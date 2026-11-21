package store

import (
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"time"

	"{{.ModulePath}}/internal/apperr"
	"{{.ModulePath}}/internal/store/model"
)

func TestAppendAndRecentReturnsChronologicalOrder(t *testing.T) {
	s := newTestStore(t)
	id, err := s.Chat.CreateSession("测试", "gpt-4o-mini")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	for i := 0; i < 5; i++ {
		if _, err := s.Chat.AppendMessage(id, "user", fmt.Sprintf("m%d", i), ""); err != nil {
			t.Fatalf("AppendMessage: %v", err)
		}
	}

	// 窗口取最近 3 条，但返回顺序必须是时间正序——AI 上下文倒着喂是典型 bug。
	got, err := s.Chat.RecentMessages(id, 3)
	if err != nil {
		t.Fatalf("RecentMessages: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("len = %d, want 3", len(got))
	}
	want := []string{"m2", "m3", "m4"}
	for i, m := range got {
		if m.Content != want[i] {
			t.Errorf("got[%d] = %s, want %s", i, m.Content, want[i])
		}
	}
}

func TestDeleteSessionRemovesMessages(t *testing.T) {
	s := newTestStore(t)
	id, _ := s.Chat.CreateSession("临时", "m")
	if _, err := s.Chat.AppendMessage(id, "assistant", "hi", "current_time"); err != nil {
		t.Fatalf("AppendMessage: %v", err)
	}
	before, _ := s.Chat.CountMessages()
	if err := s.Chat.DeleteSession(id); err != nil {
		t.Fatalf("DeleteSession: %v", err)
	}
	after, _ := s.Chat.CountMessages()
	if after != before-1 {
		t.Errorf("消息数 %d→%d, 级联删没生效", before, after)
	}
	if _, err := s.Chat.RecentMessages(id, 10); err == nil {
		t.Error("已删会话读历史应当报错")
	}
}

// DeleteSession 只该删自己会话的消息。单会话的用例测不出这件事：
// WHERE 写成 !=、或换成别的列，只有存在第二个会话时才暴露。
func TestDeleteSessionLeavesOtherSessionsIntact(t *testing.T) {
	s := newTestStore(t)
	a, err := s.Chat.CreateSession("A", "m")
	if err != nil {
		t.Fatalf("CreateSession(A): %v", err)
	}
	b, err := s.Chat.CreateSession("B", "m")
	if err != nil {
		t.Fatalf("CreateSession(B): %v", err)
	}
	for _, id := range []int64{a, b} {
		if _, err := s.Chat.AppendMessage(id, "user", "keep", ""); err != nil {
			t.Fatalf("AppendMessage(%d): %v", id, err)
		}
	}

	if err := s.Chat.DeleteSession(a); err != nil {
		t.Fatalf("DeleteSession(A): %v", err)
	}

	left, err := s.Chat.RecentMessages(b, 10)
	if err != nil {
		t.Fatalf("RecentMessages(B): %v", err)
	}
	if len(left) != 1 {
		t.Errorf("删 A 之后 B 的消息数 = %d, want 1", len(left))
	}
	if total, _ := s.Chat.CountMessages(); total != 1 {
		t.Errorf("总消息数 = %d, want 1", total)
	}
}

func TestDeleteMissingSessionReturnsCode(t *testing.T) {
	s := newTestStore(t)
	err := s.Chat.DeleteSession(9999)
	if err == nil || CodeOf(err) != "db.not_found" {
		t.Fatalf("DeleteSession(不存在) err = %v, want db.not_found", err)
	}
}

// 会话删掉后追加必须报错，而且不能留下无主消息。
func TestAppendToDeletedSessionReturnsCodeAndLeavesNoOrphan(t *testing.T) {
	s := newTestStore(t)
	id, err := s.Chat.CreateSession("临时", "m")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if err := s.Chat.DeleteSession(id); err != nil {
		t.Fatalf("DeleteSession: %v", err)
	}
	before, _ := s.Chat.CountMessages()

	_, err = s.Chat.AppendMessage(id, "user", "hi", "")
	if err == nil || CodeOf(err) != "db.not_found" {
		t.Fatalf("AppendMessage(已删会话) err = %v, want db.not_found", err)
	}
	if after, _ := s.Chat.CountMessages(); after != before {
		t.Errorf("消息数 %d→%d, 报错的同时不该留下无主消息", before, after)
	}
}

// 并发追加与删除的无主消息回归。Exist→Insert→touch 各自成事务的旧写法，
// 实测 60 轮里 41 轮留下孤儿消息；改成"两条写语句同事务 + 核对 touch 影响行"后 0/60。
// 用多轮而不是单次：交错窗口只有一条语句那么宽，能否命中靠调度。
func TestConcurrentAppendAndDeleteLeavesNoOrphans(t *testing.T) {
	const rounds = 10
	const appenders = 3

	for round := 0; round < rounds; round++ {
		s := newTestStore(t)
		id, err := s.Chat.CreateSession("r", "m")
		if err != nil {
			t.Fatalf("round %d CreateSession: %v", round, err)
		}

		var wg sync.WaitGroup
		deadline := time.Now().Add(20 * time.Millisecond)
		for w := 0; w < appenders; w++ {
			wg.Add(1)
			go func(worker int) {
				defer wg.Done()
				for i := 0; time.Now().Before(deadline); i++ {
					// 会话被删之后的 db.not_found 是预期结果，这里要盯的是库里的残留行。
					if _, err := s.Chat.AppendMessage(id, "user", fmt.Sprintf("w%d-%d", worker, i), ""); err != nil && CodeOf(err) != "db.not_found" {
						t.Errorf("round %d AppendMessage: %v", round, err)
					}
				}
			}(w)
		}
		time.Sleep(10 * time.Millisecond)
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := s.Chat.DeleteSession(id); err != nil && CodeOf(err) != "db.not_found" {
				t.Errorf("round %d DeleteSession: %v", round, err)
			}
		}()
		wg.Wait()

		rows, err := s.engine.Query("select count(*) as n from chat_message where session_id not in (select id from chat_session)")
		if err != nil {
			t.Fatalf("round %d 孤儿查询: %v", round, err)
		}
		var orphans int
		if _, err := fmt.Sscanf(string(rows[0]["n"]), "%d", &orphans); err != nil {
			t.Fatalf("round %d 孤儿计数解析: %v", round, err)
		}
		if orphans != 0 {
			t.Fatalf("round %d 留下 %d 条无主消息", round, orphans)
		}
	}
}

// touch 是 ListSessions"按最近活动排序"的唯一依据。它静默失效（去掉 Cols、
// 或影响 0 行）不会报错，只能直接比时间。DATETIME 只到秒，所以必须跨一秒才看得出前移。
func TestAppendAdvancesSessionUpdatedAt(t *testing.T) {
	s := newTestStore(t)
	a, err := s.Chat.CreateSession("A", "m")
	if err != nil {
		t.Fatalf("CreateSession(A): %v", err)
	}
	b, err := s.Chat.CreateSession("B", "m")
	if err != nil {
		t.Fatalf("CreateSession(B): %v", err)
	}

	var before model.ChatSession
	if _, err := s.engine.ID(a).Get(&before); err != nil {
		t.Fatalf("Get(A): %v", err)
	}
	if _, err := s.Chat.AppendMessage(a, "user", "x", ""); err != nil {
		t.Fatalf("AppendMessage: %v", err)
	}
	time.Sleep(1100 * time.Millisecond)
	if _, err := s.Chat.AppendMessage(a, "user", "y", ""); err != nil {
		t.Fatalf("AppendMessage: %v", err)
	}

	var afterA, afterB model.ChatSession
	if _, err := s.engine.ID(a).Get(&afterA); err != nil {
		t.Fatalf("Get(A): %v", err)
	}
	if _, err := s.engine.ID(b).Get(&afterB); err != nil {
		t.Fatalf("Get(B): %v", err)
	}
	if !afterA.UpdatedAt.After(before.UpdatedAt) {
		t.Errorf("A.updated_at 未前移: %v → %v", before.UpdatedAt, afterA.UpdatedAt)
	}
	if afterA.Title != "A" || afterA.Model != "m" {
		t.Errorf("touch 动了别的列: title=%q model=%q", afterA.Title, afterA.Model)
	}

	// 只该动被追加的那个会话：条件从 Insert 语句间漏到 UPDATE 上时，这里会先炸。
	var bNow model.ChatSession
	if _, err := s.engine.ID(b).Get(&bNow); err != nil {
		t.Fatalf("Get(B): %v", err)
	}
	if !bNow.UpdatedAt.Equal(afterB.UpdatedAt) {
		t.Errorf("B.updated_at 被 A 的追加动了: %v → %v", afterB.UpdatedAt, bNow.UpdatedAt)
	}
}

func TestRecentMessagesFallsBackToDefaultWindow(t *testing.T) {
	s := newTestStore(t)
	id, err := s.Chat.CreateSession("s", "m")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	for i := 0; i < 5; i++ {
		if _, err := s.Chat.AppendMessage(id, "user", fmt.Sprintf("m%d", i), ""); err != nil {
			t.Fatalf("AppendMessage: %v", err)
		}
	}
	// limit<=0 回落到 model.DefaultContextValue（数字形态的默认窗口，20），不是 0 条也不是 1 条。
	for _, limit := range []int{0, -1} {
		got, err := s.Chat.RecentMessages(id, limit)
		if err != nil {
			t.Fatalf("RecentMessages(limit=%d): %v", limit, err)
		}
		if len(got) != 5 {
			t.Errorf("RecentMessages(limit=%d) = %d 条, want 5", limit, len(got))
		}
	}
}

func TestRenameSessionNotFoundReturnsCode(t *testing.T) {
	s := newTestStore(t)
	err := s.Chat.RenameSession(9999, "x")
	if err == nil || CodeOf(err) != "db.not_found" {
		t.Fatalf("RenameSession err = %v, want db.not_found", err)
	}
}

func TestRenameEmptyTitleClears(t *testing.T) {
	s := newTestStore(t)
	id, err := s.Chat.CreateSession("原标题", "m")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if err := s.Chat.RenameSession(id, ""); err != nil {
		t.Fatalf("RenameSession(空标题): %v", err)
	}
	rows, err := s.Chat.ListSessions()
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("会话数 = %d, want 1", len(rows))
	}
	if rows[0].Title != "" {
		t.Errorf("清空标题后 Title = %q, want 空字符串", rows[0].Title)
	}
}

func TestListSessionsNewestFirstOnSameSecond(t *testing.T) {
	s := newTestStore(t)
	var ids []int64
	for i := 0; i < 3; i++ {
		id, err := s.Chat.CreateSession(fmt.Sprintf("s%d", i), "m")
		if err != nil {
			t.Fatalf("CreateSession: %v", err)
		}
		ids = append(ids, id)
	}
	rows, err := s.Chat.ListSessions()
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	// 三个会话在同一秒内建完（updated_at 只到秒），键值全相等，
	// 必须靠 id 兜底成"最新在前"；只写 Desc("updated_at") 时实测退化成 id 升序。
	got := make([]int64, 0, len(rows))
	for _, row := range rows {
		got = append(got, row.ID)
	}
	if want := fmt.Sprint([]int64{ids[2], ids[1], ids[0]}); fmt.Sprint(got) != want {
		t.Errorf("ListSessions 顺序 = %v, want %s", got, want)
	}
}

func TestCountSessionsMatchesRows(t *testing.T) {
	s := newTestStore(t)
	n, err := s.Chat.CountSessions()
	if err != nil || n != 0 {
		t.Fatalf("空库想要 0,nil，得到 %d,%v", n, err)
	}
	for i := 0; i < 2; i++ {
		if _, err := s.Chat.CreateSession("s", "m"); err != nil {
			t.Fatalf("CreateSession: %v", err)
		}
	}
	// 消息不能混进会话计数：第三个会话带一条消息。
	sessID, err := s.Chat.CreateSession("s3", "m")
	if err != nil {
		t.Fatalf("CreateSession#3: %v", err)
	}
	if _, err := s.Chat.AppendMessage(sessID, "user", "hi", ""); err != nil {
		t.Fatalf("AppendMessage: %v", err)
	}
	if n, err = s.Chat.CountSessions(); err != nil || n != 3 {
		t.Fatalf("CountSessions() = %d,%v, want 3", n, err)
	}
}

// AllMessages 与 RecentMessages 的分工：前者给 UI 显示整段（不限条数、正序），
// 后者给 AI 截断上下文。删掉的会话不能留下可读的孤儿历史。
func TestAllMessagesFullHistoryAscending(t *testing.T) {
	s := newTestStore(t)
	id, err := s.Chat.CreateSession("s", "m")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	for i := 0; i < 25; i++ {
		if _, err := s.Chat.AppendMessage(id, "user", "m", ""); err != nil {
			t.Fatalf("AppendMessage: %v", err)
		}
	}
	got, err := s.Chat.AllMessages(id)
	if err != nil {
		t.Fatalf("AllMessages: %v", err)
	}
	if len(got) != 25 {
		t.Fatalf("len = %d, want 25（RecentMessages 的默认截断是 20，这里不能被截）", len(got))
	}
	if got[0].Content != "m" || got[0].ID > got[24].ID {
		t.Errorf("顺序不对：首条 %+v 末条 %+v, want 按 id 正序", got[0], got[24])
	}
}

func TestAllMessagesEmptySerializesAsJSONArray(t *testing.T) {
	s := newTestStore(t)
	id, err := s.Chat.CreateSession("s", "m")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	got, err := s.Chat.AllMessages(id)
	if err != nil {
		t.Fatalf("AllMessages: %v", err)
	}
	// nil 切片过 Wails 边界是 null，前端 .map 当场炸；同 repo_demo.List 的 items:[] 约定。
	body, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	if string(body) != "[]" {
		t.Fatalf("空历史序列化 = %s, want []", body)
	}
}

func TestListSessionsEmptySerializesAsJSONArray(t *testing.T) {
	// 新库零会话：Task 29 实测这是 `-i` interface 模式绑定的活路径（class 模式被 $Create.Array
	// 兜成 []，interface 模式原样透传 null，聊天页 bootstrap 当场 .filter 炸）。
	// 同 TestAllMessagesEmptySerializesAsJSONArray 的口径，只是那条管历史，这条管会话列表。
	s := newTestStore(t)
	got, err := s.Chat.ListSessions()
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	body, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	if string(body) != "[]" {
		t.Fatalf("空会话列表序列化 = %s, want []", body)
	}
}

func TestAllMessagesMissingSessionIsNotFound(t *testing.T) {
	s := newTestStore(t)
	_, err := s.Chat.AllMessages(4242)
	if apperr.Code(err) != apperr.DBNotFound {
		t.Fatalf("码 = %q, want %q", apperr.Code(err), apperr.DBNotFound)
	}
}

// 会话删掉后它的 id 不再存在，AllMessages 要报 not_found 而不是静默返回空历史。
func TestAllMessagesAfterSessionDeleted(t *testing.T) {
	s := newTestStore(t)
	id, err := s.Chat.CreateSession("s", "m")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if _, err := s.Chat.AppendMessage(id, "user", "hi", ""); err != nil {
		t.Fatalf("AppendMessage: %v", err)
	}
	if err := s.Chat.DeleteSession(id); err != nil {
		t.Fatalf("DeleteSession: %v", err)
	}
	if _, err := s.Chat.AllMessages(id); apperr.Code(err) != apperr.DBNotFound {
		t.Fatalf("删掉的会话想要 db.not_found，得到 %v", err)
	}
}

func TestGetSessionRoundTrip(t *testing.T) {
	s := newTestStore(t)
	id, err := s.Chat.CreateSession("标题", "模型")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	got, err := s.Chat.GetSession(id)
	if err != nil {
		t.Fatalf("GetSession: %v", err)
	}
	if got.ID != id || got.Title != "标题" || got.Model != "模型" {
		t.Errorf("整行 = %+v, want id=%d 标题/模型", got, id)
	}
	if _, err := s.Chat.GetSession(id + 1000); apperr.Code(err) != apperr.DBNotFound {
		t.Errorf("缺行想要 db.not_found，得到 %v", err)
	}
}
