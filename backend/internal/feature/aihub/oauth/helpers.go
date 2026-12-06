package oauth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// SpawnLoopbackServer 在本机 127.0.0.1 绑定 OAuth 回调端口并返回实际端口。
func SpawnLoopbackServer(
	ctx context.Context,
	preferredPorts []int,
	callbackPath string,
	onCallback func(q url.Values) (ok bool, msg string),
) (int, error) {
	var ln net.Listener
	var err error
	for _, port := range preferredPorts {
		addr := fmt.Sprintf("127.0.0.1:%d", port)
		ln, err = net.Listen("tcp", addr)
		if err == nil {
			break
		}
	}
	if ln == nil {
		ln, err = net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return 0, fmt.Errorf("启动本机 OAuth 回调监听失败: %w", err)
		}
	}
	actualPort := ln.Addr().(*net.TCPAddr).Port
	mux := http.NewServeMux()
	var once sync.Once
	srv := &http.Server{Handler: mux}
	mux.HandleFunc(callbackPath, func(w http.ResponseWriter, req *http.Request) {
		ok, msg := onCallback(req.URL.Query())
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if ok {
			_, _ = w.Write([]byte("<!doctype html><html><body style='font-family:system-ui;padding:32px;text-align:center'><h2>授权成功</h2><p>" + msg + "</p><p>您可以关闭此标签页并返回 Mote。</p></body></html>"))
		} else {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte("<!doctype html><html><body style='font-family:system-ui;padding:32px;text-align:center'><h2>授权未完成</h2><p>" + msg + "</p></body></html>"))
		}
		once.Do(func() {
			go func() {
				time.Sleep(800 * time.Millisecond)
				_ = srv.Shutdown(context.Background())
			}()
		})
	})
	go func() {
		<-ctx.Done()
		_ = srv.Shutdown(context.Background())
	}()
	go func() {
		_ = srv.Serve(ln)
	}()
	return actualPort, nil
}

// SpawnLoopbackListener 在调用方已绑定的 net.Listener 上托管 OAuth 回调服务并在完成后优雅关闭。
func SpawnLoopbackListener(
	wg *sync.WaitGroup,
	ctx context.Context,
	listener net.Listener,
	callbackPath string,
	handler func(reqURL *url.URL) (string, error),
) {
	mux := http.NewServeMux()
	var once sync.Once
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	mux.HandleFunc(callbackPath, func(w http.ResponseWriter, req *http.Request) {
		label, err := handler(req.URL)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = fmt.Fprintf(w, "<!doctype html><html><meta charset='utf-8'><body style='font-family:system-ui;padding:40px;text-align:center'><h2>授权未完成</h2><p>%s</p></body></html>", err.Error())
		} else {
			_, _ = fmt.Fprintf(w, "<!doctype html><html><meta charset='utf-8'><body style='font-family:system-ui;padding:40px;text-align:center'><h2>授权成功</h2><p>已导入账号 %s，可关闭此标签页返回 Mote。</p></body></html>", label)
		}
		once.Do(func() {
			go func() {
				time.Sleep(300 * time.Millisecond)
				_ = srv.Close()
			}()
		})
	})

	if wg != nil {
		wg.Add(1)
	}
	go func() {
		if wg != nil {
			defer wg.Done()
		}
		go func() {
			select {
			case <-ctx.Done():
				_ = srv.Close()
			case <-time.After(5 * time.Minute):
				_ = srv.Close()
			}
		}()
		_ = srv.Serve(listener)
	}()
}

func DecodeJWTPayload(jwt string) map[string]any {
	parts := strings.Split(strings.TrimSpace(jwt), ".")
	if len(parts) < 2 {
		return nil
	}
	seg := parts[1]
	switch len(seg) % 4 {
	case 2:
		seg += "=="
	case 3:
		seg += "="
	}
	raw, err := base64.URLEncoding.DecodeString(seg)
	if err != nil {
		return nil
	}
	var out map[string]any
	if json.Unmarshal(raw, &out) != nil {
		return nil
	}
	return out
}

func RandomBase64URL(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func PKCEChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func FirstString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func ExtractJSONErrorCode(body []byte) string {
	var doc map[string]any
	if json.Unmarshal(body, &doc) != nil {
		return ""
	}
	if errObj, ok := doc["error"].(map[string]any); ok {
		if code := FirstString(errObj, "code", "type", "status", "message"); code != "" {
			return code
		}
	}
	return FirstString(doc, "error", "error_code", "code")
}

func ParseIntervalSeconds(v any, fallback int) int {
	switch val := v.(type) {
	case float64:
		if val >= 1 {
			return int(val)
		}
	case string:
		var n int
		if _, err := fmt.Sscanf(strings.TrimSpace(val), "%d", &n); err == nil && n >= 1 {
			return n
		}
	}
	return fallback
}

func ParseISO8601Ms(raw string) int64 {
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
