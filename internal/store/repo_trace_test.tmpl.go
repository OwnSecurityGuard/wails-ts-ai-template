package store

import (
	"fmt"
	"testing"

	"{{.ModulePath}}/internal/apperr"
	"{{.ModulePath}}/internal/store/model"
)

func traceRun(sessionID int64, modelName string) *model.AITrace {
	return &model.AITrace{
		SessionID:        sessionID,
		Model:            modelName,
		DurationMS:       1234,
		PromptTokens:     30,
		CompletionTokens: 12,
		TotalTokens:      42,
	}
}

func traceSteps(n int) []*model.AITraceStep {
	out := make([]*model.AITraceStep, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, &model.AITraceStep{
			Seq:              i,
			Kind:             "tool",
			Name:             fmt.Sprintf("t%d", i),
			Detail:           `{"q":"笔"}`,
			Result:           "ok",
			Status:           "ok",
			DurationMS:       7,
			PromptTokens:     0,
			CompletionTokens: 0,
		})
	}
	return out
}

func TestSaveTraceRoundTrip(t *testing.T) {
	s := newTestStore(t)
	sessionID, err := s.Chat.CreateSession("诊断", "gpt-test")
	if err != nil {
		t.Fatal(err)
	}

	run := traceRun(sessionID, "gpt-test")
	run.Failure = "upstream boom"
	steps := traceSteps(3)
	steps[1].Status = "failed"
	steps[1].Error = "timeout"
	if err := s.Trace.Save(run, steps); err != nil {
		t.Fatalf("Save: %v", err)
	}
	// 自增 id 必须回填到入参上：调用方拿它做后续关联（服务层现在不用，但契约是这个）。
	if run.ID == 0 {
		t.Fatal("Save 没有把自增 id 回填到 run 上")
	}

	got, err := s.Trace.ListBySession(sessionID, 10)
	if err != nil {
		t.Fatalf("ListBySession: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("len = %d, want 1", len(got))
	}
	d := got[0]
	if d.Run.Model != "gpt-test" || d.Run.TotalTokens != 42 || d.Run.Failure != "upstream boom" {
		t.Errorf("run 字段没落全：%+v", d.Run)
	}
	if d.Run.CreatedAt.IsZero() {
		t.Error("created_at 没被 xorm 填上")
	}
	if len(d.Steps) != 3 {
		t.Fatalf("steps = %d, want 3", len(d.Steps))
	}
	for i, st := range d.Steps {
		// Seq 是唯一可靠的顺序：并行工具调用的 started_at 可能同毫秒。
		if st.Seq != i {
			t.Errorf("steps[%d].Seq = %d, want %d", i, st.Seq, i)
		}
		if st.TraceID != run.ID {
			t.Errorf("steps[%d].TraceID = %d, want %d", i, st.TraceID, run.ID)
		}
	}
	if d.Steps[1].Status != "failed" || d.Steps[1].Error != "timeout" {
		t.Errorf("失败 step 没保住：%+v", d.Steps[1])
	}
}

func TestListTracesNewestFirst(t *testing.T) {
	s := newTestStore(t)
	sessionID, _ := s.Chat.CreateSession("顺序", "m")
	for i := 0; i < 3; i++ {
		if err := s.Trace.Save(traceRun(sessionID, fmt.Sprintf("m%d", i)), traceSteps(1)); err != nil {
			t.Fatal(err)
		}
	}

	got, err := s.Trace.ListBySession(sessionID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("len = %d, want 3", len(got))
	}
	want := []string{"m2", "m1", "m0"}
	for i, d := range got {
		if d.Run.Model != want[i] {
			t.Errorf("got[%d] = %s, want %s（最近一轮必须在最前）", i, d.Run.Model, want[i])
		}
	}
}

// 独立 trace 窗口按工作区读：不能把别的区的记录混进来，也不能逐会话查（N+1）。
func TestListByWorkspace(t *testing.T) {
	s := newTestStore(t)
	other, err := s.Workspace.Create("另一个区", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// CreateSession 是旧签名（workspace_id=0，只给旧测试用）；这里要按工作区隔离，
	// 必须显式写 DefaultWorkspaceID。
	mainSession, _ := s.Chat.CreateSessionIn("主区会话", "m", model.DefaultWorkspaceID)
	otherSession, _ := s.Chat.CreateSessionIn("另一个区会话", "m", other.ID)
	if err := s.Trace.Save(traceRun(mainSession, "main-0"), traceSteps(1)); err != nil {
		t.Fatal(err)
	}
	if err := s.Trace.Save(traceRun(mainSession, "main-1"), traceSteps(2)); err != nil {
		t.Fatal(err)
	}
	if err := s.Trace.Save(traceRun(otherSession, "other"), traceSteps(3)); err != nil {
		t.Fatal(err)
	}

	got, err := s.Trace.ListByWorkspace(model.DefaultWorkspaceID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Run.Model != "main-1" || got[1].Run.Model != "main-0" {
		t.Fatalf("主区记录 = %+v, want 两轮且新的在前", got)
	}
	if len(got[0].Steps) != 2 || len(got[1].Steps) != 1 {
		t.Errorf("跨会话查询没把 step 分组带上：%d/%d", len(got[0].Steps), len(got[1].Steps))
	}

	otherRuns, err := s.Trace.ListByWorkspace(other.ID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(otherRuns) != 1 || otherRuns[0].Run.Model != "other" || len(otherRuns[0].Steps) != 3 {
		t.Fatalf("另一个区的记录 = %+v", otherRuns)
	}
}

func TestSavePrunesOldTraces(t *testing.T) {
	s := newTestStore(t)
	sessionID, _ := s.Chat.CreateSession("裁剪", "m")
	// 超一轮：第 51 条落库时，第 1 条连同它的 step 必须一起消失。
	total := TraceKeepPerSession + 1
	for i := 0; i < total; i++ {
		if err := s.Trace.Save(traceRun(sessionID, fmt.Sprintf("m%02d", i)), traceSteps(2)); err != nil {
			t.Fatalf("Save %d: %v", i, err)
		}
	}

	if n, err := s.engine.Count(new(model.AITrace)); err != nil || n != TraceKeepPerSession {
		t.Fatalf("ai_trace 行数 = %d (err=%v), want %d", n, err, TraceKeepPerSession)
	}
	if n, err := s.engine.Count(new(model.AITraceStep)); err != nil || n != TraceKeepPerSession*2 {
		t.Fatalf("ai_trace_step 行数 = %d (err=%v), want %d——step 没跟着裁", n, err, TraceKeepPerSession*2)
	}

	got, err := s.Trace.ListBySession(sessionID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != TraceKeepPerSession {
		t.Fatalf("len = %d, want %d", len(got), TraceKeepPerSession)
	}
	if got[len(got)-1].Run.Model != "m01" {
		t.Errorf("最老的一条 = %s, want m01（m00 应已被裁掉）", got[len(got)-1].Run.Model)
	}
}

func TestDeleteSessionRemovesTraces(t *testing.T) {
	s := newTestStore(t)
	keepID, _ := s.Chat.CreateSession("保留", "m")
	dropID, _ := s.Chat.CreateSession("删除", "m")
	if err := s.Trace.Save(traceRun(keepID, "keep"), traceSteps(1)); err != nil {
		t.Fatal(err)
	}
	if err := s.Trace.Save(traceRun(dropID, "drop"), traceSteps(2)); err != nil {
		t.Fatal(err)
	}

	if err := s.Chat.DeleteSession(dropID); err != nil {
		t.Fatalf("DeleteSession: %v", err)
	}
	if n, err := s.engine.Count(new(model.AITrace)); err != nil || n != 1 {
		t.Fatalf("会话删掉后 ai_trace 剩 %d 行 (err=%v), want 1", n, err)
	}
	// step 一并删：只删 run 会留下永远查不到的孤儿行。
	if n, err := s.engine.Count(new(model.AITraceStep)); err != nil || n != 1 {
		t.Fatalf("会话删掉后 ai_trace_step 剩 %d 行 (err=%v), want 1", n, err)
	}
}

func TestListTracesMissingSession(t *testing.T) {
	s := newTestStore(t)
	if _, err := s.Trace.ListBySession(999, 10); CodeOf(err) != apperr.DBNotFound {
		t.Fatalf("CodeOf(err) = %q, want %q", CodeOf(err), apperr.DBNotFound)
	}
}

func TestSaveTraceSkipsDeletedSession(t *testing.T) {
	s := newTestStore(t)
	// 运行期间会话被删 = 正常竞态，不是错误：安静跳过，别留孤儿行。
	if err := s.Trace.Save(traceRun(999, "m"), traceSteps(1)); err != nil {
		t.Fatalf("Save 对已删会话不该报错：%v", err)
	}
	if n, err := s.engine.Count(new(model.AITrace)); err != nil || n != 0 {
		t.Fatalf("ai_trace 行数 = %d (err=%v), want 0", n, err)
	}
}

func TestListTracesEmptyIsEmptySlice(t *testing.T) {
	s := newTestStore(t)
	sessionID, _ := s.Chat.CreateSession("空", "m")
	got, err := s.Trace.ListBySession(sessionID, 10)
	if err != nil {
		t.Fatal(err)
	}
	// nil 会被序列化成 null，前端在 .map 上炸（同 AllMessages 的口径）。
	if got == nil {
		t.Fatal("空会话返回了 nil，want 空切片")
	}
	if len(got) != 0 {
		t.Fatalf("len = %d, want 0", len(got))
	}
}
