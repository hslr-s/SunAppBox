package repository

import (
	"errors"
	"gorm.io/gorm"
	"sun-appbox/internal/model"
)

func (d *Database) Issue(row model.Session) error {
	return d.orm.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("expires_at<=?", row.CreatedAt).Delete(&model.Session{}).Error; err != nil {
			return err
		}
		return tx.Create(&row).Error
	})
}
func (d *Database) Session(hash []byte) (*model.Session, error) {
	var row model.Session
	err := d.orm.Take(&row, "token_hash=?", hash).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &row, err
}
func (d *Database) Revoke(hash []byte) error {
	return d.orm.Where("token_hash=?", hash).Delete(&model.Session{}).Error
}

func (d *Database) UpdateAdminAndRevoke(previous, next model.Admin) error {
	return d.orm.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&model.Admin{}).Where("id = ? AND hash = ?", previous.ID, previous.Hash).
			Updates(map[string]any{"user": next.User, "hash": next.Hash})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return errors.New("administrator changed")
		}
		return tx.Exec("DELETE FROM sessions").Error
	})
}
