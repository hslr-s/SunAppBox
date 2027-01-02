package server

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"sun-appbox/internal/config"
)

func TestSessionPersistence(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "admin.json"), []byte(`{"User":"test","Hash":"fixture"}`), 0600); err != nil {
		t.Fatal(err)
	}
	r, err := New("", root)
	if err != nil {
		t.Fatal(err)
	}
	sid, s, err := r.db.issue(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err = r.Close(); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join(root, "auth.sqlite"))
	if err != nil || bytes.Contains(content, []byte(sid)) {
		t.Fatal("invalid session storage")
	}
	r, err = New("", root)
	if err != nil {
		t.Fatal(err)
	}
	check := func(method, path, token, csrf string, want int) {
		t.Helper()
		req := httptest.NewRequest(method, "http://127.0.0.1/api/"+path, nil)
		req.AddCookie(&http.Cookie{Name: "appbox", Value: token})
		req.Header.Set("X-AppBox", "1")
		req.Header.Set("X-CSRF", csrf)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s: got %d, want %d", path, w.Code, want)
		}
	}
	check("GET", "apps", sid, s.csrf, 200)
	check("GET", "apps", sid, "wrong", 403)
	check("GET", "apps", token(), s.csrf, 401)
	check("DELETE", "session", sid, s.csrf, 204)
	check("GET", "apps", sid, s.csrf, 401)
	old, expired, err := r.db.issue(time.Now().Add(-(config.DefaultSessionHours + 1) * time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	check("GET", "apps", old, expired.csrf, 401)
	var count int
	if err = r.db.QueryRow("SELECT count(*) FROM sessions").Scan(&count); err != nil || count != 0 {
		t.Fatal("revoked or expired record retained")
	}
	sid, s, err = r.db.issue(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	check("GET", "apps", sid, s.csrf, 200)
	if err = r.Close(); err != nil {
		t.Fatal(err)
	}
	check("GET", "apps", sid, s.csrf, 503)
	check("GET", "session", sid, "", 503)
}
func TestSessionHoursFromConfig(t *testing.T) {
	root := t.TempDir()
	var cfg config.Config
	cfg.Storage.DataDir = root
	cfg.Database.Driver = "sqlite"
	cfg.Database.SQLitePath = filepath.Join(root, "auth.sqlite")
	cfg.Auth.SessionHours = 3
	db, err := connectSessions(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Now()
	sid, _, err := db.issue(now)
	if err != nil {
		t.Fatal(err)
	}
	hash := tokenHash(sid)
	row, err := db.Session(hash[:])
	if err != nil || row == nil {
		t.Fatalf("session not stored: %v", err)
	}
	want := now.Add(3 * time.Hour).Unix()
	if row.ExpiresAt < want-2 || row.ExpiresAt > want+2 {
		t.Fatalf("unexpected session expiry: got %d want ~%d", row.ExpiresAt, want)
	}
}

func TestSessionSlidingRenewal(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "admin.json"), []byte(`{"User":"test","Hash":"fixture"}`), 0600); err != nil {
		t.Fatal(err)
	}
	r, err := New("", root)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	// Simulate elapsed time through expires_at instead of sleeping, so the test
	// is deterministic even when issued near a second boundary.
	now := time.Now()
	sid, s, err := r.db.issue(now)
	if err != nil {
		t.Fatal(err)
	}
	hash := tokenHash(sid)
	initial, err := r.db.Session(hash[:])
	if err != nil || initial == nil {
		t.Fatalf("session not stored: %v", err)
	}
	request := func(path, csrf string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest("GET", "http://127.0.0.1"+path, nil)
		req.AddCookie(&http.Cookie{Name: "appbox", Value: sid})
		req.Header.Set("X-AppBox", "1")
		req.Header.Set("X-CSRF", csrf)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	if w := request("/api/apps", s.csrf); w.Code != 200 {
		t.Fatalf("initial request got %d", w.Code)
	}
	row, err := r.db.Session(hash[:])
	if err != nil || row.ExpiresAt != initial.ExpiresAt {
		t.Fatalf("renewal should be throttled right after issue: %v %+v", err, row)
	}

	// Past the 1-minute renewal interval but still valid: active use slides expiry.
	adjusted := now.Unix() + 30
	if _, err := r.db.Exec("UPDATE sessions SET expires_at=? WHERE token_hash=?", adjusted, hash[:]); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path, csrf string
		code       int
	}{
		{"/api/apps", "invalid", 403},
		{"/api/session", "", 200},
		{"/api/version", s.csrf, 200},
		{"/api/community", s.csrf, 200},
	} {
		w := request(tc.path, tc.csrf)
		row, err := r.db.Session(hash[:])
		if w.Code != tc.code || len(w.Result().Cookies()) != 0 || err != nil || row == nil || row.ExpiresAt != adjusted {
			t.Fatalf("%s changed expiry or cookie, status %d: %v", tc.path, w.Code, err)
		}
	}
	w := request("/api/apps", s.csrf)
	if w.Code != 200 {
		t.Fatalf("active request got %d", w.Code)
	}
	row, err = r.db.Session(hash[:])
	if err != nil || row == nil || row.ExpiresAt <= adjusted {
		t.Fatalf("active session was not renewed: %v %+v", err, row)
	}
	var refreshed *http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == "appbox" {
			refreshed = c
		}
	}
	if refreshed == nil || refreshed.MaxAge != int(r.db.ttl.Seconds()) {
		t.Fatalf("session cookie was not refreshed: %+v", refreshed)
	}
	renewed := row.ExpiresAt

	if w = request("/api/apps", s.csrf); w.Code != 200 {
		t.Fatalf("immediate follow-up request got %d", w.Code)
	}
	row, err = r.db.Session(hash[:])
	if err != nil || row.ExpiresAt != renewed {
		t.Fatalf("renewal should be throttled: %v %+v", err, row)
	}

	// Idle past expiry: the same session must expire and be revoked.
	if _, err := r.db.Exec("UPDATE sessions SET expires_at=? WHERE token_hash=?", time.Now().Unix()-1, hash[:]); err != nil {
		t.Fatal(err)
	}
	if w = request("/api/apps", s.csrf); w.Code != 401 {
		t.Fatalf("idle session got %d, want 401", w.Code)
	}
	row, err = r.db.Session(hash[:])
	if err != nil || row != nil {
		t.Fatalf("expired session retained: %v %+v", err, row)
	}
}

func TestSessionRenewDoesNotRevive(t *testing.T) {
	db, err := openSessions(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	sid, _, err := db.issue(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	hash := tokenHash(sid)
	now := time.Now().Unix()
	if ok, err := db.Renew(hash[:], now, now+3600); err != nil || !ok {
		t.Fatalf("renew live session failed: %v %t", err, ok)
	}
	if ok, err := db.Renew(hash[:], now+3601, now+7200); err != nil || ok {
		t.Fatalf("renew expired session should not succeed: %v %t", err, ok)
	}
	if err := db.revoke(hash); err != nil {
		t.Fatal(err)
	}
	if ok, err := db.Renew(hash[:], now, now+3600); err != nil || ok {
		t.Fatalf("renew revoked session should not succeed: %v %t", err, ok)
	}
}

func BenchmarkSessionLookup(b *testing.B) {
	db, err := openSessions(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	defer db.Close()
	sid, _, err := db.issue(time.Now())
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if s, err := db.lookup(tokenHash(sid)); err != nil || s == nil {
			b.Fatal("lookup failed")
		}
	}
}
