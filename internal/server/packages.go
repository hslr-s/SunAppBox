package server

import (
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
	"sun-appbox/internal/library"
)

func suggestAppID(name, entry string) string {
	if name == "" {
		name = strings.TrimSuffix(path.Base(entry), path.Ext(entry))
	}
	var out strings.Builder
	out.WriteString("app")
	for _, r := range strings.ToLower(name) {
		if out.Len() >= 32 {
			break
		}
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			out.WriteRune(r)
		} else if !strings.HasSuffix(out.String(), "-") && out.Len() > 3 {
			out.WriteByte('-')
		}
	}
	return "local." + strings.TrimSuffix(out.String(), "-")
}

func (h *host) updatePackage(c *gin.Context) {
	select {
	case h.uploading <- struct{}{}:
		defer func() { <-h.uploading }()
	default:
		fail(c, 429, "busy", "")
		return
	}
	m, err := c.Request.MultipartReader()
	if err != nil {
		fail(c, 400, "choose", "")
		return
	}
	dir, err := os.MkdirTemp(h.store.Root, ".update-")
	if err != nil {
		dbFailure(c)
		return
	}
	defer os.RemoveAll(dir)
	b, err := library.Read(dir, c.Query("mode"), m, packageLimits(h.cfg))
	if err != nil {
		packageError(c, err)
		return
	}
	if _, _, _, err := checkPackageIcon(b); err != nil {
		packageError(c, err)
		return
	}
	digest := b.Digest()
	h.Lock()
	defer h.Unlock()
	current, err := h.current(c)
	if err != nil {
		dbFailure(c)
		return
	}
	if current == nil || current.csrf != c.GetHeader("X-CSRF") {
		fail(c, 401, "expired", "")
		return
	}
	old, ok := h.store.Apps[c.Param("id")]
	if !ok {
		fail(c, 404, "missing", "")
		return
	}
	next, err := h.store.PrepareUpdate(old, b, c.Query("entry"))
	if err != nil {
		packageError(c, err)
		return
	}
	if c.Query("confirm") != "true" {
		c.JSON(200, gin.H{"oldVersion": old.Version, "newVersion": next.Version, "appId": old.AppID,
			"source": next.PackageSource, "entries": b.Entries, "suggested": next.Entry, "warning": b.Warning, "warnings": b.ManifestWarnings(), "digest": digest})
		return
	}
	if c.Query("digest") != digest || c.Query("previousVersion") != old.Version {
		fail(c, 409, "packageChanged", "")
		return
	}
	app, err := h.store.CommitUpdate(b, next)
	if err != nil {
		packageError(c, err)
		return
	}
	for _, session := range h.sessions {
		delete(session.keys, old.ID)
	}
	c.JSON(200, installedPackageResource(app, b))
}

func checkPackageIcon(b *library.Bundle) ([]byte, int, int, error) {
	if b.Manifest == nil || b.Manifest.Icon == "" {
		return nil, 0, 0, nil
	}
	filename := filepath.Join(b.Root, b.ManifestPrefix, b.Manifest.Icon)
	raw, err := os.ReadFile(filename)
	if err != nil {
		return nil, 0, 0, err
	}
	media := "image/jpeg"
	if strings.EqualFold(filepath.Ext(filename), ".png") {
		media = "image/png"
	}
	png, w, h, problem := transcodeIcon(raw, media, media)
	if problem != nil {
		return nil, 0, 0, &library.ImportError{Code: "invalidIcon", Message: "包内图片无效"}
	}
	return png, w, h, nil
}
