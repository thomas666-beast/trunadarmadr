package userapi

import (
	"errors"
	"net/http/httptest"
	"testing"

	"trunadarmadr/internal/store"
)

func TestSendLimit(t *testing.T) {
	s, _ := setup(t)
	s.SetSendLimit(3)
	try := func(name string) (int, string) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/", nil)
		err := s.checkSendLimit(w, r, &authed{User: &store.User{Username: name}})
		var he *httpError
		if errors.As(err, &he) {
			return he.Code, w.Header().Get("Retry-After")
		}
		if err != nil {
			t.Fatal(err)
		}
		return 0, ""
	}
	for i := 1; i <= 3; i++ {
		if code, _ := try("alice"); code != 0 {
			t.Fatalf("send %d was blocked", i)
		}
	}
	if code, ra := try("alice"); code != 429 || ra != "3600" {
		t.Fatalf("got %d / %q, want 429 / 3600", code, ra)
	}
	if code, _ := try("bob"); code != 0 {
		t.Fatal("another user must not be limited")
	}
}

func TestSendLimitDisabled(t *testing.T) {
	s, _ := setup(t)
	s.SetSendLimit(0)
	for i := 0; i < 500; i++ {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/", nil)
		if err := s.checkSendLimit(w, r, &authed{User: &store.User{Username: "alice"}}); err != nil {
			t.Fatal(err)
		}
	}
}
