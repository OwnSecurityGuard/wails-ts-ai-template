package store

import (
	"path/filepath"
	"testing"

	"xorm.io/xorm"

	"{{.ModulePath}}/internal/store/model"

	_ "modernc.org/sqlite"
)

func TestMigrationsCreateVersionTableAndStampCurrent(t *testing.T) {
	s := newTestStore(t)
	ok, err := s.engine.IsTableExist("schema_version")
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("schema_version 表未建出")
	}
	if got := s.schemaVersion(); got != currentSchemaVersion {
		t.Fatalf("schemaVersion() = %d, want %d", got, currentSchemaVersion)
	}
}

func TestMigrationUpgradesExistingSettingValue(t *testing.T) {
	// 模拟真正的老库：版本表不存在、setting 里已有 legacy 默认值。
	// 用原生 SQL 造，而不是先 New() 再 Set()——后者会先把版本 stamp 到 1，
	// 再写入的 legacy 值当然不会再被迁移（那不是老库的形状）。
	dbPath := filepath.Join(t.TempDir(), "old.db")
	old, err := xorm.NewEngine("sqlite", dsn(dbPath))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec("CREATE TABLE `setting` (`key` TEXT PRIMARY KEY, `value` TEXT, `updated_at` DATETIME)"); err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec("INSERT INTO `setting` (`key`, `value`) VALUES (?, ?)", model.KeyAIModel, "legacy-model"); err != nil {
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}

	second, err := New(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()

	got, err := second.Settings.Get("ai.model")
	if err != nil {
		t.Fatal(err)
	}
	if got != "gpt-4o-mini" {
		t.Fatalf("迁移后 ai.model = %q, want gpt-4o-mini（老值必须被升级）", got)
	}
}

func TestMigrationV2BackfillsExistingDataIntoDefaultWorkspace(t *testing.T) {
	// 造真正的 v1 库：没有工作区列、版本表停在 1，里面有会话和数据条目。
	dbPath := filepath.Join(t.TempDir(), "v1.db")
	old, err := xorm.NewEngine("sqlite", dsn(dbPath))
	if err != nil {
		t.Fatal(err)
	}
	for _, ddl := range []string{
		"CREATE TABLE `chat_session` (`id` INTEGER PRIMARY KEY AUTOINCREMENT, `title` TEXT, `model` TEXT, `created_at` DATETIME, `updated_at` DATETIME)",
		"CREATE TABLE `demo_item` (`id` INTEGER PRIMARY KEY AUTOINCREMENT, `name` TEXT, `price` REAL, `quantity` INTEGER, `created_at` DATETIME, `updated_at` DATETIME)",
		"CREATE TABLE `schema_version` (`id` INTEGER PRIMARY KEY AUTOINCREMENT, `version` INTEGER)",
	} {
		if _, err := old.Exec(ddl); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := old.Exec("INSERT INTO `chat_session` (`title`,`model`) VALUES (?,?)", "老会话", "m"); err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec("INSERT INTO `demo_item` (`name`,`price`,`quantity`) VALUES (?,?,?)", "老商品", 2, 3); err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec("INSERT INTO `schema_version` (`version`) VALUES (1)"); err != nil {
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}

	s, err := New(dbPath)
	if err != nil {
		t.Fatalf("升级打开失败: %v", err)
	}
	defer s.Close()
	if n, err := s.Chat.CountSessionsIn(model.DefaultWorkspaceID); err != nil || n != 1 {
		t.Fatalf("老会话未归入默认工作区: n=%d err=%v", n, err)
	}
	if sum, err := s.Demo.SummaryIn(model.DefaultWorkspaceID); err != nil || sum.Count != 1 {
		t.Fatalf("老数据条目未归入默认工作区: %+v err=%v", sum, err)
	}
	cur, err := s.Workspace.Current()
	if err != nil || cur.ID != model.DefaultWorkspaceID {
		t.Fatalf("默认工作区缺失: %+v err=%v", cur, err)
	}
	skills, err := s.Workspace.Skills(model.DefaultWorkspaceID, true)
	if err != nil || len(skills) != 3 {
		t.Fatalf("默认工具开关 = %d, err %v, want 3", len(skills), err)
	}
}

func TestMigrationV3BackfillsWorkspaceDir(t *testing.T) {
	// 造一个停在 v2 的库，里面有工作区但没有 dir 值（v2 时代还没有这个字段）。
	dbPath := filepath.Join(t.TempDir(), "v2.db")
	dataDir := filepath.Dir(dbPath)
	old, err := xorm.NewEngine("sqlite", dsn(dbPath))
	if err != nil {
		t.Fatal(err)
	}
	for _, ddl := range []string{
		"CREATE TABLE `workspace` (`id` INTEGER PRIMARY KEY AUTOINCREMENT, `name` TEXT, `dir` TEXT, `is_current` INTEGER, `created_at` DATETIME, `updated_at` DATETIME)",
		"CREATE TABLE `schema_version` (`id` INTEGER PRIMARY KEY AUTOINCREMENT, `version` INTEGER)",
	} {
		if _, err := old.Exec(ddl); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := old.Exec("INSERT INTO `workspace` (`id`,`name`,`dir`,`is_current`) VALUES (1,'Default','',1)"); err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec("INSERT INTO `schema_version` (`version`) VALUES (2)"); err != nil {
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}

	s, err := New(dbPath)
	if err != nil {
		t.Fatalf("升级打开失败: %v", err)
	}
	defer s.Close()
	got, err := s.Workspace.ResolveDir(model.DefaultWorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(dataDir, "workspaces", "1")
	if got != want {
		t.Fatalf("回填 dir = %q, want %q", got, want)
	}

	// 用户改过的值不能被重复迁移冲掉：再开一次仍保留自定义路径。
	custom := filepath.Join(dataDir, "my-notes")
	if err := s.Workspace.SetDir(model.DefaultWorkspaceID, custom); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s2, err := New(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	if got, _ := s2.Workspace.ResolveDir(model.DefaultWorkspaceID); got != custom {
		t.Fatalf("重复迁移覆盖了用户 dir = %q, want %q", got, custom)
	}
}

func TestMigrationRunsOnceAndKeepsUserEdit(t *testing.T) {
	// 升级只在版本跃迁时跑一次：用户在新版本里改过的值不能被下次启动再冲掉。
	dbPath := filepath.Join(t.TempDir(), "twice.db")
	s, err := New(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Settings.Set("ai.model", "my-custom-model"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	s2, err := New(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	got, err := s2.Settings.Get("ai.model")
	if err != nil {
		t.Fatal(err)
	}
	if got != "my-custom-model" {
		t.Fatalf("第二次打开后 ai.model = %q, want my-custom-model（迁移重复执行了）", got)
	}
}
