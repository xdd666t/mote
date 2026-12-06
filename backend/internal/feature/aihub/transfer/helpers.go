package transfer

import (
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const qoderSentinelExpiresAtMs = int64(253402214400000)

func firstString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func makeIDSet(ids []string) map[string]struct{} {
	set := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if s := strings.TrimSpace(id); s != "" {
			set[s] = struct{}{}
		}
	}
	return set
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

func decodeJWTPayload(tok string) map[string]any {
	parts := strings.Split(strings.TrimSpace(tok), ".")
	if len(parts) < 2 {
		return nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		raw, err = base64.URLEncoding.DecodeString(parts[1])
		if err != nil {
			return nil
		}
	}
	var claims map[string]any
	if json.Unmarshal(raw, &claims) != nil {
		return nil
	}
	return claims
}

func extractRefreshTokenFromMap(m map[string]any) string {
	if rt := firstString(m, "refresh_token", "refreshToken"); rt != "" {
		return rt
	}
	if tok, ok := m["token"].(map[string]any); ok {
		return firstString(tok, "refresh_token", "refreshToken")
	}
	return ""
}

func validAGProjectID(pid string) string {
	t := strings.TrimSpace(pid)
	if t == "" || t == "aicode-consumers" {
		return ""
	}
	return t
}

func computeKiroClientIDHash(startURL string) string {
	sum := sha1.Sum([]byte(strings.TrimSpace(startURL)))
	return hex.EncodeToString(sum[:])
}

func normalizeCursorAccessToken(raw string) (string, string) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", ""
	}
	if strings.Contains(s, "WorkosCursorSessionToken=") {
		for _, part := range strings.Split(s, ";") {
			p := strings.TrimSpace(part)
			if strings.HasPrefix(p, "WorkosCursorSessionToken=") {
				s = strings.TrimPrefix(p, "WorkosCursorSessionToken=")
				break
			}
		}
	}
	if dec, err := url.QueryUnescape(s); err == nil && strings.Contains(dec, "::") {
		s = dec
	}
	if idx := strings.Index(s, "::"); idx > 0 {
		return strings.TrimSpace(s[idx+2:]), strings.TrimSpace(s[:idx])
	}
	return s, ""
}

func extractCursorAuthIDFromJWT(token string) string {
	claims := decodeJWTPayload(token)
	if claims == nil {
		return ""
	}
	return firstString(claims, "sub")
}

func extractWBTokenParts(raw string) (uid, token string) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", ""
	}
	if prefix, suffix, ok := strings.Cut(trimmed, "+"); ok {
		suffix = strings.TrimSpace(suffix)
		if suffix != "" {
			return strings.TrimSpace(prefix), suffix
		}
	}
	if claims := decodeJWTPayload(trimmed); claims != nil {
		if sub, _ := claims["sub"].(string); strings.TrimSpace(sub) != "" {
			return strings.TrimSpace(sub), trimmed
		}
	}
	return "", trimmed
}

func parseWBTokenExpiryMs(data map[string]any) int64 {
	if v, ok := jsonInt64Field(data, "expiresAt", "expires_at"); ok && v > 0 {
		if v < 100_000_000_000 {
			return v * 1000
		}
		return v
	}
	if sec, ok := jsonInt64Field(data, "expiresIn", "expires_in"); ok && sec > 0 {
		return time.Now().Add(time.Duration(sec) * time.Second).UnixMilli()
	}
	return 0
}

func jsonInt64Field(m map[string]any, keys ...string) (int64, bool) {
	if m == nil {
		return 0, false
	}
	for _, k := range keys {
		raw, exists := m[k]
		if !exists || raw == nil {
			continue
		}
		switch v := raw.(type) {
		case float64:
			return int64(v), true
		case int64:
			return v, true
		case int:
			return int64(v), true
		case string:
			var n int64
			if _, err := fmt.Sscanf(strings.TrimSpace(v), "%d", &n); err == nil {
				return n, true
			}
		}
	}
	return 0, false
}

func parseJSONBool(m map[string]any, snake, camel string, fallback bool) bool {
	for _, k := range []string{snake, camel} {
		raw, exists := m[k]
		if !exists || raw == nil {
			continue
		}
		switch v := raw.(type) {
		case bool:
			return v
		case float64:
			return v != 0
		case int:
			return v != 0
		case string:
			low := strings.ToLower(strings.TrimSpace(v))
			if low == "true" || low == "1" {
				return true
			}
			if low == "false" || low == "0" {
				return false
			}
		}
	}
	return fallback
}

func parseTraeTimestampMs(v any) int64 {
	switch x := v.(type) {
	case float64:
		n := int64(x)
		if n <= 0 {
			return 0
		}
		if n > 10_000_000_000 {
			return n
		}
		return n * 1000
	case int64:
		if x <= 0 {
			return 0
		}
		if x > 10_000_000_000 {
			return x
		}
		return x * 1000
	case string:
		s := strings.TrimSpace(x)
		if s == "" {
			return 0
		}
		for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05Z"} {
			if t, err := time.Parse(layout, s); err == nil {
				return t.UnixMilli()
			}
		}
		var n int64
		if _, err := fmt.Sscanf(s, "%d", &n); err == nil && n > 0 {
			if n > 10_000_000_000 {
				return n
			}
			return n * 1000
		}
	}
	return 0
}

func parseQoderMillis(v any) int64 {
	ms := parseTraeTimestampMs(v)
	if ms >= qoderSentinelExpiresAtMs {
		return 0
	}
	return ms
}
