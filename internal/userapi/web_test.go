package userapi

import "testing"

func TestFrontendIsMountedWithoutShadowingTheAPI(t *testing.T) {
	s, _ := setup(t)
	c := newClient(t, s)

	rec := c.do("GET", "/", nil)
	if rec.Code != 200 && rec.Code != 503 {
		t.Fatalf("GET / should serve the app (or 503 when unbuilt), got %d", rec.Code)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("security headers missing: %v", rec.Header())
	}
	code(t, c.do("GET", "/api/v1/does-not-exist", nil), 404)
	code(t, c.do("GET", "/api/v1/me", nil), 401)
}
