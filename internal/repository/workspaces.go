package repository

import (
	"strings"
	"sun-appbox/internal/model"
)

// Match historical SQLite NOCASE (ASCII only), regardless of server collation.
func workspaceKey(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + 32
		}
		return r
	}, s)
}

func (d *Database) Workspaces() ([]model.Workspace, error) {
	var rows []model.Workspace
	err := d.orm.Order("id").Find(&rows).Error
	return rows, err
}
func (d *Database) NameTaken(id int64, name string) (bool, error) {
	var count int64
	err := d.orm.Model(&model.Workspace{}).Where("id<>? AND name_key=?", id, workspaceKey(name)).Count(&count).Error
	return count > 0, err
}
func (d *Database) CreateWorkspace(name string, data []byte) (int64, error) {
	row := model.Workspace{Name: name, NameKey: workspaceKey(name), Layout: string(data), Version: 1}
	err := d.orm.Create(&row).Error
	return row.ID, err
}

// Compare-and-swap keeps stale browser tabs from overwriting newer layouts.
func (d *Database) ChangeWorkspace(w model.Workspace, remove bool) (bool, error) {
	q := d.orm.Where("id=? AND version=?", w.ID, w.Version)
	if remove {
		q = q.Delete(&model.Workspace{})
	} else {
		q = q.Model(&model.Workspace{}).Updates(map[string]any{"name": w.Name, "name_key": workspaceKey(w.Name), "layout": w.Layout, "version": w.Version + 1})
	}
	return q.RowsAffected == 1, q.Error
}
func (d *Database) Embed() (model.EmbedSettings, error) {
	var row model.EmbedSettings
	err := d.orm.Take(&row, 1).Error
	return row, err
}
func (d *Database) SetEmbed(enabled bool, origins string) error {
	return affected(d.orm.Model(&model.EmbedSettings{}).Where("id=1").Updates(map[string]any{"enabled": enabled, "origins": origins}))
}
