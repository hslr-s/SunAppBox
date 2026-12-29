package repository

import (
	"gorm.io/gorm"
	"sun-appbox/internal/model"
)

func (d *Database) AddPrincipal(p model.APIPrincipal, t model.APIToken) error {
	return d.orm.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&p).Error; err != nil {
			return err
		}
		return tx.Create(&t).Error
	})
}
func (d *Database) AddToken(t model.APIToken) error { return d.orm.Create(&t).Error }
func (d *Database) AddIcon(i model.APIIcon) error   { return d.orm.Create(&i).Error }
