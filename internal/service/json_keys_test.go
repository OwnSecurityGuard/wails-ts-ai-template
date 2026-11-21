package service

import (
	"encoding/json"
	"sort"
	"testing"
)

// 与 store 包同名测试同一件事的服务层半边：AIConfig 是设置页的表单形状，
// Overview 是首页卡片的形状。改字段名 = 改前端契约，必须同时改这里。
func TestWireDTOServiceKeysArePinned(t *testing.T) {
	assertServiceJSONKeys(t, AIConfig{}, "baseUrl", "contextWindow", "model", "temperature", "timeoutSeconds")
	assertServiceJSONKeys(t, Overview{}, "dbDir", "itemCount", "itemValue", "messages", "sessions")
	// trace 抽屉读的是这个形状：id/createdAt 来自库，trace 里是与 ai:trace 事件同形的载荷。
	assertServiceJSONKeys(t, TraceRun{}, "createdAt", "id", "trace")
}

func assertServiceJSONKeys(t *testing.T, value any, want ...string) {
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
