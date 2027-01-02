package library

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/mod/semver"
)

type Manifest struct {
	AppJSONVersion string `json:"appJsonVersion"`
	Version        string `json:"version"`
	Author         string `json:"author"`
	AppID          string `json:"appId"`
	AppInfo        struct {
		Name        string `json:"appName"`
		Description string `json:"description,omitempty"`
	} `json:"appInfo"`
	Entry       string `json:"entry"`
	Icon        string `json:"icon,omitempty"`
	IconVersion int    `json:"iconVersion,omitempty"`
	Pages       []Page `json:"pages,omitempty"`
}
type Page struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	URI  string `json:"uri"`
}

const supportedManifestVersion = "1.0"
const UnsupportedManifestVersion = "unsupportedManifestVersion"
const NewerManifestMinorWarning = "NEWER_MANIFEST_MINOR"

var manifestVersionPattern = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

var slug = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)

func validSlug(s string) bool { return len(s) <= 32 && slug.MatchString(s) }
func ValidLocalID(s string) bool {
	return strings.HasPrefix(s, "local.") && validSlug(strings.TrimPrefix(s, "local."))
}
func validVersion(s string) bool {
	return len(s) <= 64 && strings.Count(strings.SplitN(strings.SplitN(s, "+", 2)[0], "-", 2)[0], ".") == 2 && semver.IsValid("v"+s)
}
func NewerVersion(next, old string) bool {
	return validVersion(next) && semver.Compare("v"+next, "v"+old) > 0
}
func LegacyAppID(uuid string) string {
	return "local.app-" + strings.ReplaceAll(strings.ToLower(uuid), "-", "")[:28]
}

func (b *Bundle) readManifest() error {
	p := "app.json"
	if !b.seen[p] {
		top := ""
		for name := range b.seen {
			first, _, _ := strings.Cut(name, "/")
			if top != "" && top != first {
				return nil
			}
			top = first
		}
		// Use the actual case of the directory and insist on the exact file name.
		for _, entry := range b.Entries {
			first, _, ok := strings.Cut(entry, "/")
			if ok && strings.EqualFold(first, top) {
				p = first + "/app.json"
				break
			}
		}
		if !b.seen[strings.ToLower(p)] {
			return nil
		}
	}
	f, err := os.Open(filepath.Join(b.Root, p))
	if err != nil {
		return badManifest()
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, (32<<10)+1))
	if err != nil || len(raw) > 32<<10 || !utf8.Valid(raw) {
		return badManifest()
	}
	tokens := json.NewDecoder(bytes.NewReader(raw))
	if err := uniqueJSON(tokens, 0); err != nil {
		return badManifest()
	}
	// Read the version before decoding version-specific fields. Unmarshal
	// validates the entire document; uniqueJSON has already checked duplicates.
	var header struct {
		Version string `json:"appJsonVersion"`
	}
	if json.Unmarshal(raw, &header) != nil || !manifestVersionPattern.MatchString(header.Version) {
		return badManifest()
	}
	major, _, _ := strings.Cut(header.Version, ".")
	supportedMajor, _, _ := strings.Cut(supportedManifestVersion, ".")
	if len(major) > len(supportedMajor) || len(major) == len(supportedMajor) && major > supportedMajor {
		return &ImportError{UnsupportedManifestVersion, "此应用需要更高版本的光匣，请升级光匣后再安装"}
	}
	if major != supportedMajor {
		return badManifest()
	}
	var m Manifest
	d := json.NewDecoder(bytes.NewReader(raw))
	if header.Version == supportedManifestVersion {
		d.DisallowUnknownFields()
	}
	if err = d.Decode(&m); err != nil || d.Decode(new(any)) != io.EOF ||
		!validVersion(m.Version) || !validSlug(m.Author) || m.Author == "local" ||
		!strings.HasPrefix(m.AppID, m.Author+".") || !validSlug(strings.TrimPrefix(m.AppID, m.Author+".")) ||
		!validText(m.AppInfo.Name, 64) || utf8.RuneCountInString(m.AppInfo.Description) > 200 || m.IconVersion < 0 ||
		m.Icon == "" && m.IconVersion != 0 || len(m.Pages) > 32 {
		return badManifest()
	}
	prefix := ""
	if dir := path.Dir(p); dir != "." {
		prefix = dir + "/"
	}
	if !manifestPath(m.Entry) || !slices.Contains(b.Entries, prefix+m.Entry) {
		return badManifest()
	}
	if m.Icon != "" {
		ext := strings.ToLower(path.Ext(m.Icon))
		if !manifestPath(m.Icon) || ext != ".png" && ext != ".jpeg" && ext != ".jpg" {
			return badManifest()
		}
		if info, err := os.Stat(filepath.Join(b.Root, prefix+m.Icon)); err != nil || !info.Mode().IsRegular() || info.Size() > 2<<20 {
			return badManifest()
		}
	}
	seen := map[string]bool{"default": true}
	for _, page := range m.Pages {
		u, err := url.Parse(page.URI)
		if err != nil || len(page.URI) > 2048 || page.URI == "" || !validSlug(page.ID) || seen[page.ID] || !validText(page.Name, 64) ||
			u.IsAbs() || u.Host != "" || strings.HasPrefix(page.URI, "/") ||
			strings.ContainsAny(page.URI, "\\\r\n\x00") {
			return badManifest()
		}
		if u.Path != "" && (!manifestPath(u.Path) || u.RawPath != "" || !slices.Contains(b.Entries, prefix+u.Path)) {
			return badManifest()
		}
		q, err := url.ParseQuery(u.RawQuery)
		if err != nil {
			return badManifest()
		}
		for key, values := range q {
			if key == "" || len(values) != 1 {
				return badManifest()
			}
		}
		seen[page.ID] = true
	}
	b.Manifest = &m
	b.ManifestPrefix = prefix
	b.Default = prefix + m.Entry
	return nil
}

// ManifestWarnings reports compatibility notices for a validated package.
func (b *Bundle) ManifestWarnings() []string {
	if b.newerManifestMinor() {
		return []string{NewerManifestMinorWarning}
	}
	return []string{}
}

func (b *Bundle) newerManifestMinor() bool {
	return b.Manifest != nil && b.Manifest.AppJSONVersion != supportedManifestVersion
}

// Persist only known fields for an accepted newer minor. Package integrity is
// checked against the submitted bytes before this normalization at publication.
func (b *Bundle) sanitizeManifest() error {
	if !b.newerManifestMinor() {
		return nil
	}
	raw, err := json.MarshalIndent(b.Manifest, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(b.Root, b.ManifestPrefix, "app.json"), raw, 0600)
}

func validText(s string, max int) bool {
	return strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= max
}
func manifestPath(s string) bool { return valid(s) && !strings.ContainsAny(s, "%?#") }
func badManifest() error {
	return &ImportError{"invalidManifest", "app.json 格式、字段或包内资源无效"}
}

func uniqueJSON(d *json.Decoder, depth int) error {
	if depth > 32 {
		return errors.New("nested manifest")
	}
	t, err := d.Token()
	if err != nil {
		return err
	}
	if t != json.Delim('{') && t != json.Delim('[') {
		return nil
	}
	seen := map[string]bool{}
	for d.More() {
		if t == json.Delim('{') {
			k, err := d.Token()
			key, ok := k.(string)
			key = strings.ToLower(key)
			if err != nil || !ok || seen[key] {
				return errors.New("duplicate manifest key")
			}
			seen[key] = true
		}
		if err := uniqueJSON(d, depth+1); err != nil {
			return err
		}
	}
	_, err = d.Token()
	return err
}
