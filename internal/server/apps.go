package server

import (
	"encoding/json"
	"errors"
	"github.com/gin-gonic/gin"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sun-appbox/internal/library"
	"time"
)

func (h *host) list(c *gin.Context) {
	h.Lock()
	defer h.Unlock()
	s := c.MustGet("session").(*session)
	type card struct {
		library.App
		URL string
	}
	out := []card{}
	for id, a := range h.store.Apps {
		if a.Kind == "online" {
			out = append(out, card{a, a.Website})
			continue
		}
		if s.keys[id] == "" {
			s.keys[id] = token()
		}
		u := url.URL{Path: "/run/" + id + "/" + s.keys[id] + "/" + a.Entry}
		out = append(out, card{a, u.String()})
	}
	c.JSON(200, out)
}
func nameOK(s string) bool { return strings.TrimSpace(s) != "" && len([]rune(s)) <= 64 }
func (h *host) install(c *gin.Context) {
	select {
	case h.uploading <- struct{}{}:
		defer func() { <-h.uploading }()
	default:
		fail(c, 429, "busy", "正在处理另一个导入")
		return
	}
	a := library.App{Name: strings.TrimSpace(c.Query("name")), Icon: c.Query("icon"), Description: c.Query("description"), Entry: c.Query("entry"), IconID: c.Query("iconID")}
	if (a.Name != "" && !nameOK(a.Name)) || len([]rune(a.Icon)) > 8 || len([]rune(a.Description)) > 200 {
		fail(c, 400, "metadata", "请检查名称、图标或简介长度")
		return
	}
	m, err := c.Request.MultipartReader()
	if err != nil {
		fail(c, 400, "choose", "需要上传文件")
		return
	}
	dir, err := os.MkdirTemp(h.store.Root, ".import-")
	if err != nil {
		fail(c, 500, "storage", "无法创建临时目录")
		return
	}
	defer os.RemoveAll(dir)
	b, err := library.Read(dir, c.Query("mode"), m)
	if err != nil {
		if detail, ok := err.(*library.ImportError); ok {
			fail(c, 400, detail.Code, detail.Error())
		} else {
			fail(c, 400, "failed", "文件读取失败")
		}
		return
	}
	png, w, ht, err := checkPackageIcon(b)
	if err != nil {
		packageError(c, err)
		return
	}
	if a.Entry == "" {
		c.JSON(200, gin.H{"entries": b.Entries, "suggested": b.Default, "warning": b.Warning, "manifest": b.Manifest, "digest": b.Digest(), "suggestedAppID": suggestAppID(a.Name, b.Default)})
		return
	}
	h.Lock()
	defer h.Unlock()
	if s, err := h.current(c); err != nil {
		dbFailure(c)
		return
	} else if s == nil {
		fail(c, 401, "expired", "会话已过期")
		return
	}
	if b.Manifest == nil && a.Name == "" {
		fail(c, 400, "metadata", "")
		return
	}
	if logical := c.Query("appId"); logical != "" {
		if b.Manifest != nil && logical != b.Manifest.AppID {
			fail(c, 400, "appIDMismatch", "")
			return
		}
		a.AppID = &logical
	}
	a.CompatibleLocal = c.Query("compatibleLocal") == "true"
	digest := c.Query("digest")
	requiresDigest := b.Manifest != nil || c.Query("appId") != "" || a.CompatibleLocal
	if (requiresDigest || digest != "") && digest != b.Digest() {
		fail(c, 409, "packageChanged", "")
		return
	}
	if !h.validIconID(a.IconID) {
		fail(c, 422, "invalidIcon", "")
		return
	}
	if len(png) > 0 && a.IconID == "" && a.Icon == "" {
		result := h.storeIconLocked(adminIconOwner, png, w, ht)
		if result.p != nil {
			dbFailure(c)
			return
		}
		a.IconID = result.resource
	}
	app, err := h.store.Install(b, a)
	if err != nil {
		packageError(c, err)
		return
	}
	c.JSON(201, app)
}
func (h *host) change(c *gin.Context) {
	id := c.Param("id")
	var in struct {
		siteInput
		CompatibleLocal *bool
		Network         *networkPolicy
	}
	if c.Request.Method == "PATCH" && (c.ShouldBindJSON(&in) != nil || !nameOK(in.Name)) {
		fail(c, 400, "metadata", "请输入有效名称")
		return
	}
	h.Lock()
	defer h.Unlock()
	active, authErr := h.current(c)
	if authErr != nil {
		dbFailure(c)
		return
	}
	if active == nil || active.csrf != c.GetHeader("X-CSRF") {
		fail(c, 401, "expired", "")
		return
	}
	a, ok := h.store.Apps[id]
	if !ok {
		fail(c, 404, "missing", "应用不存在")
		return
	}
	var err error
	if c.Request.Method == "DELETE" {
		err = h.store.Remove(id)
		for _, s := range h.sessions {
			delete(s.keys, id)
		}
	} else {
		if a.Kind == "online" {
			if !in.valid(c) {
				return
			}
			if in.IconID != nil {
				if !h.validIconID(*in.IconID) {
					fail(c, 422, "invalidIcon", "")
					return
				}
				a.IconID = *in.IconID
			}
			a.Compatible = in.Compatible
			a.TrustConfirmed = in.Compatible && in.TrustConfirmed
			a.Website, a.Icon, a.Description = in.Website, in.Icon, in.Description
		}
		changed := a.Kind == "local" && in.CompatibleLocal != nil && a.CompatibleLocal != *in.CompatibleLocal
		if changed {
			a.CompatibleLocal = *in.CompatibleLocal
		}
		if a.Kind == "local" && in.Network != nil {
			policy, err := normalizeNetwork(*in.Network)
			if err != nil {
				fail(c, 400, "invalidNetworkOrigins", "")
				return
			}
			encoded, _ := json.Marshal(policy)
			previous := a.NetworkPolicy
			if previous == "" && !policy.Enabled && len(policy.Origins) == 0 {
				encoded = nil
			}
			changed = changed || previous != string(encoded)
			a.NetworkPolicy = string(encoded)
		}
		a.Name = strings.TrimSpace(in.Name)
		err = h.store.Update(a)
		if err == nil && changed {
			for _, session := range h.sessions {
				delete(session.keys, id)
			}
		}
	}
	if err != nil {
		fail(c, 500, "storage", "磁盘操作失败，请检查数据目录")
		return
	}
	c.Status(204)
}

// A per-session, per-app capability lets an opaque sandbox request relative
// assets without the administrator cookie. Never serve a top-level document.
func (h *host) serve(c *gin.Context) {
	id, key := c.Param("id"), c.Param("key")
	p := strings.TrimPrefix(c.Param("file"), "/")
	h.Lock()
	allowed := false
	for hash, s := range h.sessions {
		if s.keys[id] == key && s.expires.After(time.Now()) {
			active, err := h.db.lookup(hash)
			allowed = err == nil && active != nil
			break
		}
	}
	app := h.store.Apps[id]
	dest := c.GetHeader("Sec-Fetch-Dest")
	if (dest == "iframe" && c.GetHeader("Sec-Fetch-Site") != "same-origin") || !allowed || !fs.ValidPath(p) || strings.ContainsAny(p, "\\:") || dest == "document" || dest == "serviceworker" || dest == "worker" || dest == "sharedworker" {
		h.Unlock()
		c.String(403, "禁止直接访问")
		return
	}
	f, err := os.Open(filepath.Join(h.store.ResourceDir(app), p))
	h.Unlock()

	if err != nil {
		c.Status(404)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		c.Status(404)
		return
	}
	scheme := "http"
	if c.Request.TLS != nil {
		scheme = "https"
	}
	base := scheme + "://" + c.Request.Host + "/run/" + id + "/" + key + "/"
	// When AppBox itself is embedded, frame-ancestors and X-Frame-Options on
	// inner apps must also accept the outer ancestor chain. Sec-Fetch-Site
	// still requires same-origin for iframe requests, and the sandbox stays.
	ancestors, xfo := h.embed.headers(true)
	if xfo != "" {
		c.Header("X-Frame-Options", xfo)
	}
	sandbox := "sandbox allow-scripts"
	if app.CompatibleLocal {
		sandbox += " allow-downloads"
	}
	c.Header("Content-Security-Policy", sandbox+"; default-src 'none'; script-src 'unsafe-inline' "+base+"; style-src 'unsafe-inline' "+base+"; img-src data: blob: "+base+"; media-src blob: "+base+"; font-src data: "+base+"; connect-src "+base+"; base-uri 'none'; form-action 'none'; worker-src 'none'; frame-ancestors "+ancestors)
	c.Header("Referrer-Policy", "no-referrer")
	c.Header("Cache-Control", "no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Access-Control-Allow-Origin", "null")
	http.ServeContent(c.Writer, c.Request, p, info.ModTime(), f)
}

type siteInput struct {
	TrustConfirmed                   bool
	Compatible                       bool
	Name, Website, Icon, Description string
	IconID                           *string
}

func (in siteInput) valid(c *gin.Context) bool {
	if !nameOK(in.Name) || len([]rune(in.Icon)) > 8 || len([]rune(in.Description)) > 200 {
		fail(c, 400, "metadata", "请检查名称、图标或简介长度")
		return false
	}
	// Cookies are scoped to a host, not a port.
	host := library.SiteHost(in.Website)
	own := library.SiteHost("http://" + c.Request.Host)
	if host == "" || own == "" || host == own {
		fail(c, 400, "invalidSite", "请填写其他主机的 HTTP(S) 地址")
		return false
	}
	return true
}
func (h *host) site(c *gin.Context) {
	var in siteInput
	if c.ShouldBindJSON(&in) != nil {
		fail(c, 400, "invalidSite", "无效网站")
		return
	}
	if !in.valid(c) {
		return
	}
	h.Lock()
	defer h.Unlock()
	iconID := ""
	if in.IconID != nil {
		iconID = *in.IconID
	}
	if !h.validIconID(iconID) {
		fail(c, 422, "invalidIcon", "")
		return
	}
	if err := h.store.AddSite(library.App{IconID: iconID, TrustConfirmed: in.Compatible && in.TrustConfirmed, Compatible: in.Compatible, Name: strings.TrimSpace(in.Name), Icon: in.Icon, Description: in.Description, Website: in.Website}); err != nil {
		fail(c, 500, "storage", "磁盘操作失败")
		return
	}
	c.Status(201)
}

func packageError(c *gin.Context, err error) {
	var detail *library.ImportError
	if errors.As(err, &detail) {
		status := 400
		switch detail.Code {
		case "duplicateAppID", "appIDMismatch", "versionNotNewer":
			status = 409
		}
		fail(c, status, detail.Code, detail.Message)
		return
	}
	dbFailure(c)
}
