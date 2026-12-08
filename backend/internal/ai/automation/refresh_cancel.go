package automation

import (
	"context"
	"fmt"

	"mote/backend/internal/ai/spi"
)

// registerRefreshTask 为一次批量刷新任务派生可取消的子上下文并登记取消句柄。
func (c *Coordinator) registerRefreshTask(parent context.Context, taskID string) (context.Context, func()) {
	return c.tasks.Register(parent, taskID)
}

// CancelRefresh 终止指定批量刷新任务：已在途的请求会被中断，尚未开始的账号不再刷新。
// 返回该任务此前是否仍在运行。
func (c *Coordinator) CancelRefresh(taskID string) bool {
	return c.tasks.Cancel(taskID)
}

// broadcastRefreshCancelled 广播任务已终止的终态事件，让前端结束刷新态。
func (c *Coordinator) broadcastRefreshCancelled(taskID, kind string, completed, total, succeeded, failed int) {
	if taskID == "" {
		return
	}
	c.host.BroadcastProgress(spi.ProgressEvent{
		TaskID: taskID, Kind: kind, Label: "已终止刷新",
		Done: completed, Completed: completed, Total: total, Succeeded: succeeded, Failed: failed,
		Message: fmt.Sprintf("已终止刷新（完成 %d/%d）", completed, total), Status: "cancelled",
	})
}
