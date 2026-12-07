package webui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func site() http.Handler {
	return newHandler(fstest.MapFS{
		"index.html":    {Data: []byte("<html>app</html>")},
		"assets/app.js": {Data: []byte("console.log(1)")},
		"favicon.ico":   {Data: []byte("ico")},
	})
}

func get(h http.Handler, method, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec
}

func TestIndexAndClientRoutes(t *testing.T) {
	for _, p := range []string{"/", "/admin/peers", "/login", "/some/deep/route"} {
		rec := get(site(), "GET", p)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), "app") {
			t.Fatalf("%s: %d %q", p, rec.Code, rec.Body.String())
		}
		if rec.Header().Get("Cache-Control") != "no-cache" {
			t.Fatalf("%s: index must not be cached: %q", p, rec.Header().Get("Cache-Control"))
		}
	}
}

func TestAssetsAreImmutableAndMissingFilesAre404(t *testing.T) {
	rec := get(site(), "GET", "/assets/app.js")
	if rec.Code != 200 || !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("asset: %d %v", rec.Code, rec.Header())
	}
	if rec := get(site(), "GET", "/assets/missing.js"); rec.Code != 404 {
		t.Fatalf("missing asset should be 404, got %d", rec.Code)
	}
	if rec := get(site(), "GET", "/favicon.ico"); rec.Code != 200 {
		t.Fatalf("favicon: %d", rec.Code)
	}
}

func TestAPIPathsNeverGetHTML(t *testing.T) {
	rec := get(site(), "GET", "/api/v1/nope")
	if rec.Code != 404 || !strings.Contains(rec.Header().Get("Content-Type"), "json") ||
		strings.Contains(rec.Body.String(), "app") {
		t.Fatalf("api 404 wrong: %d %q %v", rec.Code, rec.Body.String(), rec.Header())
	}
}

func TestSecurityHeadersAndMethods(t *testing.T) {
	rec := get(site(), "GET", "/")
	if !strings.Contains(rec.Header().Get("Content-Security-Policy"), "default-src 'self'") ||
		rec.Header().Get("X-Content-Type-Options") != "nosniff" ||
		rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("missing security headers: %v", rec.Header())
	}
	if rec := get(site(), "POST", "/"); rec.Code != 405 {
		t.Fatalf("POST should be 405, got %d", rec.Code)
	}
	if rec := get(site(), "HEAD", "/"); rec.Code != 200 {
		t.Fatalf("HEAD should work, got %d", rec.Code)
	}
}

func TestUnbuiltFrontendGives503(t *testing.T) {
	rec := get(newHandler(fstest.MapFS{".gitkeep": {}}), "GET", "/")
	if rec.Code != 503 {
		t.Fatalf("expected 503, got %d", rec.Code)
	}
}
