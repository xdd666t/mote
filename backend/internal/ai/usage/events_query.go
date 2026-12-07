package usage

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"time"

	"mote/backend/internal/ai/spi"
)

// GetEvents 分页查询带缓存异常标注的请求事件明细。
func (e *Engine) GetEvents(ctx context.Context, q spi.UsageEventsQuery) (spi.UsageEventsPage, error) {
	plat := strings.ToLower(strings.TrimSpace(q.Platform))
	plug, uc, err := e.resolvePlugin(plat)
	if err != nil {
		return spi.UsageEventsPage{}, err
	}
	gs := e.repo.GetGlobalSettings(ctx)
	rates := e.effectiveRates(uc)
	scan, err := e.scanEvents(ctx, plat, uc, q.ForceScan, false, gs.PricingMode)
	if err != nil {
		return spi.UsageEventsPage{}, err
	}
	var anomalies map[string]spi.CacheAnomaly
	if !q.ErrorsOnly {
		anomalies = AnnotateCacheAnomalies(scan.events)
	}

	accSet := make(map[string]struct{})
	modelSet := make(map[string]struct{})
	hasUnattr := false
	for _, ev := range scan.events {
		if k := strings.ToLower(strings.TrimSpace(ev.AccountEmail)); k == "" {
			hasUnattr = true
		} else {
			accSet[k] = struct{}{}
		}
		if m := NormalizeModelID(ev.Model); m != "" {
			modelSet[m] = struct{}{}
		}
	}

	needle := strings.ToLower(strings.TrimSpace(q.Query))
	accFilter := strings.ToLower(strings.TrimSpace(q.AccountKey))
	modelFilter := strings.ToLower(strings.TrimSpace(q.Model))
	modelGroupFilter := strings.ToLower(strings.TrimSpace(q.ModelGroup))
	statusFilter := strings.ToLower(strings.TrimSpace(q.Status))
	mgCapable, _ := plug.(spi.UsageModelGroupCapable)
	var keyResolver func(spi.UsageEvent) string
	if mr, ok := plug.(spi.PricingModelResolver); ok {
		keyResolver = mr.ResolvePricingModelKey
	}

	matchCommonFilters := func(ev spi.UsageEvent) bool {
		if accFilter != "" && accFilter != "all" {
			ek := strings.ToLower(strings.TrimSpace(ev.AccountEmail))
			if isUnattributedSentinel(accFilter) {
				if ek != "" {
					return false
				}
			} else if ek != accFilter {
				return false
			}
		}
		if modelFilter != "" && modelFilter != "all" && NormalizeModelID(ev.Model) != modelFilter {
			return false
		}
		if modelGroupFilter != "" && modelGroupFilter != "all" {
			matched := false
			if mgCapable != nil {
				matched = strings.EqualFold(strings.TrimSpace(mgCapable.ResolveEventModelGroup(ev.Model)), modelGroupFilter)
			}
			if !matched {
				matched = strings.Contains(strings.ToLower(NormalizeModelID(ev.Model)), modelGroupFilter)
			}
			if !matched {
				return false
			}
		}
		if needle != "" {
			hay := strings.ToLower(ev.Model + " " + ev.ProjectName + " " + ev.AccountEmail + " " + ev.Error + " " + ev.ConversationID)
			if !strings.Contains(hay, needle) {
				return false
			}
		}
		return true
	}

	filtered := make([]spi.UsageEvent, 0, len(scan.events))
	for _, ev := range scan.events {
		if !q.ErrorsOnly {
			if an, ok := anomalies[ev.ID]; ok {
				anCopy := an
				ev.CacheAnomaly = &anCopy
			}
		}
		if ev.CostUsd == nil {
			override := ""
			if keyResolver != nil {
				override = keyResolver(ev)
			}
			if c, ok := EstimateEventCostWithKey(ev, override, rates, gs.PricingMode); ok {
				ev.CostUsd = &c
			}
		}
		if q.ErrorsOnly {
			if ev.Status == "error" || strings.TrimSpace(ev.Error) != "" {
				if matchCommonFilters(ev) {
					filtered = append(filtered, ev)
				}
			}
			for _, reEv := range ExpandRetryErrorEvents(ev) {
				if matchCommonFilters(reEv) {
					filtered = append(filtered, reEv)
				}
			}
			continue
		}
		if statusFilter != "" && statusFilter != "all" {
			if statusFilter == "cache-drop" {
				if ev.CacheAnomaly == nil {
					continue
				}
			} else if strings.ToLower(ev.Status) != statusFilter {
				continue
			}
		}
		if !matchCommonFilters(ev) {
			continue
		}
		filtered = append(filtered, ev)
	}
	sort.Slice(filtered, func(i, j int) bool {
		if filtered[i].TimestampMs != filtered[j].TimestampMs {
			return filtered[i].TimestampMs > filtered[j].TimestampMs
		}
		return filtered[i].ID > filtered[j].ID
	})

	limit := q.Limit
	if limit <= 0 {
		limit = 50
	} else if limit > 200 {
		limit = 200
	}
	offset := q.Offset
	if offset < 0 {
		offset = 0
	}
	end := offset + limit
	if offset > len(filtered) {
		offset = len(filtered)
	}
	if end > len(filtered) {
		end = len(filtered)
	}

	availAccs := mapKeysSorted(accSet)
	availModels := mapKeysSorted(modelSet)

	return spi.UsageEventsPage{
		Platform:          plat,
		Capabilities:      uc.UsageCapabilities(),
		UpdatedAtMs:       time.Now().UnixMilli(),
		Total:             len(filtered),
		Offset:            offset,
		Limit:             limit,
		HasMore:           end < len(filtered),
		Currency:          gs.DisplayCurrency,
		FxRate:            e.FX.RateFor(gs.DisplayCurrency),
		PricingMode:       gs.PricingMode,
		AvailableAccounts: availAccs,
		AvailableModels:   availModels,
		HasUnattributed:   hasUnattr,
		AnomalyCount:      len(anomalies),
		SyncStatus:        scan.syncStatus,
		SyncHint:          scan.syncHint,
		Items:             filtered[offset:end],
	}, nil
}

func (e *Engine) GetPricing(ctx context.Context, platformID string) (spi.PricingState, error) {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	plug, uc, err := e.resolvePlugin(plat)
	if err != nil {
		return spi.PricingState{}, err
	}
	gs := e.repo.GetGlobalSettings(ctx)
	fxRates, fxUpd, fxSrc := e.FX.Snapshot()
	checkedAt, source, status := standardPricingDate, "plugin+standard", "ok"
	if pr, ok := plug.(spi.PricingRefreshCapable); ok {
		ca, src, st := pr.PricingMeta()
		checkedAt = spi.NonEmptyOr(ca, checkedAt)
		source = spi.NonEmptyOr(src, source)
		status = spi.NonEmptyOr(st, status)
	}
	return spi.PricingState{
		Platform:    plat,
		Rates:       e.effectiveRates(uc),
		CheckedAt:   checkedAt,
		Source:      source,
		Status:      status,
		Currency:    gs.DisplayCurrency,
		PricingMode: gs.PricingMode,
		FxRates:     fxRates,
		FxUpdatedAt: fxUpd,
		FxSource:    fxSrc,
	}, nil
}

func (e *Engine) RefreshPricing(ctx context.Context, platformID string) (spi.PricingState, error) {
	var httpClient *http.Client
	if e.env != nil {
		httpClient = e.env.Client
	}
	if plug, _, err := e.resolvePlugin(platformID); err == nil {
		if pr, ok := plug.(spi.PricingRefreshCapable); ok && (e.env == nil || !e.env.Isolated) {
			_, _ = pr.RefreshPricing(ctx, httpClient)
		}
	}
	if e.env == nil || !e.env.Isolated {
		_ = e.FX.Refresh(ctx, httpClient)
	}
	return e.GetPricing(ctx, platformID)
}

func isUnattributedSentinel(raw string) bool {
	return raw == "unattributed" || raw == "__unattributed__"
}

func (e *Engine) TriggerScan(ctx context.Context, platformID string, forceReparse bool) error {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	_, uc, err := e.resolvePlugin(plat)
	if err != nil {
		return err
	}
	gs := e.repo.GetGlobalSettings(ctx)
	if _, err = e.scanEvents(ctx, plat, uc, true, forceReparse, gs.PricingMode); err != nil {
		return err
	}
	if e.host != nil {
		e.host.BroadcastUsageUpdated(plat)
	}
	return nil
}

func (e *Engine) OnQuotaUpdated(ctx context.Context, platformID string, acc spi.StoredAccount, prevQuota json.RawMessage, prevAnchorMs int64) {
	_, uc, err := e.resolvePlugin(platformID)
	if err != nil {
		return
	}
	uc.OnQuotaUpdated(ctx, acc, prevQuota, prevAnchorMs)
}

func mapKeysSorted(m map[string]struct{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
