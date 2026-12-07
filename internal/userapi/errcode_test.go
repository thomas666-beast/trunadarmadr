package userapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestFailIncludesCode(t *testing.T) {
	s := New(nil, nil, "x", false)

	w := httptest.NewRecorder()
	s.fail(w, httpCode(http.StatusTooManyRequests, "login_locked", "locked"))
	var got map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if w.Code != 429 || got["error"] != "locked" || got["code"] != "login_locked" {
		t.Fatalf("got %d %v", w.Code, got)
	}

	w = httptest.NewRecorder()
	s.fail(w, httpErr(http.StatusBadRequest, "plain"))
	got = nil
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if _, has := got["code"]; has || got["error"] != "plain" {
		t.Fatalf("uncoded error should omit code: %v", got)
	}
}

func TestEveryErrorCodeHasEnglishText(t *testing.T) {
	raw, err := os.ReadFile("../../web/src/i18n/locales/en.json")
	if err != nil {
		t.Fatal(err)
	}
	var loc struct {
		Errors map[string]any `json:"errors"`
	}
	if err := json.Unmarshal(raw, &loc); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob("*.go")
	re := regexp.MustCompile(`httpCode\([^,]+,\s*"([a-z_]+)"`)
	seen := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range re.FindAllStringSubmatch(string(src), -1) {
			seen++
			if _, ok := loc.Errors[m[1]]; !ok {
				t.Errorf("%s: code %q has no errors.%s in en.json", f, m[1], m[1])
			}
		}
	}
	if seen == 0 {
		t.Fatal("found no httpCode calls")
	}
}
