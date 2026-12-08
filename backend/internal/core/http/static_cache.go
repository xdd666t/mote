package netutil

import (
	nethttp "net/http"
	"path"
	"strings"
)

const (
	noStoreCacheControl   = "no-store, no-cache, must-revalidate"
	immutableCacheControl = "public, max-age=31536000, immutable"
)

// isHashedFrontendAssetPath 判断路径是否为 Vite 构建产物中的带内容哈希静态资源（/assets/*）。
func isHashedFrontendAssetPath(urlPath string) bool {
	clean := path.Clean("/" + urlPath)
	return strings.HasPrefix(clean, "/assets/") && path.Ext(clean) != ""
}

type staticCacheResponseWriter struct {
	nethttp.ResponseWriter
	immutableOnOK bool
	wroteHeader   bool
}

func (w *staticCacheResponseWriter) Unwrap() nethttp.ResponseWriter {
	return w.ResponseWriter
}

func (w *staticCacheResponseWriter) WriteHeader(code int) {
	if w.wroteHeader {
		return
	}
	w.wroteHeader = true
	h := w.Header()
	if w.immutableOnOK && (code == nethttp.StatusOK || code == nethttp.StatusPartialContent) {
		h.Set("Cache-Control", immutableCacheControl)
		h.Del("Pragma")
		h.Del("Expires")
	} else {
		h.Set("Cache-Control", noStoreCacheControl)
		h.Set("Pragma", "no-cache")
		h.Set("Expires", "0")
		h.Del("Last-Modified")
		h.Del("ETag")
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *staticCacheResponseWriter) Write(p []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(nethttp.StatusOK)
	}
	return w.ResponseWriter.Write(p)
}

// WrapStaticFrontendCacheControl 为桌面前端静态资源处理器注入严格缓存策略：
//   - 入口 HTML 及非 /assets/* 路径禁用缓存并剥离条件请求头，彻底阻断 WebView2 跨版本启发式缓存陈旧 index.html；
//   - /assets/* 内容哈希资源仅在 200/206 时启用不可变长缓存，404/异常响应强制 no-store 避免缓存坏状态。
func WrapStaticFrontendCacheControl(next nethttp.Handler) nethttp.Handler {
	if next == nil {
		return nethttp.NotFoundHandler()
	}
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		hashed := isHashedFrontendAssetPath(r.URL.Path)
		req := r
		if !hashed && (r.Header.Get("If-Modified-Since") != "" ||
			r.Header.Get("If-None-Match") != "" ||
			r.Header.Get("If-Unmodified-Since") != "" ||
			r.Header.Get("If-Match") != "") {
			req = r.Clone(r.Context())
			req.Header.Del("If-Modified-Since")
			req.Header.Del("If-None-Match")
			req.Header.Del("If-Unmodified-Since")
			req.Header.Del("If-Match")
		}
		cw := &staticCacheResponseWriter{
			ResponseWriter: w,
			immutableOnOK:  hashed,
		}
		next.ServeHTTP(cw, req)
	})
}
