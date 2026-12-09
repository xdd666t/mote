package codex

import (
	"context"
	"errors"

	"mote/backend/internal/ai/spi"
)

func (p *Plugin) ActiveDegradeBatch() *DegradeBatch {
	p.degradeMu.Lock()
	job := p.activeDegrade
	p.degradeMu.Unlock()
	if job == nil {
		return nil
	}
	job.mu.Lock()
	defer job.mu.Unlock()
	if job.dismissed {
		return nil
	}
	cp := cloneDegradeBatch(job.batch)
	return &cp
}

func (p *Plugin) GetDegradeBatch(batchID string) (DegradeBatch, error) {
	p.degradeMu.Lock()
	job := p.activeDegrade
	p.degradeMu.Unlock()
	if job != nil {
		snap := job.snapshot()
		if snap.ID == batchID {
			return snap, nil
		}
	}
	return p.getDegradeStore().GetBatch(batchID)
}

func (p *Plugin) GetDegradeArtifact(batchID, itemID string) (DegradeArtifact, error) {
	return p.getDegradeStore().GetArtifact(batchID, itemID)
}

func (p *Plugin) RetryDegradeItem(ctx context.Context, batchID, itemID string) (DegradeBatch, error) {
	p.degradeMu.Lock()
	job := p.activeDegrade
	p.degradeMu.Unlock()
	if job == nil {
		return DegradeBatch{}, errors.New("仅当前活动批次支持单条重测，请从历史记录新建相同配置检测")
	}

	cli := p.DetectCodexCLI(ctx)
	if !cli.Available {
		return DegradeBatch{}, errors.New(spi.NonEmptyOr(cli.Message, "未检测到本机官方 Codex CLI"))
	}
	caps := p.probeDegradeCLICapabilities(ctx, cli.BinaryPath)

	job.mu.Lock()
	if job.batch.ID != batchID || job.dismissed {
		job.mu.Unlock()
		return DegradeBatch{}, errors.New("未找到对应活动检测批次")
	}
	if job.batch.Status == DegradeStatusCancelling {
		job.mu.Unlock()
		return DegradeBatch{}, errors.New("批次正在终止，请稍后再试")
	}
	idx := -1
	for i := range job.batch.Items {
		if job.batch.Items[i].ID == itemID {
			idx = i
			break
		}
	}
	if idx < 0 {
		job.mu.Unlock()
		return DegradeBatch{}, errors.New("未找到对应账号条目")
	}
	st := job.batch.Items[idx].Status
	if st != DegradeItemFailed && st != DegradeItemCancelled && st != DegradeItemInterrupted {
		job.mu.Unlock()
		return DegradeBatch{}, errors.New("仅失败或已终止的条目可以重测")
	}

	job.cli = cli
	job.caps = caps
	if job.ctx == nil || job.ctx.Err() != nil || job.cancel == nil {
		job.ctx, job.cancel = context.WithCancel(p.backgroundContext())
	}
	useCtx := job.ctx

	job.batch.Status = DegradeStatusRunning
	job.batch.FinishedAt = 0
	job.batch.Items[idx].Status = DegradeItemQueued
	job.batch.Items[idx].StartedAt = 0
	job.batch.Items[idx].FinishedAt = 0
	job.batch.Items[idx].RoundIndex = 0
	job.batch.Items[idx].ReplyPreview = ""
	job.batch.Items[idx].HasHTML = false
	job.batch.Items[idx].Error = ""
	job.batch.Items[idx].ResponseModel = ""
	job.batch.Items[idx].Usage = nil
	job.batch.Revision++
	job.activeWorkers++
	snap := cloneDegradeBatch(job.batch)
	job.mu.Unlock()

	_ = p.getDegradeStore().SaveBatch(&snap)
	p.spawnDegradeWorker(useCtx, job, idx, 0)
	return snap, nil
}

func (p *Plugin) CancelDegradeBatch(batchID string) (DegradeBatch, error) {
	p.degradeMu.Lock()
	job := p.activeDegrade
	p.degradeMu.Unlock()
	if job == nil {
		return DegradeBatch{}, errors.New("当前没有运行中的检测任务")
	}

	job.mu.Lock()
	if job.batch.ID != batchID {
		job.mu.Unlock()
		return DegradeBatch{}, errors.New("未找到对应检测批次")
	}
	if isDegradeBatchRunningStatus(job.batch.Status) {
		job.batch.Status = DegradeStatusCancelling
		job.batch.Revision++
		if job.cancel != nil {
			job.cancel()
		}
	}
	snap := cloneDegradeBatch(job.batch)
	job.mu.Unlock()

	_ = p.getDegradeStore().SaveBatch(&snap)
	return snap, nil
}

func (p *Plugin) DismissDegradeBatch(batchID string) error {
	p.degradeMu.Lock()
	job := p.activeDegrade
	p.degradeMu.Unlock()
	if job == nil {
		return nil
	}
	job.mu.Lock()
	if job.batch.ID != batchID {
		job.mu.Unlock()
		return nil
	}
	if isDegradeBatchRunningStatus(job.batch.Status) {
		job.batch.Status = DegradeStatusCancelling
		job.batch.Revision++
		if job.cancel != nil {
			job.cancel()
		}
	}
	job.dismissed = true
	snap := cloneDegradeBatch(job.batch)
	job.mu.Unlock()

	_ = p.getDegradeStore().SaveBatch(&snap)
	p.degradeMu.Lock()
	if p.activeDegrade == job {
		p.activeDegrade = nil
	}
	p.degradeMu.Unlock()
	return nil
}
