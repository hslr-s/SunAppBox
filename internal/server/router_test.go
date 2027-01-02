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

func TestRoutes(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("host"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, web := range []string{"", dir} {
		r, err := New(web, t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		for path, want := range map[string]string{"/api/health": `{"status":"ok"}`, "/api/missing": "", "/assets/missing.js": "", "/": "host", "/workspace": "host", "/settings": "host", "/tokens": "host", "/desk/1": "host"} {
			if web == "" && want == "host" {
				want = ""
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest("GET", "http://127.0.0.1"+path, nil))
			if want == "" {
				if w.Code != 404 {
					t.Errorf("%s: got %d, want 404", path, w.Code)
				}
			} else if w.Code != 200 || w.Body.String() != want {
				t.Errorf("%s: %d %q, want 200 %q", path, w.Code, w.Body.String(), want)
			}
		}
	}
}

func TestAuth(t *testing.T) {
	r, err := New("", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	post := func(body string, cookie *http.Cookie, csrf string, path string, code int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest("POST", "http://127.0.0.1"+path, strings.NewReader(body))
		req.Header.Set("X-AppBox", "1")
		req.Header.Set("X-CSRF", csrf)
		if cookie != nil {
			req.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != code {
			t.Fatalf("%s got %d want %d", path, w.Code, code)
		}
		return w
	}
	post("", nil, "", "/api/apps", 401)
	for _, invalid := range []string{"12", "光🌞", strings.Repeat("光", 24) + "a"} {
		post(`{"user":"test","password":"`+invalid+`","setup":true}`, nil, "", "/api/session", 400)
	}
	post(`{"user":"test","password":"123","setup":true}`, nil, "", "/api/session", 200)
	w := post(`{"user":"test","password":"123"}`, nil, "", "/api/session", 200)
	cookie := w.Result().Cookies()[0]
	if !cookie.HttpOnly || cookie.Path != "/api" || cookie.SameSite != http.SameSiteStrictMode {
		t.Fatal("cookie policy")
	}
	post("", cookie, "bad", "/api/apps", 403)
	post("", nil, "", "/api/sites", 401)
	post("", cookie, "bad", "/api/sites", 403)
	var result struct{ CSRF string }
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"http://127.0.0.1:9999/api", "https://user@example.org", "javascript:alert(1)"} {
		post(`{"Name":"X","Website":"`+value+`"}`, cookie, result.CSRF, "/api/sites", 400)
	}
	for i := 0; i < 6; i++ {
		code := 401
		if i == 5 {
			code = 429
		}
		post(`{"user":"test","password":"abcdefghij","setup":true}`, nil, "", "/api/session", code)
	}
}

func TestLANHost(t *testing.T) {
	const ip = "192.0.2.101"
	const domain = "app.example.com"
	for _, setting := range []string{"", ip + ",fd00::1," + domain} {
		t.Setenv("APPBOX_ALLOWED_HOSTS", setting)
		r, err := New("", t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		check := func(host, origin string, want int) {
			t.Helper()
			req := httptest.NewRequest("GET", "/api/session", nil)
			req.Host = host
			req.Header.Set("X-AppBox", "1")
			req.Header.Set("X-Forwarded-Host", ip)
			if origin != "" {
				req.Header.Set("Origin", origin)
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != want {
				t.Errorf("setting=%q host=%q origin=%q got %d want %d", setting, host, origin, w.Code, want)
			}
		}
		for _, host := range []string{"localhost", "localhost:3000", "127.0.0.1:8080", "[::1]:8080"} {
			check(host, "", 200)
		}
		for _, host := range []string{"192.0.2.102", ip + ".example.org", ip + ":0", ip + ":99999", ip + ":abc", "example.org", "localhost:bad", "[127.0.0.1]"} {
			check(host, "", 403)
		}
		code := 403
		if setting != "" {
			code = 200
		}
		check(ip, "", code)
		check("[fd00::1]:8888", "", code)
		check(ip+":8888", "http://"+ip+":8888", code)
		check(domain, "", code)
		check(domain+":443", "http://"+domain+":443", code)
		check("APP.EXAMPLE.COM", "", code)
		for _, origin := range []string{"null", "http://localhost", "http://" + ip + ":9999", "https://" + ip + ":8888", "http://evil.example.com"} {
			check(ip+":8888", origin, 403)
		}
	}
	for _, bad := range []string{"*", "*.example.com", "0.0.0.0", "192.168.50.0/24", "192.168.50.10:9999", "app.example.com:443", "8.8.8.8:8300"} {
		t.Setenv("APPBOX_ALLOWED_HOSTS", bad)
		if r, err := New("", t.TempDir()); err == nil {
			r.Close()
			t.Fatal(bad)
		}
	}
}

func TestLANSession(t *testing.T) {
	t.Setenv("APPBOX_ALLOWED_HOSTS", "192.168.50.10")
	r, err := New("", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	srv := httptest.NewServer(r)
	defer srv.Close()
	const host = "192.168.50.10:8300"
	req, _ := http.NewRequest("POST", srv.URL+"/api/session", strings.NewReader(`{"user":"test","password":"fixture","setup":true}`))
	req.Host = host
	req.Header.Set("Origin", "http://"+host)
	req.Header.Set("X-AppBox", "1")
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var session struct{ CSRF string }
	if res.StatusCode != 200 || json.NewDecoder(res.Body).Decode(&session) != nil || session.CSRF == "" {
		t.Fatal(res.StatusCode)
	}
	for csrf, want := range map[string]int{"": 403, session.CSRF: 200} {
		req, _ = http.NewRequest("GET", srv.URL+"/api/apps", nil)
		req.Host = host
		req.Header.Set("X-AppBox", "1")
		req.Header.Set("X-CSRF", csrf)
		req.AddCookie(res.Cookies()[0])
		apps, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		apps.Body.Close()
		if apps.StatusCode != want {
			t.Fatal(apps.StatusCode)
		}
	}
}

func TestDockerBridgeHostLiterals(t *testing.T) {
	t.Setenv("APPBOX_CONFIG_TEMPLATE", "docker")
	t.Setenv("APPBOX_ALLOWED_HOSTS", "")
	r, err := New("", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for host, code := range map[string]int{
		"192.168.254.17:8300": 200, "[fd00:1234::1]:8300": 200,
		"192.168.254.17.attacker.example": 403, "public.example": 403,
		"8.8.8.8": 403, "169.254.169.254": 403, "localhost:+80": 403,
	} {
		req := httptest.NewRequest("GET", "/api/health", nil)
		req.Host = host
		req.Header.Set("X-Forwarded-Host", "192.168.254.17")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != code {
			t.Errorf("%q: got %d, want %d", host, w.Code, code)
		}
	}
}
