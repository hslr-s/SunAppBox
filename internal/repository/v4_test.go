package repository

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"

	"sun-appbox/internal/model"
)

func TestV3PackageMetadataMigration(t *testing.T) {
	root := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(root, "auth.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(existing)
	exec(`
 CREATE TABLE schema_migrations(version INTEGER PRIMARY KEY);
 INSERT INTO schema_migrations VALUES(1),(2),(3);
 CREATE TABLE admins(id INTEGER PRIMARY KEY,user TEXT,hash TEXT);
 CREATE TABLE apps(id TEXT PRIMARY KEY,added_order INTEGER,kind TEXT,owner_id TEXT,icon_id TEXT,trust_confirmed INTEGER,compatible INTEGER,website TEXT,name TEXT,icon TEXT,description TEXT,entry TEXT,warning INTEGER);
 `)
	exec(sqliteV3)
	for i := 0; i < 8; i++ {
		id := fmt.Sprintf("%08x-0000-4000-8000-000000000000", i)
		exec(`INSERT INTO apps(id,added_order,kind,owner_id,icon_id,trust_confirmed,compatible,website,name,icon,description,entry,warning) VALUES (?,?,'local','','',0,0,'','fixture','X','','index.html',0)`, id, i)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		d, err := Open(root, func(string, model.App) error { return nil })
		if err != nil {
			t.Fatal(err)
		}
		apps, err := d.Catalog()
		if err != nil || len(apps) != 8 {
			t.Fatal(len(apps), err)
		}
		ids := map[string]bool{}
		for id, app := range apps {
			if id != app.ID || app.AppID == nil || ids[*app.AppID] || app.Version != "1.0.0" || app.PackageSource != "legacy" || app.Revision != "" || app.CompatibleLocal || app.Entry != "index.html" || app.Icon != "X" {
				t.Fatal("legacy application fields changed or logical ID missing", id)
			}
			ids[*app.AppID] = true
		}
		if err = d.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
