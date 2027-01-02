package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"sun-appbox/internal/model"
)

func TestFramePolicyUnrestricted(t *testing.T) {
	raw := `["same-origin","forms","local-storage","top-navigation"]`
	for _, a := range []model.App{
		{Kind: "local", CompatibleLocal: true},
		{Kind: "online", Compatible: true, TrustConfirmed: true},
		{Kind: "online", Compatible: true, TrustConfirmed: true, FramePermissions: &raw},
	} {
		if p := framePolicy(a); p.Sandbox != "" || p.Allow != "" || len(p.Selected) != 0 || len(p.Available) != 0 || p.Custom {
			t.Fatalf("frame policy must be unrestricted: %+v", p)
		}
	}
}

func TestFramePermissionsAPI(t *testing.T) {
	root := t.TempDir()
	open := func() *Router {
		r, err := New("", root)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	r := open()
	defer func() { r.Close() }()
	cookie, csrf := loginFixture(t, r)
	call := func(method, path, body string, cookie *http.Cookie, token string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "http://127.0.0.1"+path, strings.NewReader(body))
		req.Header.Set("X-AppBox", "1")
		req.Header.Set("X-CSRF", token)
		if cookie != nil {
			req.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s returned %d: %s", method, path, w.Code, w.Body)
		}
		return w
	}
	call("POST", "/api/sites", `{"name":"site","website":"https://example.invalid/","Compatible":true,"TrustConfirmed":true}`, cookie, csrf, 201)
	type card struct {
		ID    string
		Frame frameSettings
	}
	id := readFrameCard[card](t, call("GET", "/api/apps", "", cookie, csrf, 200)).ID
	path := "/api/apps/" + id + "/frame-permissions"
	call("PUT", path, `{}`, nil, csrf, 401)
	call("PUT", path, `{}`, cookie, "bad", 403)
	call("PUT", path, `{}`, cookie, csrf, 204)
	if p := readFrameCard[card](t, call("GET", "/api/apps", "", cookie, csrf, 200)).Frame; p.Sandbox != "" || p.Allow != "" {
		t.Fatalf("frame policy must remain unrestricted: %+v", p)
	}
}

func readFrameCard[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var cards []T
	if err := json.Unmarshal(w.Body.Bytes(), &cards); err != nil || len(cards) != 1 {
		t.Fatalf("expected one card, got %s", w.Body)
	}
	return cards[0]
}
