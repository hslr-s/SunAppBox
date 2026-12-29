package server

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"sun-appbox/internal/library"
	"testing"
)

func TestWorkspaces(t *testing.T) {
	dir := t.TempDir()
	store, err := testCatalog(t, dir)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.AddSite(library.App{Name: "demo", Website: "https://example.org"}); err != nil {
		t.Fatal(err)
	}
	var id string
	for key := range store.Apps {
		id = key
	}
	r, err := New("", dir)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	var auth struct{ CSRF string }
	var cookie string
	call := func(method, path string, body any, status int) string {
		t.Helper()
		data, _ := json.Marshal(body)
		req := httptest.NewRequest(method, "http://localhost/api/"+path, strings.NewReader(string(data)))
		req.Header.Set("X-AppBox", "1")
		req.Header.Set("Cookie", cookie)
		req.Header.Set("X-CSRF", auth.CSRF)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s %s %d want %d", method, path, w.Code, status)
		}
		if path == "session" {
			cookie = w.Result().Cookies()[0].String()
			cookie = strings.Split(cookie, ";")[0]
		}
		return w.Body.String()
	}
	call("GET", "desks", nil, 401)
	session := call("POST", "session", map[string]any{"user": "t", "password": "fixture", "setup": true}, 200)
	call("POST", "desks", nil, 403)
	if err = json.Unmarshal([]byte(session), &auth); err != nil {
		t.Fatal(err)
	}
	var l layout
	l.Grid.X = 50
	l.Grid.Y = 60
	l.Columns.Widths = map[string][]float64{"2": {300, 500}}
	l.IDs = []string{id}
	for _, change := range []func(*layout){
		func(x *layout) { x.Grid.X2 = 20; x.Grid.Y2 = 70 },
		func(x *layout) { x.Grid.Y2 = -1 },
		func(x *layout) { x.Grid.X2 = 100 },
		func(x *layout) { x.Grid.X = 101 }, func(x *layout) { x.IDs = []string{id, id} }, func(x *layout) { x.Max = "missing" }, func(x *layout) { x.IDs = []string{"missing"} }, func(x *layout) { x.Columns.Widths = map[string][]float64{"2": {-2, 1}} }, func(x *layout) { x.IDs = make([]string, 33) },
	} {
		bad := l
		change(&bad)
		call("POST", "desks", desk{Name: "test", Layout: bad}, 400)
	}
	call("POST", "desks", desk{Name: "  ", Layout: l}, 400)
	l.Grid.X2 = 68
	l.Max = id
	var saved desk
	if err = json.Unmarshal([]byte(call("POST", "desks", desk{Name: "test", Layout: l}, 200)), &saved); err != nil {
		t.Fatal(err)
	}
	if saved.Layout.Max != "" {
		t.Fatal("zoom persisted")
	}
	call("PUT", "desks", saved, 200)
	call("PUT", "desks", saved, 409)
	call("DELETE", "apps/"+id, nil, 204)
	var rows []desk
	if err = json.Unmarshal([]byte(call("GET", "desks", nil, 200)), &rows); err != nil || len(rows) != 1 || rows[0].Layout.Grid.X2 != 68 || !rows[0].Missing || len(rows[0].Layout.IDs) != 0 {
		t.Fatal("missing app not pruned")
	}
}

func testCatalog(t *testing.T, root string) (*library.Store, error) {
	db, e := library.OpenDatabase(root)
	if e != nil {
		return nil, e
	}
	t.Cleanup(func() { db.Close() })
	return library.NewStore(root, db)
}
