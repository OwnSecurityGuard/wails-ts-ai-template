package store

import (
	"xorm.io/xorm"

	"{{.ModulePath}}/internal/apperr"
	"{{.ModulePath}}/internal/store/model"
)

type ChatRepo struct{ engine *xorm.Engine }

func (r *ChatRepo) CreateSession(title, modelName string) (int64, error) {
	return r.CreateSessionIn(title, modelName, 0)
}

// CreateSessionIn 把会话挂到指定工作区。workspaceID<=0 只在旧调用和测试里出现，
// 生产路径由 service 强制传有效 id。
func (r *ChatRepo) CreateSessionIn(title, modelName string, workspaceID int64) (int64, error) {
	row := &model.ChatSession{Title: title, Model: modelName, WorkspaceID: workspaceID}
	if _, err := r.engine.Insert(row); err != nil {
		return 0, apperr.New(apperr.DBInitFailed, err.Error())
	}
	return row.ID, nil
}

func (r *ChatRepo) ListSessions() ([]*model.ChatSession, error) { return r.ListSessionsIn(0) }

// ListSessionsIn 只列本工作区的会话。排序规则与 ListSessions 相同，
// 并列时按 id 兜底——updated_at 只到秒，同秒建的会话不能靠 SQLite 的任意顺序。
func (r *ChatRepo) ListSessionsIn(workspaceID int64) ([]*model.ChatSession, error) {
	var rows []*model.ChatSession
	q := r.engine.NewSession()
	defer q.Close()
	if workspaceID > 0 {
		q = q.Where("workspace_id = ?", workspaceID)
	}
	err := q.Desc("updated_at").Desc("id").Find(&rows)
	if err != nil {
		return nil, apperr.New(apperr.DBInitFailed, err.Error())
	}
	// 空库也返回空切片而不是 Find 留下的 nil：nil 序列化成 null（同 AllMessages 末尾的口径）。
	// 这条在 class 模式的绑定里看不出来（$Create.Array 把 null 兜成 []），但 `task dev`/`task build`
	// 用的是 `-i` 的 interface 模式，原样透传——前端拿到 null 就在 .filter 上炸，且只在零会话的新库里炸。
	out := make([]*model.ChatSession, len(rows))
	copy(out, rows)
	return out, nil
}

func (r *ChatRepo) RenameSession(id int64, title string) error {
	// 必须点名 Cols("title")：xorm 的 Update 跳过零值字符串列，
	// 不点名的话 RenameSession(id, "") 只刷 updated_at、标题原样留着却返回 nil。
	updated, err := r.engine.ID(id).Cols("title").Update(&model.ChatSession{Title: title})
	if err != nil {
		return apperr.New(apperr.DBInitFailed, err.Error())
	}
	if updated == 0 {
		return apperr.New(apperr.DBNotFound, "session not found")
	}
	return nil
}

// DeleteSession 显式多步删而不依赖 FK 级联：foreign_keys 开关依赖连接串，
// 模板不该把数据完整性押在一个 DSN 参数上。
// 运行记录（ai_trace / ai_trace_step）也在这一个事务里清掉——会话没了，
// 它的诊断数据再留着只是一堆查不到的孤儿。
func (r *ChatRepo) DeleteSession(id int64) error {
	session := r.engine.NewSession()
	defer session.Close()
	// 必须显式 Begin：NewSession 出来是 isAutoCommit=true（session.go:119），
	// 不 Begin 时几条 DELETE 各自成事务，中间崩就留下无主消息；
	// 而 Commit() 在 isAutoCommit 时直接返回 nil（session_tx.go:44 的守卫），
	// 光写 Commit 看着像事务、其实什么都没做。
	if err := session.Begin(); err != nil {
		return apperr.New(apperr.DBInitFailed, err.Error())
	}
	if _, err := session.Where("session_id = ?", id).Delete(new(model.ChatMessage)); err != nil {
		session.Rollback()
		return apperr.New(apperr.DBInitFailed, err.Error())
	}
	if err := deleteSessionTraces(session, id); err != nil {
		session.Rollback()
		return apperr.New(apperr.DBInitFailed, err.Error())
	}
	affected, err := session.ID(id).Delete(new(model.ChatSession))
	if err != nil {
		session.Rollback()
		return apperr.New(apperr.DBInitFailed, err.Error())
	}
	// 会话行影响 0 行就是不存在，报错而不是静默成功——和 RenameSession 保持一致。
	if affected == 0 {
		session.Rollback()
		return apperr.New(apperr.DBNotFound, "session not found")
	}
	// Commit 的错误必须包装：xorm 原样透传驱动错误（session_tx.go:49），
	// 裸 error 过 Wails 的序列化边界只剩 {}，前端拿不到 code。
	// 这里不补 Rollback：Commit 在真正调 tx.Commit 之前就把 isCommitedOrRollbacked 置真
	// （session_tx.go:46），之后再 Rollback 只会被 32 行的守卫吞掉返回 nil，是假清理。
	if err := session.Commit(); err != nil {
		return apperr.New(apperr.DBInitFailed, err.Error())
	}
	return nil
}

// AppendMessage 把消息和会话的 updated_at 一起写入（ListSessions 靠它按最近活动排序）。
//
// 这个结构是实测出来的，改之前请读完：
//   - 存在性检查放在事务外。挪进去后并发删除会爆发 "database is locked (517)"
//     （实测 60 轮 3865 次）：deferred 事务因读操作拿到 SHARED 锁，再想升写时撞上
//     别的写者已提交，WAL 直接返回 BUSY_SNAPSHOT，而 busy_timeout 对这种锁升级死锁不重试。
//     事务里只放写语句，第一条 INSERT 就去取 RESERVED，排队交给 busy_timeout。
//   - 检查与插入之间有空窗，会话可能刚好被删掉，插进去的消息会成孤儿
//     （实测 60 轮 41 轮出现）。所以插入后仍要核对 touch 的影响行数：按主键更新只可能改
//     0 或 1 行，0 就说明会话已消失，回滚，别把孤儿留在库里。
func (r *ChatRepo) AppendMessage(sessionID int64, role, content, toolName string) (*model.ChatMessage, error) {
	exist, err := r.engine.ID(sessionID).Exist(new(model.ChatSession))
	if err != nil {
		return nil, apperr.New(apperr.DBInitFailed, err.Error())
	}
	if !exist {
		return nil, apperr.New(apperr.DBNotFound, "session not found")
	}

	session := r.engine.NewSession()
	defer session.Close()
	if err := session.Begin(); err != nil {
		return nil, apperr.New(apperr.DBInitFailed, err.Error())
	}
	msg := &model.ChatMessage{SessionID: sessionID, Role: role, Content: content, ToolName: toolName}
	if _, err := session.Insert(msg); err != nil {
		session.Rollback()
		return nil, apperr.New(apperr.DBInitFailed, err.Error())
	}
	// 必须点名 Cols("updated_at")：今天传的是空 bean，不带 Cols 时 xorm 只会跳过
	// 全零字段、生成的 SQL 恰好也只有 updated_at 一列（实测两种写法 SQL 相同）；
	// 但那是"bean 刚好全零"的巧合——哪天往这里填了字段又漏掉 Cols，它就会跟着被写库
	// （实测 &ChatSession{Model:"hijack"} 不带 Cols 生成 SET `model` = ?, `updated_at` = ?）。
	affected, err := session.ID(sessionID).Cols("updated_at").Update(new(model.ChatSession))
	if err != nil {
		session.Rollback()
		return nil, apperr.New(apperr.DBInitFailed, err.Error())
	}
	if affected == 0 {
		session.Rollback()
		return nil, apperr.New(apperr.DBNotFound, "session not found")
	}
	// Commit 失败不补 Rollback，原因见 DeleteSession 里的说明。
	if err := session.Commit(); err != nil {
		return nil, apperr.New(apperr.DBInitFailed, err.Error())
	}
	return msg, nil
}

// RecentMessages 取最近 limit 条并按时间正序返回（AI 上下文顺序敏感）。
func (r *ChatRepo) RecentMessages(sessionID int64, limit int) ([]*model.ChatMessage, error) {
	exist, err := r.engine.ID(sessionID).Exist(new(model.ChatSession))
	if err != nil {
		return nil, apperr.New(apperr.DBInitFailed, err.Error())
	}
	if !exist {
		return nil, apperr.New(apperr.DBNotFound, "session not found")
	}
	if limit <= 0 {
		// 调用方是计划二的 AI 服务，传的是设置里的 ai.context_window（本轮没有消费者，
		// grep RecentMessages 只有这里和测试），所以这层只兜住 <=0。
		// 兜底取 model.DefaultContextValue——那个数字形态就为这件事存在：
		// 不重写字面量 20（两处各写一份迟早分叉），也不在这里 Atoi 字符串形态
		// （那等于当场为"仓库自己把常量写错"决定一种失败下场，而 service 层当年
		// 对同一个常量选的是另一种）。这种手误现在由 model/setting_test.go 的
		// 形态一致性断言来抓，不再靠运行期分支。
		limit = model.DefaultContextValue
	}
	var desc []*model.ChatMessage
	err = r.engine.Where("session_id = ?", sessionID).Desc("id").Limit(limit).Find(&desc)
	if err != nil {
		return nil, apperr.New(apperr.DBInitFailed, err.Error())
	}
	out := make([]*model.ChatMessage, len(desc))
	for i, m := range desc {
		out[len(desc)-1-i] = m
	}
	return out, nil
}

func (r *ChatRepo) CountMessages() (int64, error) {
	n, err := r.engine.Count(new(model.ChatMessage))
	if err != nil {
		return 0, apperr.New(apperr.DBInitFailed, err.Error())
	}
	return n, nil
}

// CountSessions 与 CountMessages 对称，给 StatsService 用：
// 不再"取全表再 len()"（计划一 §0.5 记的推迟项）。
func (r *ChatRepo) CountSessions() (int64, error) {
	n, err := r.engine.Count(new(model.ChatSession))
	if err != nil {
		return 0, apperr.New(apperr.DBInitFailed, err.Error())
	}
	return n, nil
}

// CountSessionsIn / CountMessagesIn 是工作区口径的首页统计。消息表没有 workspace_id，
// 经会话表 join 过去，避免再存一份会漂移的冗余列。
func (r *ChatRepo) CountSessionsIn(workspaceID int64) (int64, error) {
	n, err := r.engine.Where("workspace_id = ?", workspaceID).Count(new(model.ChatSession))
	if err != nil {
		return 0, apperr.New(apperr.DBInitFailed, err.Error())
	}
	return n, nil
}

func (r *ChatRepo) CountMessagesIn(workspaceID int64) (int64, error) {
	var row struct {
		C int64 `xorm:"c"`
	}
	_, err := r.engine.SQL(
		"SELECT COUNT(*) AS c FROM `chat_message` m INNER JOIN `chat_session` s ON s.id = m.session_id WHERE s.workspace_id = ?",
		workspaceID,
	).Get(&row)
	if err != nil {
		return 0, apperr.New(apperr.DBInitFailed, err.Error())
	}
	return row.C, nil
}

// AllMessages 取整段会话历史，按 id 正序（给聊天页显示）。
// 给 AI 的上下文用 RecentMessages：那条按 limit 截断，这条不截。
func (r *ChatRepo) AllMessages(sessionID int64) ([]*model.ChatMessage, error) {
	exist, err := r.engine.ID(sessionID).Exist(new(model.ChatSession))
	if err != nil {
		return nil, apperr.New(apperr.DBInitFailed, err.Error())
	}
	if !exist {
		return nil, apperr.New(apperr.DBNotFound, "session not found")
	}
	var rows []*model.ChatMessage
	// 必须点名 Asc("id")：无 ORDER BY 时 SQLite 不保证次序，
	// 删过行的库里"按插入顺序返回"会破（同 ListSessions 补 Desc("id") 的理由）。
	if err := r.engine.Where("session_id = ?", sessionID).Asc("id").Find(&rows); err != nil {
		return nil, apperr.New(apperr.DBInitFailed, err.Error())
	}
	// 空历史返回空切片而不是 Find 留下的 nil：nil 序列化成 null（见测试）。
	out := make([]*model.ChatMessage, len(rows))
	copy(out, rows)
	return out, nil
}

// GetSession 给 ChatService.CreateSession 用：Insert 会把自增 id 写回行对象，
// 但服务层要的是整行（title/model/created_at 都在库里生成），所以按 id 再读一次。
func (r *ChatRepo) GetSession(id int64) (*model.ChatSession, error) {
	row := &model.ChatSession{}
	ok, err := r.engine.ID(id).Get(row)
	if err != nil {
		return nil, apperr.New(apperr.DBInitFailed, err.Error())
	}
	if !ok {
		return nil, apperr.New(apperr.DBNotFound, "session not found")
	}
	return row, nil
}
