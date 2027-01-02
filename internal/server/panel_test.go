package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPanelSettingsCredentialsAndExactOrigin(t *testing.T) {
	root := t.TempDir()
	r, err := New("", root)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { r.Close() }()
	cookie, csrf := loginFixture(t, r)
	call := func(method, path, body, token string, status int) string {
		t.Helper()
		req := httptest.NewRequest(method, "http://127.0.0.1"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-AppBox", "1")
		req.Header.Set("X-CSRF", token)
		req.AddCookie(cookie)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s %s: %d", method, path, w.Code)
		}
		contents := w.Body.String()
		if strings.Contains(contents, "fixture-secret") {
			t.Fatal("returned configured token")
		}
		return contents
	}
	valid := `{"apiOrigin":"https://panel.example.org","panelOrigin":"http://192.168.99.5:8080","boxOrigin":"http://192.168.99.5:8300","token":"fixture-secret"}`
	call("PUT", "/api/panel", valid, "bad", 403)
	call("PUT", "/api/panel", strings.Replace(valid, "https://panel.example.org", "http://169.254.169.254", 1), csrf, 400)
	call("PUT", "/api/panel", valid, csrf, 200)
	call("PUT", "/api/panel", strings.Replace(valid, "https://panel.example.org", "https://new.example.org", 1), csrf, 200)
	call("PUT", "/api/panel", strings.Replace(valid, `"token":"fixture-secret"`, `"token":""`, 1), csrf, 400)
	call("PUT", "/api/panel", valid, csrf, 200)
	call("POST", "/api/panel/allow-origin", `{"origin":"https://unrelated.example.org"}`, csrf, 409)
	output := call("POST", "/api/panel/allow-origin", `{"origin":"http://192.168.99.5:8080"}`, csrf, 200)
	if !strings.Contains(output, `"allowed":true`) {
		t.Fatal("exact origin was not allowed")
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	r, err = New("", root)
	if err != nil {
		t.Fatal(err)
	}
	if got := call("GET", "/api/panel", "", csrf, 200); !strings.Contains(got, `"allowed":true`) {
		t.Fatal("settings lost on restart")
	}
}
func TestPanelCreateIdempotency(t *testing.T) {
	card := panelCard{OnlyName: "sunappbox_fixture_id", Title: "Fixture", URL: "http://192.168.99.5:8300/workspace?app=fixture&panel=1", Group: 2, OpenMethod: "modal", ShowTitle: true}
	var saved panelCard
	writes := 0
	modified := false
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" || r.URL.Path != "/openapi/v2/itemCards" || r.Header.Get("Cookie") != "" {
			t.Error("unexpected fixture request")
			w.WriteHeader(400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if r.Method == "POST" {
			var in panelCard
			if json.NewDecoder(r.Body).Decode(&in) != nil || in != card {
				t.Error("creation payload mismatch")
				w.WriteHeader(400)
				return
			}
			if saved.ID > 0 {
				w.WriteHeader(409)
				return
			}
			saved = in
			saved.ID = 5
			writes++
			w.WriteHeader(201)
		} else if r.Method != "GET" || r.URL.Query().Get("onlyName") != card.OnlyName {
			t.Error("unexpected reconciliation request")
			w.WriteHeader(400)
			return
		}
		out := saved
		if modified {
			out.Group++
		}
		_ = json.NewEncoder(w).Encode(out)
	}))
	defer mock.Close()
	client := panelClient{mock.URL, "test-token", mock.Client()}
	for _, want := range []int{201, 200, 409} {
		modified = want == 409
		got, err := client.create(context.Background(), card)
		if err != nil || got != want {
			t.Fatalf("got %d %v, want %d", got, err, want)
		}
	}
	if writes != 1 {
		t.Fatalf("created %d cards", writes)
	}
}

func TestPanelSameLANIPRequiresDifferentPort(t *testing.T) {
	req := httptest.NewRequest("GET", "http://192.168.99.5:18443", nil)
	for _, tc := range []struct {
		origin  string
		allowed bool
	}{
		{"http://192.168.99.5:13002", true},
		{"http://192.168.99.5:8300", false},
		{"https://192.168.99.5:18443", false},
		{"http://127.0.0.1:13002", false},
		{"http://169.254.169.254", false},
	} {
		target, err := panelTarget(tc.origin, "http://192.168.99.5:18443")
		if err == nil {
			_, err = pinPanelTarget(context.Background(), target, req, "127.0.0.1:8300")
		}
		if (err == nil) != tc.allowed {
			t.Errorf("%s: %v", tc.origin, err)
		}
	}
}
