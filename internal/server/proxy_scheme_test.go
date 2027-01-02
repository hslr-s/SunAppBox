package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"sun-appbox/internal/config"
)

func TestTrustedHTTPSProxySession(t *testing.T) {
	root := t.TempDir()
	cfg, err := config.Load(config.Options{WorkDir: root, DisableDefaultFile: true})
	if err != nil {
		t.Fatal(err)
	}
	cfg.Storage.DataDir = root
	cfg.Database.SQLitePath = filepath.Join(root, "auth.sqlite")
	cfg.Server.TrustedProxies = []string{"127.0.0.1/32"}
	r, err := NewWithConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	backend := httptest.NewServer(r)
	defer backend.Close()
	target, err := url.Parse(backend.URL)
	if err != nil {
		t.Fatal(err)
	}
	proxy := httptest.NewTLSServer(&httputil.ReverseProxy{Rewrite: func(req *httputil.ProxyRequest) {
		req.SetURL(target)
		req.Out.Host = req.In.Host
		req.Out.Header.Set("X-Forwarded-Proto", "https")
	}})
	defer proxy.Close()
	client := proxy.Client()
	client.Jar, err = cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	send := func(method, path, body, origin, csrf string, want int) ([]byte, []*http.Cookie) {
		t.Helper()
		req, err := http.NewRequest(method, proxy.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Origin", origin)
		req.Header.Set("X-AppBox", "1")
		req.Header.Set("Content-Type", "application/json")
		if csrf != "" {
			req.Header.Set("X-CSRF", csrf)
		}
		response, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		data, err := io.ReadAll(response.Body)
		if err != nil || response.StatusCode != want {
			t.Fatalf("%s %s: got HTTP %d want %d, %v", method, path, response.StatusCode, want, err)
		}
		return data, response.Cookies()
	}
	checkCookie := func(cookies []*http.Cookie, revoked bool) {
		t.Helper()
		if len(cookies) != 1 || cookies[0].Name != "appbox" || !cookies[0].Secure || !cookies[0].HttpOnly ||
			cookies[0].SameSite != http.SameSiteStrictMode || (cookies[0].MaxAge < 0) != revoked {
			t.Fatal("missing or unsafe session cookie")
		}
	}
	body, cookies := send("POST", "/api/session", `{"user":"admin","password":"fixture-password","setup":true}`, proxy.URL, "", 200)
	checkCookie(cookies, false)
	var session struct{ CSRF string }
	if err := json.Unmarshal(body, &session); err != nil || session.CSRF == "" {
		t.Fatal("missing CSRF token")
	}
	if _, err := r.db.Exec("UPDATE sessions SET expires_at=?", time.Now().Unix()+30); err != nil {
		t.Fatal(err)
	}
	_, cookies = send("PUT", "/api/footer", `{"text":"saved via proxy","url":""}`, "https://hostile.example", session.CSRF, 403)
	if len(cookies) != 0 {
		t.Fatal("hostile origin reset the cookie")
	}
	_, cookies = send("PUT", "/api/footer", `{"text":"saved via proxy","url":""}`, proxy.URL, session.CSRF, 200)
	checkCookie(cookies, false)
	body, _ = send("GET", "/api/footer", "", proxy.URL, session.CSRF, 200)
	if !strings.Contains(string(body), "saved via proxy") {
		t.Fatal("proxy save was not persisted")
	}
	_, cookies = send("DELETE", "/api/session", "", proxy.URL, session.CSRF, 204)
	checkCookie(cookies, true)

	for _, tc := range []struct {
		name, remote, host, origin string
		proto                      []string
		forwarded                  string
		want                       int
	}{
		{"untrusted peer", "192.0.2.5:12345", "localhost", "https://localhost", []string{"https"}, "", 403},
		{"host spoof", "127.0.0.1:12345", "hostile.example", "https://localhost", []string{"https"}, "", 403},
		{"duplicates", "127.0.0.1:12345", "localhost", "https://localhost", []string{"https", "https"}, "", 400},
		{"combined", "127.0.0.1:12345", "localhost", "https://localhost", []string{"https,http"}, "", 400},
		{"invalid", "127.0.0.1:12345", "localhost", "https://localhost", []string{"ftp"}, "", 400},
		{"conflict", "127.0.0.1:12345", "localhost", "https://localhost", []string{"https"}, "proto=http", 400},
		{"plain LAN", "192.0.2.5:12345", "localhost", "http://localhost", nil, "", 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/api/session", nil)
			req.RemoteAddr, req.Host = tc.remote, tc.host
			req.Header.Set("Origin", tc.origin)
			req.Header.Set("X-AppBox", "1")
			req.Header.Set("X-Forwarded-Host", "localhost")
			req.Header.Set("X-Forwarded-For", "127.0.0.1")
			for _, proto := range tc.proto {
				req.Header.Add("X-Forwarded-Proto", proto)
			}
			if tc.forwarded != "" {
				req.Header.Set("Forwarded", tc.forwarded)
			}
			response := httptest.NewRecorder()
			r.ServeHTTP(response, req)
			if response.Code != tc.want {
				t.Errorf("got %d, want %d", response.Code, tc.want)
			}
		})
	}
}
