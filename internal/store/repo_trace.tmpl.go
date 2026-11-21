package store

import (
	"xorm.io/xorm"

	"{{.ModulePath}}/internal/apperr"
	"{{.ModulePath}}/internal/store/model"
)

// TraceKeepPerSession 是每个会话保留的运行记录条数上限。导出是给服务层做入参收窄：
// 读超过这个数也没有更多行存在。
//
// 诊断数据的价值随时间衰减，而它是逐轮产生的：不设上限的话，长期使用后库里会堆着
// 几百轮早没人看的 step。裁剪放在写入的同一个事务里，读路径就不必再关心陈旧数据。
const TraceKeepPerSession = 50

type AITraceRepo struct{ engine *xorm.Engine }

// TraceDetail 是一轮记录连同它的 step。一次查询取回整批 step 再按 trace_id 分组，
// 而不是逐轮查一次——抽屉打开时要的多半是最近若干轮，N+1 会立刻显形。
type TraceDetail struct {
	Run   *model.AITrace
	Steps []*model.AITraceStep
}

// Save 把一轮记录和它所有 step 写进同一个事务，并顺手裁掉该会话超额的旧记录。
//
// 会话存在性检查放在事务外，理由与 ChatRepo.AppendMessage 相同：deferred 事务里先读
// 会拿到 SHARED 锁，再想升写时可能撞上 BUSY_SNAPSHOT，而 busy_timeout 对这种锁升级不重试。
// 检查与写入之间有空窗，会话刚好被删掉时这两行就是查不到的孤儿——代价可接受，
// 但不要为了"彻底"把检查挪进事务，那会换来更常见的写失败。
func (r *AITraceRepo) Save(run *model.AITrace, steps []*model.AITraceStep) error {
	if run == nil {
		return apperr.New(apperr.ValidationFailed, "trace is required")
	}
	exist, err := r.engine.ID(run.SessionID).Exist(new(model.ChatSession))
	if err != nil {
		return apperr.New(apperr.DBInitFailed, err.Error())
	}
	if !exist {
		// 会话在运行期间被删了：没什么可记的，安静跳过而不是报错。
		return nil
	}
	session := r.engine.NewSession()
	defer session.Close()
	// 必须显式 Begin：NewSession 出来是 isAutoCommit=true，插入与裁剪会各自成事务，
	// 中间失败就留下"有 run 没 step"或"该裁的没裁"的半截状态。
	if err := session.Begin(); err != nil {
		return apperr.New(apperr.DBInitFailed, err.Error())
	}
	if _, err := session.Insert(run); err != nil {
		session.Rollback()
		return apperr.New(apperr.DBInitFailed, err.Error())
	}
	// TraceID 由这里统一回填：映射发生在 Insert 之前，调用方那时还拿不到自增 id。
	for _, st := range steps {
		st.TraceID = run.ID
	}
	if len(steps) > 0 {
		if _, err := session.Insert(&steps); err != nil {
			session.Rollback()
			return apperr.New(apperr.DBInitFailed, err.Error())
		}
	}
	if err := pruneTraces(session, run.SessionID); err != nil {
		session.Rollback()
		return apperr.New(apperr.DBInitFailed, err.Error())
	}
	// Commit 失败不补 Rollback，原因见 ChatRepo.DeleteSession 里的说明。
	if err := session.Commit(); err != nil {
		return apperr.New(apperr.DBInitFailed, err.Error())
	}
	return nil
}

// idRow 只为了让 xorm 能把单列结果扫出来：Find 需要一个结构体切片，
// 直接给它 []int64 是未定义行为。
type idRow struct {
	ID int64 `xorm:"'id'"`
}

// pruneTraces 删掉该会话除最近 TraceKeepPerSession 轮之外的所有记录（含 step）。
// 子查询而不是 "LIMIT -1 OFFSET n"：后者是 SQLite 的方言，读代码的人得先查文档。
func pruneTraces(session *xorm.Session, sessionID int64) error {
	var stale []idRow
	err := session.SQL(
		"SELECT `id` FROM `ai_trace` WHERE `session_id` = ? AND `id` NOT IN "+
			"(SELECT `id` FROM `ai_trace` WHERE `session_id` = ? ORDER BY `id` DESC LIMIT ?)",
		sessionID, sessionID, TraceKeepPerSession,
	).Find(&stale)
	if err != nil {
		return err
	}
	if len(stale) == 0 {
		return nil
	}
	ids := make([]int64, len(stale))
	for i, row := range stale {
		ids[i] = row.ID
	}
	if _, err := session.In("trace_id", ids).Delete(new(model.AITraceStep)); err != nil {
		return err
	}
	_, err = session.In("id", ids).Delete(new(model.AITrace))
	return err
}

// ListBySession 返回某个会话的运行记录，新的在前（落库与列表都按 id 递增，倒序即时间序）。
// 每条记录的 Steps 已按 Seq 排好；空会话返回空切片而不是 nil（同 AllMessages 的口径）。
func (r *AITraceRepo) ListBySession(sessionID int64, limit int) ([]*TraceDetail, error) {
	// 与会话的其它读方法保持一致：不存在的会话报 db.not_found，而不是安静地返回空。
	exist, err := r.engine.ID(sessionID).Exist(new(model.ChatSession))
	if err != nil {
		return nil, apperr.New(apperr.DBInitFailed, err.Error())
	}
	if !exist {
		return nil, apperr.New(apperr.DBNotFound, "session not found")
	}
	if limit <= 0 {
		limit = TraceKeepPerSession
	}

	var runs []*model.AITrace
	// 必须补 Asc/Desc 显式排序：SQLite 对没有 ORDER BY 的查询不保证次序，
	// 而"最近一轮在最上面"是这个视图唯一的排序语义。
	if err := r.engine.Where("session_id = ?", sessionID).Desc("id").Limit(limit).Find(&runs); err != nil {
		return nil, apperr.New(apperr.DBInitFailed, err.Error())
	}
	return attachSteps(r.engine, runs)
}

// ListByWorkspace 返回工作区内所有会话的运行记录，新的在前。给独立 trace 窗口
// 做跨会话观察用：窗口不跟着聊天页的"当前会话"走，否则后台那轮就看不见了。
// 仍然受调用方 limit 收窄——一个区可能有几十个会话，全量拉会成为启动瓶颈。
func (r *AITraceRepo) ListByWorkspace(workspaceID int64, limit int) ([]*TraceDetail, error) {
	if limit <= 0 {
		limit = TraceKeepPerSession
	}
	var runs []*model.AITrace
	// 走 join 而不是先查会话再逐个 ListBySession：后者是 N+1，且顺序要自己归并。
	// 原生 SQL 的列映射由 xorm 按字段名处理，与 Find(&runs) 的其它读法一致。
	if err := r.engine.SQL(
		"SELECT `t`.* FROM `ai_trace` `t` INNER JOIN `chat_session` `s` ON `s`.`id` = `t`.`session_id` "+
			"WHERE `s`.`workspace_id` = ? ORDER BY `t`.`id` DESC LIMIT ?",
		workspaceID, limit,
	).Find(&runs); err != nil {
		return nil, apperr.New(apperr.DBInitFailed, err.Error())
	}
	return attachSteps(r.engine, runs)
}

// attachSteps 一次取出这批 run 的所有 step 再按 trace_id 分组。
// 抽屉与观察窗共用，避免"两个视图一个 N+1 一个没有"的分叉。
func attachSteps(engine *xorm.Engine, runs []*model.AITrace) ([]*TraceDetail, error) {
	out := make([]*TraceDetail, 0, len(runs))
	if len(runs) == 0 {
		return out, nil
	}

	ids := make([]int64, len(runs))
	for i, run := range runs {
		ids[i] = run.ID
	}
	var steps []*model.AITraceStep
	if err := engine.In("trace_id", ids).Asc("trace_id").Asc("seq").Find(&steps); err != nil {
		return nil, apperr.New(apperr.DBInitFailed, err.Error())
	}
	byTrace := make(map[int64][]*model.AITraceStep, len(runs))
	for _, st := range steps {
		byTrace[st.TraceID] = append(byTrace[st.TraceID], st)
	}
	for _, run := range runs {
		out = append(out, &TraceDetail{Run: run, Steps: byTrace[run.ID]})
	}
	return out, nil
}

// deleteSessionTraces 在调用方的事务里清掉某个会话的运行记录。
// 与消息一样手工两步删：不依赖 FK 级联（DSN 里虽然开了 foreign_keys，
// 但模板不该把数据完整性押在一个连接串参数上）。
func deleteSessionTraces(session *xorm.Session, sessionID int64) error {
	if _, err := session.Exec(
		"DELETE FROM `ai_trace_step` WHERE `trace_id` IN (SELECT `id` FROM `ai_trace` WHERE `session_id` = ?)",
		sessionID,
	); err != nil {
		return err
	}
	_, err := session.Where("session_id = ?", sessionID).Delete(new(model.AITrace))
	return err
}
