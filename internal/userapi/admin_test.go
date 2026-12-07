package userapi

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"trunadarmadr/internal/store"
	"trunadarmadr/internal/users"
)

func mkAdmin(t *testing.T, st *store.Store, name string) {
	t.Helper()
	if _, err := users.Create(ctx, st, name, "long-password-1", "admin"); err != nil {
		t.Fatal(err)
	}
}

func items(t *testing.T, rec *httptest.ResponseRecorder, key string) []map[string]any {
	t.Helper()
	var m map[string][]map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("bad JSON %q: %v", rec.Body.String(), err)
	}
	return m[key]
}

func TestAdminOnly(t *testing.T) {
	s, st := setup(t)
	mkAdmin(t, st, "root")
	mkUser(t, st, "alice")

	paths := []string{"/api/v1/admin/stats", "/api/v1/admin/audit", "/api/v1/admin/peers", "/api/v1/admin/users"}
	anon, user, adm := newClient(t, s), newClient(t, s), newClient(t, s)
	code(t, user.login("alice", "long-password-1"), 200)
	code(t, adm.login("root", "long-password-1"), 200)

	for _, p := range paths {
		code(t, anon.do("GET", p, nil), 401)
		code(t, user.do("GET", p, nil), 403)
		code(t, adm.do("GET", p, nil), 200)
	}
	code(t, user.do("POST", "/api/v1/admin/users",
		map[string]string{"username": "x", "password": "long-password-1", "role": "user"}), 403)
}

func TestAdminUsers(t *testing.T) {
	s, st := setup(t)
	mkAdmin(t, st, "root")
	adm := newClient(t, s)
	code(t, adm.login("root", "long-password-1"), 200)

	create := func(name, pw, role string) *httptest.ResponseRecorder {
		return adm.do("POST", "/api/v1/admin/users", map[string]string{"username": name, "password": pw, "role": role})
	}
	code(t, create("carol", "carol-long-password", "user"), 201)
	code(t, create("carol", "carol-long-password", "user"), 409)
	code(t, create("bad name", "carol-long-password", "user"), 400)
	code(t, create("dave", "short", "user"), 400)
	code(t, create("dave", "dave-long-password", "root"), 400)
	if got := items(t, adm.do("GET", "/api/v1/admin/users", nil), "users"); len(got) != 2 {
		t.Fatalf("users: %v", got)
	}

	carol := newClient(t, s)
	code(t, carol.login("carol", "carol-long-password"), 200)
	code(t, adm.do("POST", "/api/v1/admin/users/carol/disable", nil), 200)
	code(t, carol.do("GET", "/api/v1/me", nil), 401)
	code(t, newClient(t, s).login("carol", "carol-long-password"), 401)
	code(t, adm.do("POST", "/api/v1/admin/users/carol/enable", nil), 200)

	carol = newClient(t, s)
	code(t, carol.login("carol", "carol-long-password"), 200)
	code(t, adm.do("POST", "/api/v1/admin/users/carol/password", map[string]string{"password": "new-long-password-9"}), 200)
	code(t, carol.do("GET", "/api/v1/me", nil), 401)
	code(t, newClient(t, s).login("carol", "carol-long-password"), 401)
	code(t, newClient(t, s).login("carol", "new-long-password-9"), 200)
	code(t, adm.do("POST", "/api/v1/admin/users/carol/password", map[string]string{"password": "x"}), 400)

	code(t, adm.do("POST", "/api/v1/admin/users/root/disable", nil), 409)
	code(t, adm.do("POST", "/api/v1/admin/users/ghost/disable", nil), 404)

	entries := items(t, adm.do("GET", "/api/v1/admin/audit?action=user_disabled", nil), "entries")
	if len(entries) != 1 || entries[0]["actor"] != "admin:root" || entries[0]["detail"] != "carol" {
		t.Fatalf("audit: %v", entries)
	}
}

func TestAdminPeersWithoutNetwork(t *testing.T) {
	s, st := setup(t)
	mkAdmin(t, st, "root")
	adm := newClient(t, s)
	code(t, adm.login("root", "long-password-1"), 200)

	request := func(host, fp string) *httptest.ResponseRecorder {
		return adm.do("POST", "/api/v1/admin/peers", map[string]string{"host": host, "expected_fingerprint": fp})
	}
	if got := items(t, adm.do("GET", "/api/v1/admin/peers", nil), "peers"); len(got) != 0 {
		t.Fatalf("expected no peers, got %v", got)
	}
	code(t, request("bad host!", ""), 400)
	code(t, request("localhost:1", "zz"), 400)
	code(t, request(nodeHost, ""), 400)
	code(t, request("localhost:1", ""), 502)

	peers := items(t, adm.do("GET", "/api/v1/admin/peers", nil), "peers")
	if len(peers) != 1 || peers[0]["host"] != "localhost:1" || peers[0]["state"] != "outgoing_pending" {
		t.Fatalf("peers: %v", peers)
	}
	code(t, request("localhost:1", ""), 409)

	code(t, adm.do("POST", "/api/v1/admin/peers/localhost:1/accept", nil), 409)
	code(t, adm.do("POST", "/api/v1/admin/peers/localhost:1/resend", nil), 409)
	code(t, adm.do("POST", "/api/v1/admin/peers/nowhere.example/accept", nil), 404)

	q := "/api/v1/admin/peers/localhost:1/quota"
	code(t, adm.do("PUT", q, map[string]int{"per_hour": 50}), 200)
	if got := items(t, adm.do("GET", "/api/v1/admin/peers", nil), "peers"); got[0]["quota_per_hour"].(float64) != 50 {
		t.Fatalf("quota not stored: %v", got)
	}
	code(t, adm.do("PUT", q, map[string]int{"per_hour": -1}), 400)
	code(t, adm.do("PUT", q, map[string]string{}), 400)

	code(t, adm.do("POST", "/api/v1/admin/peers/localhost:1/revoke", nil), 200)
	code(t, adm.do("POST", "/api/v1/admin/peers/localhost:1/revoke", nil), 409)

	stats := jsonMap(t, adm.do("GET", "/api/v1/admin/stats", nil))
	if stats["peers_by_state"].(map[string]any)["revoked"].(float64) != 1 {
		t.Fatalf("stats: %v", stats)
	}
	entries := items(t, adm.do("GET", "/api/v1/admin/audit?action=peering_requested", nil), "entries")
	if len(entries) != 1 || entries[0]["actor"] != "admin:root" {
		t.Fatalf("audit actor: %v", entries)
	}
}

func hasAction(peer map[string]any, name string) bool {
	list, _ := peer["actions"].([]any)
	for _, v := range list {
		if v == name {
			return true
		}
	}
	return false
}

func TestAdminPeerActionsFollowState(t *testing.T) {
	s, st := setup(t)
	mkAdmin(t, st, "root")
	adm := newClient(t, s)
	code(t, adm.login("root", "long-password-1"), 200)
	code(t, adm.do("POST", "/api/v1/admin/peers", map[string]string{"host": "localhost:1"}), 502)

	p := items(t, adm.do("GET", "/api/v1/admin/peers", nil), "peers")[0]
	if !hasAction(p, "revoke") || hasAction(p, "accept") {
		t.Fatalf("outgoing_pending actions wrong: %v", p["actions"])
	}
	code(t, adm.do("POST", "/api/v1/admin/peers/localhost:1/revoke", nil), 200)
	p = items(t, adm.do("GET", "/api/v1/admin/peers", nil), "peers")[0]
	if hasAction(p, "revoke") || hasAction(p, "accept") {
		t.Fatalf("revoked actions wrong: %v", p["actions"])
	}
}
