package repository

import (
	"sun-appbox/internal/model"

	"gorm.io/gorm/clause"
)

const footerSchema = "CREATE TABLE IF NOT EXISTS footer_settings (" +
	"id INTEGER NOT NULL PRIMARY KEY CHECK (id=1), " +
	"label VARCHAR(160) NOT NULL, link_url VARCHAR(2048) NOT NULL)"

func (d *Database) Footer() (model.FooterSettings, error) {
	var row model.FooterSettings
	err := d.orm.Where("id = ?", 1).Find(&row).Error
	return row, err
}

func (d *Database) SetFooter(label, link string) error {
	row := model.FooterSettings{ID: 1, Label: label, LinkURL: link}
	return d.orm.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "id"}},
		DoUpdates: clause.AssignmentColumns([]string{"label", "link_url"}),
	}).Create(&row).Error
}
