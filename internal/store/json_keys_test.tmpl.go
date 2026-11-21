package store

import (
	"encoding/json"
	"sort"
	"testing"

	"{{.ModulePath}}/internal/store/model"
)

// 过 Wails 边界的 JSON 键名就是前端的属性名：计划二的 TS 类型层按这些字符串手写，
// 而 bindings/ 是 gitignore 的生成物——改了 Go 字段却忘了重新生成，或前端类型没跟上，
// 编译与测试全都发现不了，只会在运行时静默变成 undefined。
// 这里把键名钉死：改名必须同时改这里，等于强制提醒"这是一次前端破坏性变更"。
func assertJSONKeys(t *testing.T, value any, want ...string) {
	t.Helper()
	body, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("json.Marshal(%T): %v", value, err)
	}
	var got map[string]json.RawMessage
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("json.Unmarshal(%s): %v", body, err)
	}
	names := make([]string, 0, len(got))
	for k := range got {
		names = append(names, k)
	}
	sort.Strings(names)
	sort.Strings(want)
	if len(names) != len(want) {
		t.Fatalf("%T 的 JSON 键是 %v，want %v", value, names, want)
	}
	for i := range names {
		if names[i] != want[i] {
			t.Fatalf("%T 的 JSON 键是 %v，want %v", value, names, want)
		}
	}
}

func TestWireDTOKeysArePinned(t *testing.T) {
	// 入参：前端分页表格每页都发一个。
	assertJSONKeys(t, ListQuery{}, "desc", "page", "search", "size", "sort")
	// 返回值：items/total 是表格的数据源；items 恒为数组这条由
	// TestEmptyListSerializesAsJSONArray 单独钉（这里的空 ListResult 不含 items）。
	assertJSONKeys(t, ListResult{Items: []*model.DemoItem{{.Opn}}ID: 1{{.Cls}}}, "items", "total")
	assertJSONKeys(t, Summary{}, "count", "totalQuantity", "totalValue")
	// 表结构体同样是绑定出去的 model 类。
	assertJSONKeys(t, model.DemoItem{}, "createdAt", "id", "name", "price", "quantity", "updatedAt", "workspaceId")
	assertJSONKeys(t, model.Setting{}, "key", "updatedAt", "value")
	assertJSONKeys(t, model.ChatSession{}, "createdAt", "id", "model", "title", "updatedAt", "workspaceId")
	assertJSONKeys(t, model.ChatMessage{}, "content", "createdAt", "id", "role", "sessionId", "toolName")
	// 工作区的三个形状同样是绑定到前端的 model 类。
	assertJSONKeys(t, model.Workspace{}, "createdAt", "dir", "id", "isCurrent", "name", "updatedAt")
	assertJSONKeys(t, model.WorkspaceMemory{}, "content", "id", "updatedAt", "workspaceId")
	assertJSONKeys(t, model.WorkspaceSkill{}, "content", "createdAt", "description", "enabled", "id", "kind", "name", "updatedAt", "workspaceId")
}
