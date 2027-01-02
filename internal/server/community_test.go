package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"sun-appbox/internal/config"
)

func TestCommunityLifecycle(t *testing.T) {
	root := t.TempDir()
	db, err := openSessions(root)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	server := gin.New()
	pkg := func(version string) []byte {
		return zipBody(t, map[string]string{"index.html": "<p>" + version + "</p>", "app.json": fmt.Sprintf(`{"appJsonVersion":"1.10","appId":"fixture.example","author":"fixture","extra":true,"version":%q,"appInfo":{"appName":"Example"},"entry":"index.html"}`, version)})
	}
	entry := communityApp{ID: "fixture.example", Name: "Example", Author: "fixture", Version: "1.0.0", URL: "https://github.com/fixture/sunappbox-app-example/releases/download/v1/example.zip"}
	archive := pkg(entry.Version)
	entry.SHA256 = fmt.Sprintf("%x", sha256.Sum256(archive))
	status := 200
	catalogCalls := 0
	downloadCalls := 0
	failDownloadOnce := true
	store := newCommunity("", "")
	store.source = "https://index.example.org/catalog.json"
	store.fetch = func(_ context.Context, raw, _ string, github bool, headers http.Header) (*http.Response, error) {
		if github {
			downloadCalls++
			if failDownloadOnce {
				failDownloadOnce = false
				return &http.Response{StatusCode: 502, Body: io.NopCloser(strings.NewReader("retry"))}, nil
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(archive))}, nil
		}
		catalogCalls++
		if catalogCalls > 1 && headers.Get("If-None-Match") != "fixture" {
			t.Fatal("missing conditional header")
		}
		if raw != store.source {
			t.Fatal("unexpected catalog target")
		}
		payload, _ := json.Marshal(communityIndex{1, []communityApp{entry}})
		resp := &http.Response{StatusCode: status, Body: io.NopCloser(bytes.NewReader(payload)), Header: make(http.Header)}
		resp.Header.Set("ETag", "fixture")
		return resp, nil
	}
	cfg, err := config.Load(config.Options{DisableDefaultFile: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := mount(server, root, db, &embedState{}, store, cfg); err != nil {
		t.Fatal(err)
	}
	var cookie *http.Cookie
	var csrf string
	send := func(method, path string, body any, want int) *httptest.ResponseRecorder {
		t.Helper()
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(method, path, bytes.NewReader(raw))
		req.Header.Set("X-AppBox", "1")
		req.Header.Set("X-CSRF", csrf)
		req.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			req.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		server.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s: %d want %d: %s", method, path, w.Code, want, w.Body)
		}
		return w
	}
	send("GET", "/api/community", nil, 401)
	login := send("POST", "/api/session", gin.H{"setup": true, "user": "fixture", "password": "123"}, 200)
	cookie = login.Result().Cookies()[0]
	var session struct{ CSRF string }
	if err := json.Unmarshal(login.Body.Bytes(), &session); err != nil {
		t.Fatal(err)
	}
	csrf = session.CSRF
	send("GET", "/api/community", nil, 200)
	send("POST", "/api/community/refresh", nil, 200)
	if catalogCalls != 1 {
		t.Fatal("refresh not limited")
	}
	store.lastAttempt = time.Time{}
	status = 304
	send("POST", "/api/community/refresh", nil, 200)
	if store.stale {
		t.Fatal("304 marked stale")
	}
	store.lastAttempt = time.Time{}
	status = 503
	send("POST", "/api/community/refresh", nil, 200)
	if !store.stale || len(store.apps) != 1 {
		t.Fatal("lost cache")
	}
	input := gin.H{"appId": entry.ID, "sha256": entry.SHA256}
	send("POST", "/api/community/install", input, 400)
	input["trusted"] = true
	auth := csrf
	csrf = ""
	send("POST", "/api/community/install", input, 403)
	csrf = auth
	publish := func(pkg []byte) {
		archive = pkg
		entry.SHA256 = fmt.Sprintf("%x", sha256.Sum256(pkg))
		input["sha256"] = entry.SHA256
		store.lastAttempt = time.Time{}
		status = 200
		send("POST", "/api/community/refresh", nil, 200)
	}
	rejectFuture := func() {
		future := zipBody(t, map[string]string{
			"index.html": "<p>future</p>",
			"app.json":   fmt.Sprintf(`{"appJsonVersion":"2.0","appId":"fixture.example","author":"fixture","version":%q,"future":true}`, entry.Version),
		})
		publish(future)
		w := send("POST", "/api/community/install", input, 422)
		if !strings.Contains(w.Body.String(), "unsupportedManifestVersion") {
			t.Fatal(w.Body.String())
		}
	}
	originalArchive := archive
	rejectFuture()
	publish(originalArchive)
	downloadCalls = 0
	failDownloadOnce = true
	first := send("POST", "/api/community/install", input, 201)
	if !strings.Contains(first.Body.String(), "NEWER_MANIFEST_MINOR") {
		t.Fatal(first.Body.String())
	}
	if downloadCalls != 2 {
		t.Fatal("expected one retry for upstream 502")
	}
	var installed struct{ ID string }
	if err := json.Unmarshal(first.Body.Bytes(), &installed); err != nil || installed.ID == "" {
		t.Fatal(first.Body.String())
	}
	send("POST", "/api/community/install", input, 409)
	input["installationId"], input["previousVersion"] = installed.ID, "1.0.0"
	entry.Version = "1.1.0"
	archive = pkg(entry.Version)
	validArchive := archive
	entry.SHA256 = fmt.Sprintf("%x", sha256.Sum256(archive))
	input["sha256"] = entry.SHA256
	store.lastAttempt = time.Time{}
	status = 200
	send("POST", "/api/community/refresh", nil, 200)
	serve := func(version string) {
		t.Helper()
		var apps []struct{ ID, Version, URL string }
		w := send("GET", "/api/apps", nil, 200)
		if err := json.Unmarshal(w.Body.Bytes(), &apps); err != nil || len(apps) != 1 || apps[0].ID != installed.ID || apps[0].Version != version {
			t.Fatal(w.Body.String())
		}
		if w := send("GET", apps[0].URL, nil, 200); !strings.Contains(w.Body.String(), version) {
			t.Fatal("wrong live package")
		}
		url := strings.TrimSuffix(apps[0].URL, "index.html") + "app.json"
		manifest := send("GET", url, nil, 200).Body.String()
		if strings.Contains(manifest, `"extra"`) || !strings.Contains(manifest, `"1.10"`) {
			t.Fatal("unknown fields were persisted or the protocol version was lost")
		}
	}
	archive = []byte("tampered")
	before := downloadCalls
	bad := send("POST", "/api/community/install", input, 502)
	if downloadCalls != before+1 || !strings.Contains(bad.Body.String(), "storeIntegrity") {
		t.Fatal("bad digest was retried or not distinguished")
	}
	serve("1.0.0")
	rejectFuture()
	serve("1.0.0")
	publish(validArchive)
	updated := send("POST", "/api/community/install", input, 200)
	if !strings.Contains(updated.Body.String(), "NEWER_MANIFEST_MINOR") {
		t.Fatal(updated.Body.String())
	}
	serve("1.1.0")
	send("POST", "/api/community/install", input, 409)
}

func TestCommunityRejectsUnsafeTargets(t *testing.T) {
	for _, raw := range []string{
		"http://github.com/a/sunappbox-app-x/releases/download/v1/a.zip",
		"https://github.com.evil.invalid/a/sunappbox-app-x/releases/download/v1/a.zip",
		"https://user@github.com/a/sunappbox-app-x/releases/download/v1/a.zip",
		"https://github.com/a/sunappbox-app-x/archive/refs/heads/main.zip",
		"https://github.com/a/sunappbox-app-x/releases/download/v1/a.zip?token=x",
	} {
		if isReleaseURL(raw) {
			t.Fatal(raw)
		}
	}
	if _, err := communityFetch(context.Background(), "https://127.0.0.1/catalog.json", "localhost", false, nil); err == nil {
		t.Fatal("accepted loopback")
	}
}

func TestCommunitySettingsAndFreshness(t *testing.T) {
	t.Setenv("APPBOX_STORE_CATALOG", "https://index.example.org/catalog.json")
	t.Setenv("APPBOX_STORE_ACCELERATOR", "https://proxy.example.org/download")
	f := newOpenAPIFixture(t, []string{scopeRead})
	const route = "/api/community/settings"
	status := func(w *httptest.ResponseRecorder, code int) {
		t.Helper()
		if w.Code != code {
			t.Fatalf("HTTP %d want %d: %s", w.Code, code, w.Body)
		}
	}
	env := f.admin("GET", route, nil)
	status(env, 200)
	if !strings.Contains(env.Body.String(), "proxy.example.org") {
		t.Fatal("missing environment fallback")
	}
	for _, body := range []string{
		`{"catalogUrl":"http://example.org/index","acceleratorUrl":""}`,
		`{"catalogUrl":"https://127.0.0.1/index","acceleratorUrl":""}`,
		`{"catalogUrl":"https://user:secret@example.org/index","acceleratorUrl":""}`,
		`{"catalogUrl":"https://example.org/index","acceleratorUrl":"https://example.org/?token=x"}`,
		`{"catalogUrl":"https://example.org/index"}`,
	} {
		status(f.admin("PUT", route, []byte(body)), 400)
	}
	req := httptest.NewRequest("DELETE", "http://127.0.0.1"+route, nil)
	req.Header.Set("X-AppBox", "1")
	w := httptest.NewRecorder()
	f.r.ServeHTTP(w, req)
	status(w, 401)
	req.AddCookie(f.cookie)
	w = httptest.NewRecorder()
	f.r.ServeHTTP(w, req)
	status(w, 403)

	const custom = `{"catalogUrl":"https://custom.example.org/catalog.json","acceleratorUrl":""}`
	status(f.admin("PUT", route, []byte(custom)), 200)
	s := newCommunity("", "")
	if err := s.loadSettings(f.root); err != nil || s.source != "https://custom.example.org/catalog.json" || s.accelerator != "" {
		t.Fatalf("custom settings did not persist: %v", err)
	}
	attempts := 0
	failFetch := false
	s.fetch = func(_ context.Context, raw, _ string, _ bool, headers http.Header) (*http.Response, error) {
		attempts++
		if raw != s.source {
			t.Fatal("wrong index URL")
		}
		if failFetch {
			if headers.Get("If-None-Match") != "fresh" {
				t.Fatal("missing validator")
			}
			return nil, fmt.Errorf("fixture offline")
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Etag": []string{"fresh"}},
			Body: io.NopCloser(strings.NewReader(`{"schemaVersion":1,"apps":[]}`))}, nil
	}
	ctx := context.Background()
	s.refresh(ctx, "localhost", false)
	s.lastAttempt = time.Now().Add(-time.Minute)
	s.refresh(ctx, "localhost", false)
	if attempts != 1 || s.apps == nil || s.stale {
		t.Fatal("an empty index must remain cached during its TTL")
	}
	s.lastSuccess = time.Now().Add(-time.Hour - time.Second)
	failFetch = true
	s.refresh(ctx, "localhost", false)
	s.refresh(ctx, "localhost", true)
	if attempts != 2 || !s.stale || s.apps == nil {
		t.Fatal("failed refresh must preserve cache and be rate limited")
	}
	if err := s.saveSettings(communitySettings{CatalogURL: officialCatalog}); err != nil {
		t.Fatal(err)
	}
	if s.apps != nil || s.stale || s.etag != "" || !s.lastAttempt.IsZero() || !s.lastSuccess.IsZero() {
		t.Fatal("old address cache leaked after change")
	}
	status(f.admin("PUT", route, []byte(custom)), 200)
	status(f.admin("DELETE", route, nil), 200)
	s = newCommunity("", "")
	if err := s.loadSettings(f.root); err != nil || s.source != officialCatalog || s.accelerator != "" {
		t.Fatalf("defaults did not override environment after restart: %v", err)
	}
}

func TestCommunityIconURL(t *testing.T) {
	const asset = "https://github.com/fixture/sunappbox-app-example/releases/download/v1/sunappbox-app.zip"
	const icon = "https://raw.githubusercontent.com/fixture/sunappbox-app-example/1234567890123456789012345678901234567890/icon.png"
	if !isCommunityIcon(asset, icon) {
		t.Fatal("expected immutable PNG in release repository")
	}
	for _, invalid := range []string{
		strings.Replace(icon, "/fixture/", "/other/", 1),
		strings.Replace(icon, "raw.githubusercontent.com", "example.org", 1),
		strings.Replace(icon, "/icon.png", "/icon.svg", 1),
		strings.Replace(icon, "1234567890123456789012345678901234567890", "main", 1),
		icon + "?query",
	} {
		if isCommunityIcon(asset, invalid) {
			t.Fatalf("unexpected accepted icon URL: %s", invalid)
		}
	}
}

func TestCommunityOfficialProvenance(t *testing.T) {
	const asset = "https://github.com/SunAppBox/sunappbox-app-example/releases/download/v1/sunappbox-app.zip"
	for _, tc := range []struct {
		name, source, author, url string
		want                      bool
	}{
		{"official", officialCatalog, "SunAppBox", asset, true},
		{"case-insensitive", officialCatalog, "sunappbox", strings.Replace(asset, "SunAppBox/", "SUNAPPBOX/", 1), true},
		{"author spoof", officialCatalog, "sunappbox", strings.Replace(asset, "SunAppBox/", "other/", 1), false},
		{"third-party author", officialCatalog, "someone", asset, false},
		{"custom index", "https://example.org/catalog.json", "sunappbox", asset, false},
		{"different Pages path", "https://sunappbox.github.io/test/catalog.json", "sunappbox", asset, false},
		{"lookalike host", officialCatalog, "sunappbox", strings.Replace(asset, "github.com/", "github.com.example.org/", 1), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := officialCommunityApp(tc.source, communityApp{Author: tc.author, URL: tc.url}); got != tc.want {
				t.Fatalf("official=%v, want %v", got, tc.want)
			}
		})
	}
}
