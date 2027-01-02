package library

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/mod/semver"
)

func (s *Store) HasAppID(logical string) bool {
	for _, app := range s.Apps {
		if app.AppID != nil && *app.AppID == logical {
			return true
		}
	}
	return false
}

// ResourceDir is derived solely from the stored installation and revision.
func (s *Store) ResourceDir(app App) string {
	if app.Revision == "" {
		return s.Dir(app.ID)
	}
	return s.revisionDir(app)
}
func (s *Store) revisionDir(app App) string {
	return filepath.Join(s.Root, "revisions", app.ID, app.Revision)
}
func (s *Store) PrepareUpdate(old App, b *Bundle, entry string) (App, error) {
	if old.Kind != "local" || old.AppID == nil {
		return App{}, &ImportError{"invalidUpdate", "只能更新已安装的本地应用"}
	}
	next := old
	next.Warning = b.Warning
	if b.Manifest != nil {
		if old.PackageSource != "native" || *old.AppID != b.Manifest.AppID {
			return App{}, &ImportError{"appIDMismatch", "新版来源或应用 ID 不符"}
		}
		if !NewerVersion(b.Manifest.Version, old.Version) {
			return App{}, &ImportError{"versionNotNewer", "新版版本必须更高"}
		}
		next.Version, next.Entry = b.Manifest.Version, b.Default
	} else {
		if old.PackageSource == "native" {
			return App{}, &ImportError{"appIDMismatch", "原生应用必须用原生包更新"}
		}
		core := strings.SplitN(semver.Canonical("v"+old.Version), "-", 2)[0]
		parts := strings.Split(core, ".")
		if len(parts) != 3 {
			return App{}, &ImportError{"invalidUpdate", "当前版本无效"}
		}
		patch, err := strconv.ParseUint(parts[2], 10, 63)
		if err != nil {
			return App{}, &ImportError{"invalidUpdate", "版本超限"}
		}
		next.Version = strings.TrimPrefix(strings.Join(parts[:2], ".")+".", "v") + strconv.FormatUint(patch+1, 10)
		next.PackageSource = "converted"
		if entry == "" {
			entry = b.Default
		}
		if entry != "" && !slices.Contains(b.Entries, entry) {
			return App{}, &ImportError{"invalidEntry", "入口无效"}
		}
		next.Entry = entry
	}
	return next, nil
}

// CommitUpdate publishes immutable files before moving the catalog pointer.
// The caller serializes publication with all catalog edits and runtime opens.
func (s *Store) CommitUpdate(b *Bundle, next App) (App, error) {
	old := s.Apps[next.ID]
	if !slices.Contains(b.Entries, next.Entry) {
		return App{}, &ImportError{"invalidEntry", "请选择入口"}
	}
	if b.Manifest == nil {
		if err := writeConvertedManifest(b, next); err != nil {
			return App{}, err
		}
	}
	if err := b.sanitizeManifest(); err != nil {
		return App{}, err
	}
	revision, err := NewID()
	if err != nil {
		return App{}, err
	}
	next.Revision = revision
	dir := s.revisionDir(next)
	if err := os.MkdirAll(filepath.Dir(dir), 0700); err != nil {
		return App{}, err
	}
	if err := os.Rename(b.Root, dir); err != nil {
		return App{}, err
	}
	if err := s.db.SwitchApp(old, next); err != nil {
		// Keep the candidate on an uncertain commit outcome. It is never served
		// unless the catalog points to it.
		return App{}, err
	}
	s.Apps[next.ID] = next
	// Retain previous revisions until an offline maintenance pass. A response
	// opened before publication can still be streaming from the old files.
	return next, nil
}

func writeConvertedManifest(b *Bundle, a App) error {
	m := Manifest{AppJSONVersion: "1.0", Version: a.Version, Author: "local", AppID: *a.AppID, Entry: a.Entry}
	m.AppInfo.Name, m.AppInfo.Description = a.Name, a.Description
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(b.Root, "app.json"), raw, 0600)
}
