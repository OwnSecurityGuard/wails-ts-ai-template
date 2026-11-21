package ai

import (
	"encoding/json"
	"testing"
)

// JSON 键名是前端契约的一部分：TS 侧 ToolEvent 的字段就是这个结构体的序列化形状。
// 用 struct 直接 marshal 断言，比读生成物早一步发现问题。
func TestToolEventJSONKeys(t *testing.T) {
	raw, err := json.Marshal(ToolEvent{SessionID: 7, CallId: "c1", Name: "query_items", Status: ToolStatusCalling, Detail: "d"})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"sessionId":7,"callId":"c1","name":"query_items","status":"calling","detail":"d"}`
	if string(raw) != want {
		t.Fatalf("ToolEvent = %s, want %s", raw, want)
	}
}

func TestErrorEventJSONKeys(t *testing.T) {
	raw, err := json.Marshal(ErrorEvent{SessionID: 7, Code: "ai.tool_failed", Msg: "boom"})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"sessionId":7,"code":"ai.tool_failed","msg":"boom"}`
	if string(raw) != want {
		t.Fatalf("ErrorEvent = %s, want %s", raw, want)
	}
}

func TestTokenAndDoneEventJSONKeys(t *testing.T) {
	token, err := json.Marshal(TokenEvent{SessionID: 7, Delta: "你好"})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"sessionId":7,"delta":"你好"}`; string(token) != want {
		t.Fatalf("TokenEvent = %s, want %s", token, want)
	}
	done, err := json.Marshal(DoneEvent{SessionID: 7})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"sessionId":7}`; string(done) != want {
		t.Fatalf("DoneEvent = %s, want %s", done, want)
	}
}

// 事件名常量的字符串值是前端的引用点（生成的常量 AiToken 等映射回它们）。
// 改这里等于改协议，必须同步 locales 与 §0.8 E 的命名规则。
func TestEventNames(t *testing.T) {
	got := []string{EventToken, EventTool, EventError, EventDone}
	want := []string{"ai:token", "ai:tool", "ai:error", "ai:done"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("事件名[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

// 工具状态的三个取值也是文案键的一部分（chat.tool.<status>）。
func TestToolStatuses(t *testing.T) {
	got := []string{ToolStatusCalling, ToolStatusCalled, ToolStatusFailed}
	want := []string{"calling", "called", "failed"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("状态[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}
