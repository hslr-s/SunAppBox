package repository

import (
	"os"
	"reflect"
	"strings"
	"sun-appbox/internal/model"
	"testing"
)

// APPBOX_TEST_MYSQL_DSN must point at a disposable, empty database.
// Never drop an existing database or inherit the production DSN in tests.
func TestStoreContract(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql"} {
		t.Run(dialect, func(t *testing.T) {
			root := t.TempDir()
			dsn := os.Getenv("APPBOX_TEST_MYSQL_DSN")
			check := func(k string, a model.App) error { return nil }
			open := func() *Database {
				var d *Database
				var err error
				if dialect == "mysql" {
					if dsn == "" {
						t.Skip("set APPBOX_TEST_MYSQL_DSN for a fresh disposable schema")
					}
					d, err = OpenMySQL(root, dsn, check)
				} else {
					d, err = Open(root, check)
				}
				if err != nil {
					t.Fatal(err)
				}
				return d
			}
			if dialect == "mysql" && dsn != "" {
				// Inject failure after the first committed DDL. A new connection must
				// resume the pending version, not recreate or adopt another database.
				ddl := mysqlV3
				mysqlV3 = strings.Replace(ddl, ";", "; INVALID_DDL;", 1)
				failed, err := OpenMySQL(root, dsn, check)
				mysqlV3 = ddl
				if err == nil {
					failed.Close()
					t.Fatal("forced DDL failure was ignored")
				}
				if !strings.Contains(err.Error(), "schema step 2:") {
					t.Fatal("did not reach injected DDL error")
				}
			}
			db := open()
			defer func() { db.Close() }()
			must := func(e error) {
				t.Helper()
				if e != nil {
					t.Fatal(e)
				}
			}
			const id = "33333333-3333-4333-8333-333333333333"
			if dialect == "mysql" {
				if wrong, err := OpenMySQL(t.TempDir(), dsn, check); err == nil {
					wrong.Close()
					t.Fatal("accepted mismatched storage")
				}
			}
			must(db.CreateAdmin(model.Admin{User: "test", Hash: "fixture"}))
			a := model.App{ID: id, Name: "测试🌞", Kind: "online", Website: "https://example.org", Compatible: true}
			must(db.PutApp(a, false))
			a.Compatible = false
			must(db.PutApp(a, true))
			must(db.SetEmbed(false, "[]"))
			must(db.SetEmbed(false, "[]"))
			layout := "{\"value\":\"" + strings.Repeat("界", 24000) + "\"}"
			w, e := db.CreateWorkspace("A桌🌞", []byte(layout))
			must(e)
			if taken, e := db.NameTaken(0, "a桌🌞"); e != nil || !taken {
				t.Fatal("ASCII folding", e)
			}
			if _, e := db.CreateWorkspace("a桌🌞", []byte("{}")); e == nil {
				t.Fatal("duplicate desk")
			}
			if _, e := db.CreateWorkspace("bad", []byte("{")); e == nil {
				t.Fatal("invalid json")
			}
			if e := db.Issue(model.Session{TokenHash: []byte{1}, CSRF: "fake", CreatedAt: 1, ExpiresAt: 100}); e == nil {
				t.Fatal("short digest")
			}
			must(db.Issue(model.Session{TokenHash: make([]byte, 32), CSRF: "fixture", CreatedAt: 1, ExpiresAt: 100}))
			const localID = "44444444-4444-4444-8444-444444444444"
			if dialect == "mysql" {
				must(db.PutApp(model.App{ID: localID, Name: "legacy", Kind: "local", Entry: "index.html"}, false))
				// Reproduce V3 before reopening this disposable database.
				_, e = db.Exec("ALTER TABLE apps DROP INDEX apps_logical_id, DROP COLUMN app_id, DROP COLUMN version, DROP COLUMN package_source, DROP COLUMN revision, DROP COLUMN compatible_local, DROP COLUMN network_policy")
				must(e)
				_, e = db.Exec("UPDATE schema_migrations SET version=3")
				must(e)
			}
			must(db.Close())
			db = open()
			if dialect == "mysql" {
				rows, e := db.Catalog()
				must(e)
				old := rows[localID]
				if old.AppID == nil || old.Version != "1.0.0" || old.PackageSource != "legacy" {
					t.Fatal("V3 package backfill", old)
				}
				next := old
				next.Version = "1.0.1"
				next.Revision = "55555555-5555-4555-8555-555555555555"
				must(db.SwitchApp(old, next))
				if db.SwitchApp(old, next) == nil {
					t.Fatal("stale version switch")
				}
				rows, e = db.Catalog()
				must(e)
				if rows[localID].Revision != next.Revision || rows[localID].Version != next.Version {
					t.Fatal("version switch did not persist")
				}
			}
			// Recreate the V5 schema, then verify a separate V5-to-V6 startup.
			_, e = db.Exec("DROP TABLE footer_settings")
			must(e)
			if dialect == "mysql" {
				_, e = db.Exec("UPDATE schema_migrations SET version=5")
			} else {
				_, e = db.Exec("DELETE FROM schema_migrations WHERE version>=6")
			}
			must(e)
			must(db.Close())
			db = open()
			footer, e := db.Footer()
			must(e)
			if footer.Label != "" || footer.LinkURL != "" {
				t.Fatal("expected an empty footer after migration")
			}
			must(db.SetFooter("旧值", ""))
			must(db.SetFooter("站点🌞", "https://example.org/about"))
			must(db.Close())
			db = open()
			footer, e = db.Footer()
			must(e)
			if footer.Label != "站点🌞" || footer.LinkURL != "https://example.org/about" {
				t.Fatal("footer persistence", footer)
			}

			// Start from a V6 schema with an existing application and footer.
			_, e = db.Exec("ALTER TABLE apps DROP COLUMN frame_permissions")
			must(e)
			if dialect == "mysql" {
				_, e = db.Exec("UPDATE schema_migrations SET version=6")
			} else {
				_, e = db.Exec("DELETE FROM schema_migrations WHERE version>=7")
			}
			must(e)
			must(db.Close())
			db = open()
			stored, e := db.Catalog()
			must(e)
			if stored[id].FramePermissions != nil {
				t.Fatal("legacy app changed permissions")
			}
			explicit := "[]"
			a = stored[id]
			a.FramePermissions = &explicit
			must(db.PutApp(a, true))
			must(db.Close())
			db = open()
			stored, e = db.Catalog()
			must(e)
			if value := stored[id].FramePermissions; value == nil || *value != explicit {
				t.Fatal("explicit all-off policy did not persist")
			}

			_, e = db.Exec("DROP TABLE panel_settings")
			must(e)
			if dialect == "mysql" {
				_, e = db.Exec("UPDATE schema_migrations SET version=7")
			} else {
				_, e = db.Exec("DELETE FROM schema_migrations WHERE version=8")
			}
			must(e)
			must(db.Close())
			db = open()
			panel, e := db.Panel()
			must(e)
			if panel.AccessToken != "" {
				t.Fatal("unexpected migrated token")
			}
			panel = model.PanelSettings{InstallKey: "fixture-install", APIOrigin: "https://example.org", AccessToken: "fixture"}
			must(db.SetPanel(panel))
			must(db.Close())
			db = open()
			actualPanel, e := db.Panel()
			must(e)
			if actualPanel.InstallKey != panel.InstallKey || actualPanel.AccessToken != panel.AccessToken {
				t.Fatal("panel configuration did not persist")
			}

			if dialect == "mysql" {
				if x, e := Open(root, check); e == nil {
					x.Close()
					t.Fatal("SQLite fallback")
				}
			}
			rows, e := db.Workspaces()
			must(e)
			if len(rows) != 1 || rows[0].Layout != layout || rows[0].ID != w {
				t.Fatal("layout roundtrip")
			}
			ok, e := db.ChangeWorkspace(rows[0], false)
			must(e)
			if !ok {
				t.Fatal("update")
			}
			ok, e = db.ChangeWorkspace(rows[0], true)
			must(e)
			if ok {
				t.Fatal("stale delete")
			}
			catalog, e := db.Catalog()
			must(e)
			if !reflect.DeepEqual(catalog[id], a) {
				t.Fatal("catalog roundtrip")
			}
			must(db.DeleteApp(id))
			session, e := db.Session(make([]byte, 32))
			must(e)
			if session == nil {
				t.Fatal("session")
			}
			must(db.Revoke(session.TokenHash))
		})
	}
}
