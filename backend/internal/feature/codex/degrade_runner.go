package codex

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"mote/backend/internal/ai/spi"
)

const (
	// 单项降智评测总超时 15m；ModelTrace 单轮放宽至 5m 且整项受 15m 总上限约束。
	codexDegradeTotalTimeout           = 15 * time.Minute
	codexDegradeModelTraceRoundTimeout = 5 * time.Minute
	// codex exec --json 仅在整条 item 完成时才输出一行，因此空闲超时设 5m 兼顾 max/ultra 深度思考。
	codexDegradeCLIIdleTimeout = 5 * time.Minute
)

type degradeActiveJob struct {
	mu            sync.Mutex
	batch         DegradeBatch
	cli           CodexCLIStatus
	caps          DegradeCLICapabilities
	ctx           context.Context
	cancel        context.CancelFunc
	sem           chan struct{}
	activeWorkers int
	dismissed     bool
}

func cloneDegradeBatch(b DegradeBatch) DegradeBatch {
	cp := b
	cp.Items = make([]DegradeItem, len(b.Items))
	for i, it := range b.Items {
		cp.Items[i] = it
		if it.Usage != nil {
			u := *it.Usage
			cp.Items[i].Usage = &u
		}
		if it.Quota != nil {
			q := *it.Quota
			cp.Items[i].Quota = &q
		}
	}
	return cp
}

func (j *degradeActiveJob) snapshot() DegradeBatch {
	j.mu.Lock()
	defer j.mu.Unlock()
	return cloneDegradeBatch(j.batch)
}

func (j *degradeActiveJob) update(fn func(*DegradeBatch)) DegradeBatch {
	j.mu.Lock()
	fn(&j.batch)
	j.batch.Revision++
	snap := cloneDegradeBatch(j.batch)
	j.mu.Unlock()
	return snap
}

func (p *Plugin) getDegradeStore() *degradeStore {
	p.degradeMu.Lock()
	defer p.degradeMu.Unlock()
	if p.degradeStore == nil {
		dataDir := ""
		if p.svc.Host != nil {
			dataDir = p.svc.Host.Paths().DataDir
		}
		p.degradeStore = newDegradeStore(dataDir)
	}
	return p.degradeStore
}

func (p *Plugin) backgroundContext() context.Context {
	if p.svc.Events != nil && p.svc.Events.BackgroundContext() != nil {
		return p.svc.Events.BackgroundContext()
	}
	return context.Background()
}

func (p *Plugin) trackBGStart() {
	if p.svc.Events != nil && p.svc.Events.BackgroundWG() != nil {
		p.svc.Events.BackgroundWG().Add(1)
	}
}

func (p *Plugin) trackBGDone() {
	if p.svc.Events != nil && p.svc.Events.BackgroundWG() != nil {
		p.svc.Events.BackgroundWG().Done()
	}
}

// StartDegradeCheck 启动一次纯官方 Codex CLI 只读沙盒隔离降智检测批次。
func (p *Plugin) StartDegradeCheck(ctx context.Context, in DegradeStartInput) (DegradeBatch, error) {
	benchmarkID := normalizeDegradeBenchmarkID(in.BenchmarkID)
	model := normalizeWakeupModel(in.Model)
	effort := normalizeWakeupReasoningEffort(in.ReasoningEffort)
	concurrency, err := normalizeDegradeConcurrency(in.Concurrency)
	if err != nil {
		return DegradeBatch{}, err
	}
	prompt := strings.TrimSpace(in.Prompt)
	if benchmarkID != "modeltrace" {
		if prompt == "" {
			return DegradeBatch{}, errors.New("检测提示词不能为空")
		}
		if len(prompt) > MaxDegradePromptBytes {
			return DegradeBatch{}, errors.New("检测提示词长度超过上限")
		}
	}

	cli := p.DetectCodexCLI(ctx)
	if !cli.Available {
		return DegradeBatch{}, errors.New("未检测到本机官方 Codex CLI，请先在弹窗内点击「一键安装 CLI」后再执行安全检测")
	}
	caps := p.probeDegradeCLICapabilities(ctx, cli.BinaryPath)

	if p.svc.Store == nil {
		return DegradeBatch{}, errors.New("Codex 账号存储未就绪")
	}
	allAccs, err := p.svc.Store.ListAccounts(ctx)
	if err != nil {
		return DegradeBatch{}, fmt.Errorf("读取 Codex 账号列表失败: %w", err)
	}
	byID := make(map[string]spi.StoredAccount, len(allAccs))
	for _, a := range allAccs {
		byID[a.ID] = a
	}

	seen := make(map[string]struct{}, len(in.AccountIDs))
	var targets []spi.StoredAccount
	for _, rawID := range in.AccountIDs {
		id := strings.TrimSpace(rawID)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		if acc, ok := byID[id]; ok {
			targets = append(targets, acc)
		}
	}
	if len(targets) == 0 {
		return DegradeBatch{}, errors.New("请至少选择一个有效的 Codex OAuth 账号")
	}
	if len(targets) > MaxDegradeAccounts {
		return DegradeBatch{}, fmt.Errorf("单批最多同时检测 %d 个账号", MaxDegradeAccounts)
	}

	nowMs := time.Now().UnixMilli()
	items := make([]DegradeItem, 0, len(targets))
	for _, acc := range targets {
		pl := decodePayload(acc)
		totalRounds := 1
		if benchmarkID == "modeltrace" {
			totalRounds = 3
		}
		items = append(items, DegradeItem{
			ID:            newDegradeUUIDv4(),
			AccountID:     acc.ID,
			AccountEmail:  spi.NonEmptyOr(acc.Identity, acc.DisplayName),
			WorkspaceName: pl.AccountName,
			PlanType:      pl.PlanType,
			Status:        DegradeItemQueued,
			TotalRounds:   totalRounds,
		})
	}

	batch := DegradeBatch{
		ID:           newDegradeUUIDv4(),
		Revision:     1,
		CreatedAt:    nowMs,
		Status:       DegradeStatusRunning,
		BenchmarkID:  benchmarkID,
		Prompt:       prompt,
		Model:        model,
		Effort:       effort,
		Concurrency:  concurrency,
		RefreshAfter: in.RefreshAfter,
		Transport:    DegradeTransportCLI,
		Items:        items,
	}

	jobCtx, cancel := context.WithCancel(p.backgroundContext())
	job := &degradeActiveJob{
		batch:         cloneDegradeBatch(batch),
		cli:           cli,
		caps:          caps,
		ctx:           jobCtx,
		cancel:        cancel,
		sem:           make(chan struct{}, concurrency),
		activeWorkers: len(items),
	}

	p.degradeMu.Lock()
	if p.activeDegrade != nil {
		prevSnap := p.activeDegrade.snapshot()
		if isDegradeBatchRunningStatus(prevSnap.Status) {
			p.degradeMu.Unlock()
			cancel()
			return DegradeBatch{}, errors.New("已有降智检测批次正在运行，请先等待完成或终止")
		}
	}
	p.activeDegrade = job
	p.degradeMu.Unlock()

	store := p.getDegradeStore()
	if saveErr := store.SaveBatch(&batch); saveErr != nil {
		p.degradeMu.Lock()
		if p.activeDegrade == job {
			p.activeDegrade = nil
		}
		p.degradeMu.Unlock()
		cancel()
		return DegradeBatch{}, saveErr
	}

	initialSnap := cloneDegradeBatch(batch)
	for idx := range items {
		p.spawnDegradeWorker(jobCtx, job, idx, idx)
	}
	return initialSnap, nil
}

func (p *Plugin) spawnDegradeWorker(jobCtx context.Context, job *degradeActiveJob, itemIdx, staggerIdx int) {
	p.trackBGStart()
	go func() {
		defer p.trackBGDone()
		defer p.finishDegradeWorker(job)

		if jobCtx.Err() != nil {
			snap := job.update(func(b *DegradeBatch) {
				b.Items[itemIdx].Status = DegradeItemCancelled
				b.Items[itemIdx].FinishedAt = time.Now().UnixMilli()
				b.Items[itemIdx].Error = "已终止检测"
			})
			_ = p.getDegradeStore().SaveBatch(&snap)
			return
		}

		// 在抢占信号量之前排队等待；取消立即退出
		select {
		case job.sem <- struct{}{}:
			defer func() { <-job.sem }()
		case <-jobCtx.Done():
			snap := job.update(func(b *DegradeBatch) {
				b.Items[itemIdx].Status = DegradeItemCancelled
				b.Items[itemIdx].FinishedAt = time.Now().UnixMilli()
				b.Items[itemIdx].Error = "已终止检测"
			})
			_ = p.getDegradeStore().SaveBatch(&snap)
			return
		}

		// 安全串行护栏：多账号之间注入 2.0-4.5s 随机抖动间隔，降低同出口并发风控概率。
		if staggerIdx > 0 && !p.DegradeSkipJitter && p.svc.Host != nil {
			if !p.svc.Host.SleepWithJitter(jobCtx, 2000, 4500) {
				snap := job.update(func(b *DegradeBatch) {
					b.Items[itemIdx].Status = DegradeItemCancelled
					b.Items[itemIdx].FinishedAt = time.Now().UnixMilli()
					b.Items[itemIdx].Error = "已终止检测"
				})
				_ = p.getDegradeStore().SaveBatch(&snap)
				return
			}
		}

		p.executeDegradeItem(jobCtx, job, itemIdx)
	}()
}

func (p *Plugin) finishDegradeWorker(job *degradeActiveJob) {
	var finalSnap *DegradeBatch
	job.mu.Lock()
	if job.activeWorkers > 0 {
		job.activeWorkers--
	}
	if job.activeWorkers == 0 {
		if job.batch.Status == DegradeStatusCancelling || anyItemCancelled(job.batch.Items) {
			job.batch.Status = DegradeStatusCancelled
		} else {
			job.batch.Status = DegradeStatusCompleted
		}
		job.batch.FinishedAt = time.Now().UnixMilli()
		job.batch.Revision++
		cp := cloneDegradeBatch(job.batch)
		finalSnap = &cp
		if job.cancel != nil {
			job.cancel()
			job.cancel = nil
		}
	}
	job.mu.Unlock()

	if finalSnap != nil {
		if err := p.getDegradeStore().SaveBatch(finalSnap); err != nil {
			job.update(func(b *DegradeBatch) { b.Error = err.Error() })
		}
		if finalSnap.RefreshAfter && p.svc.Events != nil {
			p.svc.Events.NotifyPlatformChanged(PlatformID)
		}
	}
}

func anyItemCancelled(items []DegradeItem) bool {
	for _, it := range items {
		if it.Status == DegradeItemCancelled {
			return true
		}
	}
	return false
}

func (p *Plugin) executeDegradeItem(jobCtx context.Context, job *degradeActiveJob, itemIdx int) {
	snap := job.update(func(b *DegradeBatch) {
		b.Items[itemIdx].Status = DegradeItemRunning
		b.Items[itemIdx].StartedAt = time.Now().UnixMilli()
		b.Items[itemIdx].FinishedAt = 0
		b.Items[itemIdx].Error = ""
		b.Items[itemIdx].RoundIndex = 1
	})
	_ = p.getDegradeStore().SaveBatch(&snap)

	item := snap.Items[itemIdx]
	acc, found, err := p.svc.Store.GetAccount(jobCtx, item.AccountID)
	if err != nil || !found {
		failSnap := job.update(func(b *DegradeBatch) {
			b.Items[itemIdx].Status = DegradeItemFailed
			b.Items[itemIdx].FinishedAt = time.Now().UnixMilli()
			b.Items[itemIdx].Error = "未找到对应 Codex 账号"
		})
		_ = p.getDegradeStore().SaveBatch(&failSnap)
		return
	}

	beforeQuota := decodeAccountQuota(acc)
	var artifact DegradeArtifact
	var totalUsage *DegradeTokenUsage
	var responseModel string
	var runErrMsg string
	cancelled := false

	if snap.BenchmarkID == "modeltrace" {
		challenges := BuildModelTraceChallenges()
		artifact.SubReplies = make([]string, len(challenges))
		artifact.SubExpectedCounts = make([]int, len(challenges))
		var combined strings.Builder
		itemCtx, cancelItem := context.WithTimeout(jobCtx, codexDegradeTotalTimeout)
		defer cancelItem()
		for rIdx, ch := range challenges {
			if jobCtx.Err() != nil {
				cancelled = true
				break
			}
			if rIdx > 0 && !p.DegradeSkipJitter && p.svc.Host != nil {
				if !p.svc.Host.SleepWithJitter(jobCtx, 600, 1400) {
					cancelled = true
					break
				}
			}
			upd := job.update(func(b *DegradeBatch) {
				b.Items[itemIdx].RoundIndex = rIdx + 1
				b.Items[itemIdx].TotalRounds = len(challenges)
			})
			_ = p.getDegradeStore().SaveBatch(&upd)

			roundCtx, cancelRound := context.WithTimeout(itemCtx, codexDegradeModelTraceRoundTimeout)
			res := p.runDegradeCLISinglePrompt(roundCtx, job.cli, job.caps, acc, snap.Model, snap.Effort, ch.PromptText)
			cancelRound()

			if res.Usage != nil {
				totalUsage = mergeTokenUsage(totalUsage, res.Usage)
			}
			if res.ResponseModel != "" {
				responseModel = res.ResponseModel
			}
			if jobCtx.Err() != nil {
				cancelled = true
				break
			}
			if res.Error != "" {
				runErrMsg = fmt.Sprintf("第 %d/%d 轮失败：%s", rIdx+1, len(challenges), res.Error)
				break
			}
			artifact.SubReplies[rIdx] = res.Reply
			artifact.SubExpectedCounts[rIdx] = ch.ExpectedCount
			if combined.Len() > 0 {
				combined.WriteString("\n\n---\n\n")
			}
			combined.WriteString(fmt.Sprintf("[Round %d/%d · expect %d]\n%s", rIdx+1, len(challenges), ch.ExpectedCount, res.Reply))
		}
		artifact.RawReply = combined.String()
	} else {
		itemCtx, cancelItem := context.WithTimeout(jobCtx, codexDegradeTotalTimeout)
		res := p.runDegradeCLISinglePrompt(itemCtx, job.cli, job.caps, acc, snap.Model, snap.Effort, snap.Prompt)
		cancelItem()
		totalUsage = res.Usage
		responseModel = res.ResponseModel
		if jobCtx.Err() != nil {
			cancelled = true
		} else if res.Error != "" {
			runErrMsg = res.Error
		} else {
			artifact.RawReply = res.Reply
			artifact.HTML = extractDegradeHTML(res.Reply)
		}
	}

	if cancelled {
		cancelSnap := job.update(func(b *DegradeBatch) {
			b.Items[itemIdx].Status = DegradeItemCancelled
			b.Items[itemIdx].FinishedAt = time.Now().UnixMilli()
			b.Items[itemIdx].Error = "已终止检测"
		})
		_ = p.getDegradeStore().SaveBatch(&cancelSnap)
		return
	}

	if runErrMsg != "" {
		failSnap := job.update(func(b *DegradeBatch) {
			b.Items[itemIdx].Status = DegradeItemFailed
			b.Items[itemIdx].FinishedAt = time.Now().UnixMilli()
			b.Items[itemIdx].ResponseModel = responseModel
			b.Items[itemIdx].Usage = totalUsage
			b.Items[itemIdx].Error = runErrMsg
		})
		_ = p.getDegradeStore().SaveBatch(&failSnap)
		return
	}

	if err := p.getDegradeStore().SaveArtifact(snap.ID, item.ID, artifact); err != nil {
		saveErrSnap := job.update(func(b *DegradeBatch) {
			b.Items[itemIdx].Status = DegradeItemFailed
			b.Items[itemIdx].FinishedAt = time.Now().UnixMilli()
			b.Items[itemIdx].Error = err.Error()
		})
		_ = p.getDegradeStore().SaveBatch(&saveErrSnap)
		return
	}

	var quotaSnap *DegradeQuotaSnapshot
	if snap.RefreshAfter {
		quotaSnap = p.snapshotItemQuotaAfterRun(jobCtx, acc, beforeQuota)
	} else {
		quotaSnap = buildDegradeQuotaSnapshot(beforeQuota, nil)
	}

	doneSnap := job.update(func(b *DegradeBatch) {
		b.Items[itemIdx].Status = DegradeItemCompleted
		b.Items[itemIdx].FinishedAt = time.Now().UnixMilli()
		b.Items[itemIdx].ReplyPreview = truncateDegradeRunes(artifact.RawReply, DegradePreviewRunes)
		b.Items[itemIdx].HasHTML = artifact.HTML != ""
		b.Items[itemIdx].ResponseModel = responseModel
		b.Items[itemIdx].Usage = totalUsage
		b.Items[itemIdx].Quota = quotaSnap
		b.Items[itemIdx].Error = ""
	})
	_ = p.getDegradeStore().SaveBatch(&doneSnap)
}
