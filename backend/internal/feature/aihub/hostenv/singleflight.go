package hostenv

import (
	"context"
	"strings"
	"sync"
)

type refreshFlightCall struct {
	done chan struct{}
	err  error
}

// AccountRefreshFlight 对同一 platform:accountID 的并发刷新做单飞去重，避免双击或定时任务重叠放大上游请求频率。
type AccountRefreshFlight struct {
	mu    sync.Mutex
	calls map[string]*refreshFlightCall
}

func NewAccountRefreshFlight() *AccountRefreshFlight {
	return &AccountRefreshFlight{
		calls: make(map[string]*refreshFlightCall),
	}
}

// Do 确保相同 key 同时仅执行一次 fn；后到的调用方等待结果（支持独立 ctx 取消）。
func (f *AccountRefreshFlight) Do(ctx context.Context, key string, fn func() error) error {
	if f == nil {
		return fn()
	}
	normKey := strings.ToLower(strings.TrimSpace(key))
	f.mu.Lock()
	if existing, ok := f.calls[normKey]; ok {
		f.mu.Unlock()
		select {
		case <-existing.done:
			return existing.err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	call := &refreshFlightCall{done: make(chan struct{})}
	f.calls[normKey] = call
	f.mu.Unlock()

	defer func() {
		f.mu.Lock()
		delete(f.calls, normKey)
		f.mu.Unlock()
		close(call.done)
	}()

	call.err = fn()
	return call.err
}
