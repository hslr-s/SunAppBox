package server

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenAPIPackageLifecycle(t *testing.T) {
	f := newOpenAPIFixture(t, []string{scopeCreate, scopeRead, scopePackage, scopeUpdate, scopeCompatibility, scopeNetwork})
	_, other := f.createPrincipal("other", []string{scopeRead, scopePackage, scopeNetwork})
	_, legacy := f.createPrincipal("legacy", []string{scopeCreate, scopeUpdate})
	const apps = "/openapi/v1/apps"
	check := func(args []byte, out any) {
		t.Helper()
		if err := json.Unmarshal(args, out); err != nil {
			t.Fatal(err)
		}
	}
	send := func(route, token, key string, fields map[string]string, version string) {
		t.Helper()
		pkg := zipBody(t, map[string]string{"index.html": "<p>" + version + "</p>", "app.json": fmt.Sprintf(`{"appJsonVersion":"1.1","optional":{},"version":%q,"author":"fixture","appId":"fixture.native","appInfo":{"appName":"Fixture"},"entry":"index.html"}`, version)})
		ct, body := multipartBody(t, fields, "native.zip", "application/zip", pkg)
		w := f.call("POST", route, token, key, ct, body, nil)
		if route == apps {
			if w.Code != 201 || !strings.Contains(w.Body.String(), "NEWER_MANIFEST_MINOR") {
				t.Fatal("create", w.Code, w.Body.String())
			}
		}
	}
	send(apps, f.token, "auto", map[string]string{"kind": "local"}, "1.0.0")
	list := f.call("GET", apps, f.token, "", "", nil, nil)
	if list.Code != 200 {
		t.Fatal(list.Code, list.Body.String())
	}
	var resources struct{ Apps []createdApp }
	check(list.Body.Bytes(), &resources)
	if len(resources.Apps) != 1 {
		t.Fatal("query length")
	}
	first := resources.Apps[0]
	if first.LogicalAppID == nil || *first.LogicalAppID != "fixture.native" || first.Source != "native" || first.Version != "1.0.0" {
		t.Fatal("missing package identity")
	}
	route := apps + "/" + first.AppID
	future := zipBody(t, map[string]string{
		"index.html": "<p>future</p>",
		"app.json":   `{"appJsonVersion":"2.0","version":"1.1.0","author":"fixture","appId":"fixture.native","future":true}`,
	})
	for _, attempt := range []struct {
		path   string
		fields map[string]string
	}{
		{apps, map[string]string{"kind": "local"}},
		{route + "/package", map[string]string{"preview": "true"}},
		{route + "/package", map[string]string{"previousVersion": "1.0.0", "digest": strings.Repeat("a", 64)}},
	} {
		ct, body := multipartBody(t, attempt.fields, "future.zip", "application/zip", future)
		assertProblem(t, f.call("POST", attempt.path, f.token, "auto", ct, body, nil), 422, "UNSUPPORTED_MANIFEST_VERSION")
	}
	var after createdApp
	check(f.call("GET", route, f.token, "", "", nil, nil).Body.Bytes(), &after)
	if after.Version != "1.0.0" || after.AppID != first.AppID {
		t.Fatal("future manifest changed old record")
	}

	assertProblem(t, f.call("GET", route, other, "", "", nil, nil), 404, "APP_NOT_FOUND")
	assertProblem(t, f.call("GET", apps, legacy, "", "", nil, nil), 403, "INSUFFICIENT_SCOPE")
	assertProblem(t, f.call("GET", apps+"/fixture.native", f.token, "", "", nil, nil), 400, "INVALID_REQUEST")
	assertProblem(t, f.call("PUT", route+"/network", legacy, "auto", "application/json", []byte(`{"enabled":false,"origins":[]}`), nil), 403, "INSUFFICIENT_SCOPE")
	w := f.call("PUT", route+"/network", f.token, "auto", "application/json", []byte(`{"enabled":true,"origins":["https://example.org"]}`), nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	snapshot := w.Body.String()
	w = f.call("PATCH", route, f.token, "auto", "application/json", []byte(`{"compatibleLocal":true,"name":"Edited"}`), nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	pkg := zipBody(t, map[string]string{"index.html": "<p>new</p>", "app.json": `{"appJsonVersion":"1.10","optional":{},"version":"1.1.0","author":"fixture","appId":"fixture.native","appInfo":{"appName":"Package name"},"entry":"index.html"}`})
	ct, body := multipartBody(t, map[string]string{"preview": "true"}, "new.zip", "application/zip", pkg)
	assertProblem(t, f.call("POST", route+"/package", legacy, "auto", ct, body, nil), 403, "INSUFFICIENT_SCOPE")
	assertProblem(t, f.call("POST", route+"/package", other, "auto", ct, body, nil), 404, "APP_NOT_FOUND")
	w = f.call("POST", route+"/package", f.token, "auto", ct, body, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var preview struct{ Digest, OldVersion, NewVersion string }
	check(w.Body.Bytes(), &preview)
	if !strings.Contains(w.Body.String(), "NEWER_MANIFEST_MINOR") || preview.OldVersion != "1.0.0" || preview.NewVersion != "1.1.0" || preview.Digest == "" {
		t.Fatal(preview)
	}
	ct, body = multipartBody(t, map[string]string{"previousVersion": "0.1.0", "digest": preview.Digest}, "new.zip", "application/zip", pkg)
	assertProblem(t, f.call("POST", route+"/package", f.token, "auto", ct, body, nil), 409, "PACKAGE_CHANGED")
	ct, body = multipartBody(t, map[string]string{"previousVersion": preview.OldVersion, "digest": preview.Digest}, "new.zip", "application/zip", pkg)
	const key = "885f7ea1-922f-4c6a-9a4a-3f7dbc11a1de"
	db, err := sql.Open("sqlite", filepath.Join(f.root, "auth.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	runURL := func() string {
		var rows []struct{ URL string }
		check(f.admin("GET", "/api/apps", nil).Body.Bytes(), &rows)
		if len(rows) != 1 {
			t.Fatal("wrong app count")
		}
		return rows[0].URL
	}
	oldURL := runURL()
	if _, err = db.Exec("CREATE TRIGGER fail_api_package BEFORE UPDATE OF revision ON apps BEGIN SELECT RAISE(ABORT,'fixture fail'); END"); err != nil {
		t.Fatal(err)
	}
	assertProblem(t, f.call("POST", route+"/package", f.token, key, ct, body, nil), 503, "UNAVAILABLE")
	if runURL() != oldURL {
		t.Fatal("failed upgrade revoked the old runtime")
	}
	served := httptest.NewRecorder()
	f.r.ServeHTTP(served, httptest.NewRequest("GET", "http://127.0.0.1"+oldURL, nil))
	if served.Code != 200 || !strings.Contains(served.Body.String(), "1.0.0") {
		t.Fatal("old package is unavailable")
	}
	if _, err = db.Exec("DROP TRIGGER fail_api_package"); err != nil {
		t.Fatal(err)
	}
	w = f.call("POST", route+"/package", f.token, key, ct, body, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var updated createdApp
	check(w.Body.Bytes(), &updated)
	if !contains(updated.Warnings, "NEWER_MANIFEST_MINOR") || updated.AppID != first.AppID || updated.Version != "1.1.0" || updated.Name != "Edited" || !updated.CompatibleLocal {
		t.Fatal(updated)
	}
	replay := f.call("POST", route+"/package", f.token, key, ct, body, nil)
	if replay.Code != 200 || replay.Body.String() != w.Body.String() {
		t.Fatal("not replayed")
	}
	if w = f.call("GET", route+"/network", f.token, "", "", nil, nil); w.Code != 200 || w.Body.String() != snapshot {
		t.Fatal("network policy changed")
	}
	if w = f.call("GET", route, f.token, "", "", nil, nil); w.Code != 200 {
		t.Fatal(w.Code)
	}
	// A token with old metadata scope cannot acquire the new download capability,
	// even when it owns the target application.
	ct, body = multipartBody(t, map[string]string{"kind": "local", "name": "Plain", "logicalAppID": "local.plain"}, "plain.html", "text/html", []byte("<p>plain</p>"))
	w = f.call("POST", apps, legacy, "auto", ct, body, nil)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	var plain createdApp
	check(w.Body.Bytes(), &plain)
	assertProblem(t, f.call("PATCH", apps+"/"+plain.AppID, legacy, "auto", "application/json", []byte(`{"compatibleLocal":true}`), nil), 403, "INSUFFICIENT_SCOPE")
	ct, body = multipartBody(t, map[string]string{"kind": "local", "name": "Owned plain", "logicalAppID": "local.owned"}, "plain.html", "text/html", []byte("<p>plain</p>"))
	w = f.call("POST", apps, f.token, "auto", ct, body, nil)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	var owned createdApp
	check(w.Body.Bytes(), &owned)
	plainRoute := apps + "/" + owned.AppID + "/package"
	newer := []byte("<p>plain v2</p>")
	ct, body = multipartBody(t, map[string]string{"preview": "true"}, "plain.html", "text/html", newer)
	w = f.call("POST", plainRoute, f.token, "auto", ct, body, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	check(w.Body.Bytes(), &preview)
	if preview.NewVersion != "1.0.1" {
		t.Fatal(preview)
	}
	ct, body = multipartBody(t, map[string]string{"previousVersion": preview.OldVersion, "digest": preview.Digest}, "plain.html", "text/html", newer)
	w = f.call("POST", plainRoute, f.token, "auto", ct, body, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	check(w.Body.Bytes(), &updated)
	if updated.AppID != owned.AppID || updated.Version != "1.0.1" || updated.LogicalAppID == nil || *updated.LogicalAppID != "local.owned" {
		t.Fatal(updated)
	}
	tokenID, _, _ := strings.Cut(f.token, ".")
	if w = f.admin("POST", "/api/tokens/"+tokenID+"/revoke", nil); w.Code != 204 {
		t.Fatal("revoke", w.Code)
	}
	assertProblem(t, f.call("GET", route, f.token, "", "", nil, nil), 401, "INVALID_TOKEN")

}
