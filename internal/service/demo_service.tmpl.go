package service

import (
	"{{.ModulePath}}/internal/apperr"
	"{{.ModulePath}}/internal/store"
	"{{.ModulePath}}/internal/store/model"
)

// DemoService 是 store.DemoRepo 的转发层：仓库返回的已经是 *apperr.Error 本体，
// 这里绝不再包一层 fmt.Errorf("%w")，否则码在 Wails 边界上会变成 {}（见包注释）。
type DemoService struct{ repo *store.DemoRepo }

func NewDemoService(s *store.Store) *DemoService { return &DemoService{repo: s.Demo} }

// 所有方法都带 workspaceID：数据条目归工作区所有，跨区的 id 一律当不存在。
func (svc *DemoService) List(q store.ListQuery, workspaceID int64) (*store.ListResult, error) {
	return svc.repo.ListIn(q, workspaceID)
}

// Get 给前端编辑弹窗取库里的当前值：DemoRepo.Update 是全行覆盖，
// 拿旧对象提交回去会把 price/quantity 清零（repo_demo.go 的注释有实测）。
func (svc *DemoService) Get(id int64, workspaceID int64) (*model.DemoItem, error) {
	return svc.repo.GetIn(id, workspaceID)
}

// Create / Update 的入参是指针，而 bindgen 把 `*model.DemoItem` 生成成
// `Create(item: model$0.DemoItem | null)`（实测生成的 TS 就是这串）——前端在类型上就允许传 null。
// nil 一路走到 repo 是 item.Name 解引用 panic，panic 过 Wails 边界只剩一条没有码的错误，
// 所以在这个边界上就挡成带码错误。
func (svc *DemoService) Create(item *model.DemoItem, workspaceID int64) error {
	if item == nil {
		return apperr.New(apperr.ValidationFailed, "item is required")
	}
	return svc.repo.CreateIn(item, workspaceID)
}

func (svc *DemoService) Update(item *model.DemoItem, workspaceID int64) error {
	if item == nil {
		return apperr.New(apperr.ValidationFailed, "item is required")
	}
	return svc.repo.UpdateIn(item, workspaceID)
}

func (svc *DemoService) Delete(id int64, workspaceID int64) error {
	return svc.repo.DeleteIn(id, workspaceID)
}

// batchDeleteChunk 是 SQLite 单条语句的绑定参数上限（32766）减去工作区条件那一个参数。
// 忘记减一的话：整批 ids 刚好 32766 个时再加 WHERE workspace_id = ? 会撞 "too many SQL variables"。
const batchDeleteChunk = 32765

// BatchDelete 分批删，返回实际删除行数。口径：任一批失败就停在那一批，
// 返回已删除行数与该错误（调用方据此知道"删了多少、还剩多少"），不悄悄吞掉部分失败。
func (svc *DemoService) BatchDelete(ids []int64, workspaceID int64) (int64, error) {
	var total int64
	for start := 0; start < len(ids); start += batchDeleteChunk {
		end := start + batchDeleteChunk
		if end > len(ids) {
			end = len(ids)
		}
		n, err := svc.repo.BatchDeleteIn(ids[start:end], workspaceID)
		total += n
		if err != nil {
			return total, err
		}
	}
	return total, nil
}

func (svc *DemoService) Summary(workspaceID int64) (store.Summary, error) {
	return svc.repo.SummaryIn(workspaceID)
}
