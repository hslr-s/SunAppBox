package repository

import (
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sun-appbox/internal/model"
	"testing"
)

func TestUpgradeRollbackAndRestart(t *testing.T) {
	root := t.TempDir()
	const id = "33333333-3333-4333-8333-333333333333"
	legacy, err := sql.Open("sqlite", filepath.Join(root, "auth.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = legacy.Exec(existing); err != nil {
		t.Fatal(err)
	}
	_, err = legacy.Exec(`
 INSERT INTO workspaces VALUES(7,3,'demo','{"IDs":[]}');
 UPDATE embed_settings SET enabled=1,origins='["https://example.org"]';
 INSERT INTO sessions VALUES(zeroblob(32),'fixture',1,4102444800);
 INSERT INTO api_principals VALUES('33333333-3333-4333-8333-333333333333','AI',1);
 INSERT INTO api_tokens SELECT id,id,zeroblob(32),'[]',1,4102444800,NULL FROM api_principals;
 INSERT INTO api_icons SELECT id,id,zeroblob(32),32,32,1,1 FROM api_principals;
 INSERT INTO api_idempotency SELECT id,'POST','/apps','k',zeroblob(32),'succeeded',201,NULL,id,1,4102444800 FROM api_principals;`)
	if err != nil {
		t.Fatal(err)
	}
	defer legacy.Close()
	write := func(file, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, file), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("admin.json", `{"User":"fixture","Hash":"old-hash"}`)
	write("catalog.json", "{")
	check := func(k string, a model.App) error {
		if k != a.ID {
			return errors.New("bad ID")
		}
		return nil
	}
	if db, e := Open(root, check); e == nil {
		db.Close()
		t.Fatal("corrupt input accepted")
	}
	var count int
	if err := legacy.QueryRow("SELECT count(*) FROM sqlite_master WHERE name IN ('apps','admins','schema_migrations')").Scan(&count); err != nil || count != 0 {
		t.Fatal("partial migration", err)
	}
	app := model.App{ID: id, Name: "demo", Kind: "online", OwnerID: id, IconID: id, Compatible: true, TrustConfirmed: true, Website: "https://example.org", AddedOrder: 5}
	data, _ := json.Marshal(map[string]model.App{id: app})
	write("catalog.json", string(data))
	db, err := Open(root, check)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := db.Catalog()
	if err != nil || rows[id] != app {
		t.Fatal("app changed", err)
	}
	for _, table := range []any{&model.APIToken{}, &model.APIPrincipal{}, &model.APIIcon{}, &model.APIIdempotency{}, &model.Session{}, &model.Workspace{}, &model.EmbedSettings{}} {
		var n int64
		if err := db.orm.Model(table).Count(&n).Error; err != nil || n != 1 {
			t.Fatalf("lost %T: %v", table, err)
		}
	}
	if cfg, e := db.Embed(); e != nil || !cfg.Enabled || cfg.Origins != `["https://example.org"]` {
		t.Fatal("embed changed", e)
	}
	if w, e := db.Workspaces(); e != nil || w[0].Version != 3 || w[0].ID != 7 {
		t.Fatal("workspace changed", e)
	}
	if err = db.DeleteApp(id); err != nil {
		t.Fatal(err)
	}
	db.Close()
	db, err = Open(root, check)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if rows, e := db.Catalog(); e != nil || len(rows) != 0 {
		t.Fatal("deleted app reimported", e)
	}
	if a, e := db.Admin(); e != nil || a.User != "fixture" || a.Hash != "old-hash" {
		t.Fatal("admin changed", e)
	}
	if b, e := os.ReadFile(filepath.Join(root, "catalog.json")); e != nil || string(b) != string(data) {
		t.Fatal("legacy file modified")
	}
}
