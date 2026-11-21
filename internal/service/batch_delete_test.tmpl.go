package service

import (
	"testing"

	"{{.ModulePath}}/internal/store"
	"{{.ModulePath}}/internal/store/model"
)

func TestBatchDeleteSplitsAboveSQLiteParameterLimit(t *testing.T) {
	svc := NewDemoService(newStore(t))
	var ids []int64
	for i := 0; i < batchDeleteChunk+10; i++ {
		ids = append(ids, int64(100000+i)) // 不存在的 id：删不到，但会走满每一批的绑定参数
	}
	// 旧实现把整批 ids 一次送进 SQLite，32776 个参数会报 "too many SQL variables"。
	got, err := svc.BatchDelete(ids, model.DefaultWorkspaceID)
	if err != nil {
		t.Fatalf("BatchDelete: %v", err)
	}
	if got != 0 {
		t.Fatalf("删了 %d 行，want 0（全是虚构 id）", got)
	}
}

func TestBatchDeleteCountsActualRows(t *testing.T) {
	svc := NewDemoService(newStore(t))
	for i := 0; i < 3; i++ {
		if err := svc.Create(&model.DemoItem{Name: "x", Price: 1, Quantity: 1}, model.DefaultWorkspaceID); err != nil {
			t.Fatal(err)
		}
	}
	listed, err := svc.List(store.ListQuery{Page: 1, Size: 10}, model.DefaultWorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	var created []int64
	for _, item := range listed.Items {
		created = append(created, item.ID)
	}
	got, err := svc.BatchDelete(append(created, 999999), model.DefaultWorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	if got != 3 {
		t.Fatalf("删了 %d 行，want 3", got)
	}
}
