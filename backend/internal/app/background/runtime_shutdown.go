package background

import (
	"context"
	"sync"
	"time"
)

// Shutdown 并发取消并有界收敛全部后台运行时与本地 IPC 服务，避免串行或无界等待拖慢应用彻底退出。
func (g *RuntimeGraph) Shutdown(ctx context.Context) error {
	var firstErr error
	g.shutdownOnce.Do(func() {
		g.stopNativeUISync()
		if g.HTTPClient != nil {
			g.HTTPClient.CloseIdleConnections()
		}
		shutCtx := ctx
		var cancel context.CancelFunc
		if shutCtx == nil {
			shutCtx, cancel = context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
		}

		var (
			errMu sync.Mutex
			wg    sync.WaitGroup
		)
		recordErr := func(err error) {
			if err == nil {
				return
			}
			errMu.Lock()
			if firstErr == nil {
				firstErr = err
			}
			errMu.Unlock()
		}
		runStep := func(fn func()) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				fn()
			}()
		}

		if g.RPCServer != nil {
			runStep(func() { recordErr(g.RPCServer.Shutdown(shutCtx)) })
		}
		if g.AIRuntime != nil {
			runStep(func() { g.AIRuntime.CloseWithContext(shutCtx) })
		}
		if g.UpdaterRuntime != nil {
			runStep(func() { recordErr(g.UpdaterRuntime.Shutdown(shutCtx)) })
		}
		if g.SysToolsRuntime != nil {
			runStep(func() { _ = g.SysToolsRuntime.Shutdown(shutCtx) })
		}
		if g.FreebiesRuntime != nil {
			runStep(func() { _ = g.FreebiesRuntime.Shutdown(shutCtx) })
		}
		if g.BoundlessRuntime != nil {
			runStep(func() { _ = g.BoundlessRuntime.Shutdown(shutCtx) })
		}
		if g.WebdavRuntime != nil {
			runStep(func() { _ = g.WebdavRuntime.Shutdown(shutCtx) })
		}

		done := make(chan struct{})
		go func() {
			wg.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-shutCtx.Done():
			recordErr(shutCtx.Err())
		}

		if g.Store != nil {
			recordErr(g.Store.Close())
		}
	})
	return firstErr
}
