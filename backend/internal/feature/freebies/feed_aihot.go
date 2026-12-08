package freebies

import (
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	cnyValueRe     = regexp.MustCompile(`[≈~]?\s*[¥￥]\s*([0-9]+(?:\.[0-9]+)?)`)
	deadlineDateRe = regexp.MustCompile(`(\d{4}-\d{2}-\d{2})(?:\s+(\d{2}:\d{2}))?`)
)

// FeedSyncResult 描述一次情报源刷新结果。
type FeedSyncResult struct {
	FeedID        string `json:"feedId"`
	FeedName      string `json:"feedName"`
	Status        string `json:"status"` // "updated" | "not_modified" | "skipped_cooldown" | "error"
	Total         int    `json:"total"`
	Added         int    `json:"added"`
	Changed       int    `json:"changed"`
	Removed       int    `json:"removed"`
	SourceUpdated string `json:"sourceUpdated,omitempty"`
	Message       string `json:"message"`
}

func offerStableID(feedID, title, claimURL string) string {
	key := strings.ToLower(strings.TrimSpace(feedID)) + "|" + strings.ToLower(strings.TrimSpace(title))
	if strings.TrimSpace(claimURL) != "" {
		key = strings.ToLower(strings.TrimSpace(feedID)) + "|" + strings.ToLower(strings.TrimSpace(title)) + "|" + strings.TrimSpace(claimURL)
	}
	sum := sha256.Sum256([]byte(key))
	return "off_" + hex.EncodeToString(sum[:8])
}

func offerFingerprint(it OfferItem) string {
	raw := strings.Join([]string{
		it.Category, it.Title, it.Provider, it.ValueText, it.HowToClaim,
		it.UsableModels, strings.Join(it.Thresholds, ","), it.ValidityText,
		it.DeadlineText, it.ClaimURL,
	}, "|")
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:12])
}

func parseCNYValue(valueText string) float64 {
	m := cnyValueRe.FindStringSubmatch(valueText)
	if len(m) < 2 {
		return 0
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil || v < 0 {
		return 0
	}
	return v
}

func parseDeadlineMs(deadlineText string) int64 {
	m := deadlineDateRe.FindStringSubmatch(deadlineText)
	if len(m) < 2 {
		return 0
	}
	hhmm := "23:59"
	if len(m) >= 3 && m[2] != "" {
		hhmm = m[2]
	}
	t, err := time.ParseInLocation("2006-01-02 15:04", m[1]+" "+hhmm, beijingLocation())
	if err != nil {
		return 0
	}
	return t.UnixMilli()
}

func splitThresholds(raw string) []string {
	clean := strings.TrimSpace(raw)
	if clean == "" {
		return []string{}
	}
	repl := strings.NewReplacer("、", ",", "，", ",", ";", ",", "；", ",")
	parts := strings.Split(repl.Replace(clean), ",")
	out := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, p := range parts {
		t := strings.TrimSpace(p)
		if t == "" {
			continue
		}
		if _, dup := seen[t]; dup {
			continue
		}
		seen[t] = struct{}{}
		out = append(out, t)
	}
	return out
}

func mapSectionToCategory(heading string) string {
	h := strings.TrimSpace(heading)
	switch {
	case strings.Contains(h, "每天") || strings.Contains(strings.ToLower(h), "daily"):
		return OfferCatDaily
	case strings.Contains(h, "每周") || strings.Contains(strings.ToLower(h), "weekly"):
		return OfferCatWeekly
	case strings.Contains(h, "每月") || strings.Contains(strings.ToLower(h), "monthly"):
		return OfferCatMonthly
	default:
		return OfferCatOther
	}
}

// ParseAihotMarkdown 解析 https://aihot.news/free-tokens.md 格式的羊毛情报 Markdown 文档。
func ParseAihotMarkdown(feedID, md string) (sourceUpdated string, items []OfferItem) {
	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	currentCat := OfferCatOther
	inAnswerHint := false
	var cur *OfferItem

	flush := func() {
		if cur == nil || strings.TrimSpace(cur.Title) == "" {
			cur = nil
			return
		}
		if cur.Thresholds == nil {
			cur.Thresholds = []string{}
		}
		cur.CNYValue = parseCNYValue(cur.ValueText)
		if cur.DeadlineText != "" {
			cur.DeadlineAt = parseDeadlineMs(cur.DeadlineText)
		}
		cur.ID = offerStableID(feedID, cur.Title, cur.ClaimURL)
		cur.Fingerprint = offerFingerprint(*cur)
		items = append(items, *cur)
		cur = nil
	}

	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "- 更新：") && cur == nil {
			sourceUpdated = strings.TrimSpace(strings.TrimPrefix(line, "- 更新："))
			continue
		}
		if strings.HasPrefix(line, "## ") {
			flush()
			sec := strings.TrimSpace(strings.TrimPrefix(line, "## "))
			if strings.Contains(sec, "回答提示") {
				inAnswerHint = true
				continue
			}
			inAnswerHint = false
			currentCat = mapSectionToCategory(sec)
			continue
		}
		if inAnswerHint {
			continue
		}
		if strings.HasPrefix(line, "### ") {
			flush()
			title := strings.TrimSpace(strings.TrimPrefix(line, "### "))
			cur = &OfferItem{
				FeedID:     feedID,
				Category:   currentCat,
				Title:      title,
				Thresholds: []string{},
			}
			continue
		}
		if cur != nil && strings.HasPrefix(line, "- ") {
			body := strings.TrimPrefix(line, "- ")
			idx := strings.Index(body, "：")
			sepLen := len("：")
			if idx < 0 {
				idx = strings.Index(body, ":")
				sepLen = 1
			}
			if idx > 0 {
				k := strings.TrimSpace(body[:idx])
				v := strings.TrimSpace(body[idx+sepLen:])
				switch k {
				case "提供方", "Provider":
					cur.Provider = v
				case "能领多少", "额度", "Value":
					cur.ValueText = v
				case "怎么领", "领取方式", "How":
					cur.HowToClaim = v
				case "能用在", "适用模型", "Models":
					cur.UsableModels = v
				case "门槛", "要求", "Thresholds":
					cur.Thresholds = splitThresholds(v)
				case "有效期", "Validity":
					cur.ValidityText = v
				case "截止", "截止时间", "Deadline":
					cur.DeadlineText = v
				case "核实", "Verified":
					cur.VerifiedAtText = v
				case "去领", "链接", "URL":
					cur.ClaimURL = v
				}
			}
		}
	}
	flush()
	return sourceUpdated, items
}

// ParseCustomJSONFeed 解析自定义 JSON 羊毛订阅源（支持数组或 { updatedAt, items } 包装）。
func ParseCustomJSONFeed(feedID string, raw []byte) (string, []OfferItem, error) {
	type rawEntry struct {
		Category     string   `json:"category"`
		Title        string   `json:"title"`
		Provider     string   `json:"provider"`
		ValueText    string   `json:"valueText"`
		CNYValue     float64  `json:"cnyValue"`
		HowToClaim   string   `json:"howToClaim"`
		UsableModels string   `json:"usableModels"`
		Thresholds   []string `json:"thresholds"`
		ValidityText string   `json:"validityText"`
		DeadlineText string   `json:"deadlineText"`
		ClaimURL     string   `json:"claimUrl"`
	}
	var sourceUpdated string
	var list []rawEntry
	var wrapped struct {
		UpdatedAt string     `json:"updatedAt"`
		Items     []rawEntry `json:"items"`
	}
	if err := json.Unmarshal(raw, &wrapped); err == nil && len(wrapped.Items) > 0 {
		sourceUpdated = wrapped.UpdatedAt
		list = wrapped.Items
	} else if err2 := json.Unmarshal(raw, &list); err2 != nil {
		return "", nil, fmt.Errorf("JSON 订阅源格式无效: %w", err2)
	}
	out := make([]OfferItem, 0, len(list))
	for _, e := range list {
		if strings.TrimSpace(e.Title) == "" {
			continue
		}
		it := OfferItem{
			FeedID:       feedID,
			Category:     normalizeCategory(e.Category),
			Title:        strings.TrimSpace(e.Title),
			Provider:     strings.TrimSpace(e.Provider),
			ValueText:    strings.TrimSpace(e.ValueText),
			CNYValue:     e.CNYValue,
			HowToClaim:   strings.TrimSpace(e.HowToClaim),
			UsableModels: strings.TrimSpace(e.UsableModels),
			Thresholds:   e.Thresholds,
			ValidityText: strings.TrimSpace(e.ValidityText),
			DeadlineText: strings.TrimSpace(e.DeadlineText),
			ClaimURL:     strings.TrimSpace(e.ClaimURL),
		}
		if it.Thresholds == nil {
			it.Thresholds = []string{}
		}
		if it.CNYValue == 0 {
			it.CNYValue = parseCNYValue(it.ValueText)
		}
		if it.DeadlineText != "" {
			it.DeadlineAt = parseDeadlineMs(it.DeadlineText)
		}
		it.ID = offerStableID(feedID, it.Title, it.ClaimURL)
		it.Fingerprint = offerFingerprint(it)
		out = append(out, it)
	}
	return sourceUpdated, out, nil
}

func (rt *Runtime) syncSingleFeed(ctx context.Context, feed FeedSource, force bool) FeedSyncResult {
	res := FeedSyncResult{FeedID: feed.ID, FeedName: feed.Name}
	if !feed.Enabled {
		res.Status = "skipped_cooldown"
		res.Message = "订阅源已停用"
		return res
	}
	parsedURL, err := url.Parse(strings.TrimSpace(feed.URL))
	if err != nil || (parsedURL.Scheme != "https" && parsedURL.Scheme != "http") || parsedURL.Host == "" {
		res.Status = "error"
		res.Message = "订阅地址无效"
		return res
	}

	nowMs := time.Now().UnixMilli()
	cooldownMs := int64(maxInt(feed.CooldownMin, 30)) * 60 * 1000
	if !force && feed.LastFetchedAt > 0 && nowMs-feed.LastFetchedAt < cooldownMs && feed.ItemCount > 0 {
		res.Status = "skipped_cooldown"
		res.Total = feed.ItemCount
		res.Message = fmt.Sprintf("处于 %d 分钟防刷冷却内，已复用本地缓存", maxInt(feed.CooldownMin, 30))
		return res
	}

	reqCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, feed.URL, nil)
	if err != nil {
		res.Status = "error"
		res.Message = err.Error()
		return res
	}
	// 严格遵守 AIHOT 压缩规范与条件缓存头（gzip + If-None-Match）
	req.Header.Set("Accept-Encoding", "gzip")
	req.Header.Set("User-Agent", "Mote-FreebiesRadar/1.0")
	if feed.ETag != "" {
		req.Header.Set("If-None-Match", feed.ETag)
	}
	if feed.LastModified != "" {
		req.Header.Set("If-Modified-Since", feed.LastModified)
	}

	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			res.Status = "cancelled"
			res.Message = "已终止"
			return res
		}
		feed.LastError = err.Error()
		_, _ = rt.repo.upsertFeed(ctx, feed)
		res.Status = "error"
		res.Message = "拉取失败: " + err.Error()
		return res
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotModified {
		feed.LastFetchedAt = nowMs
		feed.LastError = ""
		_, _ = rt.repo.upsertFeed(ctx, feed)
		res.Status = "not_modified"
		res.Total = feed.ItemCount
		res.SourceUpdated = feed.SourceUpdated
		res.Message = "远端内容无变更（ETag 304 命中）"
		return res
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := fmt.Sprintf("HTTP %d", resp.StatusCode)
		if resp.StatusCode == http.StatusTooManyRequests {
			msg = "触发源站限流 (HTTP 429)，请稍后再试"
		}
		feed.LastError = msg
		_, _ = rt.repo.upsertFeed(ctx, feed)
		res.Status = "error"
		res.Message = msg
		return res
	}

	var reader io.Reader = resp.Body
	if strings.EqualFold(resp.Header.Get("Content-Encoding"), "gzip") {
		gz, gErr := gzip.NewReader(resp.Body)
		if gErr != nil {
			res.Status = "error"
			res.Message = "解压 gzip 响应失败: " + gErr.Error()
			return res
		}
		defer gz.Close()
		reader = gz
	}
	rawBytes, err := io.ReadAll(io.LimitReader(reader, 4*1024*1024))
	if err != nil {
		res.Status = "error"
		res.Message = "读取响应失败: " + err.Error()
		return res
	}

	var sourceUpdated string
	var items []OfferItem
	if feed.Kind == "custom_json" || strings.HasPrefix(strings.TrimSpace(string(rawBytes)), "{") || strings.HasPrefix(strings.TrimSpace(string(rawBytes)), "[") {
		sourceUpdated, items, err = ParseCustomJSONFeed(feed.ID, rawBytes)
		if err != nil {
			feed.LastError = err.Error()
			_, _ = rt.repo.upsertFeed(ctx, feed)
			res.Status = "error"
			res.Message = err.Error()
			return res
		}
	} else {
		sourceUpdated, items = ParseAihotMarkdown(feed.ID, string(rawBytes))
	}

	added, changed, removed, err := rt.repo.replaceFeedOffers(ctx, feed.ID, items)
	if err != nil {
		res.Status = "error"
		res.Message = "保存情报快照失败: " + err.Error()
		return res
	}

	feed.LastFetchedAt = nowMs
	feed.LastError = ""
	if et := strings.TrimSpace(resp.Header.Get("ETag")); et != "" {
		feed.ETag = et
	}
	if lm := strings.TrimSpace(resp.Header.Get("Last-Modified")); lm != "" {
		feed.LastModified = lm
	}
	if sourceUpdated != "" {
		feed.SourceUpdated = sourceUpdated
	}
	_, _ = rt.repo.upsertFeed(ctx, feed)

	res.Status = "updated"
	res.Total = len(items)
	res.Added = added
	res.Changed = changed
	res.Removed = removed
	res.SourceUpdated = feed.SourceUpdated
	res.Message = fmt.Sprintf("同步成功：共 %d 项（新增 %d · 变动 %d · 下架 %d）", len(items), added, changed, removed)
	return res
}
