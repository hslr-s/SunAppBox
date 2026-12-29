package repository

import (
	"errors"
	"gorm.io/gorm"
	"sun-appbox/internal/model"
)

func (d *Database) Admin() (model.Admin, error) {
	var a model.Admin
	err := d.orm.Take(&a, 1).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return a, nil
	}
	if err == nil && (a.Hash == "" || a.User == "") {
		return a, errors.New("invalid admin")
	}
	return a, err
}
func (d *Database) CreateAdmin(a model.Admin) error {
	a.ID = 1
	return d.orm.Create(&a).Error
}
func (d *Database) Catalog() (map[string]model.App, error) {
	var rows []model.App
	if err := d.orm.Find(&rows).Error; err != nil {
		return nil, err
	}
	apps := make(map[string]model.App, len(rows))
	for _, a := range rows {
		if err := d.validate(a.ID, a); err != nil {
			return nil, err
		}
		apps[a.ID] = a
	}
	return apps, nil
}
func (d *Database) PutApp(a model.App, exists bool) error {
	if err := d.validate(a.ID, a); err != nil {
		return err
	}
	if !exists {
		return d.orm.Create(&a).Error
	}
	return affected(d.orm.Model(&a).Select("*").Updates(&a))
}
func (d *Database) DeleteApp(id string) error {
	return affected(d.orm.Delete(&model.App{}, "id = ?", id))
}
func affected(result *gorm.DB) error {
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// SwitchApp compares the previous resource pointer in the publication update.
func (d *Database) SwitchApp(previous, next model.App) error {
	if err := d.validate(next.ID, next); err != nil {
		return err
	}
	return affected(d.orm.Model(&next).Where("id = ? AND COALESCE(revision, '') = ?", previous.ID, previous.Revision).Updates(map[string]any{
		"revision": next.Revision, "version": next.Version, "package_source": next.PackageSource,
		"entry": next.Entry, "warning": next.Warning,
	}))
}
