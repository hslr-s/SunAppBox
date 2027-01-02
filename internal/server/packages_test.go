package server

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
)

func TestPackageUpdateHTTP(t *testing.T) {
	f := newOpenAPIFixture(t, []string{"app:create"})
	archive := func(version, content string) []byte {
		return zipBody(t, map[string]string{
			"bundle/index.html": content,
			"bundle/app.json":   fmt.Sprintf(`{"appJsonVersion":"1.0","appId":"tester.sample","author":"tester","version":%q,"appInfo":{"appName":"Example"},"entry":"index.html"}`, version),
		})
	}
	send := func(route string, raw []byte, csrf bool) *httptest.ResponseRecorder {
		ct, body := multipartBody(t, nil, "test.zip", "application/zip", raw)
		r := httptest.NewRequest("POST", "http://127.0.0.1"+route, bytes.NewReader(body))
		r.Header.Set("Content-Type", ct)
		r.Header.Set("X-AppBox", "1")
		if csrf {
			r.Header.Set("X-CSRF", f.csrf)
		}
		r.AddCookie(f.cookie)
		w := httptest.NewRecorder()
		f.r.ServeHTTP(w, r)
		return w
	}
	require := func(w *httptest.ResponseRecorder, code int) {
		t.Helper()
		if w.Code != code {
			t.Fatalf("HTTP %d, want %d: %s", w.Code, code, w.Body)
		}
	}
	first := archive("1.0.0", "<p>old</p>")
	preview := send("/api/apps?mode=zip", first, true)
	require(preview, 200)
	var staged struct{ Digest string }
	if err := json.Unmarshal(preview.Body.Bytes(), &staged); err != nil || staged.Digest == "" {
		t.Fatal("missing digest", err)
	}
	install := "/api/apps?mode=zip&entry=bundle/index.html&digest=" + staged.Digest
	require(send(install, archive("1.0.0", "<p>changed</p>"), true), 409)
	created := send(install, first, true)
	require(created, 201)
	var app struct{ ID, Version, AppID string }
	if err := json.Unmarshal(created.Body.Bytes(), &app); err != nil || app.AppID != "tester.sample" {
		t.Fatal(app, err)
	}
	require(send(install, first, true), 409)
	currentURL := func() string {
		w := f.admin("GET", "/api/apps", nil)
		require(w, 200)
		var list []struct{ URL string }
		if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil || len(list) != 1 {
			t.Fatal(err, list)
		}
		return list[0].URL
	}
	serve := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", "http://127.0.0.1"+path, nil)
		w := httptest.NewRecorder()
		f.r.ServeHTTP(w, req)
		return w
	}
	oldURL := currentURL()
	if got := serve(oldURL).Body.String(); !strings.Contains(got, "old") {
		t.Fatal(got)
	}
	route := "/api/apps/" + app.ID + "/package?mode=zip"
	require(send(route, first, true), 409)
	future := zipBody(t, map[string]string{
		"index.html": "<p>future</p>",
		"app.json":   `{"appJsonVersion":"2.0","version":"1.1.0","author":"tester","appId":"tester.sample","future":true}`,
	})
	for _, path := range []string{"/api/apps?mode=zip", route, route + "&confirm=true"} {
		w := send(path, future, true)
		require(w, 422)
		if !strings.Contains(w.Body.String(), "unsupportedManifestVersion") {
			t.Fatal(w.Body.String())
		}
	}
	if got := serve(oldURL).Body.String(); !strings.Contains(got, "old") {
		t.Fatal(got)
	}

	second := archive("1.1.0", "<p>new</p>")
	require(send(route, second, false), 403)
	p := send(route, second, true)
	require(p, 200)
	if err := json.Unmarshal(p.Body.Bytes(), &staged); err != nil {
		t.Fatal(err)
	}
	commit := route + "&confirm=true&previousVersion=1.0.0&digest=" + url.QueryEscape(staged.Digest)
	db, err := sql.Open("sqlite", filepath.Join(f.root, "auth.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec("CREATE TRIGGER fail_revision BEFORE UPDATE OF revision ON apps BEGIN SELECT RAISE(ABORT,'fixture fail'); END"); err != nil {
		t.Fatal(err)
	}
	require(send(commit, second, true), 503)
	if got := serve(oldURL).Body.String(); !strings.Contains(got, "old") {
		t.Fatal(got)
	}
	if _, err = db.Exec("DROP TRIGGER fail_revision"); err != nil {
		t.Fatal(err)
	}
	require(send(commit, second, true), 200)
	require(serve(oldURL), 403)
	if got := serve(currentURL()).Body.String(); !strings.Contains(got, "new") {
		t.Fatal(got)
	}
	require(send(commit, second, true), 409)
	plain := zipBody(t, map[string]string{"index.html": "<p>plain</p>"})
	draft := send("/api/apps?mode=zip&name=Plain", plain, true)
	require(draft, 200)
	if err := json.Unmarshal(draft.Body.Bytes(), &staged); err != nil {
		t.Fatal(err)
	}
	w := send("/api/apps?mode=zip&name=Plain&entry=index.html&appId=local.plain&digest="+staged.Digest, plain, true)
	require(w, 201)
	if err := json.Unmarshal(w.Body.Bytes(), &app); err != nil || app.Version != "1.0.0" || app.AppID != "local.plain" {
		t.Fatal(app, err)
	}
	newer := zipBody(t, map[string]string{"index.html": "<p>plain updated</p>"})
	route = "/api/apps/" + app.ID + "/package?mode=zip"
	w = send(route, newer, true)
	require(w, 200)
	if err := json.Unmarshal(w.Body.Bytes(), &staged); err != nil {
		t.Fatal(err)
	}
	w = send(route+"&confirm=true&previousVersion=1.0.0&digest="+staged.Digest, newer, true)
	require(w, 200)
	var updated struct{ ID, AppID, Version string }
	if err := json.Unmarshal(w.Body.Bytes(), &updated); err != nil || updated.ID != app.ID || updated.AppID != app.AppID || updated.Version != "1.0.1" {
		t.Fatal(updated, err)
	}
}
