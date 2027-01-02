package repository

import (
	"gorm.io/gorm/clause"
	"sun-appbox/internal/model"
)

const panelSchema = "CREATE TABLE IF NOT EXISTS panel_settings (" +
	"id INTEGER NOT NULL PRIMARY KEY CHECK (id=1), install_key VARCHAR(32) NOT NULL," +
	"api_origin VARCHAR(253) NOT NULL, panel_origin VARCHAR(253) NOT NULL," +
	"box_origin VARCHAR(253) NOT NULL, access_token VARCHAR(1024) NOT NULL)"

func (d *Database) Panel() (model.PanelSettings, error) {
	var row model.PanelSettings
	err := d.orm.Where("id = ?", 1).Find(&row).Error
	return row, err
}
func (d *Database) SetPanel(row model.PanelSettings) error {
	row.ID = 1
	return d.orm.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "id"}}, DoUpdates: clause.AssignmentColumns([]string{"api_origin", "panel_origin", "box_origin", "access_token"})}).Create(&row).Error
}
