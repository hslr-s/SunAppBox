package repository

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"gorm.io/gorm"
	"os"
	"path/filepath"
	"sun-appbox/internal/model"
)

//go:embed migrations/001_existing.sql
var existing string

//go:embed migrations/003_sqlite.sql
var sqliteV3 string

// DDL, data import and version advance commit together. Never rewrite the
// original JSON files. A future version must not be opened by older code.
func (d *Database) migrate(root string) error {
	steps := []func(*gorm.DB) error{
		func(tx *gorm.DB) error { return tx.Exec(existing).Error },
		func(tx *gorm.DB) error { return d.importLegacy(tx, root) },
		func(tx *gorm.DB) error { return tx.Exec(sqliteV3).Error },
		migratePackages,
		func(tx *gorm.DB) error { return tx.Migrator().AddColumn(&model.App{}, "NetworkPolicy") },
		func(tx *gorm.DB) error { return tx.Exec(footerSchema).Error },
		func(tx *gorm.DB) error {
			if tx.Migrator().HasColumn(&model.App{}, "FramePermissions") {
				return nil
			}
			return tx.Migrator().AddColumn(&model.App{}, "FramePermissions")
		},
		func(tx *gorm.DB) error { return tx.Exec(panelSchema).Error },
	}
	return d.orm.Transaction(func(tx *gorm.DB) error {
		if e := tx.Exec("CREATE TABLE IF NOT EXISTS schema_migrations(version INTEGER PRIMARY KEY)").Error; e != nil {
			return e
		}
		var version int
		if e := tx.Raw("SELECT COALESCE(MAX(version),0) FROM schema_migrations").Scan(&version).Error; e != nil {
			return e
		}
		if version < 0 || version > len(steps) {
			return errors.New("unsupported database version")
		}
		for i := version; i < len(steps); i++ {
			if e := steps[i](tx); e != nil {
				return fmt.Errorf("migration %d: %w", i+1, e)
			}
			if e := tx.Exec("INSERT INTO schema_migrations(version) VALUES(?)", i+1).Error; e != nil {
				return e
			}
		}
		return nil
	})
}

func (d *Database) importLegacy(tx *gorm.DB, root string) error {
	if err := tx.Migrator().CreateTable(&model.Admin{}, &model.App{}); err != nil {
		return err
	}
	data, err := os.ReadFile(filepath.Join(root, "admin.json"))
	if err == nil {
		var a model.Admin
		if json.Unmarshal(data, &a) != nil || a.User == "" || a.Hash == "" {
			return errors.New("invalid admin.json")
		}
		a.ID = 1
		if e := tx.Create(&a).Error; e != nil {
			return e
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	data, err = os.ReadFile(filepath.Join(root, "catalog.json"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var apps map[string]model.App
	if json.Unmarshal(data, &apps) != nil || apps == nil {
		return errors.New("invalid catalog.json")
	}
	for id, a := range apps {
		if a.Kind == "" {
			a.Kind = "local"
		}
		if err = d.validate(id, a); err != nil {
			return err
		}
		if err = tx.Create(&a).Error; err != nil {
			return err
		}
	}
	return nil
}

func migratePackages(tx *gorm.DB) error {
	for _, field := range []string{"AppID", "Version", "PackageSource", "Revision", "CompatibleLocal"} {
		if !tx.Migrator().HasColumn(&model.App{}, field) {
			if err := tx.Migrator().AddColumn(&model.App{}, field); err != nil {
				return err
			}
		}
	}
	if err := tx.Exec("UPDATE apps SET app_id = 'local.app-' || substr(replace(lower(id),'-',''),1,28), version = '1.0.0', package_source = 'legacy' WHERE kind='local' AND app_id IS NULL").Error; err != nil {
		return err
	}
	return tx.Exec("CREATE UNIQUE INDEX IF NOT EXISTS apps_logical_id ON apps(app_id)").Error
}
