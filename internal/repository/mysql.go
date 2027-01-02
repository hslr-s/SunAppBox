package repository

import (
	"context"
	"crypto/rand"
	"database/sql"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	driver "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"sun-appbox/internal/model"
)

//go:embed migrations/003_mysql.sql
var mysqlV3 string

// MySQL uses a dedicated empty database and a dedicated file root.
// Pair them before DDL so retries cannot silently attach another catalog.
func OpenMySQL(root, dsn string, validate func(string, model.App) error) (*Database, error) {
	cfg, err := driver.ParseDSN(dsn)
	if err != nil || cfg.DBName == "" || cfg.AllowAllFiles || cfg.MultiStatements {
		return nil, errors.New("invalid MySQL configuration")
	}
	cfg.ClientFoundRows = true // match SQLite on idempotent updates
	cfg.Timeout = 5 * time.Second
	cfg.Collation = "utf8mb4_bin"
	if cfg.Params == nil {
		cfg.Params = map[string]string{}
	}
	cfg.Params["charset"] = "utf8mb4"
	cfg.Params["sql_mode"] = "'STRICT_ALL_TABLES,NO_ENGINE_SUBSTITUTION'"
	connector, err := driver.NewConnector(cfg)
	if err != nil {
		return nil, errors.New("invalid MySQL connector")
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(1) // one writer, like SQLite
	ok := false
	defer func() {
		if !ok {
			db.Close()
		}
	}()
	orm, err := gorm.Open(mysql.New(mysql.Config{Conn: db}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		return nil, errors.New("MySQL connection failed")
	}
	if err = bootstrapMySQL(root, db); err != nil {
		return nil, err
	}
	ok = true
	return &Database{db, orm, validate}, nil
}

// MySQL DDL implicitly commits. Version 0 is a durable pending marker.
// Rerun only idempotent DDL, then commit seed data and the version together.
func bootstrapMySQL(root string, pool *sql.DB) error {
	ctx := context.Background()
	db, err := pool.Conn(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	var supported bool
	if e := db.QueryRowContext(ctx, "SELECT VERSION() REGEXP '^8[.]' AND 'utf8mb4_0900_bin' IN (SELECT COLLATION_NAME FROM information_schema.COLLATIONS) AND @@foreign_key_checks=1 AND (SUBSTRING_INDEX(VERSION(),'.',2)<>'8.0' OR CAST(SUBSTRING_INDEX(VERSION(),'.',-1) AS UNSIGNED)>=17)").Scan(&supported); e != nil || !supported {
		return errors.New("MySQL 8 with enforced constraints required")
	}
	var locked int
	if err := db.QueryRowContext(ctx, "SELECT GET_LOCK(SHA2(CONCAT('appbox:',DATABASE()),256),5)").Scan(&locked); err != nil || locked != 1 {
		return errors.New("MySQL migration lock unavailable")
	}
	defer db.ExecContext(ctx, "SELECT RELEASE_LOCK(SHA2(CONCAT('appbox:',DATABASE()),256))")
	var total, known int
	if err := db.QueryRowContext(ctx, "SELECT count(*),count(CASE WHEN table_name='schema_migrations' THEN 1 END) FROM information_schema.tables WHERE table_schema=DATABASE()").Scan(&total, &known); err != nil {
		return err
	}
	if total != 0 && known == 0 {
		return errors.New("MySQL requires an empty database")
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return err
	}
	marker := filepath.Join(root, ".mysql-store")
	id, err := os.ReadFile(marker)
	mismatch := errors.New("MySQL database and file directory do not match")
	if os.IsNotExist(err) {
		entries, e := os.ReadDir(root)
		if e != nil || len(entries) != 0 || total != 0 {
			return mismatch
		}
		var key [16]byte
		if _, e = rand.Read(key[:]); e != nil {
			return e
		}
		id = []byte(hex.EncodeToString(key[:]))
		f, e := os.OpenFile(marker, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return e
		}
		_, e = f.Write(id)
		closeErr := f.Close()
		if e != nil {
			return e
		}
		if closeErr != nil {
			return closeErr
		}
	} else if err != nil || len(id) != 32 {
		return mismatch
	}
	if total == 0 {
		entries, e := os.ReadDir(root)
		if e != nil || len(entries) != 1 {
			return mismatch
		}
		if _, err = db.ExecContext(ctx, "CREATE TABLE schema_migrations (store_id CHAR(32) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,version INT NOT NULL) ENGINE=InnoDB"); err != nil {
			return err
		}
	}
	var version int
	err = db.QueryRowContext(ctx, "SELECT version FROM schema_migrations WHERE store_id=?", string(id)).Scan(&version)
	if errors.Is(err, sql.ErrNoRows) && total <= 1 {
		var count int
		if db.QueryRowContext(ctx, "SELECT COUNT(*) FROM schema_migrations").Scan(&count) != nil || count != 0 {
			return mismatch
		}
		_, err = db.ExecContext(ctx, "INSERT INTO schema_migrations(store_id,version) VALUES(?,0)", string(id))
	}
	if err != nil {
		return mismatch
	}
	if version == 8 {
		return nil
	}
	if version == 7 {
		return migrateMySQLPanel(ctx, db, string(id))
	}
	if version == 6 {
		return migrateMySQLFramePermissions(ctx, db, string(id))
	}
	if version == 5 {
		return migrateMySQLFooter(ctx, db, string(id))
	}
	if version == 4 {
		return migrateMySQLNetwork(ctx, db, string(id))
	}
	if version == 3 {
		return migrateMySQLPackages(ctx, db, string(id))
	}
	if version != 0 {
		return errors.New("unsupported MySQL schema version")
	}
	for i, q := range strings.Split(mysqlV3, ";") {
		if strings.TrimSpace(q) == "" {
			continue
		}
		if _, err = db.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("MySQL schema step %d: %w", i+1, err)
		}
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("INSERT INTO embed_settings(id,enabled,origins) VALUES(1,0,'[]')"); err != nil {
		return err
	}
	if _, err = tx.Exec("UPDATE schema_migrations SET version=3 WHERE store_id=?", string(id)); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return migrateMySQLPackages(ctx, db, string(id))
}

func migrateMySQLPackages(ctx context.Context, db *sql.Conn, id string) error {
	columns := [][2]string{
		{"app_id", "VARCHAR(65) CHARACTER SET ascii COLLATE ascii_bin NULL"},
		{"version", "VARCHAR(64) NOT NULL DEFAULT ''"},
		{"package_source", "VARCHAR(16) NOT NULL DEFAULT ''"},
		{"revision", "VARCHAR(36) NOT NULL DEFAULT ''"},
		{"compatible_local", "BOOLEAN NOT NULL DEFAULT FALSE"},
	}
	for _, column := range columns {
		var count int
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name='apps' AND column_name=?", column[0]).Scan(&count); err != nil {
			return err
		}
		if count == 0 {
			if _, err := db.ExecContext(ctx, "ALTER TABLE apps ADD COLUMN "+column[0]+" "+column[1]); err != nil {
				return err
			}
		}
	}
	var count int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.statistics WHERE table_schema=DATABASE() AND table_name='apps' AND index_name='apps_logical_id'").Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		if _, err := db.ExecContext(ctx, "CREATE UNIQUE INDEX apps_logical_id ON apps(app_id)"); err != nil {
			return err
		}
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "UPDATE apps SET app_id=CONCAT('local.app-', substr(replace(lower(id),'-',''),1,28)), version='1.0.0', package_source='legacy' WHERE kind='local' AND app_id IS NULL"); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE schema_migrations SET version=4 WHERE store_id=?", id); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return migrateMySQLNetwork(ctx, db, id)
}

func migrateMySQLNetwork(ctx context.Context, db *sql.Conn, id string) error {
	var count int
	err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name='apps' AND column_name='network_policy'").Scan(&count)
	if err != nil {
		return err
	}
	if count == 0 {
		if _, err = db.ExecContext(ctx, "ALTER TABLE apps ADD COLUMN network_policy TEXT NULL"); err != nil {
			return err
		}
	}
	if _, err = db.ExecContext(ctx, "UPDATE schema_migrations SET version=5 WHERE store_id=?", id); err != nil {
		return err
	}
	return migrateMySQLFooter(ctx, db, id)
}

func migrateMySQLFooter(ctx context.Context, db *sql.Conn, id string) error {
	if _, err := db.ExecContext(ctx, footerSchema+" ENGINE=InnoDB DEFAULT CHARSET=utf8mb4"); err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, "UPDATE schema_migrations SET version=6 WHERE store_id=?", id); err != nil {
		return err
	}
	return migrateMySQLFramePermissions(ctx, db, id)
}

func migrateMySQLFramePermissions(ctx context.Context, db *sql.Conn, id string) error {
	var count int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name='apps' AND column_name='frame_permissions'").Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		if _, err := db.ExecContext(ctx, "ALTER TABLE apps ADD COLUMN frame_permissions TEXT NULL"); err != nil {
			return err
		}
	}
	if _, err := db.ExecContext(ctx, "UPDATE schema_migrations SET version=7 WHERE store_id=?", id); err != nil {
		return err
	}
	return migrateMySQLPanel(ctx, db, id)
}

func migrateMySQLPanel(ctx context.Context, db *sql.Conn, id string) error {
	if _, err := db.ExecContext(ctx, panelSchema+" ENGINE=InnoDB DEFAULT CHARSET=utf8mb4"); err != nil {
		return err
	}
	_, err := db.ExecContext(ctx, "UPDATE schema_migrations SET version=8 WHERE store_id=?", id)
	return err
}
