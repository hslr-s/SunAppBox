package server

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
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
	old, expired, err := r.db.issue(time.Now().Add(-13 * time.Hour))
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
