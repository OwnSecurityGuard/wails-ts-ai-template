package service

import (
	"fmt"
	"testing"

	"github.com/cloudwego/eino/callbacks"

	"{{.ModulePath}}/internal/ai"
	"{{.ModulePath}}/internal/apperr"
	"{{.ModulePath}}/internal/store"
	"{{.ModulePath}}/internal/store/model"
)

// withTraceHandler 装一次全局 trace handler：生产里这一步在 main.go 的 init()，
// 测试进程没有组合根，不装的话 Send 跑完既没有 step 也不会落库——那正是这条用例要盯的链路。
//
// 全局 handler 是进程级的，用例结束必须清干净（与 internal/ai/trace_test.go 同一个写法），
// 否则同包的其它用例会被重复采集。InitCallbackHandlers 已标 Deprecated，但"覆盖重置"
// 正是这里需要的语义，AppendGlobalHandlers 做不到清空。
func withTraceHandler(t *testing.T) {
	t.Helper()
	callbacks.InitCallbackHandlers(nil)
	ai.RegisterTraceHandler()
	t.Cleanup(func() { callbacks.InitCallbackHandlers(nil) })
}

// 三件事各验一层：
//   - saveTrace 把 ai.TraceEvent 原样搬进两行表（字段一个不丢）；
//   - Traces 把两行表拼回事件形状，顺序与 token 汇总都对；
//   - Send 真的把 OnTrace 接上了（少了那行赋值，抽屉在真机上永远是空的，
//     而单测不跑这条链路就发现不了）。
func traceEventFixture(sessionID int64) ai.TraceEvent {
	return ai.TraceEvent{
		SessionID:        sessionID,
		Model:            "gpt-test",
		DurationMS:       1234,
		PromptTokens:     30,
		CompletionTokens: 12,
		TotalTokens:      42,
		Failure:          "upstream boom",
		Steps: []ai.TraceStep{
			{Kind: ai.TraceKindModel, Name: "gpt-test", Status: ai.TraceStatusOK, DurationMS: 300, PromptTokens: 10},
			{
				Kind: ai.TraceKindTool, Name: "query_items", Detail: `{"name":"笔"}`,
				Result: `{"matched":1}`, Status: ai.TraceStatusOK, DurationMS: 12,
			},
			{
				Kind: ai.TraceKindModel, Name: "gpt-test", Status: ai.TraceStatusFailed,
				DurationMS: 900, PromptTokens: 20, CompletionTokens: 12, Error: "upstream boom",
			},
		},
	}
}

func TestSaveTracePersistsEveryField(t *testing.T) {
	svc, _, s := newChat(t, "env-cred")
	session, err := svc.CreateSession(model.DefaultWorkspaceID, "诊断")
	if err != nil {
		t.Fatal(err)
	}
	svc.saveTrace(traceEventFixture(session.ID))

	runs, err := svc.Traces(session.ID, 0)
	if err != nil {
		t.Fatalf("Traces: %v", err)
	}
	if len(runs) != 1 {
		t.Fatalf("len = %d, want 1", len(runs))
	}
	got := runs[0]
	if got.ID == 0 {
		t.Error("TraceRun.ID 没落上")
	}
	if got.CreatedAt.IsZero() {
		t.Error("TraceRun.CreatedAt 没落上")
	}
	tr := got.Trace
	if tr.Model != "gpt-test" || tr.DurationMS != 1234 || tr.Failure != "upstream boom" {
		t.Errorf("run 字段没搬全：%+v", tr)
	}
	if tr.PromptTokens != 30 || tr.CompletionTokens != 12 || tr.TotalTokens != 42 {
		t.Errorf("token 汇总 = %d/%d/%d, want 30/12/42", tr.PromptTokens, tr.CompletionTokens, tr.TotalTokens)
	}
	if len(tr.Steps) != 3 {
		t.Fatalf("steps = %d, want 3", len(tr.Steps))
	}
	// 顺序必须与采集顺序一致：抽屉是按时间线读的。
	for i, want := range []string{ai.TraceKindModel, ai.TraceKindTool, ai.TraceKindModel} {
		if tr.Steps[i].Kind != want {
			t.Errorf("steps[%d].Kind = %q, want %q", i, tr.Steps[i].Kind, want)
		}
	}
	if tr.Steps[1].Detail != `{"name":"笔"}` || tr.Steps[1].Result != `{"matched":1}` {
		t.Errorf("工具入参/输出没保住：%+v", tr.Steps[1])
	}
	if tr.Steps[2].Status != ai.TraceStatusFailed || tr.Steps[2].Error != "upstream boom" {
		t.Errorf("失败 step 没保住：%+v", tr.Steps[2])
	}

	// 落库的会话不存在时不该有新记录，这里顺带确认 saveTrace 走的是这一条库。
	if n, err := s.Trace.ListBySession(session.ID, 10); err != nil || len(n) != 1 {
		t.Fatalf("库里的行数不对：%d (err=%v)", len(n), err)
	}
}

func TestTracesNewestFirstAndLimit(t *testing.T) {
	svc, _, _ := newChat(t, "env-cred")
	session, err := svc.CreateSession(model.DefaultWorkspaceID, "多轮")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"m0", "m1", "m2"} {
		ev := traceEventFixture(session.ID)
		ev.Model = name
		svc.saveTrace(ev)
	}

	// limit <= 0 取默认值：三轮都得回来。
	all, err := svc.Traces(session.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 {
		t.Fatalf("len = %d, want 3", len(all))
	}
	if all[0].Trace.Model != "m2" {
		t.Errorf("第一条是 %s, want m2（最近的在前）", all[0].Trace.Model)
	}
	// 超上限的 limit 只该被收窄，不该报错。
	if _, err := svc.Traces(session.ID, 999); err != nil {
		t.Fatalf("超上限的 limit 不该失败：%v", err)
	}
	limited, err := svc.Traces(session.ID, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(limited) != 2 || limited[0].Trace.Model != "m2" || limited[1].Trace.Model != "m1" {
		t.Fatalf("最近两轮不对：%+v", limited)
	}
}

// 独立观察窗的读路径：跨会话、按工作区隔离、沿用同一套 run/step 拼装。
func TestWorkspaceTraces(t *testing.T) {
	svc, _, _ := newChat(t, "env-cred")
	other, err := svc.store.Workspace.Create("另一个区", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	first, err := svc.CreateSession(model.DefaultWorkspaceID, "会话一")
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.CreateSession(model.DefaultWorkspaceID, "会话二")
	if err != nil {
		t.Fatal(err)
	}
	outside, err := svc.CreateSession(other.ID, "别区会话")
	if err != nil {
		t.Fatal(err)
	}
	for _, sessionID := range []int64{first.ID, second.ID, outside.ID} {
		ev := traceEventFixture(sessionID)
		ev.Model = fmt.Sprintf("m-%d", sessionID)
		svc.saveTrace(ev)
	}

	runs, err := svc.WorkspaceTraces(model.DefaultWorkspaceID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 {
		t.Fatalf("len = %d, want 2（不能带进别区）", len(runs))
	}
	if runs[0].Trace.SessionID != second.ID || runs[1].Trace.SessionID != first.ID {
		t.Errorf("顺序不对：%+v", runs)
	}
	if len(runs[0].Trace.Steps) != 3 {
		t.Errorf("step 没拼回来：%+v", runs[0].Trace)
	}
	limited, err := svc.WorkspaceTraces(model.DefaultWorkspaceID, 1)
	if err != nil || len(limited) != 1 {
		t.Fatalf("limit 没生效：%d (err=%v)", len(limited), err)
	}
	otherRuns, err := svc.WorkspaceTraces(other.ID, 0)
	if err != nil || len(otherRuns) != 1 || otherRuns[0].Trace.SessionID != outside.ID {
		t.Fatalf("别区记录 = %+v (err=%v)", otherRuns, err)
	}
}

func TestTracesMissingSession(t *testing.T) {
	svc, _, _ := newChat(t, "env-cred")
	if _, err := svc.Traces(999, 10); store.CodeOf(err) != apperr.DBNotFound {
		t.Fatalf("CodeOf(err) = %q, want %q", store.CodeOf(err), apperr.DBNotFound)
	}
}

// 端到端：Send 起一轮 → 收尾时 OnTrace 落库 → 抽屉的读路径能拿到这一轮。
func TestSendPersistsTrace(t *testing.T) {
	withTraceHandler(t)
	svc, em, _ := newChat(t, "env-cred")
	if err := svc.settings.SetAIConfig(AIConfig{
		BaseURL: "https://x", Model: "gpt-test", Temperature: 0.5, ContextN: 8,
	}); err != nil {
		t.Fatal(err)
	}
	session, err := svc.CreateSession(model.DefaultWorkspaceID, "落库")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Send(session.ID, "你好"); err != nil {
		t.Fatalf("Send: %v", err)
	}
	// 等 ai:trace 而不是 ai:done：落库在发事件之前，事件到了库里就一定有行。
	// 只等到这里就够了，不需要再轮询——顺序本身就是这两件事的契约。
	waitEvent(t, em, ai.EventTrace)

	runs, err := svc.Traces(session.ID, 10)
	if err != nil {
		t.Fatalf("Traces: %v", err)
	}
	if len(runs) != 1 {
		t.Fatalf("落库了 %d 轮, want 1", len(runs))
	}
	if len(runs[0].Trace.Steps) == 0 {
		t.Fatalf("落库的这轮没有 step：%+v", runs[0].Trace)
	}
}
