package store

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"xorm.io/xorm/log"

	"{{.ModulePath}}/internal/store/model"
)

func seedDemo(t *testing.T, s *Store, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		item := &model.DemoItem{Name: fmt.Sprintf("item-%02d", i), Price: float64(i) * 10, Quantity: i}
		if err := s.Demo.Create(item); err != nil {
			t.Fatalf("Create: %v", err)
		}
	}
}

func TestListPaginatesAndSearches(t *testing.T) {
	s := newTestStore(t)
	seedDemo(t, s, 7)

	page, err := s.Demo.List(ListQuery{Page: 2, Size: 3})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if page.Total != 7 || len(page.Items) != 3 {
		t.Fatalf("total=%d len=%d, want 7/3", page.Total, len(page.Items))
	}

	searched, err := s.Demo.List(ListQuery{Page: 1, Size: 10, Search: "item-03"})
	if err != nil {
		t.Fatalf("List search: %v", err)
	}
	if searched.Total != 1 {
		t.Errorf("search total = %d, want 1", searched.Total)
	}
}

func TestListSortWhitelistRejectsInjection(t *testing.T) {
	s := newTestStore(t)
	seedDemo(t, s, 3)

	// 光断言"报错"不够：吞掉非法字段回退默认排序、或返回一个丢了错误码的裸 error
	// （过 Wails 边界只剩 {}），前端都拿得到提示但拿不到"是校验没过"这个信息。
	for _, bad := range []string{"price; DROP TABLE demo_item", "1", "(CASE WHEN 1=1 THEN id ELSE name END)"} {
		if _, err := s.Demo.List(ListQuery{Page: 1, Size: 10, Sort: bad}); CodeOf(err) != "validation.failed" {
			t.Errorf("Sort=%q err = %v code=%q, want validation.failed", bad, err, CodeOf(err))
		}
	}
	// err 先单独判：写成 `err != nil || res.Total != 3` 的话，t.Fatalf 的实参会在 res 为
	// nil 时先解引用，测试是"失败"了但只给你一段 panic 栈（实测）。
	res, err := s.Demo.List(ListQuery{Page: 1, Size: 10})
	if err != nil {
		t.Fatalf("注入尝试之后良性查询都失败了: %v", err)
	}
	if res.Total != 3 {
		t.Fatalf("注入尝试之后表里剩 %d 行, want 3（表被 DROP 了就是这个数）", res.Total)
	}

	asc, err := s.Demo.List(ListQuery{Page: 1, Size: 10, Sort: "price"})
	if err != nil {
		t.Fatalf("List by price: %v", err)
	}
	if asc.Items[0].Price != 0 {
		t.Errorf("asc[0].Price = %v, want 0", asc.Items[0].Price)
	}
}

func TestBatchDeleteReturnsAffected(t *testing.T) {
	s := newTestStore(t)
	seedDemo(t, s, 5)

	all, _ := s.Demo.List(ListQuery{Page: 1, Size: 10})
	ids := []int64{all.Items[0].ID, all.Items[1].ID}
	n, err := s.Demo.BatchDelete(ids)
	if err != nil {
		t.Fatalf("BatchDelete: %v", err)
	}
	if n != 2 {
		t.Errorf("affected = %d, want 2", n)
	}
}

func TestSummaryAggregates(t *testing.T) {
	s := newTestStore(t)
	// 库存口径：TotalValue = Σ 单价×数量 = 0*0+10*1+20*2+30*3 = 140。
	// 140、60（Σ 单价）、6（Σ 数量）三个数互不相等，SQL 写成 SUM(price) 也会在这里炸。
	seedDemo(t, s, 4) // price 0,10,20,30 ; quantity 0,1,2,3

	got, err := s.Demo.Summary()
	if err != nil {
		t.Fatalf("Summary: %v", err)
	}
	if got.Count != 4 || got.TotalValue != 140 || got.TotalQuantity != 6 {
		t.Errorf("Summary = %+v, want count 4 / value 140 / qty 6", got)
	}
}

// 空表的 SUM 是 NULL；实测 xorm 把它扫进 int64/float64 当 0，COALESCE 是为了不依赖
// 驱动的取值行为（见 Summary 上的注释）。这条测试锁的是"空表返回全 0 而不是报错"。
func TestSummaryEmptyTableReturnsZeros(t *testing.T) {
	s := newTestStore(t)
	got, err := s.Demo.Summary()
	if err != nil {
		t.Fatalf("Summary(空表): %v", err)
	}
	if got != (Summary{}) {
		t.Errorf("Summary(空表) = %+v, want 全 0", got)
	}
}

// Get 与 Update 是一对：Update 全行覆盖，所以取单行必须走这里。
// 缺失时按 not_found 报错，和 Delete/Update 保持一致，而不是返回一个零值 bean。
func TestGetReturnsItemAndMissingReturnsNotFound(t *testing.T) {
	s := newTestStore(t)
	seedDemo(t, s, 2)
	all, err := s.Demo.List(ListQuery{Page: 1, Size: 10})
	if err != nil {
		t.Fatalf("List: %v", err)
	}

	got, err := s.Demo.Get(all.Items[0].ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.ID != all.Items[0].ID || got.Name != all.Items[0].Name || got.Price != all.Items[0].Price {
		t.Errorf("Get = %+v, want %+v", got, all.Items[0])
	}

	missing, err := s.Demo.Get(4242)
	if err == nil || CodeOf(err) != "db.not_found" {
		t.Fatalf("Get(不存在) err = %v, want db.not_found", err)
	}
	if missing != nil {
		t.Errorf("Get(不存在) 返回了 %+v, want nil", missing)
	}
}

func TestUpdateMissingIDReturnsNotFound(t *testing.T) {
	s := newTestStore(t)
	err := s.Demo.Update(&model.DemoItem{ID: 4242, Name: "x"})
	if err == nil || CodeOf(err) != "db.not_found" {
		t.Fatalf("Update err = %v, want db.not_found", err)
	}
}

// Total 和 Items 必须来自同一套过滤条件。xorm 一条语句跑完就 resetStatement()，
// 条件被清空但不报错——把 Count 和分页塞进同一个 session，这里就是 Total=2 / Items=10 行。
// 打印 []*model.DemoItem 只会输出一串指针地址，测试失败时要看得见命中的名字。
func demoNames(items []*model.DemoItem) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, it.Name)
	}
	return out
}

func TestSearchTotalAndPageItemsUseSameFilter(t *testing.T) {
	s := newTestStore(t)
	seedDemo(t, s, 12) // 只有 item-10、item-11 含 "item-1"

	res, err := s.Demo.List(ListQuery{Page: 1, Size: 10, Search: "item-1"})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if res.Total != 2 {
		t.Fatalf("total = %d, want 2", res.Total)
	}
	if len(res.Items) != 2 {
		t.Fatalf("items = %d 条, want 2（多出来的就是漏掉过滤的全表行）", len(res.Items))
	}
	for _, it := range res.Items {
		if it.Name != "item-10" && it.Name != "item-11" {
			t.Errorf("搜索串里混进不匹配的行: %q", it.Name)
		}
	}

	// 页码超出结果集：Total 保持不变、Items 为空，不能回绕到第一页。
	overflow, err := s.Demo.List(ListQuery{Page: 5, Size: 10, Search: "item-1"})
	if err != nil {
		t.Fatalf("List(越界页): %v", err)
	}
	if overflow.Total != 2 || len(overflow.Items) != 0 {
		t.Errorf("越界页 total=%d len=%d, want 2/0", overflow.Total, len(overflow.Items))
	}
}

// LIKE 的 % 和 _ 是通配符：不转义时搜 "a%b" 实测命中 4 行（a%b、a_b、abc、`a\b`），
// 搜 "a_b" 命中 3 行（a%b、a_b、`a\b`）。反斜杠在不写 ESCAPE 时只是普通字符（搜 `a\b`
// 实测 1 行），但一旦声明 ESCAPE '\' 它就升级成转义符，所以转义器必须把它先翻倍。
func TestSearchEscapesLikeWildcards(t *testing.T) {
	s := newTestStore(t)
	for _, n := range []string{"a%b", "a_b", "abc", `a\b`, "50%off"} {
		if err := s.Demo.Create(&model.DemoItem{Name: n}); err != nil {
			t.Fatalf("Create(%q): %v", n, err)
		}
	}
	for _, want := range []struct {
		q    string
		n    int64
		name string
	}{
		{"a%b", 1, "a%b"},
		{"a_b", 1, "a_b"},
		{`a\b`, 1, `a\b`}, // 反斜杠本身也得转义，否则它会把后面那个字符吃掉
		{"50%", 1, "50%off"},
		{"100%", 0, ""},
	} {
		res, err := s.Demo.List(ListQuery{Page: 1, Size: 10, Search: want.q})
		if err != nil {
			t.Fatalf("Search(%q): %v", want.q, err)
		}
		if res.Total != want.n {
			t.Errorf("Search(%q) total = %d, want %d（通配符没转义就会多命中）", want.q, res.Total, want.n)
			continue
		}
		if want.name != "" && (len(res.Items) != 1 || res.Items[0].Name != want.name) {
			t.Errorf("Search(%q) 命中 %v, want 只有 %q", want.q, demoNames(res.Items), want.name)
		}
	}
}

// 并列键必须有 id 兜底：seedDemo 的 created_at 全在同一秒，
// 实测不带兜底时 Desc("created_at") 退化成 id 升序，"最新在前"会反成"最旧在前"。
// quantity 特意每 3 行取同一个值：原来的 seedDemo 里 quantity 全互异，升序翻页根本没有并列。
// 但要说清楚——并列时"没兜底"在小表上实测仍按 rowid 给序（变异掉升序兜底，这条测试照过），
// SQLite 不保证的次序不等于它会乱给。所以真正的守卫在
// TestListOrderByCarriesIDFallback：那个只认 ORDER BY 里写没写 id。
func TestSortTieBreaksOnIDAndPagesWithoutGaps(t *testing.T) {
	s := newTestStore(t)
	for i := 0; i < 30; i++ {
		if err := s.Demo.Create(&model.DemoItem{
			Name:     fmt.Sprintf("item-%02d", i),
			Price:    float64(i) * 10,
			Quantity: i / 3, // 10 个不同的值，每个重复 3 次
		}); err != nil {
			t.Fatalf("Create: %v", err)
		}
	}

	desc, err := s.Demo.List(ListQuery{Page: 1, Size: 5, Sort: "created_at", Desc: true})
	if err != nil {
		t.Fatalf("List desc: %v", err)
	}
	if desc.Items[0].ID != 30 {
		t.Errorf("Desc(created_at) 首行 ID = %d, want 30（缺 id 兜底时实测给 1）", desc.Items[0].ID)
	}

	seen := map[int64]int{}
	var prev *model.DemoItem
	for p := 1; p <= 3; p++ {
		res, err := s.Demo.List(ListQuery{Page: p, Size: 10, Sort: "quantity"})
		if err != nil {
			t.Fatalf("List page %d: %v", p, err)
		}
		for _, it := range res.Items {
			seen[it.ID]++
			// 升序 + id 兜底 ⇒ (quantity, id) 必须严格递增。少了 id 兜底时并列组内的次序
			// 由 SQLite 随手给，翻页就会重行或漏行。
			if prev != nil && (it.Quantity < prev.Quantity ||
				(it.Quantity == prev.Quantity && it.ID <= prev.ID)) {
				t.Fatalf("翻页后顺序倒退: %+v 排在上一个 quantity=%d id=%d 之后",
					it.Name, prev.Quantity, prev.ID)
			}
			prev = it
		}
	}
	for id := int64(1); id <= 30; id++ {
		if seen[id] != 1 {
			t.Fatalf("id %d 跨页出现 %d 次, want 1 次（翻页重行/漏行）", id, seen[id])
		}
	}
}

func TestListAppliesDefaults(t *testing.T) {
	s := newTestStore(t)
	seedDemo(t, s, 250)

	// Size 超上限、Page/Size 非正数都要落到默认值，不能把非法值拼进 LIMIT。
	for _, q := range []ListQuery{{.Opn}}Page: 1, Size: 500}, {Page: 0, Size: 0}, {Page: -3, Size: -7{{.Cls}} {
		res, err := s.Demo.List(q)
		if err != nil {
			t.Fatalf("List(%+v): %v", q, err)
		}
		if res.Total != 250 || len(res.Items) != 20 || res.Items[0].ID != 1 {
			t.Errorf("List(%+v) total=%d len=%d first=%v, want 250/20/1", q, res.Total, len(res.Items), res.Items[0].ID)
		}
	}
	// 纯空白 search 等同不搜；Size=200 是允许的上限，不该被折成 20。
	blank, err := s.Demo.List(ListQuery{Page: 1, Size: 10, Search: "   "})
	if err != nil {
		t.Fatalf("List(空白搜索): %v", err)
	}
	if blank.Total != 250 {
		t.Errorf("空白 search total = %d, want 250", blank.Total)
	}
	maxSize, err := s.Demo.List(ListQuery{Page: 2, Size: 200})
	if err != nil {
		t.Fatalf("List(Size=200): %v", err)
	}
	if len(maxSize.Items) != 50 || maxSize.Items[0].ID != 201 {
		t.Errorf("Size=200 第 2 页 len=%d first=%v, want 50/201", len(maxSize.Items), maxSize.Items[0].ID)
	}
}

// 白名单里每个键都必须是真实列名，写错一个前端就只会收到 validation.failed。
func TestEverySortableKeyIsARealColumn(t *testing.T) {
	s := newTestStore(t)
	seedDemo(t, s, 3)
	for key := range sortable {
		if _, err := s.Demo.List(ListQuery{Page: 1, Size: 10, Sort: key, Desc: true}); err != nil {
			t.Errorf("Sort=%q 排不出来: %v", key, err)
		}
		if _, err := s.Demo.List(ListQuery{Page: 1, Size: 10, Sort: key}); err != nil {
			t.Errorf("Sort=%q(升序) 排不出来: %v", key, err)
		}
	}
}

// orderByClause 从 xorm 打到日志里的整条 SELECT 中切出 ORDER BY 的内容（到 LIMIT 为止）。
func orderByClause(t *testing.T, sql string) string {
	t.Helper()
	i := strings.Index(sql, "ORDER BY")
	if i < 0 {
		t.Fatalf("这条 SQL 没有 ORDER BY：%s", sql)
	}
	rest := sql[i+len("ORDER BY"):]
	if j := strings.Index(rest, " LIMIT"); j >= 0 {
		rest = rest[:j]
	}
	return strings.TrimSpace(rest)
}

// id 兜底必须真的出现在 SQL 里。上面的行为测试抓不到它（并列时 SQLite 实测仍按 rowid
// 给序，把升序兜底整段删掉也过），只有直接看生成的 SQL 才钉得住这条契约——
// 代价是绑在 modernc/SQLite 的反引号引用风格上，换驱动时这里会响亮地失败而不是静默退化。
func TestListOrderByCarriesIDFallback(t *testing.T) {
	s := newTestStore(t)
	seedDemo(t, s, 3)

	var buf bytes.Buffer
	s.engine.SetLogger(log.NewSimpleLogger(&buf))
	s.engine.ShowSQL(true)
	defer s.engine.ShowSQL(false)

	// 抓带 ORDER BY 的那条 SELECT：List 会先打 Count（无 ORDER BY），再看分页语句。
	lastOrderBySQL := func(q ListQuery) string {
		t.Helper()
		buf.Reset()
		if _, err := s.Demo.List(q); err != nil {
			t.Fatalf("List(%+v): %v", q, err)
		}
		for _, line := range strings.Split(buf.String(), "\n") {
			if i := strings.Index(line, "SELECT"); i >= 0 && strings.Contains(line, "ORDER BY") {
				return line[i:]
			}
		}
		t.Fatalf("没抓到带 ORDER BY 的 SQL，日志：\n%s", buf.String())
		return ""
	}

	for _, key := range []string{"name", "price", "quantity", "created_at"} {
		for _, desc := range []bool{false, true} {
			dir := "ASC"
			if desc {
				dir = "DESC"
			}
			got := orderByClause(t, lastOrderBySQL(ListQuery{Page: 1, Size: 2, Sort: key, Desc: desc}))
			want := fmt.Sprintf("`%s` %s, `id` %s", key, dir, dir)
			if got != want {
				t.Errorf("Sort=%s Desc=%v 的 ORDER BY = %q, want %q", key, desc, got, want)
			}
		}
	}

	// Sort 本身就是 id：不能再拼一次，重复键虽不报错但说明逻辑写错了。
	if got := orderByClause(t, lastOrderBySQL(ListQuery{Page: 1, Size: 2, Sort: "id"})); got != "`id` ASC" {
		t.Errorf("Sort=id 的 ORDER BY = %q, want 只有 `id` ASC", got)
	}
}

// Update 用 AllCols 是全行覆盖，不是"只改非零字段"：
// 只传 {ID, Name} 时 price/quantity 会被写成 0（实测），调用方必须提交完整对象。
func TestUpdateOverwritesWholeRow(t *testing.T) {
	s := newTestStore(t)
	item := &model.DemoItem{Name: "orig", Price: 99.5, Quantity: 7}
	if err := s.Demo.Create(item); err != nil {
		t.Fatalf("Create: %v", err)
	}

	if err := s.Demo.Update(&model.DemoItem{ID: item.ID, Name: "只提交名字"}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	var after model.DemoItem
	if _, err := s.engine.ID(item.ID).Get(&after); err != nil {
		t.Fatalf("Get: %v", err)
	}
	if after.Name != "只提交名字" || after.Price != 0 || after.Quantity != 0 {
		t.Errorf("整行覆盖没生效: %+v", after)
	}

	// 把价格真的改成 0 也必须落库：去掉 AllCols 后这条会失败（xorm 跳过零值列）。
	if err := s.Demo.Update(&model.DemoItem{ID: item.ID, Name: "zero", Price: 0, Quantity: 0}); err != nil {
		t.Fatalf("Update 归零: %v", err)
	}
	var zero model.DemoItem
	if _, err := s.engine.ID(item.ID).Get(&zero); err != nil {
		t.Fatalf("Get: %v", err)
	}
	if zero.Price != 0 || zero.Quantity != 0 {
		t.Errorf("零值没写进去: price=%v qty=%v", zero.Price, zero.Quantity)
	}

	// created 是插入时才写、updated 每次 Update 都前移（DATETIME 只到秒，所以睡一秒）。
	before := zero.UpdatedAt
	time.Sleep(1100 * time.Millisecond)
	if err := s.Demo.Update(&model.DemoItem{ID: item.ID, Name: "later", Price: 1, Quantity: 1}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	var final model.DemoItem
	if _, err := s.engine.ID(item.ID).Get(&final); err != nil {
		t.Fatalf("Get: %v", err)
	}
	if !final.UpdatedAt.After(before) {
		t.Errorf("updated_at 没前移: %v → %v", before, final.UpdatedAt)
	}
	if !final.CreatedAt.Equal(zero.CreatedAt) {
		t.Errorf("created_at 被 Update 改了: %v → %v", zero.CreatedAt, final.CreatedAt)
	}
}

func TestCreateAndUpdateRejectBlankName(t *testing.T) {
	s := newTestStore(t)
	for _, bad := range []string{"", "   "} {
		if err := s.Demo.Create(&model.DemoItem{Name: bad}); CodeOf(err) != "validation.failed" {
			t.Errorf("Create(%q) err = %v, want validation.failed", bad, err)
		}
	}
	seedDemo(t, s, 1)
	if err := s.Demo.Update(&model.DemoItem{ID: 1, Name: "  "}); CodeOf(err) != "validation.failed" {
		t.Errorf("Update(空名) err = %v, want validation.failed", err)
	}
}

func TestDeleteMissingReturnsNotFound(t *testing.T) {
	s := newTestStore(t)
	if err := s.Demo.Delete(9999); err == nil || CodeOf(err) != "db.not_found" {
		t.Fatalf("Delete(不存在) err = %v, want db.not_found", err)
	}
	seedDemo(t, s, 2)
	if err := s.Demo.Delete(1); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if res, _ := s.Demo.List(ListQuery{Page: 1, Size: 10}); res.Total != 1 {
		t.Errorf("删除后 total = %d, want 1", res.Total)
	}
}

// BatchDelete 只数真实删掉的行，不存在的 id 不报错也不计入；
// 空切片直接返回，不能拼出 `IN ()` 这种非法 SQL。
func TestBatchDeleteCountsOnlyRealRows(t *testing.T) {
	s := newTestStore(t)
	seedDemo(t, s, 3)
	n, err := s.Demo.BatchDelete([]int64{1, 9998})
	if err != nil {
		t.Fatalf("BatchDelete: %v", err)
	}
	if n != 1 {
		t.Errorf("affected = %d, want 1（不存在的 id 不该被数进去）", n)
	}
	if n, err := s.Demo.BatchDelete(nil); n != 0 || err != nil {
		t.Errorf("BatchDelete(nil) = %d/%v, want 0/<nil>", n, err)
	}
}

// 一条语句最多 32766 个绑定参数（实测 32766 通过、32767 报 too many SQL variables）。
// 越界必须仍带 apperr 码——裸 error 过 Wails 边界只剩 {}。
func TestBatchDeleteBeyondParamLimitKeepsErrorCode(t *testing.T) {
	s := newTestStore(t)
	ids := make([]int64, 32767)
	for i := range ids {
		ids[i] = int64(5_000_000 + i)
	}
	_, err := s.Demo.BatchDelete(ids)
	if err == nil {
		t.Fatal("超出 SQLite 绑定参数上限应当报错")
	}
	if CodeOf(err) != "db.init_failed" {
		t.Fatalf("err = %v code=%q, want db.init_failed（码丢了前端就只能看到 {}）", err, CodeOf(err))
	}
}

// 空结果的 JSON 形态必须是 [] 而不是 null：前端表格直接 .map(items) 就炸。
func TestEmptyListSerializesAsJSONArray(t *testing.T) {
	s := newTestStore(t)
	seedDemo(t, s, 3)

	res, err := s.Demo.List(ListQuery{Page: 1, Size: 10, Search: "查不到的串"})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if res.Items == nil {
		t.Fatal("无命中时 Items 是 nil，序列化会变成 null")
	}
	raw, err := json.Marshal(res)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if !strings.Contains(string(raw), `"items":[]`) {
		t.Errorf("JSON = %s, want 含 \"items\":[]", raw)
	}

	// Update 归零后同样不能有 null：全表筛选到零行也要给出 []。
	all, _ := s.Demo.List(ListQuery{Page: 1, Size: 10})
	if _, err := s.Demo.BatchDelete(demoIDs(all.Items)); err != nil {
		t.Fatalf("BatchDelete: %v", err)
	}
	empty, err := s.Demo.List(ListQuery{Page: 1, Size: 10})
	if err != nil {
		t.Fatalf("List(清空后): %v", err)
	}
	if empty.Items == nil || len(empty.Items) != 0 || empty.Total != 0 {
		t.Errorf("清空后 = %v total=%d, want 非 nil 空切片 / 0", empty.Items, empty.Total)
	}
}

func demoIDs(items []*model.DemoItem) []int64 {
	out := make([]int64, 0, len(items))
	for _, it := range items {
		out = append(out, it.ID)
	}
	return out
}

// Page 传极大值时 (page-1)*size 会溢出：int 会绕，改成 int64 也照样绕（实测 MaxInt×20
// 在 int64 里回绕成 -40），而 SQLite 把负 offset 当"不限制"——越界页本该空，却返回整张表。
// 修法是先比"第几页 / 共几页"再乘 offset，这条测试钉的就是那个顺序。
func TestListExtremePageDoesNotOverflowOffset(t *testing.T) {
	s := newTestStore(t)
	seedDemo(t, s, 12)

	for _, page := range []int{math.MaxInt, math.MaxInt - 1, 1 << 40} {
		res, err := s.Demo.List(ListQuery{Page: page, Size: 20})
		if err != nil {
			t.Fatalf("List(Page=%d): %v", page, err)
		}
		if res.Total != 12 || len(res.Items) != 0 {
			t.Errorf("List(Page=%d) total=%d len=%d, want 12/0（偏移量溢出成负数就会返回全表）",
				page, res.Total, len(res.Items))
		}
	}

	// 边界另一侧：最后一页仍然要拿到内容，别把 clamp 写成"任何大 offset 都返回空"。
	last, err := s.Demo.List(ListQuery{Page: 2, Size: 7})
	if err != nil {
		t.Fatalf("List(最后一页): %v", err)
	}
	if len(last.Items) != 5 {
		t.Errorf("第 2 页 len = %d, want 5", len(last.Items))
	}
}

// SQLite 的两套大小写规则不对称，前端必须知道：搜索框不区分（LIKE），列头排序区分（BINARY）。
func TestSearchIsCaseInsensitiveButSortIsBinary(t *testing.T) {
	s := newTestStore(t)
	for _, n := range []string{"apple", "Banana"} {
		if err := s.Demo.Create(&model.DemoItem{Name: n}); err != nil {
			t.Fatalf("Create(%q): %v", n, err)
		}
	}

	found, err := s.Demo.List(ListQuery{Page: 1, Size: 10, Search: "APPLE"})
	if err != nil {
		t.Fatalf("List(大写搜索): %v", err)
	}
	if found.Total != 1 || found.Items[0].Name != "apple" {
		t.Errorf("大写搜索命中 %v, want 只有 apple（LIKE 默认不分大小写）", demoNames(found.Items))
	}

	sorted, err := s.Demo.List(ListQuery{Page: 1, Size: 10, Sort: "name"})
	if err != nil {
		t.Fatalf("List(name 升序): %v", err)
	}
	// BINARY 按码位排：'B'(66) 在 'a'(97) 前，所以人看着"靠后"的 Banana 其实排第一。
	if sorted.Items[0].Name != "Banana" {
		t.Errorf("name 升序首行 = %q, want Banana（ORDER BY 用 BINARY，区分大小写）", sorted.Items[0].Name)
	}
}
