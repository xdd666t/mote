package freebies

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"mote/backend/internal/core/contract"
	"mote/backend/internal/core/foundation"
	"mote/backend/internal/core/logging"
	"mote/backend/internal/core/persistence"
)

type humanWaitState struct {
	Reason     string
	WindowOpen bool
}

// RuntimeDeps 定义「羊毛雷达」无头运行时的外部倒置依赖（零 GUI 框架与零跨业务包耦合）。
type RuntimeDeps struct {
	Paths        foundation.AppPaths
	Store        *persistence.Store
	Vault        *persistence.SecretVault
	Logger       *logging.Logger
	SessionHost  contract.FreebiesSessionHost
	AICheckins   contract.AICheckinSummaryProvider
	Broadcast    func(topic string, payload any)
	NavigateMain func(route string, subTab string) error
}

// Runtime 是「羊毛雷达」独立业务模块的纯 Go 无头运行时。
type Runtime struct {
	paths        foundation.AppPaths
	repo         *repository
	vault        *persistence.SecretVault
	logger       *logging.Logger
	sessionHost  contract.FreebiesSessionHost
	aiCheckins   contract.AICheckinSummaryProvider
	broadcast    func(topic string, payload any)
	navigateMain func(route string, subTab string) error

	mu         sync.Mutex
	inFlight   map[string]struct{}
	humanWaits map[string]humanWaitState

	bgMu      sync.Mutex
	bgStarted bool
	bgClosed  bool
	bgCancel  context.CancelFunc
	bgWG      sync.WaitGroup
}

func NewRuntime(deps RuntimeDeps) (*Runtime, error) {
	repo, err := newRepository(deps.Store)
	if err != nil {
		return nil, err
	}
	return &Runtime{
		paths:        deps.Paths,
		repo:         repo,
		vault:        deps.Vault,
		logger:       deps.Logger,
		sessionHost:  deps.SessionHost,
		aiCheckins:   deps.AICheckins,
		broadcast:    deps.Broadcast,
		navigateMain: deps.NavigateMain,
		inFlight:     make(map[string]struct{}),
		humanWaits:   make(map[string]humanWaitState),
	}, nil
}

func (rt *Runtime) StartBackground() {
	rt.bgMu.Lock()
	if rt.bgStarted || rt.bgClosed {
		rt.bgMu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	rt.bgStarted = true
	rt.bgCancel = cancel
	rt.bgWG.Add(1)
	rt.bgMu.Unlock()
	go rt.backgroundLoop(ctx)
}

func (rt *Runtime) Shutdown(ctx context.Context) error {
	rt.bgMu.Lock()
	rt.bgClosed = true
	cancel := rt.bgCancel
	rt.bgMu.Unlock()
	if cancel != nil {
		cancel()
	}
	if rt.sessionHost != nil {
		rt.sessionHost.CloseAll()
	}
	done := make(chan struct{})
	go func() {
		rt.bgWG.Wait()
		close(done)
	}()
	if ctx == nil {
		<-done
		return nil
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (rt *Runtime) acquireInFlight(id string) bool {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if _, busy := rt.inFlight[id]; busy {
		return false
	}
	rt.inFlight[id] = struct{}{}
	return true
}

func (rt *Runtime) releaseInFlight(id string) {
	rt.mu.Lock()
	delete(rt.inFlight, id)
	rt.mu.Unlock()
}

func (rt *Runtime) setHumanWait(accountID, reason string, windowOpen bool) {
	rt.mu.Lock()
	rt.humanWaits[accountID] = humanWaitState{Reason: reason, WindowOpen: windowOpen}
	rt.mu.Unlock()
}

func (rt *Runtime) clearHumanWait(accountID string) {
	rt.mu.Lock()
	delete(rt.humanWaits, accountID)
	rt.mu.Unlock()
}

func (rt *Runtime) isHumanWaiting(accountID string) bool {
	rt.mu.Lock()
	_, ok := rt.humanWaits[accountID]
	rt.mu.Unlock()
	return ok
}

func (rt *Runtime) broadcastEvent(topic string, payload any) {
	if rt.broadcast != nil {
		rt.broadcast(topic, payload)
	}
}

func (rt *Runtime) notifyUpdated() {
	rt.broadcastEvent("freebies.updated", map[string]any{"updatedAtMs": time.Now().UnixMilli()})
}

func (rt *Runtime) toAccountView(a AccountRecord) AccountView {
	rt.mu.Lock()
	hw, hasHW := rt.humanWaits[a.ID]
	rt.mu.Unlock()
	v := AccountView{
		ID:                      a.ID,
		TaskID:                  a.TaskID,
		Label:                   a.Label,
		Identity:                a.Identity,
		Enabled:                 a.Enabled,
		ProxyID:                 a.ProxyID,
		SessionName:             a.SessionName,
		HasCredentials:          strings.TrimSpace(a.CredSealed) != "",
		CredentialSummary:       firstNonEmpty(a.CredSummary, "未配置凭据"),
		Status:                  a.Status,
		ConsecutiveAuthFailures: a.ConsecutiveAuthFailures,
		CircuitOpen:             a.CircuitOpen,
		CircuitReason:           a.CircuitReason,
		StreakDays:              a.StreakDays,
		LastCheckinDate:         a.LastCheckinDate,
		LastCheckinAt:           a.LastCheckinAt,
		LastRewardText:          a.LastRewardText,
		LastBalanceText:         a.LastBalanceText,
		LastMessage:             a.LastMessage,
		NextRunAt:               a.NextRunAt,
		CreatedAt:               a.CreatedAt,
		UpdatedAt:               a.UpdatedAt,
	}
	if hasHW {
		v.HumanReason = hw.Reason
		v.HumanWindowOpen = hw.WindowOpen
	}
	return v
}

// Snapshot 返回前端所需的全量脱敏只读快照。
func (rt *Runtime) Snapshot(ctx context.Context) (Snapshot, error) {
	policy := rt.repo.getPolicy(ctx)
	feeds, err := rt.repo.listFeeds(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	offers, err := rt.repo.listOffers(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	tasks, err := rt.repo.listTasks(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	accs, err := rt.repo.listAccounts(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	logs, err := rt.repo.listLogs(ctx, 200)
	if err != nil {
		return Snapshot{}, err
	}
	keys, err := rt.repo.listVaultKeys(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	proxies, err := rt.repo.listProxies(ctx)
	if err != nil {
		return Snapshot{}, err
	}

	accViews := make([]AccountView, 0, len(accs))
	for _, a := range accs {
		accViews = append(accViews, rt.toAccountView(a))
	}
	keyViews := make([]VaultKeyView, 0, len(keys))
	for _, k := range keys {
		keyViews = append(keyViews, toVaultKeyView(k))
	}
	proxyViews := make([]ProxyView, 0, len(proxies))
	for _, p := range proxies {
		proxyViews = append(proxyViews, toProxyView(p))
	}

	ov := rt.buildOverview(ctx, offers, tasks, accs, logs, keys)
	return Snapshot{
		Overview:         ov,
		Policy:           policy,
		Feeds:            feeds,
		Offers:           offers,
		Tasks:            tasks,
		Accounts:         accViews,
		Logs:             logs,
		VaultKeys:        keyViews,
		Proxies:          proxyViews,
		Templates:        BuiltInTemplates(),
		RecommendedSites: BuildRecommendedSites(offers, tasks),
		UpdatedAtMs:      time.Now().UnixMilli(),
	}, nil
}

func (rt *Runtime) RefreshFeeds(ctx context.Context, feedID string, force bool) ([]FeedSyncResult, error) {
	feeds, err := rt.repo.listFeeds(ctx)
	if err != nil {
		return nil, err
	}
	targetID := strings.TrimSpace(feedID)
	var todo []FeedSource
	for _, f := range feeds {
		if targetID != "" && f.ID != targetID {
			continue
		}
		if f.Kind == "manual" {
			continue
		}
		todo = append(todo, f)
	}
	results := make([]FeedSyncResult, len(todo))
	if len(todo) == 1 {
		results[0] = rt.syncSingleFeed(ctx, todo[0], force)
	} else if len(todo) > 1 {
		workers := 4
		if len(todo) < workers {
			workers = len(todo)
		}
		type feedJob struct {
			idx  int
			feed FeedSource
		}
		jobs := make(chan feedJob, len(todo))
		for i, f := range todo {
			jobs <- feedJob{idx: i, feed: f}
		}
		close(jobs)
		var wg sync.WaitGroup
		wg.Add(workers)
		for w := 0; w < workers; w++ {
			go func() {
				defer wg.Done()
				for j := range jobs {
					results[j.idx] = rt.syncSingleFeed(ctx, j.feed, force)
				}
			}()
		}
		wg.Wait()
	}
	rt.notifyUpdated()
	return results, nil
}

func (rt *Runtime) UpsertFeed(ctx context.Context, f FeedSource) (FeedSource, error) {
	if strings.TrimSpace(f.Name) == "" || strings.TrimSpace(f.URL) == "" {
		return FeedSource{}, fmt.Errorf("订阅源名称与地址不能为空")
	}
	if f.ID == DefaultAihotFeedID {
		f.BuiltIn = true
		f.Kind = "aihot_md"
	} else if f.Kind == "" {
		f.Kind = "custom_md"
	}
	saved, err := rt.repo.upsertFeed(ctx, f)
	if err != nil {
		return FeedSource{}, err
	}
	rt.notifyUpdated()
	return saved, nil
}

func (rt *Runtime) DeleteFeed(ctx context.Context, id string) error {
	if err := rt.repo.deleteFeed(ctx, strings.TrimSpace(id)); err != nil {
		return err
	}
	rt.notifyUpdated()
	return nil
}

func (rt *Runtime) SetOfferState(ctx context.Context, st OfferState) error {
	if strings.TrimSpace(st.OfferID) == "" {
		return fmt.Errorf("缺少情报 ID")
	}
	if err := rt.repo.upsertOfferState(ctx, st); err != nil {
		return err
	}
	rt.notifyUpdated()
	return nil
}

func (rt *Runtime) UpsertCustomOffer(ctx context.Context, it OfferItem) (OfferItem, error) {
	if strings.TrimSpace(it.Title) == "" {
		return OfferItem{}, fmt.Errorf("羊毛标题不能为空")
	}
	saved, err := rt.repo.upsertCustomOffer(ctx, it)
	if err != nil {
		return OfferItem{}, err
	}
	rt.notifyUpdated()
	return saved, nil
}

func (rt *Runtime) DeleteCustomOffer(ctx context.Context, id string) error {
	if err := rt.repo.deleteCustomOffer(ctx, strings.TrimSpace(id)); err != nil {
		return err
	}
	rt.notifyUpdated()
	return nil
}

func (rt *Runtime) UpsertTask(ctx context.Context, t CheckinTask) (CheckinTask, error) {
	if strings.TrimSpace(t.Name) == "" {
		return CheckinTask{}, fmt.Errorf("任务名称不能为空")
	}
	saved, err := rt.repo.upsertTask(ctx, t)
	if err != nil {
		return CheckinTask{}, err
	}
	rt.notifyUpdated()
	return saved, nil
}

func (rt *Runtime) DeleteTask(ctx context.Context, id string) error {
	sessions, err := rt.repo.deleteTask(ctx, strings.TrimSpace(id))
	if err != nil {
		return err
	}
	if rt.sessionHost != nil {
		for _, s := range sessions {
			_ = rt.sessionHost.CloseSessionWindow(s)
		}
	}
	rt.notifyUpdated()
	return nil
}

func (rt *Runtime) UpsertAccount(ctx context.Context, in AccountUpsertInput) (AccountView, error) {
	if strings.TrimSpace(in.TaskID) == "" || strings.TrimSpace(in.Label) == "" {
		return AccountView{}, fmt.Errorf("所属任务与账号备注不能为空")
	}
	rec := AccountRecord{
		ID:       strings.TrimSpace(in.ID),
		TaskID:   strings.TrimSpace(in.TaskID),
		Label:    strings.TrimSpace(in.Label),
		Identity: strings.TrimSpace(in.Identity),
		Enabled:  in.Enabled,
		ProxyID:  strings.TrimSpace(in.ProxyID),
		Status:   StatusIdle,
	}
	if rec.ID != "" {
		if old, ok, err := rt.repo.getAccount(ctx, rec.ID); err == nil && ok {
			rec.CreatedAt = old.CreatedAt
			rec.SessionName = old.SessionName
			rec.CredSealed = old.CredSealed
			rec.CredSummary = old.CredSummary
			rec.Status = old.Status
			rec.ConsecutiveAuthFailures = old.ConsecutiveAuthFailures
			rec.CircuitOpen = old.CircuitOpen
			rec.CircuitReason = old.CircuitReason
			rec.StreakDays = old.StreakDays
			rec.LastCheckinDate = old.LastCheckinDate
			rec.LastCheckinAt = old.LastCheckinAt
			rec.LastRewardText = old.LastRewardText
			rec.LastBalanceText = old.LastBalanceText
			rec.LastMessage = old.LastMessage
			rec.NextRunAt = old.NextRunAt
		}
	}
	if in.ClearCredentials {
		rec.CredSealed = ""
		rec.CredSummary = "未配置凭据"
	} else if in.Credentials != nil {
		sealed, sum, err := sealCredentials(rt.vault, in.Credentials)
		if err != nil {
			return AccountView{}, err
		}
		rec.CredSealed = sealed
		rec.CredSummary = sum
		rec.CircuitOpen = false
		rec.CircuitReason = ""
		rec.ConsecutiveAuthFailures = 0
		if rec.Status == StatusAuthExpired || rec.Status == StatusCircuitOpen {
			rec.Status = StatusIdle
		}
	}

	if rec.NextRunAt <= 0 {
		if task, ok, _ := rt.repo.getTask(ctx, rec.TaskID); ok {
			rec.NextRunAt = computeTodayRunAt(time.Now(), task, firstNonEmpty(rec.ID, rec.Label), rt.repo.getPolicy(ctx))
		}
	}
	saved, err := rt.repo.saveAccount(ctx, rec)
	if err != nil {
		return AccountView{}, err
	}
	rt.notifyUpdated()
	return rt.toAccountView(saved), nil
}

func (rt *Runtime) DeleteAccount(ctx context.Context, id string, clearSession bool) error {
	sess, err := rt.repo.deleteAccount(ctx, strings.TrimSpace(id))
	if err != nil {
		return err
	}
	rt.clearHumanWait(strings.TrimSpace(id))
	if rt.sessionHost != nil && sess != "" {
		if clearSession {
			_ = rt.sessionHost.ClearSessionData(sess)
		} else {
			_ = rt.sessionHost.CloseSessionWindow(sess)
		}
	}
	rt.notifyUpdated()
	return nil
}

func (rt *Runtime) ResetAccountCircuit(ctx context.Context, id string) (AccountView, error) {
	acc, ok, err := rt.repo.getAccount(ctx, strings.TrimSpace(id))
	if err != nil {
		return AccountView{}, err
	}
	if !ok {
		return AccountView{}, fmt.Errorf("未找到目标账号")
	}
	acc.CircuitOpen = false
	acc.CircuitReason = ""
	acc.ConsecutiveAuthFailures = 0
	acc.Status = StatusIdle
	acc.LastMessage = "已手动重置熔断保护"
	saved, err := rt.repo.saveAccount(ctx, acc)
	if err != nil {
		return AccountView{}, err
	}
	rt.clearHumanWait(saved.ID)
	rt.notifyUpdated()
	return rt.toAccountView(saved), nil
}

func (rt *Runtime) UpdatePolicy(ctx context.Context, cfg PolicyConfig) (PolicyConfig, error) {
	saved, err := rt.repo.savePolicy(ctx, cfg)
	if err != nil {
		return saved, err
	}
	rt.notifyUpdated()
	return saved, nil
}
