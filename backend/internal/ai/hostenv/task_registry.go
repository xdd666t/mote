package hostenv

import (
	"context"
	"sync"
)

// TaskRegistry 登记可终止的长任务（批量刷新 / 批量签到 / 批量检测 / 扫描等）。
// 同一个 id 可同时登记多个实例，Cancel 会一并终止。零值可直接使用。
type TaskRegistry struct {
	mu    sync.Mutex
	seq   uint64
	tasks map[string]map[uint64]context.CancelFunc
}

// Register 为 id 派生可取消子上下文并登记；返回的 done 在任务结束时必须调用以注销。
func (r *TaskRegistry) Register(parent context.Context, id string) (context.Context, func()) {
	ctx, cancel := context.WithCancel(parent)
	r.mu.Lock()
	if r.tasks == nil {
		r.tasks = make(map[string]map[uint64]context.CancelFunc)
	}
	if r.tasks[id] == nil {
		r.tasks[id] = make(map[uint64]context.CancelFunc)
	}
	r.seq++
	seq := r.seq
	r.tasks[id][seq] = cancel
	r.mu.Unlock()
	return ctx, func() {
		r.mu.Lock()
		if m := r.tasks[id]; m != nil {
			delete(m, seq)
			if len(m) == 0 {
				delete(r.tasks, id)
			}
		}
		r.mu.Unlock()
		cancel()
	}
}

// Cancel 终止 id 下全部在跑的任务，返回此前是否存在在跑的任务。
func (r *TaskRegistry) Cancel(id string) bool {
	r.mu.Lock()
	m := r.tasks[id]
	cancels := make([]context.CancelFunc, 0, len(m))
	for _, c := range m {
		cancels = append(cancels, c)
	}
	r.mu.Unlock()
	for _, c := range cancels {
		c()
	}
	return len(cancels) > 0
}
