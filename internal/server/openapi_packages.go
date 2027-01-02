package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/gin-gonic/gin"
	"sun-appbox/internal/library"
)

func (h *host) invalidateRuntime(id string) {
	for _, session := range h.sessions {
		delete(session.keys, id)
	}
}

func validatePackageFile(form *parsedForm) *apiProblem {
	ext := strings.ToLower(filepath.Ext(form.fileName))
	media, _, err := mime.ParseMediaType(form.fileMIME)
	if err == nil {
		if (ext == ".html" || ext == ".htm") && media == "text/html" && looksLikeHTML(form.fileData) {
			return nil
		}
		if ext == ".zip" && media == "application/zip" && (bytes.HasPrefix(form.fileData, []byte("PK\x03\x04")) || bytes.HasPrefix(form.fileData, []byte("PK\x05\x06"))) {
			return nil
		}
	}
	return problem(415, "UNSUPPORTED_MEDIA")
}

func (h *host) stageOpenAPIPackage(form *parsedForm) (*library.Bundle, func(), *apiProblem) {
	dir, err := os.MkdirTemp(h.store.Root, ".openapi-")
	if err != nil {
		return nil, nil, problem(503, "UNAVAILABLE")
	}
	clean := func() { _ = os.RemoveAll(dir) }
	b := library.NewBundle(dir, packageLimits(h.cfg))
	if strings.EqualFold(filepath.Ext(form.fileName), ".zip") {
		err = b.ReadArchive(bytes.NewReader(form.fileData))
	} else {
		err = b.AddFile(safeHTMLName(form.fileName), bytes.NewReader(form.fileData))
	}
	if err == nil {
		err = b.Finish()
	}
	if err == nil {
		_, _, _, err = checkPackageIcon(b)
	}
	if err != nil {
		clean()
		return nil, nil, importProblem(err)
	}
	return b, clean, nil
}

func (h *host) readScope(c *gin.Context, scope string) (*tokenInfo, bool) {
	info := c.MustGet("apiToken").(*tokenInfo)
	if c.Request.URL.RawQuery != "" || c.Request.ContentLength != 0 || len(c.Request.TransferEncoding) > 0 {
		h.api.writeProblem(c, problem(400, "INVALID_REQUEST"))
		return nil, false
	}
	if !h.api.db.hasScope(info, scope) {
		h.api.writeProblem(c, problem(403, "INSUFFICIENT_SCOPE"))
		return nil, false
	}
	if !h.api.limit(c, "read:"+scope, 60) {
		return nil, false
	}
	return info, true
}
func (h *host) readOpenAPIApps(c *gin.Context) {
	info, ok := h.readScope(c, scopeRead)
	if !ok {
		return
	}
	id := strings.ToLower(c.Param("appID"))
	if id != "" && !querySlug.MatchString(id) {
		h.api.writeProblem(c, problem(400, "INVALID_REQUEST"))
		return
	}
	h.Lock()
	if id != "" {
		a, exists := h.store.Apps[id]
		h.Unlock()
		if !exists || a.OwnerID != info.PrincipalID {
			h.api.writeProblem(c, problem(404, "APP_NOT_FOUND"))
			return
		}
		c.JSON(200, appResource(a))
		return
	}
	apps := []createdApp{}
	for _, a := range h.store.Apps {
		if a.OwnerID == info.PrincipalID {
			apps = append(apps, appResource(a))
		}
	}
	h.Unlock()
	sort.Slice(apps, func(i, j int) bool { return apps[i].AppID < apps[j].AppID })
	c.JSON(200, gin.H{"apps": apps})
}

var digestPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

func updateProblem(err error) *apiProblem {
	var detail *library.ImportError
	if errors.As(err, &detail) {
		switch detail.Code {
		case "appIDMismatch":
			return problem(409, "APP_ID_CONFLICT")
		case "versionNotNewer":
			return problem(409, "VERSION_CONFLICT")
		case "invalidEntry":
			return problem(422, "INVALID_ENTRY")
		case "invalidUpdate":
			return problem(422, "INVALID_FIELD")
		}
	}
	return problem(503, "UNAVAILABLE")
}

func (h *host) updateOpenAPIPackage(c *gin.Context) {
	id := strings.ToLower(c.Param("appID"))
	if !querySlug.MatchString(id) {
		h.api.writeProblem(c, problem(400, "INVALID_REQUEST"))
		return
	}
	info := c.MustGet("apiToken").(*tokenInfo)
	h.api.execute(c, scopePackage, "package", packageLimits(h.cfg).Upload, true, func(raw []byte) ([32]byte, func() apiOutcome, *apiProblem) {
		form, p := parseMultipartForm(raw, c.GetHeader("Content-Type"), packageLimits(h.cfg).File, map[string]bool{"file": true, "entry": true, "previousVersion": true, "digest": true, "preview": true})
		if p != nil {
			return [32]byte{}, nil, p
		}
		if p := validatePackageFile(form); p != nil {
			return [32]byte{}, nil, p
		}
		preview := form.fields["preview"] == "true"
		if !preview && form.fields["preview"] != "" || preview && (form.fields["digest"] != "" || form.fields["previousVersion"] != "") ||
			!preview && (len(form.fields["previousVersion"]) == 0 || len(form.fields["previousVersion"]) > 64 || !digestPattern.MatchString(form.fields["digest"])) {
			return [32]byte{}, nil, problem(422, "INVALID_FIELD")
		}
		fp := canonicalFingerprint(form.fields, form.fileName, form.digest, int64(len(form.fileData)))
		return fp, func() apiOutcome {
			b, cleanup, p := h.stageOpenAPIPackage(form)
			if p != nil {
				return apiOutcome{p: p}
			}
			defer cleanup()
			digest := b.Digest()
			h.Lock()
			defer h.Unlock()
			old, exists := h.store.Apps[id]
			if !exists || old.OwnerID != info.PrincipalID {
				return apiOutcome{p: problem(404, "APP_NOT_FOUND")}
			}
			if !preview && (old.Version != form.fields["previousVersion"] || digest != form.fields["digest"]) {
				return apiOutcome{p: problem(409, "PACKAGE_CHANGED")}
			}
			if b.Manifest != nil && form.fields["entry"] != "" && form.fields["entry"] != b.Default {
				return apiOutcome{p: problem(422, "INVALID_ENTRY")}
			}
			next, err := h.store.PrepareUpdate(old, b, form.fields["entry"])
			if err != nil {
				return apiOutcome{p: updateProblem(err)}
			}
			if preview {
				return apiOutcome{status: 200, body: mustJSON(gin.H{"appID": id, "logicalAppID": old.AppID, "oldVersion": old.Version, "newVersion": next.Version, "source": next.PackageSource, "digest": digest, "entries": b.Entries, "suggested": next.Entry, "warning": b.Warning, "warnings": b.ManifestWarnings()}), resource: id}
			}
			if next.Entry == "" {
				p := problem(422, "ENTRY_REQUIRED")
				p.entries = b.Entries[:min(len(b.Entries), 20)]
				return apiOutcome{p: p}
			}
			next, err = h.store.CommitUpdate(b, next)
			if err != nil {
				return apiOutcome{p: updateProblem(err)}
			}
			h.invalidateRuntime(id)
			return apiOutcome{status: 200, body: mustJSON(openAPIPackageResource(next, b)), resource: id}
		}, nil
	})
}

func appNetworkPolicy(app library.App) networkPolicy {
	policy := networkPolicy{Origins: []string{}}
	if app.NetworkPolicy != "" {
		_ = json.Unmarshal([]byte(app.NetworkPolicy), &policy)
	}
	return policy
}
func (h *host) openAPINetwork(c *gin.Context) {
	id := strings.ToLower(c.Param("appID"))
	if !querySlug.MatchString(id) {
		h.api.writeProblem(c, problem(400, "INVALID_REQUEST"))
		return
	}
	if c.Request.Method == http.MethodGet {
		info, ok := h.readScope(c, scopeNetwork)
		if !ok {
			return
		}
		h.Lock()
		a, exists := h.store.Apps[id]
		h.Unlock()
		if !exists || a.OwnerID != info.PrincipalID {
			h.api.writeProblem(c, problem(404, "APP_NOT_FOUND"))
			return
		}
		if a.Kind != "local" {
			h.api.writeProblem(c, problem(422, "INVALID_FIELD"))
			return
		}
		c.JSON(200, appNetworkPolicy(a))
		return
	}
	info := c.MustGet("apiToken").(*tokenInfo)
	h.api.execute(c, scopeNetwork, "network", 8192, false, func(raw []byte) ([32]byte, func() apiOutcome, *apiProblem) {
		fields, err := decodeStrictObject(raw, map[string]bool{"enabled": true, "origins": true})
		var enabled *bool
		var origins []string
		if err != nil || len(fields) != 2 || json.Unmarshal(fields["enabled"], &enabled) != nil || enabled == nil ||
			json.Unmarshal(fields["origins"], &origins) != nil || origins == nil {
			return [32]byte{}, nil, problem(422, "INVALID_FIELD")
		}
		policy, err := normalizeNetwork(networkPolicy{Enabled: *enabled, Origins: origins})
		if err != nil {
			return [32]byte{}, nil, problem(422, "INVALID_FIELD")
		}
		return jsonFingerprint(policy), func() apiOutcome {
			h.Lock()
			defer h.Unlock()
			a, ok := h.store.Apps[id]
			if !ok || a.OwnerID != info.PrincipalID {
				return apiOutcome{p: problem(404, "APP_NOT_FOUND")}
			}
			if a.Kind != "local" {
				return apiOutcome{p: problem(422, "INVALID_FIELD")}
			}
			encoded := mustJSON(policy)
			if !bytes.Equal(mustJSON(appNetworkPolicy(a)), encoded) {
				a.NetworkPolicy = string(encoded)
				if err := h.store.Update(a); err != nil {
					return apiOutcome{p: problem(503, "UNAVAILABLE")}
				}
				h.invalidateRuntime(id)
			}
			return apiOutcome{status: 200, body: encoded, resource: id}
		}, nil
	})
}
