package store

import (
	"path/filepath"
	"strconv"

	"xorm.io/xorm"

	"{{.ModulePath}}/internal/apperr"
	"{{.ModulePath}}/internal/store/model"
)

// currentSchemaVersion 是最新结构版本。每改一次 model 字段或默认值语义就 +1，
// 并在 migrations 里追加一步——Sync 只会加列，老库的行数据不会自己变。
const currentSchemaVersion = 3

type schemaVersionRow struct {
	ID      int64 `xorm:"pk autoincr 'id'"`
	Version int   `xorm:"'version'"`
}

// xorm 默认按类型名推表名（schema_version_row），这里必须点名——测试与运维都看 schema_version。
func (schemaVersionRow) TableName() string { return "schema_version" }

// migration 是一个有序升级步骤。Up 必须幂等：中途失败重开时已跑过的步骤不会重来，
// 但同一个版本内的 Up 可能被执行两次（stamp 在最后）。
type migration struct {
	to int
	up func(*xorm.Engine, string) error
}

// v1：早期版本把 ai.model 的默认值写成过 "legacy-model"，老库里留着这个值。
// SeedDefaults 只补缺失键，所以必须显式升级"已知的老默认值"；用户自定义值不动。
var migrations = []migration{
	{to: 1, up: func(e *xorm.Engine, _ string) error {
		const old, newer = "legacy-model", model.DefaultModel
		rows, err := e.Query("SELECT `key`, `value` FROM `setting` WHERE `key` = ?", model.KeyAIModel)
		if err != nil {
			return err
		}
		if len(rows) == 0 || string(rows[0]["value"]) != old {
			return nil
		}
		if _, err := e.Exec("UPDATE `setting` SET `value` = ?, `updated_at` = CURRENT_TIMESTAMP WHERE `key` = ?", newer, model.KeyAIModel); err != nil {
			return err
		}
		return nil
	}},
	// v2：工作区成为顶层单位。Sync 已经加好 workspace_* 列（新列默认 0），
	// 这里把存量会话/数据条目归到固定 id=1 的默认工作区，并补上默认工具开关。
	// 每条语句都幂等：中途失败重开时重复执行不会造出第二份数据。
	{to: 2, up: func(e *xorm.Engine, _ string) error {
		id := model.DefaultWorkspaceID
		stmts := []struct {
			sql  string
			args []any
		}{
			{"INSERT OR IGNORE INTO `workspace` (`id`,`name`,`is_current`,`created_at`,`updated_at`) VALUES (?,?,1,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)", []any{id, "Default"}},
			{"UPDATE `chat_session` SET `workspace_id` = ? WHERE `workspace_id` = 0 OR `workspace_id` IS NULL", []any{id}},
			{"UPDATE `demo_item` SET `workspace_id` = ? WHERE `workspace_id` = 0 OR `workspace_id` IS NULL", []any{id}},
		}
		for _, s := range stmts {
			args := append([]any{s.sql}, s.args...)
			if _, err := e.Exec(args...); err != nil {
				return err
			}
		}
		return seedWorkspaceTools(e, id)
	}},
	// v3：工作区新增 dir 字段——用户创建时选的目录，作为 workspace_files 工具的根。
	// Sync 已经加好列（空串），这里把存量工作区指向它们原本自动生成的专属目录，
	// 保住升级前 workspace_files 的既有行为。新工作区由 Create 写入用户选的路径。
	// 只填空串，不动用户以后改过的值：迁移可重复执行也不覆盖。
	{to: 3, up: func(e *xorm.Engine, dataDir string) error {
		ids, err := e.Query("SELECT `id` FROM `workspace`")
		if err != nil {
			return err
		}
		for _, row := range ids {
			id := string(row["id"])
			if _, err := e.Exec(
				"UPDATE `workspace` SET `dir` = ? WHERE `id` = ? AND (`dir` = '' OR `dir` IS NULL)",
				filepath.Join(dataDir, "workspaces", id), id,
			); err != nil {
				return err
			}
		}
		// 老库若还没有默认工作区（v2 之前的极端形状），补一行并指到它的默认目录。
		if _, err := e.Exec(
			"INSERT OR IGNORE INTO `workspace` (`id`,`name`,`dir`,`is_current`,`created_at`,`updated_at`) VALUES (?,?,?,1,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)",
			model.DefaultWorkspaceID, "Default",
			filepath.Join(dataDir, "workspaces", strconv.FormatInt(model.DefaultWorkspaceID, 10)),
		); err != nil {
			return err
		}
		return nil
	}},
}

func (s *Store) schemaVersion() int {
	var row schemaVersionRow
	ok, err := s.engine.Get(&row)
	if err != nil || !ok {
		return 0
	}
	return row.Version
}

// runMigrations 在 Sync 之后、SeedDefaults 之前跑：
// 新表已建好，迁移可能要写 setting 表；SeedDefaults 随后补上仍缺的键。
// dataDir 传给需要落默认磁盘路径的迁移（v3 的工作区 dir 回填）。
func runMigrations(e *xorm.Engine, dataDir string) error {
	if err := e.Sync2(new(schemaVersionRow)); err != nil {
		return apperr.New(apperr.DBInitFailed, err.Error())
	}
	var row schemaVersionRow
	ok, err := e.Get(&row)
	if err != nil {
		return apperr.New(apperr.DBInitFailed, err.Error())
	}
	version := 0
	if ok {
		version = row.Version
	}
	// 库比代码新：多半是降级运行，硬跑会破坏数据——拒绝启动而不是装作没事。
	if version > currentSchemaVersion {
		return apperr.New(apperr.DBInitFailed, "database schema is newer than the app")
	}
	for _, m := range migrations {
		if version >= m.to {
			continue
		}
		if err := m.up(e, dataDir); err != nil {
			return apperr.New(apperr.DBInitFailed, err.Error())
		}
		version = m.to
	}
	if version > 0 {
		session := e.NewSession()
		defer session.Close()
		if ok {
			_, err = session.Where("id = ?", row.ID).Cols("version").Update(&schemaVersionRow{Version: version})
		} else {
			_, err = session.Insert(&schemaVersionRow{Version: version})
		}
		if err != nil {
			return apperr.New(apperr.DBInitFailed, err.Error())
		}
	}
	return nil
}
