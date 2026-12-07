package userapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"trunadarmadr/internal/config"
	"trunadarmadr/internal/peerapi"
	"trunadarmadr/internal/store"
	"trunadarmadr/internal/users"
)

var ctx = context.Background()

const nodeHost = "mail.example.test"

func setup(t *testing.T) (*Server, *store.Store) {
	t.Helper()
	st, err := store.Open(ctx, config.TestDatabaseURL())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.Reset(ctx); err != nil {
		t.Fatal(err)
	}
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	keys, _, err := st.LoadOrCreateNodeKeys(ctx, "pass")
	if err != nil {
		t.Fatal(err)
	}
	node, err := peerapi.New(nodeHost, keys, st)
	if err != nil {
		t.Fatal(err)
	}
	return New(st, node, "test-secret-test-secret", true), st
}

func mkUser(t *testing.T, st *store.Store, name string) {
	t.Helper()
	if _, err := users.Create(ctx, st, name, "long-password-1", "user"); err != nil {
		t.Fatal(err)
	}
}

type client struct {
	t      *testing.T
	h      http.Handler
	cookie *http.Cookie
	csrf   string
}

func newClient(t *testing.T, s *Server) *client { return &client{t: t, h: s.Handler()} }

func (c *client) do(method, path string, body any) *httptest.ResponseRecorder {
	c.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			c.t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	if c.cookie != nil {
		req.AddCookie(c.cookie)
	}
	if c.csrf != "" {
		req.Header.Set("X-CSRF-Token", c.csrf)
	}
	rec := httptest.NewRecorder()
	c.h.ServeHTTP(rec, req)
	return rec
}

func (c *client) login(user, pass string) *httptest.ResponseRecorder {
	c.t.Helper()
	rec := c.do("POST", "/api/v1/login", map[string]string{"username": user, "password": pass})
	if rec.Code == 200 {
		for _, ck := range rec.Result().Cookies() {
			if ck.Name == cookieName {
				c.cookie = ck
			}
		}
		c.csrf = jsonMap(c.t, rec)["csrf"].(string)
	}
	return rec
}

func jsonMap(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("bad JSON %q: %v", rec.Body.String(), err)
	}
	return m
}

func code(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status %d, want %d (body %s)", rec.Code, want, rec.Body.String())
	}
}

type listResp struct {
	Messages []struct {
		ID      string `json:"id"`
		Subject string `json:"subject"`
		IsRead  bool   `json:"is_read"`
	} `json:"messages"`
}

func (c *client) list(folder string) listResp {
	c.t.Helper()
	rec := c.do("GET", "/api/v1/messages?folder="+folder, nil)
	code(c.t, rec, 200)
	var l listResp
	if err := json.Unmarshal(rec.Body.Bytes(), &l); err != nil {
		c.t.Fatal(err)
	}
	return l
}

func TestLoginMeLogout(t *testing.T) {
	s, st := setup(t)
	mkUser(t, st, "alice")
	c := newClient(t, s)

	code(t, c.login("alice", "wrong-password-x"), 401)
	rec := c.login("Alice", "long-password-1")
	code(t, rec, 200)

	ck := c.cookie
	if !ck.HttpOnly || !ck.Secure || ck.SameSite != http.SameSiteStrictMode {
		t.Fatalf("weak cookie flags: %+v", ck)
	}
	me := c.do("GET", "/api/v1/me", nil)
	code(t, me, 200)
	if m := jsonMap(t, me); m["username"] != "alice" || m["address"] != "alice@"+nodeHost {
		t.Fatalf("me: %v", m)
	}
	code(t, newClient(t, s).do("GET", "/api/v1/me", nil), 401)

	noCSRF := &client{t: t, h: c.h, cookie: c.cookie}
	code(t, noCSRF.do("POST", "/api/v1/logout", nil), 403)
	code(t, c.do("POST", "/api/v1/logout", nil), 200)
	code(t, c.do("GET", "/api/v1/me", nil), 401)
}

func TestCSRFRequiredForWrites(t *testing.T) {
	s, st := setup(t)
	mkUser(t, st, "alice")
	mkUser(t, st, "bob")
	c := newClient(t, s)
	code(t, c.login("alice", "long-password-1"), 200)
	msg := map[string]string{"to": "bob@" + nodeHost, "subject": "s", "body": "b"}

	good := c.csrf
	c.csrf = ""
	code(t, c.do("POST", "/api/v1/messages", msg), 403)
	c.csrf = "wrong-token"
	code(t, c.do("POST", "/api/v1/messages", msg), 403)
	c.csrf = good
	code(t, c.do("POST", "/api/v1/messages", msg), 201)
}

func TestMailboxFlow(t *testing.T) {
	s, st := setup(t)
	mkUser(t, st, "alice")
	mkUser(t, st, "bob")
	alice, bob := newClient(t, s), newClient(t, s)
	code(t, alice.login("alice", "long-password-1"), 200)
	code(t, bob.login("bob", "long-password-1"), 200)

	rec := alice.do("POST", "/api/v1/messages", map[string]string{"to": "bob@" + nodeHost, "subject": "Hi", "body": "Hello"})
	code(t, rec, 201)
	sentID := jsonMap(t, rec)["id"].(string)

	inbox := bob.list("inbox")
	if len(inbox.Messages) != 1 || inbox.Messages[0].Subject != "Hi" || inbox.Messages[0].IsRead {
		t.Fatalf("bob inbox: %+v", inbox)
	}
	id := inbox.Messages[0].ID

	folders := jsonMap(t, bob.do("GET", "/api/v1/folders", nil))["folders"].([]any)
	if folders[0].(map[string]any)["unread"].(float64) != 1 {
		t.Fatalf("folders: %v", folders)
	}
	msg := bob.do("GET", "/api/v1/messages/"+id, nil)
	code(t, msg, 200)
	if jsonMap(t, msg)["body"] != "Hello" {
		t.Fatal("wrong body")
	}
	code(t, bob.do("POST", "/api/v1/messages/"+id+"/read", map[string]bool{"read": true}), 200)
	if bob.list("inbox").Messages[0].IsRead != true {
		t.Fatal("message not marked read")
	}
	code(t, bob.do("POST", "/api/v1/messages/"+id+"/read", map[string]string{}), 400)

	if len(alice.list("sent").Messages) != 1 {
		t.Fatal("alice has no sent copy")
	}
	code(t, alice.do("GET", "/api/v1/messages/"+id, nil), 404)
	code(t, alice.do("DELETE", "/api/v1/messages/"+id, nil), 404)
	code(t, alice.do("GET", "/api/v1/messages/"+sentID+"/delivery", nil), 404)

	code(t, bob.do("POST", "/api/v1/messages/"+id+"/move", map[string]string{"folder": "nowhere"}), 400)
	code(t, bob.do("DELETE", "/api/v1/messages/"+id, nil), 200)
	if len(bob.list("trash").Messages) != 1 {
		t.Fatal("message should be in trash")
	}
	code(t, bob.do("DELETE", "/api/v1/messages/"+id, nil), 200)
	code(t, bob.do("GET", "/api/v1/messages/"+id, nil), 404)
	code(t, bob.do("GET", "/api/v1/messages?folder=bogus", nil), 400)
}

func TestSendErrors(t *testing.T) {
	s, st := setup(t)
	mkUser(t, st, "alice")
	c := newClient(t, s)
	code(t, c.login("alice", "long-password-1"), 200)

	send := func(to, body string) *httptest.ResponseRecorder {
		return c.do("POST", "/api/v1/messages", map[string]string{"to": to, "subject": "s", "body": body})
	}
	code(t, send("bob@other.example", "x"), 422)
	code(t, send("nonsense", "x"), 400)
	code(t, send("ghost@"+nodeHost, "x"), 404)
	code(t, send("alice@"+nodeHost, strings.Repeat("a", store.MaxBodyLen+1)), 413)
	code(t, send("alice@"+nodeHost, strings.Repeat("a", 3<<20)), 413)
	if len(c.list("sent").Messages) != 0 {
		t.Fatal("failed sends must not be stored")
	}
}

func TestLoginRateLimit(t *testing.T) {
	s, st := setup(t)
	mkUser(t, st, "alice")
	mkUser(t, st, "bob")
	c := newClient(t, s)

	for i := 0; i < 5; i++ {
		code(t, c.login("alice", "wrong-password-x"), 401)
	}
	code(t, c.login("alice", "long-password-1"), 429)
	code(t, newClient(t, s).login("bob", "long-password-1"), 200)
}

func TestDisabledUserSessionDies(t *testing.T) {
	s, st := setup(t)
	mkUser(t, st, "alice")
	c := newClient(t, s)
	code(t, c.login("alice", "long-password-1"), 200)
	code(t, c.do("GET", "/api/v1/me", nil), 200)

	u, _ := st.GetUserByName(ctx, "alice")
	if err := st.SetUserActive(ctx, u.ID, false); err != nil {
		t.Fatal(err)
	}
	code(t, c.do("GET", "/api/v1/me", nil), 401)
	code(t, newClient(t, s).login("alice", "long-password-1"), 401)
}
