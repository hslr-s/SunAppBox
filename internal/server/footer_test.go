package server

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFooterSettings(t *testing.T) {
	root := t.TempDir()
	open := func() *Router {
		t.Helper()
		r, err := New("", root)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { r.Close() })
		return r
	}
	r := open()
	cookie, csrf := loginFixture(t, r)
	call := func(method, token, body string, authenticated bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "http://127.0.0.1/api/footer", strings.NewReader(body))
		req.Header.Set("X-AppBox", "1")
		req.Header.Set("X-CSRF", token)
		if authenticated {
			req.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	for _, method := range []string{"GET", "PUT"} {
		if w := call(method, csrf, "", false); w.Code != 401 {
			t.Fatalf("unauthenticated %s returned %d", method, w.Code)
		}
		if w := call(method, "", "", true); w.Code != 403 {
			t.Fatalf("missing CSRF on %s returned %d", method, w.Code)
		}
	}
	check := func(w *httptest.ResponseRecorder, expected footerConfig) {
		t.Helper()
		var out footerConfig
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil || out != expected {
			t.Fatalf("footer got %d: %s, want %+v", w.Code, w.Body, expected)
		}
	}
	check(call("GET", csrf, "", true), footerConfig{})
	valid := footerConfig{"站点 <b>说明</b>", "https://example.org/about?lang=zh#details"}
	check(call("PUT", csrf, `{"text":" 站点 <b>说明</b> ","url":" https://example.org/about?lang=zh#details "}`, true), valid)
	for _, body := range []string{
		`null`, `{}`, `{"text":null,"url":""}`, `{"text":"x","url":"","extra":true}`,
		`{"text":"","url":"https://example.org"}`, `{"text":"line\nbreak","url":""}`,
		`{"text":"x","url":"javascript:alert(1)"}`, `{"text":"x","url":"//example.org"}`,
		`{"text":"x","url":"https://user:password@example.org"}`,
		`{"text":"x","url":"https://example.org:99999"}`, `{"text":"x","url":""} {}`,
		`{"text":"` + strings.Repeat("字", 161) + `","url":""}`,
	} {
		if w := call("PUT", csrf, body, true); w.Code != 400 {
			t.Fatalf("invalid footer returned %d: %s", w.Code, body)
		}
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	r = open()
	check(call("GET", csrf, "", true), valid)
	check(call("PUT", csrf, `{"text":"","url":""}`, true), footerConfig{})
	check(call("GET", csrf, "", true), footerConfig{})
}
