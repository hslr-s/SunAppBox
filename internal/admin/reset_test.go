package admin

import (
	"bytes"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
	"sun-appbox/internal/config"
	"sun-appbox/internal/library"
	"sun-appbox/internal/model"
)

func sqliteConfig(dataDir string) config.Config {
	cfg, err := config.Load(config.Options{
		DisableDefaultFile: true,
		LookupEnv:          func(string) (string, bool) { return "", false },
	})
	if err != nil {
		panic(err)
	}
	cfg.Storage.DataDir = dataDir
	cfg.Database.SQLitePath = filepath.Join(dataDir, "auth.sqlite")
	return cfg
}

func seedSQLite(t *testing.T, root, password string) *sql.DB {
	t.Helper()
	db, err := library.OpenDatabase(root)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.CreateAdmin(model.Admin{ID: 1, User: "admin", Hash: string(hash)}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().Unix()
	var tokenHash [32]byte
	tokenHash[0] = 1
	if err := db.Issue(model.Session{TokenHash: tokenHash[:], CSRF: strings.Repeat("a", 64), CreatedAt: now, ExpiresAt: now + 3600}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO workspaces(version,name,name_key,layout) VALUES(1,'Main','main','{\"items\":[]}')"); err != nil {
		t.Fatal(err)
	}
	return db.DB
}

func TestResetPasswordSQLite(t *testing.T) {
	dir := t.TempDir()
	db := seedSQLite(t, dir, "old-password")
	defer db.Close()
	var out bytes.Buffer
	in := strings.NewReader("y\nnew-password\nnew-password\n")
	if err := ResetPassword(sqliteConfig(dir), in, &out); err != nil {
		t.Fatal(err)
	}
	var user, hash string
	if err := db.QueryRow("SELECT user, hash FROM admins WHERE id=1").Scan(&user, &hash); err != nil {
		t.Fatal(err)
	}
	if user != "admin" || bcrypt.CompareHashAndPassword([]byte(hash), []byte("new-password")) != nil {
		t.Fatal("new password was not stored with bcrypt")
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte("old-password")) == nil {
		t.Fatal("old password still matches")
	}
	var sessions int
	if err := db.QueryRow("SELECT count(*) FROM sessions").Scan(&sessions); err != nil || sessions != 0 {
		t.Fatalf("old sessions were not revoked: %d %v", sessions, err)
	}
	var workspaces int
	if err := db.QueryRow("SELECT count(*) FROM workspaces").Scan(&workspaces); err != nil || workspaces != 1 {
		t.Fatalf("other business data was affected: %d %v", workspaces, err)
	}
	if strings.Contains(out.String(), "new-password") {
		t.Fatal("password appeared in output")
	}
}

func TestResetPasswordErrors(t *testing.T) {
	dir := t.TempDir()
	cfg := sqliteConfig(dir)
	var out bytes.Buffer
	// Missing database must not create a new instance.
	if err := ResetPassword(cfg, strings.NewReader("y\nnew-password\nnew-password\n"), &out); err == nil {
		t.Fatal("missing database should fail")
	}
	if _, err := os.Stat(filepath.Join(dir, "auth.sqlite")); !os.IsNotExist(err) {
		t.Fatal("missing database must not be created")
	}
	db := seedSQLite(t, dir, "old-password")
	defer db.Close()
	// Cancel at service confirmation.
	if err := ResetPassword(cfg, strings.NewReader("n\n"), &out); err == nil {
		t.Fatal("cancelled reset should fail")
	}
	// Password mismatch.
	if err := ResetPassword(cfg, strings.NewReader("y\nnew-password\nother-password\n"), &out); err == nil {
		t.Fatal("mismatched password should fail")
	}
	// Too short.
	if err := ResetPassword(cfg, strings.NewReader("y\nab\nab\n"), &out); err == nil {
		t.Fatal("short password should fail")
	}
	var hash string
	if err := db.QueryRow("SELECT hash FROM admins WHERE id=1").Scan(&hash); err != nil {
		t.Fatal(err)
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte("old-password")) != nil {
		t.Fatal("original password changed on failed attempts")
	}
}
