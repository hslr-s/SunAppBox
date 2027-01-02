package repository

import (
	"database/sql"
	"path/filepath"
	"testing"

	"sun-appbox/internal/model"
)

func TestV2Upgrade(t *testing.T) {
	root := t.TempDir()
	legacy, e := sql.Open("sqlite", filepath.Join(root, "auth.sqlite"))
	if e != nil {
		t.Fatal(e)
	}
	defer legacy.Close()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := legacy.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(existing)
	exec(`
 CREATE TABLE schema_migrations(version INTEGER PRIMARY KEY);
 INSERT INTO schema_migrations VALUES(1),(2);
 CREATE TABLE admins(id INTEGER PRIMARY KEY,user TEXT,hash TEXT);
 INSERT INTO admins VALUES(1,'fixture','fixture');
 CREATE TABLE apps(id TEXT PRIMARY KEY,added_order INTEGER,kind TEXT,owner_id TEXT,icon_id TEXT,trust_confirmed INTEGER,compatible INTEGER,website TEXT,name TEXT,icon TEXT,description TEXT,entry TEXT,warning INTEGER);
 INSERT INTO workspaces VALUES(100,1,'deleted','{}');
 DELETE FROM workspaces;
 INSERT INTO api_idempotency VALUES('33333333-3333-4333-8333-333333333333','POST','/apps','k',zeroblob(32),'succeeded',201,X'7b',NULL,1,10);`)
	const payload = `{"IDs":[],"name":"布局🌞"}`
	exec("INSERT INTO workspaces VALUES(9,7,'Desk',?)", []byte(payload))
	open := func() (*Database, error) { return Open(root, func(string, model.App) error { return nil }) }
	if d, err := open(); err == nil {
		d.Close()
		t.Fatal("malformed response should roll back all table changes")
	}
	var typ string
	var version int
	if e = legacy.QueryRow("SELECT typeof(layout),(SELECT max(version) FROM schema_migrations) FROM workspaces").Scan(&typ, &version); e != nil || typ != "blob" || version != 2 {
		t.Fatal("rollback", e)
	}
	exec("UPDATE api_idempotency SET response=?", []byte(payload))
	for i := 0; i < 2; i++ {
		d, e := open()
		if e != nil {
			t.Fatal(e)
		}
		var layout, response string
		if e = d.QueryRow(`SELECT layout,response FROM workspaces,api_idempotency
 WHERE id=9 AND version=7 AND typeof(layout)='text' AND typeof(response)='text'
 AND typeof(fingerprint)='blob' AND request_key='k' AND name_key='desk'
 AND (SELECT max(version) FROM schema_migrations)=8`).Scan(&layout, &response); e != nil || layout != payload || response != payload {
			t.Fatal("v3 conversion", e)
		}
		id, e := d.CreateWorkspace(string(rune('X'+i)), []byte("{}"))
		if e != nil || id != int64(101+i) {
			t.Fatal("sequence", id, e)
		}
		d.Close()
	}
}
