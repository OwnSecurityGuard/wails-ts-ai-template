package store

import (
	"strings"

	"xorm.io/xorm"

	"{{.ModulePath}}/internal/apperr"
	"{{.ModulePath}}/internal/store/model"
)

type DemoRepo struct{ engine *xorm.Engine }

type ListQuery struct {
	Page   int    `json:"page"`
	Size   int    `json:"size"`
	Sort   string `json:"sort"`
	Desc   bool   `json:"desc"`
	Search string `json:"search"`
}

type ListResult struct {
	Items []*model.DemoItem `json:"items"`
	Total int64             `json:"total"`
}

type Summary struct {
	Count         int64   `json:"count"`
	TotalQuantity int64   `json:"totalQuantity"`
	TotalValue    float64 `json:"totalValue"`
}

// 排序字段白名单：ORDER BY 不能用占位参数，只能靠白名单挡注入。
// 键必须逐个对上 model.DemoItem 的 xorm 列名（下面 TestEverySortableKeyIsARealColumn 盯着），
// 前端列头传的就是这些库列名；updated_at 没放进来，demo 表用不到，要加就是一行。
var sortable = map[string]bool{"id": true, "name": true, "price": true, "quantity": true, "created_at": true}

// likeCond 搜索条件。必须带 ESCAPE 子句：LIKE 里 % 和 _ 本身是通配符，
// 不转义的话搜 "a%b" 会连 "a_b"、"abc"、`a\b` 一起命中（实测 naive=4 行、转义=1 行），
// 而用户敲百分号时想要的是字面字符。ESCAPE '\' 在 modernc 驱动上实测可用。
//
// 还有一处前端必须知道的不对称：SQLite 的 LIKE 对 ASCII 大小写不敏感（搜 "ITEM" 命中
// "item-01"），但 ORDER BY 走 BINARY 排序、大小写敏感且全 Unicode——同一段文字在
// 搜索框和列头排序里的行为不一样，这不是 bug，是 SQLite 的定义。
const likeCond = `name LIKE ? ESCAPE '\'`

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func likePattern(search string) string {
	return "%" + likeEscaper.Replace(search) + "%"
}

func (r *DemoRepo) List(q ListQuery) (*ListResult, error) { return r.ListIn(q, 0) }

// ListIn 是工作区口径的分页查询。workspaceID<=0 表示不过滤（旧调用与测试）。
func (r *DemoRepo) ListIn(q ListQuery, workspaceID int64) (*ListResult, error) {
	if q.Page <= 0 {
		q.Page = 1
	}
	if q.Size <= 0 || q.Size > 200 {
		q.Size = 20
	}
	if q.Sort == "" {
		q.Sort = "id"
	}
	if !sortable[q.Sort] {
		return nil, apperr.New(apperr.ValidationFailed, "invalid sort field: "+q.Sort)
	}

	like := ""
	if s := strings.TrimSpace(q.Search); s != "" {
		like = likePattern(s)
	}

	// Count 和分页查询必须各用一个 session：xorm 每条语句跑完都 defer resetStatement()
	// （Find 走 session_find.go:91，Count 走 queryRow → queryRows 的 session_raw.go:24，
	// 两者最终落到 session.go:207 清空 statement），一条语句结束就把 WHERE/ORDER BY/LIMIT 清空。
	// 复用同一个 session 不会报错（实测第二条语句照跑），但条件静默消失——
	// 带搜索时 Total 是过滤后的、Items 却是全表的，前端按 Total 算出的页数对不上内容。
	count := r.engine.NewSession()
	defer count.Close()
	page := r.engine.NewSession()
	defer page.Close()

	if workspaceID > 0 {
		count = count.Where("workspace_id = ?", workspaceID)
		page = page.Where("workspace_id = ?", workspaceID)
	}
	if like != "" {
		count = count.Where(likeCond, like)
	}
	total, err := count.Count(new(model.DemoItem))
	if err != nil {
		return nil, apperr.New(apperr.DBInitFailed, err.Error())
	}

	if like != "" {
		page = page.Where(likeCond, like)
	}
	if q.Desc {
		page = page.Desc(q.Sort)
	} else {
		page = page.Asc(q.Sort)
	}
	// 必须补 id 兜底：price/quantity/created_at 都可能并列，而并列键的次序 SQLite 不保证
	// （Task 8 实测 12 个新库的同秒 updated_at 出过 2 种顺序），跨页 LIMIT/OFFSET 就可能重行或漏行。
	// 本次实测到的确定性后果更直白：seed 30 条同秒数据后只写 Desc("created_at")，返回 [1 2 3 4 5]——
	// 全并列时 DESC 退化成 id 升序，"最新在前"直接反了（去掉兜底这条就挂在
	// TestSortTieBreaksOnIDAndPagesWithoutGaps 上）。Sort 本身就是 id 时不用重复加。
	if q.Sort != "id" {
		if q.Desc {
			page = page.Desc("id")
		} else {
			page = page.Asc("id")
		}
	}

	// 越界页必须提前返回空，且不能在乘法里判：(q.Page-1)*q.Size 哪怕用 int64，
	// Page=math.MaxInt 时乘 20 仍然绕回负数（实测 -40），而 SQLite 把负的 LIMIT offset
	// 当"不限制"（实测返回整张表）——越界页反而吐出全表。
	// 所以先比"第几页"和"总共几页"（都是不溢出的量），只有确认可分页才乘出 offset。
	pages := (total + int64(q.Size) - 1) / int64(q.Size)
	if int64(q.Page-1) >= pages {
		return &ListResult{Items: []*model.DemoItem{}, Total: total}, nil
	}
	// 走到这里 offset < total，必然落在 int 里。
	offset := int64(q.Page-1) * int64(q.Size)

	// 空结果必须是 [] 而不是 null：前端表格直接 .map(items) 就炸（Find 零命中时把切片原样
	// 留 nil，实测）。上面的守卫已经覆盖了"越界页/空表"这两条单线程路径，这里的预填管的是
	// 另一条：Count 与 Find 之间被别人删光了行（两个 session、没有事务），守卫放行后 Find
	// 仍可能零命中。这条路径要并发才能撞上了，所以没有测试钉它——别指望改这里会被测试抓住。
	items := []*model.DemoItem{}
	if err := page.Limit(q.Size, int(offset)).Find(&items); err != nil {
		return nil, apperr.New(apperr.DBInitFailed, err.Error())
	}
	return &ListResult{Items: items, Total: total}, nil
}

// Get 按主键取单行。Update 是全行覆盖，所以编辑弹窗要先用这里拿到库里的当前值，
// 而不是把前端持有的旧对象整个提交回去。
func (r *DemoRepo) Get(id int64) (*model.DemoItem, error) { return r.GetIn(id, 0) }

// GetIn 带工作区条件：跨工作区按 id 取行要给"找不到"，不能给数据。
func (r *DemoRepo) GetIn(id int64, workspaceID int64) (*model.DemoItem, error) {
	item := new(model.DemoItem)
	q := r.engine.ID(id)
	if workspaceID > 0 {
		q = q.Where("workspace_id = ?", workspaceID)
	}
	ok, err := q.Get(item)
	if err != nil {
		return nil, apperr.New(apperr.DBInitFailed, err.Error())
	}
	if !ok {
		return nil, apperr.New(apperr.DBNotFound, "item not found")
	}
	return item, nil
}

func (r *DemoRepo) Create(item *model.DemoItem) error { return r.CreateIn(item, 0) }

func (r *DemoRepo) CreateIn(item *model.DemoItem, workspaceID int64) error {
	if strings.TrimSpace(item.Name) == "" {
		return apperr.New(apperr.ValidationFailed, "name is required")
	}
	if workspaceID > 0 {
		item.WorkspaceID = workspaceID
	}
	if _, err := r.engine.Insert(item); err != nil {
		return apperr.New(apperr.DBInitFailed, err.Error())
	}
	return nil
}

// Update 是全行覆盖：前端编辑弹窗提交整个对象，所以这里用 AllCols，
// 否则把价格改成 0 的提交会被 xorm 当零值跳过、库里留着旧价却返回成功（同 RenameSession 的坑）。
// 代价是调用方必须传完整对象：实测只传 {ID, Name} 会把 price/quantity 一起清零。
func (r *DemoRepo) Update(item *model.DemoItem) error { return r.UpdateIn(item, 0) }

// UpdateIn 强制把 workspace_id 写回传入值：前端编辑表单里带着旧对象，
// 既不能信它改工作区，也不能让 AllCols 把归属清成 0。
func (r *DemoRepo) UpdateIn(item *model.DemoItem, workspaceID int64) error {
	if strings.TrimSpace(item.Name) == "" {
		return apperr.New(apperr.ValidationFailed, "name is required")
	}
	if workspaceID > 0 {
		item.WorkspaceID = workspaceID
	}
	updated, err := r.engine.AllCols().ID(item.ID).Update(item)
	if err != nil {
		return apperr.New(apperr.DBInitFailed, err.Error())
	}
	if updated == 0 {
		return apperr.New(apperr.DBNotFound, "item not found")
	}
	return nil
}

func (r *DemoRepo) Delete(id int64) error { return r.DeleteIn(id, 0) }

func (r *DemoRepo) DeleteIn(id int64, workspaceID int64) error {
	q := r.engine.ID(id)
	if workspaceID > 0 {
		q = q.Where("workspace_id = ?", workspaceID)
	}
	deleted, err := q.Delete(new(model.DemoItem))
	if err != nil {
		return apperr.New(apperr.DBInitFailed, err.Error())
	}
	if deleted == 0 {
		return apperr.New(apperr.DBNotFound, "item not found")
	}
	return nil
}

// BatchDelete 返回实际影响行数：不存在的 id 不报错，只是不计入（实测传 2 个 id、
// 其中一个不存在返回 1），所以调用方要比对 len(ids) 才能知道"有几个没删掉"。
// 上限：SQLite 一条语句最多 32766 个绑定参数（实测 32766 通过、32767 报
// "too many SQL variables"），选中超过这个数量要在服务层分批调，别在这里悄悄吞掉。
func (r *DemoRepo) BatchDelete(ids []int64) (int64, error) { return r.BatchDeleteIn(ids, 0) }

func (r *DemoRepo) BatchDeleteIn(ids []int64, workspaceID int64) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	q := r.engine.In("id", ids)
	if workspaceID > 0 {
		q = q.Where("workspace_id = ?", workspaceID)
	}
	n, err := q.Delete(new(model.DemoItem))
	if err != nil {
		return 0, apperr.New(apperr.DBInitFailed, err.Error())
	}
	return n, nil
}

// Summary 是库存口径：TotalValue = Σ 单价×数量（4 条 0/10/20/30 元 ×0/1/2/3 件 = 140），
// 不是单价之和（那是 60，一个没有业务含义的数）。
func (r *DemoRepo) Summary() (Summary, error) { return r.SummaryIn(0) }

// SummaryIn 是本工作区的库存口径：TotalValue = Σ 单价×数量，不是单价之和。
func (r *DemoRepo) SummaryIn(workspaceID int64) (Summary, error) {
	var out struct {
		C int64   `xorm:"count"`
		Q int64   `xorm:"total_quantity"`
		V float64 `xorm:"total_value"`
	}
	q := r.engine.Table(new(model.DemoItem)).
		Select("COUNT(*) AS count, COALESCE(SUM(quantity),0) AS total_quantity, COALESCE(SUM(price*quantity),0) AS total_value")
	if workspaceID > 0 {
		q = q.Where("workspace_id = ?", workspaceID)
	}
	_, err := q.Get(&out)
	if err != nil {
		return Summary{}, apperr.New(apperr.DBInitFailed, err.Error())
	}
	return Summary{Count: out.C, TotalQuantity: out.Q, TotalValue: out.V}, nil
}
