package library

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sun-appbox/internal/model"
	"sun-appbox/internal/repository"
)

type App = model.App
type Store struct {
	Root string
	Apps map[string]App
	db   *repository.Database
}

func OpenDatabase(root string) (*repository.Database, error) {
	return repository.Open(root, validateApp)
}

func OpenDatabaseFile(root, dbPath string) (*repository.Database, error) {
	return repository.OpenFile(root, dbPath, validateApp)
}
func OpenMySQL(root, dsn string) (*repository.Database, error) {
	return repository.OpenMySQL(root, dsn, validateApp)
}
func NewStore(root string, db *repository.Database) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(root, "apps"), 0700); err != nil {
		return nil, err
	}
	apps, err := db.Catalog()
	if err != nil {
		return nil, err
	}
	return &Store{root, apps, db}, nil
}
func validateApp(id string, a App) error {
	validLocal := a.Kind == "local" && a.Website == "" && valid(a.Entry)
	validSite := a.Kind == "online" && a.Entry == "" && SiteHost(a.Website) != ""
	if len(id) != 36 || !valid(id) || filepath.Base(id) != id || id != a.ID || (!validLocal && !validSite) {
		return errors.New("应用记录无效")
	}
	return nil
}
func (s *Store) Dir(id string) string { return filepath.Join(s.Root, "apps", id) }
func (s *Store) Install(b *Bundle, a App) (App, error) {
	if b.Manifest != nil {
		m := b.Manifest
		a.AppID, a.Version, a.PackageSource = &m.AppID, m.Version, "native"
		a.Entry = b.Default
		if a.Name == "" {
			a.Name = m.AppInfo.Name
		}
		if a.Description == "" {
			a.Description = m.AppInfo.Description
		}
	}
	if !slices.Contains(b.Entries, a.Entry) {
		return App{}, errors.New("请选择有效的 HTML 入口")
	}
	id, err := newID()
	if err != nil {
		return App{}, err
	}
	a.ID, a.Kind, a.Website = id, "local", ""
	a.Warning = b.Warning
	if a.AppID == nil {
		logical := LegacyAppID(id)
		a.AppID = &logical
	}
	if a.PackageSource != "native" {
		if !ValidLocalID(*a.AppID) {
			return App{}, &ImportError{"invalidAppID", "逻辑应用 ID 无效"}
		}
		a.PackageSource, a.Version = "converted", "1.0.0"
		if err := writeConvertedManifest(b, a); err != nil {
			return App{}, err
		}
	}
	if s.HasAppID(*a.AppID) {
		return App{}, &ImportError{"duplicateAppID", "应用 ID 已存在，请上传新版"}
	}
	if err := b.sanitizeManifest(); err != nil {
		return App{}, err
	}
	if err := os.Rename(b.Root, s.Dir(a.ID)); err != nil {
		return App{}, err
	}
	if err := s.Update(a); err != nil {
		os.RemoveAll(s.Dir(a.ID))
		return App{}, err
	}
	return s.Apps[a.ID], nil
}
func (s *Store) Update(a App) error {
	old, ok := s.Apps[a.ID]
	// Legacy entries have no reliable order. Never promote an edit to a new installation.
	a.AddedOrder = old.AddedOrder
	if !ok {
		for _, existing := range s.Apps {
			a.AddedOrder = max(a.AddedOrder, existing.AddedOrder)
		}
		a.AddedOrder++
	}
	s.Apps[a.ID] = a
	if err := s.db.PutApp(a, ok); err != nil {
		if ok {
			s.Apps[a.ID] = old
		} else {
			delete(s.Apps, a.ID)
		}
		return err
	}
	return nil
}
func (s *Store) Remove(id string) error {
	old, ok := s.Apps[id]
	if !ok {
		return os.ErrNotExist
	}
	delete(s.Apps, id)
	if err := s.db.DeleteApp(id); err != nil {
		s.Apps[id] = old
		return err
	}
	if old.Kind == "online" {
		return nil
	}
	return errors.Join(os.RemoveAll(s.Dir(id)), os.RemoveAll(filepath.Join(s.Root, "revisions", id)))
}

// NewID generates a random UUID v4 for application, principal and icon IDs.
func NewID() (string, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", err
	}
	id[6] = id[6]&15 | 64
	id[8] = id[8]&63 | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:]), nil
}
func newID() (string, error) { return NewID() }
func (s *Store) AddSite(a App) error {
	_, err := s.AddSiteWithID(a)
	return err
}

// AddSiteWithID stores an online bookmark and returns its generated ID.
func (s *Store) AddSiteWithID(a App) (string, error) {
	id, err := newID()
	if err != nil {
		return "", err
	}
	a.ID, a.Kind = id, "online"
	return id, s.Update(a)
}
