package providers

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"mote/backend/internal/feature/aihub/hostenv"
	"mote/backend/internal/feature/aihub/model"
)

func FirstString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func AnyFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	}
	return 0, false
}

func ClampFloat(v, minV, maxV float64) float64 {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}

func ClampQuotaInt(v int) int {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

func MinInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func MaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func MaxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

func FileExistsRegular(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func DecodeJWTPayload(tok string) map[string]any {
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

func JWTExpUnix(tok string) int64 {
	claims := DecodeJWTPayload(tok)
	if claims == nil {
		return 0
	}
	if f, ok := AnyFloat(claims["exp"]); ok && f > 0 {
		return int64(f)
	}
	return 0
}

func JSONInt64Field(m map[string]any, keys ...string) (int64, bool) {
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

func ParseJSONBool(m map[string]any, snake, camel string, fallback bool) bool {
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

func ParseTimestampMs(v any) int64 {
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
		if n, err := strconv.ParseInt(s, 10, 64); err == nil && n > 0 {
			if n > 10_000_000_000 {
				return n
			}
			return n * 1000
		}
	}
	return 0
}

func ParseISO8601ToMillis(raw string) int64 {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05Z"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UnixMilli()
		}
	}
	return 0
}

func UnsealJSONMap(env *hostenv.Env, sealed string) map[string]any {
	if env == nil {
		return nil
	}
	raw := strings.TrimSpace(env.OpenSecret(sealed))
	if raw == "" {
		return nil
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil
	}
	return out
}

func SealJSONMap(env *hostenv.Env, m map[string]any) string {
	if env == nil || len(m) == 0 {
		return ""
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return ""
	}
	sealed, err := env.SealSecret(string(raw))
	if err != nil {
		return ""
	}
	return sealed
}

func IsAccountStatusBanned(status, reason string) bool {
	s := strings.ToLower(strings.TrimSpace(status))
	r := strings.ToLower(strings.TrimSpace(reason))
	for _, kw := range []string{"banned", "suspended", "disabled", "restricted", "terminated"} {
		if strings.Contains(s, kw) || strings.Contains(r, kw) {
			return true
		}
	}
	return false
}

func CryptoRandIntn(n int) int {
	if n <= 1 {
		return 0
	}
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return 0
	}
	return int(v.Int64())
}

func ParseRetryAfterSeconds(h http.Header) int {
	if h == nil {
		return 0
	}
	v := strings.TrimSpace(h.Get("Retry-After"))
	if v == "" {
		return 0
	}
	if sec, err := strconv.Atoi(v); err == nil && sec > 0 {
		return sec
	}
	if t, err := http.ParseTime(v); err == nil {
		if diff := int(time.Until(t).Seconds()); diff > 0 {
			return diff
		}
	}
	return 0
}

func PlatformDescriptorByID(id string) model.PlatformDescriptor {
	for _, d := range model.KnownPlatformDescriptors() {
		if d.ID == id {
			return d
		}
	}
	return model.PlatformDescriptor{ID: id}
}

func CanonicalizePathForOverlap(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	abs, err := filepath.Abs(trimmed)
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}
	cleaned := filepath.Clean(abs)
	if runtime.GOOS == "windows" {
		cleaned = strings.ToLower(cleaned)
	}
	return cleaned, nil
}

func PathsOverlap(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if a == b {
		return true
	}
	sep := string(filepath.Separator)
	return strings.HasPrefix(a, b+sep) || strings.HasPrefix(b, a+sep)
}

func PostJSONSimple(ctx context.Context, client *http.Client, endpoint string, body []byte) (map[string]any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	_ = resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func ExtractNestedString(root map[string]any, paths ...[]string) string {
	if root == nil {
		return ""
	}
	for _, p := range paths {
		var cur any = root
		for _, seg := range p {
			m, ok := cur.(map[string]any)
			if !ok || m == nil {
				cur = nil
				break
			}
			cur = m[seg]
		}
		switch v := cur.(type) {
		case string:
			if strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v)
			}
		case float64:
			return fmt.Sprintf("%.0f", v)
		}
	}
	return ""
}

func ExtractNestedTimestampMs(root map[string]any, paths ...[]string) int64 {
	if root == nil {
		return 0
	}
	for _, p := range paths {
		var cur any = root
		for _, seg := range p {
			m, ok := cur.(map[string]any)
			if !ok || m == nil {
				cur = nil
				break
			}
			cur = m[seg]
		}
		if ms := ParseTimestampMs(cur); ms > 0 {
			return ms
		}
	}
	return 0
}

func ParseClockMinute(hhmm string, fallback int) int {
	var h, m int
	if _, err := fmt.Sscanf(strings.TrimSpace(hhmm), "%d:%d", &h, &m); err != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return fallback
	}
	return h*60 + m
}

func PKCS7Pad(data []byte, blockSize int) []byte {
	pad := blockSize - (len(data) % blockSize)
	out := make([]byte, len(data)+pad)
	copy(out, data)
	for i := len(data); i < len(out); i++ {
		out[i] = byte(pad)
	}
	return out
}

func PKCS7Unpad(data []byte, blockSize int) ([]byte, bool) {
	if len(data) == 0 || len(data)%blockSize != 0 {
		return nil, false
	}
	pad := int(data[len(data)-1])
	if pad <= 0 || pad > blockSize || pad > len(data) {
		return nil, false
	}
	for i := len(data) - pad; i < len(data); i++ {
		if int(data[i]) != pad {
			return nil, false
		}
	}
	return data[:len(data)-pad], true
}

func DeepCloneJSONMap(in map[string]any) map[string]any {
	if in == nil {
		return nil
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return nil
	}
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return out
}

func BuildIsolatedDesktopBaseEnv(profileDir string) []string {
	env := []string{
		"HOME=" + profileDir,
		"USERPROFILE=" + profileDir,
	}
	switch runtime.GOOS {
	case "windows":
		env = append(env,
			"APPDATA="+filepath.Join(profileDir, "appdata"),
			"LOCALAPPDATA="+filepath.Join(profileDir, "localappdata"),
		)
	case "linux":
		env = append(env,
			"XDG_CONFIG_HOME="+filepath.Join(profileDir, ".config"),
			"XDG_DATA_HOME="+filepath.Join(profileDir, ".local", "share"),
		)
	}
	return env
}

func CopyDirIfMissing(src, dst string) error {
	if _, err := os.Stat(dst); err == nil {
		return nil
	}
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		rel, rErr := filepath.Rel(src, path)
		if rErr != nil {
			return nil
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		return CopyFileSimple(path, target)
	})
}

func CopyFileSimple(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}
