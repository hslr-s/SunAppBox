package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func loginFixture(t *testing.T, r *Router) (*http.Cookie, string) {
	t.Helper()
	req := httptest.NewRequest("POST", "http://127.0.0.1/api/session", strings.NewReader(`{"user":"test","password":"123","setup":true}`))
	req.Header.Set("X-AppBox", "1")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("setup got %d: %s", w.Code, w.Body.String())
	}
	var sess struct{ CSRF string }
	if err := json.Unmarshal(w.Body.Bytes(), &sess); err != nil || sess.CSRF == "" {
		t.Fatal("missing csrf")
	}
	cookie := w.Result().Cookies()[0]
	if cookie.SameSite != http.SameSiteStrictMode {
		t.Fatalf("cookie SameSite=%v, want Strict", cookie.SameSite)
	}
	return cookie, sess.CSRF
}

func embedRequest(t *testing.T, r *Router, method string, cookie *http.Cookie, csrf, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "http://127.0.0.1/api/embed", strings.NewReader(body))
	req.Header.Set("X-AppBox", "1")
	req.Header.Set("X-CSRF", csrf)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestNormalizeOrigin(t *testing.T) {
	for _, raw := range []string{
		"HTTP://Panel.Example.COM:8080",
		"http://192.168.1.10",
		"https://[fd00::1]:8443",
		"https://example.com:443",
	} {
		got, err := normalizeOrigin(raw)
		if err != nil {
			t.Errorf("normalizeOrigin(%q) error: %v", raw, err)
		} else {
			t.Logf("%q -> %q", raw, got)
		}
	}
}

func TestEmbedDefaultValidationAndPersistence(t *testing.T) {
	root := t.TempDir()
	web := t.TempDir()
	if err := os.WriteFile(filepath.Join(web, "index.html"), []byte("host"), 0600); err != nil {
		t.Fatal(err)
	}
	checkHeaders := func(r *Router, wantXFO, wantAncestors string) {
		t.Helper()
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", "http://127.0.0.1/", nil))
		if w.Code != 200 {
			t.Fatal(w.Code)
		}
		if got := w.Header().Get("X-Frame-Options"); got != wantXFO {
			t.Errorf("X-Frame-Options=%q, want %q", got, wantXFO)
		}
		csp := w.Header().Get("Content-Security-Policy")
		if !strings.Contains(csp, "frame-ancestors "+wantAncestors+";") || !strings.Contains(csp, "object-src 'none'; base-uri 'none'") {
			t.Errorf("CSP=%q, want frame-ancestors %q and existing isolation", csp, wantAncestors)
		}
		if got := w.Header().Get("Cross-Origin-Opener-Policy"); got != "same-origin" {
			t.Errorf("COOP=%q", got)
		}
	}
	r, err := New(web, root)
	if err != nil {
		t.Fatal(err)
	}
	if w := embedRequest(t, r, "GET", nil, "", ""); w.Code != 401 {
		t.Fatalf("unauthenticated GET got %d", w.Code)
	}
	cookie, csrf := loginFixture(t, r)
	if w := embedRequest(t, r, "GET", cookie, "bad", ""); w.Code != 403 {
		t.Fatalf("bad CSRF GET got %d", w.Code)
	}
	w := embedRequest(t, r, "GET", cookie, csrf, "")
	if w.Code != 200 || w.Body.String() != `{"enabled":false,"origins":[]}` {
		t.Fatalf("default config got %d %s", w.Code, w.Body.String())
	}
	checkHeaders(r, "DENY", "'none'")

	for _, body := range []string{
		`{"enabled":true,"origins":[]}`,
		`{"enabled":true,"origins":["*"]}`,
		`{"enabled":true,"origins":["http://example.com/path"]}`,
		`{"enabled":true,"origins":["ftp://example.com"]}`,
		`{"enabled":true,"origins":["http://user@example.com"]}`,
		`{"enabled":true,"origins":["http://example.com:0"]}`,
		`{"enabled":true,"origins":["http://example.com:99999"]}`,
		`{"enabled":true,"origins":["http://*.example.com"]}`,
		`{"enabled":true,"origins":["http://192.168.1.1:8080\nX-Evil: 1"]}`,
		`{"enabled":true,"origins":["http://127.0.0.1:9000","http://127.0.0.1:9000"]}`,
		`{"enabled":true,"origins":[],"unknown":1}`,
	} {
		if w := embedRequest(t, r, "PUT", cookie, csrf, body); w.Code != 400 {
			t.Errorf("invalid body %s got %d", body, w.Code)
		}
	}
	checkHeaders(r, "DENY", "'none'")

	body := `{"enabled":true,"origins":["HTTP://Panel.Example.COM:8080","http://192.168.1.10","https://[fd00::1]:8443","https://example.com:443"]}`
	w = embedRequest(t, r, "PUT", cookie, csrf, body)
	if w.Code != 200 {
		t.Fatalf("save got %d: %s", w.Code, w.Body.String())
	}
	var cfg embedConfig
	if err := json.Unmarshal(w.Body.Bytes(), &cfg); err != nil {
		t.Fatal(err)
	}
	want := []string{"http://panel.example.com:8080", "http://192.168.1.10", "https://[fd00::1]:8443", "https://example.com"}
	if !cfg.Enabled || strings.Join(cfg.Origins, "|") != strings.Join(want, "|") {
		t.Fatalf("config=%+v, want enabled with %v", cfg, want)
	}
	checkHeaders(r, "", strings.Join(want, " "))

	// Persisted policy must survive a restart with a new Router.
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	r2, err := New(web, root)
	if err != nil {
		t.Fatal(err)
	}
	defer r2.Close()
	w = embedRequest(t, r2, "GET", cookie, csrf, "")
	if w.Code != 200 || w.Body.String() != `{"enabled":true,"origins":["http://panel.example.com:8080","http://192.168.1.10","https://[fd00::1]:8443","https://example.com"]}` {
		t.Fatalf("persisted config got %d %s", w.Code, w.Body.String())
	}
	checkHeaders(r2, "", strings.Join(want, " "))

	// Turning the setting off restores the original DENY policy.
	w = embedRequest(t, r2, "PUT", cookie, csrf, `{"enabled":false,"origins":["http://panel.example.com:8080"]}`)
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	checkHeaders(r2, "DENY", "'none'")
}

func TestEmbedInternalAppFraming(t *testing.T) {
	root := t.TempDir()
	const id = "11111111-1111-4111-8111-111111111111"
	catalog, _ := json.Marshal(map[string]any{
		id: map[string]any{"ID": id, "Kind": "local", "Name": "Demo", "Entry": "index.html"},
	})
	if err := os.WriteFile(filepath.Join(root, "catalog.json"), catalog, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "apps", id), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "apps", id, "index.html"), []byte("<p>hello</p>"), 0600); err != nil {
		t.Fatal(err)
	}
	r, err := New("", root)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	cookie, csrf := loginFixture(t, r)

	req := httptest.NewRequest("GET", "http://127.0.0.1/api/apps", nil)
	req.Header.Set("X-AppBox", "1")
	req.Header.Set("X-CSRF", csrf)
	req.AddCookie(cookie)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	var apps []struct{ URL string }
	if err := json.Unmarshal(w.Body.Bytes(), &apps); err != nil || len(apps) != 1 {
		t.Fatalf("apps=%s", w.Body.String())
	}
	runPath := apps[0].URL

	serveRun := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", "http://127.0.0.1"+runPath, nil)
		req.Header.Set("Sec-Fetch-Dest", "iframe")
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	check := func(wantXFO, wantAncestors string) {
		t.Helper()
		w := serveRun()
		if w.Code != 200 || w.Body.String() != "<p>hello</p>" {
			t.Fatalf("run got %d %q", w.Code, w.Body.String())
		}
		if got := w.Header().Get("X-Frame-Options"); got != wantXFO {
			t.Errorf("run XFO=%q, want %q", got, wantXFO)
		}
		csp := w.Header().Get("Content-Security-Policy")
		if !strings.Contains(csp, "sandbox allow-scripts;") || !strings.Contains(csp, "frame-ancestors "+wantAncestors) {
			t.Errorf("run CSP=%q, want sandbox and frame-ancestors %q", csp, wantAncestors)
		}
		if got := w.Header().Get("Access-Control-Allow-Origin"); got != "null" {
			t.Errorf("run ACAO=%q", got)
		}
	}
	check("SAMEORIGIN", "'self'")

	if w := embedRequest(t, r, "PUT", cookie, csrf, `{"enabled":true,"origins":["http://127.0.0.1:9000"]}`); w.Code != 200 {
		t.Fatal(w.Code)
	}
	check("", "'self' http://127.0.0.1:9000")
}
