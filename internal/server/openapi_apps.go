package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"sun-appbox/internal/library"
)

type createdApp struct {
	AppID           string   `json:"appID"`
	LogicalAppID    *string  `json:"logicalAppID,omitempty"`
	Version         string   `json:"version,omitempty"`
	Source          string   `json:"source,omitempty"`
	CompatibleLocal bool     `json:"compatibleLocal"`
	Kind            string   `json:"kind"`
	Name            string   `json:"name"`
	Description     string   `json:"description"`
	IconID          string   `json:"iconID,omitempty"`
	TrustMode       bool     `json:"trustMode"`
	Warnings        []string `json:"warnings"`
	Entry           string   `json:"entry,omitempty"`
	URL             string   `json:"url,omitempty"`
}

type parsedForm struct {
	fields   map[string]string
	fileName string
	fileMIME string
	fileData []byte
	digest   [32]byte
}

func decodeStrictObject(raw []byte, allowed map[string]bool) (map[string]json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '{' {
		return nil, errors.New("expected object")
	}
	out := map[string]json.RawMessage{}
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, ok := keyTok.(string)
		if !ok || !allowed[key] {
			return nil, errors.New("unknown field")
		}
		if _, exists := out[key]; exists {
			return nil, errors.New("duplicate field")
		}
		var val json.RawMessage
		if err := dec.Decode(&val); err != nil {
			return nil, err
		}
		out[key] = val
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	var extra any
	if dec.Decode(&extra) != io.EOF {
		return nil, errors.New("trailing data")
	}
	return out, nil
}

func strictString(m map[string]json.RawMessage, key string) (string, bool, error) {
	raw, ok := m[key]
	if !ok {
		return "", false, nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", true, err
	}
	return s, true, nil
}

func parseMultipartForm(raw []byte, contentType string, maxFieldBytes int64, allowed map[string]bool) (*parsedForm, *apiProblem) {
	_, params, err := mime.ParseMediaType(contentType)
	if err != nil || !strings.HasPrefix(strings.ToLower(contentType), "multipart/form-data") || params["boundary"] == "" {
		return nil, problem(415, "UNSUPPORTED_MEDIA")
	}
	m := multipart.NewReader(bytes.NewReader(raw), params["boundary"])
	form := &parsedForm{fields: map[string]string{}}
	for {
		part, err := m.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, problem(400, "INVALID_REQUEST")
		}
		name := part.FormName()
		if !allowed[name] {
			part.Close()
			return nil, problem(400, "INVALID_REQUEST")
		}
		if name == "file" {
			if form.fileData != nil || part.FileName() == "" {
				part.Close()
				return nil, problem(400, "INVALID_REQUEST")
			}
			form.fileName = part.FileName()
			form.fileMIME = part.Header.Get("Content-Type")
			data, err := io.ReadAll(io.LimitReader(part, maxFieldBytes+1))
			part.Close()
			if err != nil || int64(len(data)) > maxFieldBytes {
				return nil, problem(413, "LIMIT_EXCEEDED")
			}
			form.fileData = data
			form.digest = sha256.Sum256(data)
			continue
		}
		if _, exists := form.fields[name]; exists {
			part.Close()
			return nil, problem(400, "INVALID_REQUEST")
		}
		val, err := io.ReadAll(io.LimitReader(part, 8193))
		part.Close()
		if err != nil || len(val) > 8192 {
			return nil, problem(400, "INVALID_REQUEST")
		}
		form.fields[name] = string(val)
	}
	return form, nil
}

func validAPIName(s string) bool {
	s = strings.TrimSpace(s)
	return s != "" && len([]rune(s)) <= 64 && strings.IndexFunc(s, func(r rune) bool { return r < 0x20 || r == 0x7f }) < 0
}

func validAPIDescription(s string) bool {
	return len([]rune(s)) <= 200 && strings.IndexFunc(s, func(r rune) bool { return r < 0x20 && r != '\n' && r != '\t' || r == 0x7f }) < 0
}

func (h *host) validIconRef(iconID, principalID string) bool {
	if iconID == "" {
		return true
	}
	iconID = strings.ToLower(iconID)
	if !querySlug.MatchString(iconID) {
		return false
	}
	var id string
	err := h.db.QueryRow("SELECT icon_id FROM api_icons WHERE icon_id=? AND principal_id=?", iconID, principalID).Scan(&id)
	return err == nil
}

// Reject any site sharing a host (or host alias) with the current instance.
func (h *host) siteAllowed(c *gin.Context, raw string) (string, bool) {
	host := library.SiteHost(raw)
	if host == "" {
		return "", false
	}
	own := library.SiteHost("http://" + c.Request.Host)
	forbidden := map[string]bool{}
	if own != "" {
		forbidden[own] = true
		if own == "127.0.0.1" || own == "::1" || own == "localhost" {
			forbidden["127.0.0.1"] = true
			forbidden["::1"] = true
			forbidden["localhost"] = true
		}
	}
	for _, entry := range h.cfg.Server.AllowedHosts {
		if ip, err := netip.ParseAddr(strings.TrimSpace(entry)); err == nil {
			forbidden[ip.Unmap().String()] = true
		}
	}
	if forbidden[host] {
		return "", false
	}
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 4096 || strings.Contains(raw, "#") {
		return "", false
	}
	return u.String(), true
}

func (h *host) createOpenAPIApp(c *gin.Context) {
	info := c.MustGet("apiToken").(*tokenInfo)
	ct := c.GetHeader("Content-Type")
	media, _, err := mime.ParseMediaType(ct)
	if err != nil {
		h.api.writeProblem(c, problem(415, "UNSUPPORTED_MEDIA"))
		return
	}
	switch media {
	case "application/json":
		h.api.execute(c, scopeCreate, "create", 8192, false, func(raw []byte) ([32]byte, func() apiOutcome, *apiProblem) {
			return h.parseOnlineCreate(c, info, raw)
		})
	case "multipart/form-data":
		h.api.execute(c, scopeCreate, "create", packageLimits(h.cfg).Upload, true, func(raw []byte) ([32]byte, func() apiOutcome, *apiProblem) {
			return h.parseLocalCreate(c, info, raw, ct)
		})
	default:
		h.api.writeProblem(c, problem(415, "UNSUPPORTED_MEDIA"))
	}
}

func (h *host) parseOnlineCreate(c *gin.Context, info *tokenInfo, raw []byte) ([32]byte, func() apiOutcome, *apiProblem) {
	m, err := decodeStrictObject(raw, map[string]bool{"kind": true, "name": true, "url": true, "description": true, "iconID": true})
	if err != nil {
		return [32]byte{}, nil, problem(400, "INVALID_REQUEST")
	}
	kind, _, err := strictString(m, "kind")
	if err != nil || kind != "online" {
		return [32]byte{}, nil, problem(422, "INVALID_FIELD")
	}
	name, _, err := strictString(m, "name")
	if err != nil || !validAPIName(name) {
		return [32]byte{}, nil, problem(422, "INVALID_FIELD")
	}
	rawURL, ok, err := strictString(m, "url")
	if err != nil || !ok {
		return [32]byte{}, nil, problem(422, "INVALID_FIELD")
	}
	desc, _, err := strictString(m, "description")
	if err != nil || !validAPIDescription(desc) {
		return [32]byte{}, nil, problem(422, "INVALID_FIELD")
	}
	iconID, _, err := strictString(m, "iconID")
	iconID = strings.ToLower(iconID)
	if err != nil || !querySlug.MatchString(iconID) && iconID != "" {
		return [32]byte{}, nil, problem(422, "INVALID_FIELD")
	}
	canonical, allowed := h.siteAllowed(c, rawURL)
	if !allowed {
		return [32]byte{}, nil, problem(422, "INVALID_URL")
	}
	normName := strings.TrimSpace(name)
	fp := jsonFingerprint(struct {
		Kind, Name, Description, IconID, URL string
	}{"online", normName, desc, iconID, canonical})
	return fp, func() apiOutcome {
		h.Lock()
		defer h.Unlock()
		if !h.validIconRef(iconID, info.PrincipalID) {
			return apiOutcome{p: problem(422, "INVALID_FIELD")}
		}
		a := library.App{
			OwnerID: info.PrincipalID, IconID: iconID,
			Name: normName, Description: desc, Website: canonical,
			Kind: "online", TrustConfirmed: false, Compatible: false,
		}
		id, err := h.store.AddSiteWithID(a)
		if err != nil {
			return apiOutcome{p: problem(503, "UNAVAILABLE")}
		}
		a.ID = id
		return apiOutcome{status: 201, body: mustJSON(appResource(a)), resource: a.ID}
	}, nil
}

func (h *host) parseLocalCreate(c *gin.Context, info *tokenInfo, raw []byte, contentType string) ([32]byte, func() apiOutcome, *apiProblem) {
	allowedFields := map[string]bool{"kind": true, "name": true, "description": true, "iconID": true, "entry": true, "logicalAppID": true, "file": true}
	form, p := parseMultipartForm(raw, contentType, packageLimits(h.cfg).File, allowedFields)
	if p != nil {
		return [32]byte{}, nil, p
	}
	if form.fields["kind"] != "local" || (form.fields["name"] != "" && !validAPIName(form.fields["name"])) || !validAPIDescription(form.fields["description"]) {
		return [32]byte{}, nil, problem(422, "INVALID_FIELD")
	}
	iconID := strings.ToLower(form.fields["iconID"])
	if iconID != "" && !querySlug.MatchString(iconID) {
		return [32]byte{}, nil, problem(422, "INVALID_FIELD")
	}
	entry := form.fields["entry"]
	if entry != "" && (!validRelativePath(entry) || strings.ToLower(path.Ext(entry)) != ".html" && strings.ToLower(path.Ext(entry)) != ".htm") {
		return [32]byte{}, nil, problem(422, "INVALID_ENTRY")
	}
	if len(form.fileData) == 0 {
		return [32]byte{}, nil, problem(422, "INVALID_ARCHIVE")
	}
	if p := validatePackageFile(form); p != nil {
		return [32]byte{}, nil, p
	}
	fp := canonicalFingerprint(form.fields, form.fileName, form.digest, int64(len(form.fileData)))
	return fp, func() apiOutcome {
		b, cleanup, p := h.stageOpenAPIPackage(form)
		if p != nil {
			return apiOutcome{p: p}
		}
		defer cleanup()
		logical := form.fields["logicalAppID"]
		if b.Manifest == nil {
			if !validAPIName(form.fields["name"]) || logical != "" && !library.ValidLocalID(logical) {
				return apiOutcome{p: problem(422, "INVALID_FIELD")}
			}
		} else if logical != "" && logical != b.Manifest.AppID {
			return apiOutcome{p: problem(409, "APP_ID_CONFLICT")}
		}
		if b.Manifest != nil && entry != "" && entry != b.Default {
			return apiOutcome{p: problem(422, "INVALID_ENTRY")}
		}
		chosen := b.Default
		if entry != "" {
			if !contains(b.Entries, entry) {
				return apiOutcome{p: problem(422, "INVALID_ENTRY")}
			}
			chosen = entry
		} else if chosen == "" {
			entries := b.Entries
			if len(entries) > 20 {
				entries = entries[:20]
			}
			p := problem(422, "ENTRY_REQUIRED")
			p.entries = entries
			return apiOutcome{p: p}
		}
		normName := strings.TrimSpace(form.fields["name"])
		h.Lock()
		defer h.Unlock()
		if !h.validIconRef(iconID, info.PrincipalID) {
			return apiOutcome{p: problem(422, "INVALID_FIELD")}
		}
		a := library.App{
			OwnerID: info.PrincipalID, IconID: iconID,
			Name: normName, Description: form.fields["description"],
			Entry: chosen, Warning: b.Warning, Kind: "local",
		}
		if logical != "" {
			a.AppID = &logical
		}
		if iconID == "" {
			png, w, ht, err := checkPackageIcon(b)
			if err != nil {
				return apiOutcome{p: problem(422, "INVALID_ICON")}
			}
			if len(png) > 0 {
				icon := h.storeIconLocked(info.PrincipalID, png, w, ht)
				if icon.p != nil {
					return icon
				}
				a.IconID = icon.resource
			}
		}
		installed, err := h.store.Install(b, a)
		if err != nil {
			var detail *library.ImportError
			if errors.As(err, &detail) && detail.Code == "duplicateAppID" {
				return apiOutcome{p: problem(409, "APP_ID_CONFLICT")}
			}
			return apiOutcome{p: problem(503, "UNAVAILABLE")}
		}
		_ = h.gcIcons(time.Now().Unix())
		return apiOutcome{status: 201, body: mustJSON(openAPIPackageResource(installed, b)), resource: installed.ID}
	}, nil
}

func importProblem(err error) *apiProblem {
	var ie *library.ImportError
	if errors.As(err, &ie) {
		switch ie.Code {
		case library.UnsupportedManifestVersion:
			return problem(422, "UNSUPPORTED_MANIFEST_VERSION")
		case "size":
			return problem(413, "LIMIT_EXCEEDED")
		case "badZip", "unsafeZip", "path", "format", "noEntry", "storage":
			return problem(422, "INVALID_ARCHIVE")
		}
	}
	return problem(422, "INVALID_ARCHIVE")
}

func validRelativePath(p string) bool {
	return len(p) <= 512 && strings.Count(p, "/") < 32 && !strings.ContainsAny(p, "\\:\x00\r\n") && path.Clean(p) == p && !strings.HasPrefix(p, "/") && p != "." && p != ".."
}

func safeHTMLName(name string) string {
	name = strings.TrimSpace(filepath.Base(name))
	if !validRelativePath(name) {
		name = "index.html"
	}
	return name
}

func looksLikeHTML(data []byte) bool {
	data = bytes.TrimSpace(bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF}))
	return len(data) > 0 && data[0] == '<'
}

func contains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func appResource(a library.App) createdApp {
	out := createdApp{
		AppID: a.ID, Kind: a.Kind, Name: a.Name, Description: a.Description,
		IconID: a.IconID, TrustMode: a.TrustConfirmed, Warnings: []string{},
		LogicalAppID: a.AppID, Version: a.Version, Source: a.PackageSource, CompatibleLocal: a.CompatibleLocal,
	}
	if a.Warning {
		out.Warnings = append(out.Warnings, "FIXED_PATH")
	}
	if a.Kind == "online" {
		out.URL = a.Website
	} else {
		out.Entry = a.Entry
	}
	return out
}

func (h *host) updateOpenAPIApp(c *gin.Context) {
	info := c.MustGet("apiToken").(*tokenInfo)
	id := strings.ToLower(c.Param("appID"))
	if !querySlug.MatchString(id) {
		h.api.writeProblem(c, problem(400, "INVALID_REQUEST"))
		return
	}
	h.api.execute(c, scopeUpdate, "update", 8192, false, func(raw []byte) ([32]byte, func() apiOutcome, *apiProblem) {
		m, err := decodeStrictObject(raw, map[string]bool{
			"name": true, "description": true, "iconID": true, "url": true, "entry": true, "compatibleLocal": true,
		})
		if err != nil {
			return [32]byte{}, nil, problem(400, "INVALID_REQUEST")
		}
		if len(m) == 0 {
			return [32]byte{}, nil, problem(422, "INVALID_FIELD")
		}
		name, hasName, err := strictString(m, "name")
		if hasName && (err != nil || !validAPIName(name)) {
			return [32]byte{}, nil, problem(422, "INVALID_FIELD")
		}
		description, hasDescription, err := strictString(m, "description")
		if hasDescription && (err != nil || !validAPIDescription(description)) {
			return [32]byte{}, nil, problem(422, "INVALID_FIELD")
		}
		iconID, hasIcon, err := strictString(m, "iconID")
		iconID = strings.ToLower(iconID)
		if hasIcon && (err != nil || iconID != "" && !querySlug.MatchString(iconID)) {
			return [32]byte{}, nil, problem(422, "INVALID_FIELD")
		}
		rawURL, hasURL, err := strictString(m, "url")
		if hasURL && err != nil {
			return [32]byte{}, nil, problem(422, "INVALID_FIELD")
		}
		canonicalURL := ""
		if hasURL {
			var ok bool
			canonicalURL, ok = h.siteAllowed(c, rawURL)
			if !ok {
				return [32]byte{}, nil, problem(422, "INVALID_URL")
			}
		}
		entry, hasEntry, err := strictString(m, "entry")
		if hasEntry && (err != nil || !validRelativePath(entry) || strings.ToLower(path.Ext(entry)) != ".html" && strings.ToLower(path.Ext(entry)) != ".htm") {
			return [32]byte{}, nil, problem(422, "INVALID_ENTRY")
		}
		var compatibility *bool
		if field, ok := m["compatibleLocal"]; ok {
			if !h.api.db.hasScope(info, scopeCompatibility) {
				return [32]byte{}, nil, problem(403, "INSUFFICIENT_SCOPE")
			}
			if json.Unmarshal(field, &compatibility) != nil || compatibility == nil {
				return [32]byte{}, nil, problem(422, "INVALID_FIELD")
			}
		}
		legacyFields := struct {
			ID, Name, Description, IconID, URL, Entry          string
			HasName, HasDescription, HasIcon, HasURL, HasEntry bool
		}{id, strings.TrimSpace(name), description, iconID, canonicalURL, entry, hasName, hasDescription, hasIcon, hasURL, hasEntry}
		fp := jsonFingerprint(legacyFields)
		if compatibility != nil {
			fp = jsonFingerprint(struct {
				Legacy          any
				CompatibleLocal bool
			}{legacyFields, *compatibility})
		}
		return fp, func() apiOutcome {
			h.Lock()
			defer h.Unlock()
			a, ok := h.store.Apps[id]
			if !ok || a.OwnerID != info.PrincipalID {
				return apiOutcome{p: problem(404, "APP_NOT_FOUND")}
			}
			if hasURL && a.Kind != "online" {
				return apiOutcome{p: problem(422, "INVALID_FIELD")}
			}
			if (hasEntry || compatibility != nil) && a.Kind != "local" {
				return apiOutcome{p: problem(422, "INVALID_FIELD")}
			}
			if hasName {
				a.Name = strings.TrimSpace(name)
			}
			if hasDescription {
				a.Description = description
			}
			if hasIcon {
				if iconID == "" {
					a.IconID = ""
				} else if !h.validIconRef(iconID, info.PrincipalID) {
					return apiOutcome{p: problem(422, "INVALID_FIELD")}
				} else {
					a.IconID = iconID
				}
			}
			if hasURL {
				if a.FramePermissions != nil && a.Website != canonicalURL {
					empty := "[]"
					a.FramePermissions = &empty
				}
				a.Website = canonicalURL
				// Trust is granted per site; changing the site resets it.
				a.TrustConfirmed = false
				a.Compatible = false
			}
			if hasEntry {
				full := filepath.Join(h.store.ResourceDir(a), filepath.FromSlash(entry))
				st, err := os.Stat(full)
				if err != nil || !st.Mode().IsRegular() {
					return apiOutcome{p: problem(422, "INVALID_ENTRY")}
				}
				data, err := os.ReadFile(full)
				if err != nil {
					return apiOutcome{p: problem(503, "UNAVAILABLE")}
				}
				a.Entry = entry
				a.Warning = library.HasFixedPath(data)
			}
			changed := compatibility != nil && a.CompatibleLocal != *compatibility
			if changed {
				a.CompatibleLocal = *compatibility
			}
			if err := h.store.Update(a); err != nil {
				return apiOutcome{p: problem(503, "UNAVAILABLE")}
			}
			if changed {
				h.invalidateRuntime(a.ID)
			}
			_ = h.gcIcons(time.Now().Unix())
			return apiOutcome{status: 200, body: mustJSON(appResource(a)), resource: a.ID}
		}, nil
	})
}

func (h *host) deleteOpenAPIApp(c *gin.Context) {
	info := c.MustGet("apiToken").(*tokenInfo)
	id := strings.ToLower(c.Param("appID"))
	if !querySlug.MatchString(id) {
		h.api.writeProblem(c, problem(400, "INVALID_REQUEST"))
		return
	}
	h.api.execute(c, scopeDelete, "delete", 0, false, func(raw []byte) ([32]byte, func() apiOutcome, *apiProblem) {
		fp := sha256.Sum256([]byte("delete\n" + id))
		return fp, func() apiOutcome {
			h.Lock()
			defer h.Unlock()
			a, ok := h.store.Apps[id]
			if !ok || a.OwnerID != info.PrincipalID {
				return apiOutcome{p: problem(404, "APP_NOT_FOUND")}
			}
			if err := h.store.Remove(id); err != nil {
				return apiOutcome{p: problem(503, "UNAVAILABLE")}
			}
			for _, s := range h.sessions {
				delete(s.keys, id)
			}
			_ = h.gcIcons(time.Now().Unix())
			return apiOutcome{status: http.StatusNoContent}
		}, nil
	})
}

func openAPIPackageResource(app library.App, bundle *library.Bundle) createdApp {
	out := appResource(app)
	out.Warnings = append(out.Warnings, bundle.ManifestWarnings()...)
	return out
}
