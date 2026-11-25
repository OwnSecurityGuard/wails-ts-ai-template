package ai

import (
	"context"
	"strconv"
	"sync"
	"sync/atomic"
)

// ConfirmGate 是 ToolConfirmer 的默认实现：发一条 ai:confirm，然后挂起等前端回传。
// 不持有 tool、不懂 UI，只维护 id → 等待者的映射。
type ConfirmGate struct {
	emitter Emitter
	mu      sync.Mutex
	pending map[string]chan bool
	seq     atomic.Int64
}

func NewConfirmGate(emitter Emitter) *ConfirmGate {
	return &ConfirmGate{emitter: emitter, pending: map[string]chan bool{}}
}

// Confirm 发确认请求并等待。ctx 取消（用户点停止/关窗）或到期（工具超时）
// 都直接返回错误，调用方不要再把它当成"用户拒绝"。
func (g *ConfirmGate) Confirm(ctx context.Context, toolName, arguments string) (bool, error) {
	id := strconv.FormatInt(g.seq.Add(1), 10)
	ch := make(chan bool, 1)
	g.mu.Lock()
	g.pending[id] = ch
	g.mu.Unlock()
	defer g.drop(id)

	scope, _ := ScopeFrom(ctx)
	g.emitter.Emit(EventConfirm, ConfirmEvent{
		SessionID: scope.SessionID,
		ID:        id,
		Tool:      toolName,
		Args:      clip(arguments),
	})

	select {
	case approved := <-ch:
		return approved, nil
	case <-ctx.Done():
		return false, ctx.Err()
	}
}

// Resolve 由服务层的前端回调调用。返回 false 表示 id 不存在或已经处理过——
// 用户重复点、确认窗口晚到都不该 panic 或二次放行。
func (g *ConfirmGate) Resolve(id string, approved bool) bool {
	g.mu.Lock()
	ch := g.pending[id]
	g.mu.Unlock()
	if ch == nil {
		return false
	}
	// buffered channel：Confirm 已因超时退出时这里也不会阻塞。
	ch <- approved
	g.drop(id)
	return true
}

// Pending 返回仍在等待的请求数，给诊断与测试用。
func (g *ConfirmGate) Pending() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.pending)
}

func (g *ConfirmGate) drop(id string) {
	g.mu.Lock()
	delete(g.pending, id)
	g.mu.Unlock()
}
