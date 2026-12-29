package library

import (
	"encoding/json"
	"os"
	"testing"
)

func TestSiteHost(t *testing.T) {
	for _, s := range []string{"javascript:alert(1)", "data:text/html,X", "file:///index.html", "/path", "https:example.org", "http://", "https://@example.org", "http://x:y@example.org", "http://x\\@evil", "http://a b", "http://bad-.org", "http://invalid..org", "http://[example.org]", "http://127.1", "http://0x7f000001", "http://2130706433", "http://x:0", "http://x:65536"} {
		if SiteHost(s) != "" {
			t.Error(s)
		}
	}
	for _, s := range []string{"https://example.org/path?q=hello#top", "http://localhost:3000", "http://[::1]:5000", "http://127.0.0.1:5000"} {
		if SiteHost(s) == "" {
			t.Error(s)
		}
	}
}
func TestLegacyAndSite(t *testing.T) {
	root := t.TempDir()
	id := "12345678-1234-1234-1234-123456789012"
	data, _ := json.Marshal(map[string]App{id: {ID: id, Entry: "index.html"}})
	if err := os.WriteFile(root+"/catalog.json", data, 0600); err != nil {
		t.Fatal(err)
	}
	s, err := testStore(t, root)
	if err != nil || s.Apps[id].Kind != "local" {
		t.Fatal("legacy", err)
	}
	if err = s.AddSite(App{Name: "site", Website: "https://example.org"}); err != nil {
		t.Fatal(err)
	}
	s, err = testStore(t, root)
	if err != nil || len(s.Apps) != 2 {
		t.Fatal(err)
	}
	for key, a := range s.Apps {
		if key == id {
			continue
		}
		if s.Apps[id].AddedOrder != 0 || a.AddedOrder != 1 || a.Compatible || a.Kind != "online" || a.Website != "https://example.org" {
			t.Fatal(a)
		}
		a.Name = "renamed"
		a.AddedOrder = 100
		if err = s.Update(a); err != nil || s.Apps[key].AddedOrder != 1 {
			t.Fatal("edit changed order", err)
		}
		if err = os.Mkdir(s.Dir(key), 0700); err != nil {
			t.Fatal(err)
		}
		if err = s.Remove(key); err != nil {
			t.Fatal(err)
		}
		if _, err = os.Stat(s.Dir(key)); err != nil {
			t.Fatal("directory removed")
		}
	}
}

func testStore(t *testing.T, root string) (*Store, error) {
	db, e := OpenDatabase(root)
	if e != nil {
		return nil, e
	}
	t.Cleanup(func() { db.Close() })
	return NewStore(root, db)
}
