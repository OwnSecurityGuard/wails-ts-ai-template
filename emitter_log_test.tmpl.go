package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"{{.ModulePath}}/internal/ai"
)

func TestEmitterLogsErrorEventAsJSONL(t *testing.T) {
	dir := t.TempDir()
	emitter := lazyEmitter{log: newRuntimeLogger(dir)}
	t.Cleanup(func() { _ = emitter.log.Close() })

	emitter.Emit(ai.EventError, ai.ErrorEvent{SessionID: 7, Code: "ai.model_call_failed", Msg: "dial tcp 127.0.0.1:1: connect: refused"})
	// 非错误事件不写盘：token 每帧一条，写进去会把真正的诊断信息冲没。
	emitter.Emit(ai.EventToken, "半截文本")

	raw, err := os.ReadFile(filepath.Join(dir, runtimeLogName))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 1 {
		t.Fatalf("runtime.log 有 %d 行，want 1：%s", len(lines), raw)
	}
	var rec map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &rec); err != nil {
		t.Fatalf("runtime.log 不是 JSON：%v", err)
	}
	for key, want := range map[string]string{
		"event": "ai:error",
		"code":  "ai.model_call_failed",
		"msg":   "dial tcp 127.0.0.1:1: connect: refused",
	} {
		if got, _ := rec[key].(string); got != want {
			t.Errorf("record[%q] = %q, want %q", key, got, want)
		}
	}
	if got, _ := rec["sessionId"].(float64); got != 7 {
		t.Errorf("record[sessionId] = %v, want 7", rec["sessionId"])
	}
	if rec["time"] == nil || rec["level"] != "INFO" {
		t.Errorf("记录缺少时间或级别：%v", rec)
	}
}

func TestEmitterWithoutRuntimeLogDoesNotPanic(t *testing.T) {
	// 组合根之外（含测试）可能用零值 emitter：诊断是尽力而为，不能因此 panic。
	lazyEmitter{}.Emit(ai.EventError, ai.ErrorEvent{Code: "ai.tool_failed", Msg: "boom"})
	// 日志目录不可用时 newRuntimeLogger 走 io.Discard，同样不能 panic。
	bad := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(bad, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	e := lazyEmitter{log: newRuntimeLogger(filepath.Join(bad, "child"))}
	e.Emit(ai.EventError, ai.ErrorEvent{Code: "ai.model_call_failed", Msg: "boom"})
	_ = e.log.Close()
}
