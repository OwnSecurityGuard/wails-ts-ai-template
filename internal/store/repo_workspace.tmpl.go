package store

import (
	"path/filepath"
	"strconv"
	"strings"

	"xorm.io/xorm"

	"{{.ModulePath}}/internal/apperr"
	"{{.ModulePath}}/internal/store/model"
)

// WorkspaceRepo 管工作区本身、它的记忆/技能，以及它的磁盘目录。
// 目录来自用户创建时选的路径（workspace.dir），存应用数据目录下的是历史默认值：
// 迁移与早期版本用它， ResolveDir 在 dir 为空时回落到这里，保证老库行为不变。
type WorkspaceRepo struct {
	engine  *xorm.Engine
	dataDir string
}

func dbErr(err error) error { return apperr.New(apperr.DBInitFailed, err.Error()) }

// legacyDir 是 dir 字段为空时的回落路径（早期版本自动生成的专属目录）。
func (r *WorkspaceRepo) legacyDir(id int64) string {
	return filepath.Join(r.dataDir, "workspaces", strconv.FormatInt(id, 10))
}

// ResolveDir 返回工作区当前生效的目录：用户选过就用它，否则回落到历史默认目录。
// 只读，不创建——用户选的目录必须已经存在（由服务层校验），回落目录由迁移建好。
func (r *WorkspaceRepo) ResolveDir(id int64) (string, error) {
	ws, err := r.Get(id)
	if err != nil {
		return "", err
	}
	if ws.Dir != "" {
		return ws.Dir, nil
	}
	return r.legacyDir(id), nil
}

func (r *WorkspaceRepo) List() ([]*model.Workspace, error) {
	rows := []*model.Workspace{}
	if err := r.engine.Asc("id").Find(&rows); err != nil {
		return nil, dbErr(err)
	}
	return rows, nil
}

func (r *WorkspaceRepo) Get(id int64) (*model.Workspace, error) {
	row := new(model.Workspace)
	ok, err := r.engine.ID(id).Get(row)
	if err != nil {
		return nil, dbErr(err)
	}
	if !ok {
		return nil, apperr.New(apperr.DBNotFound, "workspace not found")
	}
	return row, nil
}

// Current 返回 is_current 的那一个；库被手工改乱（多行/零行）时回落到默认工作区，
// 不让整个应用因为没有"当前"而打不开。
func (r *WorkspaceRepo) Current() (*model.Workspace, error) {
	row := new(model.Workspace)
	ok, err := r.engine.Where("is_current = ?", 1).Get(row)
	if err != nil {
		return nil, dbErr(err)
	}
	if !ok {
		return r.Get(model.DefaultWorkspaceID)
	}
	return row, nil
}

// SetCurrent 先清后设放在同一事务里：中间态被别的窗口读到，最坏也只是短暂没有当前工作区，
// Current() 有回落，不会炸。
func (r *WorkspaceRepo) SetCurrent(id int64) error {
	exist, err := r.engine.ID(id).Exist(new(model.Workspace))
	if err != nil {
		return dbErr(err)
	}
	if !exist {
		return apperr.New(apperr.DBNotFound, "workspace not found")
	}
	s := r.engine.NewSession()
	defer s.Close()
	if err := s.Begin(); err != nil {
		return dbErr(err)
	}
	// 必须点名 Cols：xorm 会跳过零值字段，不点名时"把 is_current 全清成 false"不会生成 SQL。
	if _, err := s.Cols("is_current").Where("id > 0").Update(new(model.Workspace)); err != nil {
		s.Rollback()
		return dbErr(err)
	}
	if _, err := s.ID(id).Cols("is_current").Update(&model.Workspace{IsCurrent: true}); err != nil {
		s.Rollback()
		return dbErr(err)
	}
	if err := s.Commit(); err != nil {
		return dbErr(err)
	}
	return nil
}

// defaultTools 与 internal/ai 的 Tool* 常量逐字对齐。store 不 import ai：
// 数据层不认识工具实现，只负责给每个工作区种一份默认开关。
// workspace_write 默认关闭：有副作用的工具必须由用户显式打开，再由确认门逐次放行。
var defaultTools = []struct {
	name    string
	enabled bool
}{
	{"query_items", true},
	{"current_time", true},
	{"workspace_files", true},
	{"workspace_write", false},
}

// seedWorkspaceTools 给新工作区补默认工具开关。幂等：迁移与 Create 都会调。
// INSERT OR IGNORE 不覆盖用户已改过的值——包括老工作区里尚无的新工具行。
func seedWorkspaceTools(e *xorm.Engine, workspaceID int64) error {
	for _, tool := range defaultTools {
		enabled := 0
		if tool.enabled {
			enabled = 1
		}
		if _, err := e.Exec(
			"INSERT OR IGNORE INTO `workspace_skill` (`workspace_id`,`kind`,`name`,`description`,`content`,`enabled`,`created_at`,`updated_at`) VALUES (?,?,?,?,?,?,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)",
			workspaceID, model.SkillKindTool, tool.name, "", "", enabled,
		); err != nil {
			return err
		}
	}
	return nil
}

// Create 建一条工作区记录。dir 是用户创建时选的绝对路径，服务层已校验它存在且是目录；
// 仓储只持久化，不创建也不删除任何磁盘目录——那是用户的数据，不属于数据库事务。
func (r *WorkspaceRepo) Create(name, dir string) (*model.Workspace, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, apperr.New(apperr.ValidationFailed, "workspace name is required")
	}
	row := &model.Workspace{Name: name, Dir: dir}
	if _, err := r.engine.Insert(row); err != nil {
		return nil, dbErr(err)
	}
	if err := seedWorkspaceTools(r.engine, row.ID); err != nil {
		return nil, dbErr(err)
	}
	return row, nil
}

// SetDir 更新工作区的文件根目录。服务层校验路径；这里只落库。
func (r *WorkspaceRepo) SetDir(id int64, dir string) error {
	updated, err := r.engine.ID(id).Cols("dir").Update(&model.Workspace{Dir: dir})
	if err != nil {
		return dbErr(err)
	}
	if updated == 0 {
		return apperr.New(apperr.DBNotFound, "workspace not found")
	}
	return nil
}

func (r *WorkspaceRepo) Rename(id int64, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return apperr.New(apperr.ValidationFailed, "workspace name is required")
	}
	updated, err := r.engine.ID(id).Cols("name").Update(&model.Workspace{Name: name})
	if err != nil {
		return dbErr(err)
	}
	if updated == 0 {
		return apperr.New(apperr.DBNotFound, "workspace not found")
	}
	return nil
}

// Delete 级联清掉工作区在数据库里拥有的一切。用户选的目录不删——那是用户的数据，
// 可能装着别的东西；工作区可以重建指向它，删库记录不等于删文件。
// 默认工作区不可删：迁移把所有存量数据都放在它里面，删掉等于让用户一手清空历史。
func (r *WorkspaceRepo) Delete(id int64) error {
	if id == model.DefaultWorkspaceID {
		return apperr.New(apperr.ValidationFailed, "default workspace cannot be deleted")
	}
	exist, err := r.engine.ID(id).Exist(new(model.Workspace))
	if err != nil {
		return dbErr(err)
	}
	if !exist {
		return apperr.New(apperr.DBNotFound, "workspace not found")
	}
	sessions, err := r.sessionsOf(id)
	if err != nil {
		return err
	}
	s := r.engine.NewSession()
	defer s.Close()
	if err := s.Begin(); err != nil {
		return dbErr(err)
	}
	for _, sid := range sessions {
		if _, err := s.Where("session_id = ?", sid).Delete(new(model.ChatMessage)); err != nil {
			s.Rollback()
			return dbErr(err)
		}
		if err := deleteSessionTraces(s, sid); err != nil {
			s.Rollback()
			return dbErr(err)
		}
	}
	if _, err := s.Where("workspace_id = ?", id).Delete(new(model.ChatSession)); err != nil {
		s.Rollback()
		return dbErr(err)
	}
	for _, table := range []any{new(model.DemoItem), new(model.WorkspaceMemory), new(model.WorkspaceSkill)} {
		if _, err := s.Where("workspace_id = ?", id).Delete(table); err != nil {
			s.Rollback()
			return dbErr(err)
		}
	}
	if _, err := s.ID(id).Delete(new(model.Workspace)); err != nil {
		s.Rollback()
		return dbErr(err)
	}
	if err := s.Commit(); err != nil {
		return dbErr(err)
	}
	// 注意：这里刻意不删磁盘目录。dir 指向用户选的任意路径，删库记录不代表能删文件。
	return nil
}

func (r *WorkspaceRepo) sessionsOf(workspaceID int64) ([]int64, error) {
	var rows []struct {
		ID int64 `xorm:"id"`
	}
	if err := r.engine.Table(new(model.ChatSession)).Where("workspace_id = ?", workspaceID).Cols("id").Find(&rows); err != nil {
		return nil, dbErr(err)
	}
	out := make([]int64, len(rows))
	for i, row := range rows {
		out[i] = row.ID
	}
	return out, nil
}

// Memory 只读整段文本。没有记录时返回空串——新工作区本来就没有记忆，
// 这不是"找不到"的错误，前端可以直接进编辑态。
func (r *WorkspaceRepo) Memory(workspaceID int64) (string, error) {
	row := new(model.WorkspaceMemory)
	ok, err := r.engine.Where("workspace_id = ?", workspaceID).Get(row)
	if err != nil {
		return "", dbErr(err)
	}
	if !ok {
		return "", nil
	}
	return row.Content, nil
}

// SetMemory 用 INSERT ... ON CONFLICT 做 upsert：工作区记忆只有一行，
// 先读再决定是否 Insert 会在并发写时撞唯一键。
func (r *WorkspaceRepo) SetMemory(workspaceID int64, content string) error {
	_, err := r.engine.Exec(
		"INSERT INTO `workspace_memory` (`workspace_id`,`content`,`updated_at`) VALUES (?,?,CURRENT_TIMESTAMP) "+
			"ON CONFLICT(`workspace_id`) DO UPDATE SET `content` = excluded.`content`, `updated_at` = CURRENT_TIMESTAMP",
		workspaceID, content)
	if err != nil {
		return dbErr(err)
	}
	return nil
}

func (r *WorkspaceRepo) Skills(workspaceID int64, enabledOnly bool) ([]*model.WorkspaceSkill, error) {
	q := r.engine.Where("workspace_id = ?", workspaceID)
	if enabledOnly {
		q = q.And("enabled = ?", 1)
	}
	rows := []*model.WorkspaceSkill{}
	if err := q.Asc("kind").Asc("id").Find(&rows); err != nil {
		return nil, dbErr(err)
	}
	return rows, nil
}

// SaveSkill 按 id 更新；id 为 0 时按 (workspace_id,kind,name) 查重再决定插入还是更新。
// 这样前端"改开关"和"新建技能"可以用同一个调用，不必先查再决定。
func (r *WorkspaceRepo) SaveSkill(skill *model.WorkspaceSkill) (*model.WorkspaceSkill, error) {
	if skill == nil || strings.TrimSpace(skill.Name) == "" {
		return nil, apperr.New(apperr.ValidationFailed, "skill name is required")
	}
	if skill.Kind != model.SkillKindTool && skill.Kind != model.SkillKindInstruction {
		return nil, apperr.New(apperr.ValidationFailed, "invalid skill kind")
	}
	skill.Name = strings.TrimSpace(skill.Name)
	if skill.ID > 0 {
		ok, err := r.engine.ID(skill.ID).Exist(new(model.WorkspaceSkill))
		if err != nil {
			return nil, dbErr(err)
		}
		if !ok {
			return nil, apperr.New(apperr.DBNotFound, "skill not found")
		}
	} else {
		old := new(model.WorkspaceSkill)
		ok, err := r.engine.Where("workspace_id = ? AND kind = ? AND name = ?", skill.WorkspaceID, skill.Kind, skill.Name).Get(old)
		if err != nil {
			return nil, dbErr(err)
		}
		if ok {
			skill.ID = old.ID
		}
	}
	if skill.ID > 0 {
		// 显式点名列：enabled=false 是合法值（xorm 默认跳过零值布尔），
		// 而 created_at 不能被前端传来的空串/零值覆盖。
		cols := []string{"workspace_id", "kind", "name", "description", "content", "enabled", "updated_at"}
		if _, err := r.engine.ID(skill.ID).Cols(cols...).Update(skill); err != nil {
			return nil, dbErr(err)
		}
		if _, err := r.engine.ID(skill.ID).Get(skill); err != nil {
			return nil, dbErr(err)
		}
		return skill, nil
	}
	if _, err := r.engine.Insert(skill); err != nil {
		return nil, dbErr(err)
	}
	return skill, nil
}

func (r *WorkspaceRepo) DeleteSkill(id int64) error {
	deleted, err := r.engine.ID(id).Delete(new(model.WorkspaceSkill))
	if err != nil {
		return dbErr(err)
	}
	if deleted == 0 {
		return apperr.New(apperr.DBNotFound, "skill not found")
	}
	return nil
}
