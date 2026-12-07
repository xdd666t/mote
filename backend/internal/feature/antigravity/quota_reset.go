package antigravity

import (
	"strings"

	"mote/backend/internal/ai/hostenv"
)

type effectiveAGBucket struct {
	Bucket     QuotaBucket
	Percentage int
	Period     string
	Group      string
}

func normalizeAGGroupKey(b QuotaBucket) string {
	g := strings.ToLower(strings.TrimSpace(b.Group))
	if g != "" {
		return g
	}
	k := strings.ToLower(strings.TrimSpace(b.Key))
	if idx := strings.IndexByte(k, ':'); idx > 0 {
		return k[:idx]
	}
	return k
}

func bucketBasePercentage(b QuotaBucket, authoritative bool) int {
	if authoritative {
		pct, _ := remoteBucketAnchor(b)
		return pct
	}
	return hostenv.ClampQuotaInt(b.Percentage)
}

func isBucketLocallyExpired(b QuotaBucket, nowMs int64, authoritative bool) bool {
	if b.ResetAt <= 0 || nowMs < b.ResetAt {
		return false
	}
	if !authoritative && b.Live != nil && b.Live.AnchorFromReset {
		return false
	}
	return true
}

// computeEffectiveAntigravityBuckets 执行周配额联动门控（#3387/#3388/#3448）：
// 1. isForbidden 账号绝不在本地把过期桶恢复为 100%；
// 2. 同模型组存在未过期且已耗尽（<=0%）的 weekly 桶时，阻止同组 5h 桶在本地回弹为 100%；
// 3. 同模型组已耗尽的 weekly 桶到达 ResetAt 本地恢复后，同步解除无 ResetAt 的被阻断 5h 桶。
func computeEffectiveAntigravityBuckets(q *Quota, nowMs int64, authoritative bool) []effectiveAGBucket {
	if q == nil || len(q.Buckets) == 0 {
		return nil
	}
	weeklyActiveExhausted := make(map[string]bool)
	weeklyExpiredRestored := make(map[string]bool)

	for _, b := range q.Buckets {
		if normalizeBucketPeriod(b) != "weekly" {
			continue
		}
		grp := normalizeAGGroupKey(b)
		pct := bucketBasePercentage(b, authoritative)
		exhausted := pct <= 0 || b.Exhausted
		if !exhausted {
			continue
		}
		if !q.IsForbidden && isBucketLocallyExpired(b, nowMs, authoritative) {
			weeklyExpiredRestored[grp] = true
		} else {
			weeklyActiveExhausted[grp] = true
		}
	}

	out := make([]effectiveAGBucket, 0, len(q.Buckets))
	for _, b := range q.Buckets {
		grp := normalizeAGGroupKey(b)
		period := normalizeBucketPeriod(b)
		pct := bucketBasePercentage(b, authoritative)

		if !q.IsForbidden {
			if period == "weekly" {
				if isBucketLocallyExpired(b, nowMs, authoritative) {
					pct = 100
				}
			} else {
				if weeklyActiveExhausted[grp] {
					// 周配额未重置且已耗尽时，阻止 5h 桶本地恢复为 100%
					if pct > 0 && isBucketLocallyExpired(b, nowMs, authoritative) {
						pct = 0
					}
				} else if isBucketLocallyExpired(b, nowMs, authoritative) {
					pct = 100
				} else if pct <= 0 && b.ResetAt <= 0 && weeklyExpiredRestored[grp] {
					// 周配额已过期恢复，解除因周耗尽被隐藏 resetAt 的 5h 阻断态
					pct = 100
				}
			}
		}

		out = append(out, effectiveAGBucket{
			Bucket:     b,
			Percentage: hostenv.ClampQuotaInt(pct),
			Period:     period,
			Group:      grp,
		})
	}
	return out
}

func isGroupWeeklyActiveExhausted(q *Quota, group string, nowMs int64) bool {
	if q == nil {
		return false
	}
	target := strings.ToLower(strings.TrimSpace(group))
	for _, b := range q.Buckets {
		if normalizeBucketPeriod(b) != "weekly" || normalizeAGGroupKey(b) != target {
			continue
		}
		pct, _ := remoteBucketAnchor(b)
		if pct <= 0 || b.Exhausted {
			if q.IsForbidden || b.ResetAt <= 0 || nowMs < b.ResetAt {
				return true
			}
		}
	}
	return false
}
