package store

import (
	"path/filepath"
	"testing"

	"{{.ModulePath}}/internal/apperr"
	"{{.ModulePath}}/internal/store/model"
)

func TestWorkspaceCRUDAndCurrent(t *testing.T) {
	s := newTestStore(t)
	// 仓储 layer 的 dir 是用户传入的绝对路径，不创建目录、不校验存在性（那是服务层的职责）。
	userDir := filepath.Join(t.TempDir(), "my-project")
	ws, err := s.Workspace.Create("项目 A", userDir)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	all, err := s.Workspace.List()
	if err != nil || len(all) != 2 {
		t.Fatalf("List = %d rows, err %v, want 2 (默认 + 新建)", len(all), err)
	}
	cur, err := s.Workspace.Current()
	if err != nil || cur.ID != model.DefaultWorkspaceID {
		t.Fatalf("Current = %+v, err %v, want default", cur, err)
	}
	if err := s.Workspace.SetCurrent(ws.ID); err != nil {
		t.Fatalf("SetCurrent: %v", err)
	}
	cur, _ = s.Workspace.Current()
	if cur.ID != ws.ID {
		t.Fatalf("Current = %d, want %d", cur.ID, ws.ID)
	}
	if err := s.Workspace.Rename(ws.ID, "  改名  "); err != nil {
		t.Fatalf("Rename: %v", err)
	}
	got, _ := s.Workspace.Get(ws.ID)
	if got.Name != "改名" {
		t.Fatalf("name = %q, want 改名", got.Name)
	}
	if got, err := s.Workspace.ResolveDir(ws.ID); err != nil || got != userDir {
		t.Fatalf("ResolveDir = %q, err %v, want %q", got, err, userDir)
	}
	// SetDir 只落库，不改磁盘。
	newDir := filepath.Join(t.TempDir(), "moved")
	if err := s.Workspace.SetDir(ws.ID, newDir); err != nil {
		t.Fatalf("SetDir: %v", err)
	}
	if got, _ := s.Workspace.ResolveDir(ws.ID); got != newDir {
		t.Fatalf("ResolveDir after SetDir = %q, want %q", got, newDir)
	}
	// 默认工作区不可删：存量数据都在它里面。
	if code := apperr.Code(s.Workspace.Delete(model.DefaultWorkspaceID)); code != apperr.ValidationFailed {
		t.Fatalf("delete default code = %q, want validation.failed", code)
	}
	if err := s.Workspace.Delete(ws.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	// 删除工作区只删库记录，绝不删用户目录（目录本来就没被我们创建）。
	if code := apperr.Code(func() error { _, e := s.Workspace.Get(ws.ID); return e }()); code != apperr.DBNotFound {
		t.Fatalf("delete 后 Get code = %q, want db.not_found", code)
	}
}

func TestWorkspaceDeleteCascades(t *testing.T) {
	s := newTestStore(t)
	ws, err := s.Workspace.Create("待删", filepath.Join(t.TempDir(), "cascade"))
	if err != nil {
		t.Fatal(err)
	}
	sid, err := s.Chat.CreateSessionIn("会话", "m", ws.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Chat.AppendMessage(sid, "user", "hi", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.Demo.CreateIn(&model.DemoItem{Name: "item"}, ws.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.Workspace.SetMemory(ws.ID, "记忆"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Workspace.SaveSkill(&model.WorkspaceSkill{
		WorkspaceID: ws.ID, Kind: model.SkillKindInstruction, Name: "技能", Content: "内容", Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	// 默认工作区也放一份，级联不能误伤它。
	if _, err := s.Chat.CreateSessionIn("保留", "m", model.DefaultWorkspaceID); err != nil {
		t.Fatal(err)
	}
	if err := s.Workspace.Delete(ws.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	for _, tc := range []struct {
		table string
		col   string
		id    int64
	}{
		{"chat_session", "workspace_id", ws.ID},
		{"chat_message", "session_id", sid},
		{"demo_item", "workspace_id", ws.ID},
		{"workspace_memory", "workspace_id", ws.ID},
		{"workspace_skill", "workspace_id", ws.ID},
	} {
		n, err := s.engine.Table(tc.table).Where(tc.col+" = ?", tc.id).Count()
		if err != nil {
			t.Fatalf("count %s: %v", tc.table, err)
		}
		if n != 0 {
			t.Fatalf("%s 残留 %d 行", tc.table, n)
		}
	}
	n, err := s.Chat.CountSessionsIn(model.DefaultWorkspaceID)
	if err != nil || n != 1 {
		t.Fatalf("默认工作区会话 = %d, err %v, want 1", n, err)
	}
}

func TestWorkspaceMemoryAndSkillsUpsert(t *testing.T) {
	s := newTestStore(t)
	if got, err := s.Workspace.Memory(model.DefaultWorkspaceID); err != nil || got != "" {
		t.Fatalf("新工作区记忆 = %q, err %v, want 空串", got, err)
	}
	if err := s.Workspace.SetMemory(model.DefaultWorkspaceID, "第一版"); err != nil {
		t.Fatal(err)
	}
	if err := s.Workspace.SetMemory(model.DefaultWorkspaceID, "第二版"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Workspace.Memory(model.DefaultWorkspaceID); got != "第二版" {
		t.Fatalf("记忆 = %q, want 第二版（重复写不能撞唯一键）", got)
	}
	skills, err := s.Workspace.Skills(model.DefaultWorkspaceID, false)
	if err != nil || len(skills) != 4 {
		t.Fatalf("默认工具 = %d, err %v, want 4", len(skills), err)
	}
	// 有副作用的工具默认关闭，用户不主动开就不该进工具集。
	for _, sk := range skills {
		if sk.Name == "workspace_write" && sk.Enabled {
			t.Fatal("workspace_write 默认应关闭")
		}
	}
	// 按 (workspace_id,kind,name) 查重：关掉再开都应该只有一行。
	skills[0].Enabled = false
	saved, err := s.Workspace.SaveSkill(skills[0])
	if err != nil || saved.Enabled {
		t.Fatalf("关工具失败: %+v, %v", saved, err)
	}
	skills[0].Enabled = true
	if _, err := s.Workspace.SaveSkill(skills[0]); err != nil {
		t.Fatalf("再开工具: %v", err)
	}
	all, _ := s.Workspace.Skills(model.DefaultWorkspaceID, false)
	if len(all) != 4 {
		t.Fatalf("工具/技能总行数 = %d, want 4", len(all))
	}
	enabled, _ := s.Workspace.Skills(model.DefaultWorkspaceID, true)
	if len(enabled) != 3 {
		t.Fatalf("启用行数 = %d, want 3", len(enabled))
	}
}

func TestWorkspaceScopedChatAndDemo(t *testing.T) {
	s := newTestStore(t)
	ws, _ := s.Workspace.Create("另一区", filepath.Join(t.TempDir(), "scoped"))
	_, err := s.Chat.CreateSessionIn("本区会话", "m", ws.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Demo.CreateIn(&model.DemoItem{Name: "本区商品"}, ws.ID); err != nil {
		t.Fatal(err)
	}
	sessions, _ := s.Chat.ListSessionsIn(ws.ID)
	if len(sessions) != 1 || sessions[0].WorkspaceID != ws.ID {
		t.Fatalf("会话隔离失败: %+v", sessions)
	}
	res, err := s.Demo.ListIn(ListQuery{Page: 1, Size: 10}, ws.ID)
	if err != nil || res.Total != 1 {
		t.Fatalf("数据隔离失败: total=%d err=%v", res.Total, err)
	}
	if _, err := s.Demo.GetIn(res.Items[0].ID, model.DefaultWorkspaceID); apperr.Code(err) != apperr.DBNotFound {
		t.Fatalf("跨区 Get code = %q, want db.not_found", apperr.Code(err))
	}
	// UpdateIn 强制写回工作区归属：前端带来的旧对象改不了它。
	res.Items[0].WorkspaceID = model.DefaultWorkspaceID
	if err := s.Demo.UpdateIn(res.Items[0], ws.ID); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Demo.GetIn(res.Items[0].ID, ws.ID)
	if got.WorkspaceID != ws.ID {
		t.Fatalf("UpdateIn 把归属改成了 %d", got.WorkspaceID)
	}
}
