package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"{{.ModulePath}}/internal/ai"
	"{{.ModulePath}}/internal/apperr"
	"{{.ModulePath}}/internal/store/model"
)

func TestWorkspaceContextInjectsMemoryAndSkills(t *testing.T) {
	chat, _, s := newChat(t, "key")
	wsSvc := NewWorkspaceService(s)
	// validateDir 要求绝对路径且真实存在；测试用 t.TempDir()。
	ws, err := wsSvc.Create("项目 A", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := wsSvc.SetMemory(ws.ID, "用户偏好中文"); err != nil {
		t.Fatal(err)
	}
	if _, err := wsSvc.SaveSkill(&model.WorkspaceSkill{
		WorkspaceID: ws.ID, Kind: model.SkillKindInstruction,
		Name: "写作规范", Content: "回答用短句", Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	instruction, enabled, err := chat.workspaceContext(ws.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{ai.Instruction, "用户偏好中文", "回答用短句"} {
		if !strings.Contains(instruction, want) {
			t.Fatalf("系统提示词缺 %q: %s", want, instruction)
		}
	}
	for _, name := range []string{ai.ToolQueryItems, ai.ToolCurrentTime, ai.ToolWorkspaceFiles} {
		if !enabled[name] {
			t.Fatalf("默认工具 %s 未启用", name)
		}
	}
	// 关掉一个工具后，开关必须真的变成 false——这是工作区级工具集的落点。
	all, _ := wsSvc.Skills(ws.ID)
	for _, sk := range all {
		if sk.Kind == model.SkillKindTool && sk.Name == ai.ToolCurrentTime {
			sk.Enabled = false
			if _, err := wsSvc.SaveSkill(sk); err != nil {
				t.Fatal(err)
			}
		}
	}
	_, enabled, _ = chat.workspaceContext(ws.ID)
	if enabled[ai.ToolCurrentTime] || !enabled[ai.ToolQueryItems] {
		t.Fatalf("工具开关没生效: %+v", enabled)
	}
	dir, err := wsSvc.Dir(ws.ID)
	if err != nil {
		t.Fatal(err)
	}
	tools, err := ai.ToolsFor(&demoItemSource{repo: s.Demo, workspaceID: ws.ID}, &workspaceFileSource{dir: dir}, enabled)
	if err != nil || len(tools) != 2 {
		t.Fatalf("按开关挂工具 = %d, err %v, want 2", len(tools), err)
	}
}

func TestWorkspaceDirValidation(t *testing.T) {
	chat, _, s := newChat(t, "key")
	_ = chat
	wsSvc := NewWorkspaceService(s)
	real := t.TempDir()
	for _, tc := range []struct {
		name string
		dir  string
		want string
	}{
		{"空", "", apperr.ValidationFailed},
		{"相对路径", "relative/path", apperr.ValidationFailed},
		{"不存在", filepath.Join(real, "missing"), apperr.ValidationFailed},
		{"是文件不是目录", writeTempFile(t, real), apperr.ValidationFailed},
	} {
		if _, err := wsSvc.Create("X", tc.dir); apperr.Code(err) != tc.want {
			t.Fatalf("Create(%s) code = %q, want %q", tc.name, apperr.Code(err), tc.want)
		}
	}
	// 合法目录能建区，Dir 原样返回。
	ws, err := wsSvc.Create("OK", real)
	if err != nil {
		t.Fatalf("Create 合法目录: %v", err)
	}
	if got, _ := wsSvc.Dir(ws.ID); got != real {
		t.Fatalf("Dir = %q, want %q", got, real)
	}
}

func writeTempFile(t *testing.T, dir string) string {
	t.Helper()
	p := filepath.Join(dir, "a-file")
	if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestWorkspaceFileSourceReadsOnlyInsideWorkspace(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "note.md"), []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	src := &workspaceFileSource{dir: dir}
	names, err := src.ListFiles()
	if err != nil || len(names) != 1 || names[0] != "note.md" {
		t.Fatalf("ListFiles = %v, err %v", names, err)
	}
	got, err := src.ReadFile("note.md")
	if err != nil || got != "hello" {
		t.Fatalf("ReadFile = %q, err %v", got, err)
	}
	for _, path := range []string{
		"../" + filepath.Base(outside),
		"..\\outside",
		filepath.Join("..", "..", "secret.txt"),
		filepath.Join(dir, "note.md"), // 绝对路径也不许（模型可能把完整路径发回来）
	} {
		if _, err := src.ReadFile(path); apperr.Code(err) != apperr.ValidationFailed && apperr.Code(err) != apperr.DBNotFound {
			t.Fatalf("ReadFile(%q) code = %q, want 拒绝", path, apperr.Code(err))
		}
	}
}

// 写工具与读工具共用同一条路径守卫：越界与软链逃逸都必须在落盘前被挡住。
func TestWorkspaceFileSourceWritesOnlyInsideWorkspace(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	outsideFile := filepath.Join(outside, "secret.txt")
	if err := os.WriteFile(outsideFile, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	src := &workspaceFileSource{dir: dir}

	if err := src.WriteFile("new.txt", "hello"); err != nil {
		t.Fatalf("WriteFile 新文件: %v", err)
	}
	if got, err := src.ReadFile("new.txt"); err != nil || got != "hello" {
		t.Fatalf("读回 = %q, err %v, want hello", got, err)
	}
	for _, path := range []string{
		"../secret.txt",
		"..\\secret.txt",
		filepath.Join(outside, "secret.txt"),
	} {
		if err := src.WriteFile(path, "changed"); apperr.Code(err) != apperr.ValidationFailed && apperr.Code(err) != apperr.DBNotFound {
			t.Fatalf("WriteFile(%q) code = %q, want 拒绝", path, apperr.Code(err))
		}
	}
	if body, err := os.ReadFile(outsideFile); err != nil || string(body) != "original" {
		t.Fatalf("越界文件被改写了: %q, err %v", body, err)
	}

	// Windows 上建软链可能需要额外权限，建不了就跳过这一支。
	link := filepath.Join(dir, "escape.txt")
	if err := os.Symlink(outsideFile, link); err == nil {
		if err := src.WriteFile("escape.txt", "changed"); apperr.Code(err) != apperr.ValidationFailed {
			t.Fatalf("软链逃逸 code = %q, want validation.failed", apperr.Code(err))
		}
	}
}
