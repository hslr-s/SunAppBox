package repository

import (
	"database/sql"
	"errors"
	driver "github.com/go-sql-driver/mysql"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	modern "modernc.org/sqlite"
	"net/url"
	"os"
	"path/filepath"
	"sun-appbox/internal/model"
)

type Database struct {
	*sql.DB
	orm      *gorm.DB
	validate func(string, model.App) error
}

func Open(root string, validate func(string, model.App) error) (*Database, error) {
	return OpenFile(root, filepath.Join(root, "auth.sqlite"), validate)
}

// OpenFile opens (or creates) a SQLite database at dbPath while keeping root as
// the application package directory.
func OpenFile(root, dbPath string, validate func(string, model.App) error) (*Database, error) {
	if _, err := os.Stat(filepath.Join(root, ".mysql-store")); !os.IsNotExist(err) {
		return nil, errors.New("MySQL data directory requires database.driver: mysql")
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(dbPath), 0700); err != nil {
		return nil, err
	}
	path, err := filepath.Abs(dbPath)
	if err != nil {
		return nil, err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = file.Close(); err != nil {
		return nil, err
	}
	uri := url.URL{Scheme: "file", Path: filepath.ToSlash(path), RawQuery: "mode=rw&_pragma=foreign_keys(1)&_pragma=busy_timeout(1500)&_pragma=journal_mode(WAL)"}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)

	// Use modernc for both GORM and native SQL. Never log bound parameters.
	orm, err := gorm.Open(sqlite.Dialector{Conn: db, DriverName: "sqlite"}, &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	d := &Database{db, orm, validate}
	if err == nil {
		err = d.migrate(root)
	}
	if err != nil {
		db.Close()
		return nil, err
	}
	return d, nil
}

// Native transaction errors bypass the GORM error translator.
func (d *Database) Duplicate(err error) bool {
	var m *driver.MySQLError
	var s *modern.Error
	return errors.As(err, &m) && m.Number == 1062 || errors.As(err, &s) && (s.Code() == 1555 || s.Code() == 2067)
}
