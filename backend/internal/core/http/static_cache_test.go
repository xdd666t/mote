package netutil

import (
	nethttp "net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
	"time"
)

func TestWrapStaticFrontendCacheControl(t *testing.T) {
	modTime := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	fsys := fstest.MapFS{
		"index.html": {
			Data:    []byte("<html><body>v1</body></html>"),
			ModTime: modTime,
		},
		"assets/CodexPage-ABCD1234.js": {
			Data:    []byte("export const x = 1;"),
			ModTime: modTime,
		},
	}
	handler := WrapStaticFrontendCacheControl(nethttp.FileServerFS(fsys))

	t.Run("index html disables cache and ignores If-Modified-Since", func(t *testing.T) {
		req := httptest.NewRequest(nethttp.MethodGet, "/", nil)
		req.Header.Set("If-Modified-Since", modTime.Format(nethttp.TimeFormat))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != nethttp.StatusOK {
			t.Fatalf("expected 200 OK even with If-Modified-Since, got %d", rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != noStoreCacheControl {
			t.Fatalf("expected Cache-Control %q, got %q", noStoreCacheControl, got)
		}
		if got := rec.Header().Get("Last-Modified"); got != "" {
			t.Fatalf("expected Last-Modified stripped on index.html, got %q", got)
		}
		if body := rec.Body.String(); body != "<html><body>v1</body></html>" {
			t.Fatalf("unexpected body %q", body)
		}
	})

	t.Run("hashed asset gets immutable cache on 200", func(t *testing.T) {
		req := httptest.NewRequest(nethttp.MethodGet, "/assets/CodexPage-ABCD1234.js", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != nethttp.StatusOK {
			t.Fatalf("expected 200 OK, got %d", rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != immutableCacheControl {
			t.Fatalf("expected Cache-Control %q, got %q", immutableCacheControl, got)
		}
	})

	t.Run("missing hashed asset gets no-store on 404", func(t *testing.T) {
		req := httptest.NewRequest(nethttp.MethodGet, "/assets/CodexPage-MISSING.js", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != nethttp.StatusNotFound {
			t.Fatalf("expected 404 Not Found, got %d", rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != noStoreCacheControl {
			t.Fatalf("expected 404 Cache-Control %q, got %q", noStoreCacheControl, got)
		}
	})
}
