package server

import (
	"github.com/gin-gonic/gin"
	"net/http"
	"strings"
	"sun-appbox/internal/config"
	"sun-appbox/internal/library"
)

func mount(r *gin.Engine, root string, db *sessionDB, embed *embedState, community *communityStore, cfg config.Config) error {
	store, err := library.NewStore(root, db.Database)
	if err != nil {
		return err
	}
	apiDB, err := initOpenAPI(db)
	if err != nil {
		return err
	}
	if err := community.loadSettings(root); err != nil {
		return err
	}
	cleanOpenAPITemp(root)
	h := &host{
		store:     store,
		community: community,
		db:        db,
		sessions:  map[digest]*session{},
		uploading: make(chan struct{}, 1), relaying: make(chan struct{}, 8),
		embed: embed,
		cfg:   cfg,
		api:   newOpenAPIState(apiDB, cfg.OpenAPI.External, cfg.OpenAPI.GatewayTLS),
	}
	h.account, err = db.Admin()
	if err != nil {
		return err
	}
	if h.account.Hash == "" {
		if _, err = db.Exec("DELETE FROM sessions"); err != nil {
			return err
		}
	}
	api := r.Group("/api", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		// Require a non-simple request, including during setup. No API CORS.
		if !sameOrigin(c.Request) {
			fail(c, 403, "forbidden", "来源无效")
			return
		}
		if c.GetHeader("X-AppBox") != "1" || c.GetHeader("Sec-Fetch-Site") == "cross-site" {
			fail(c, 403, "forbidden", "来源无效")
			return
		}
		limit := int64(8192)
		if strings.HasPrefix(c.Request.URL.Path, "/api/apps/") && strings.HasSuffix(c.Request.URL.Path, "/network") {
			limit = 96 << 10
		}
		if c.Request.URL.Path == "/api/icons" {
			limit = maxIconFile
		}
		if c.Request.URL.Path == "/api/desks" {
			limit = 32768
		}
		if c.Request.Method == "POST" && (c.Request.URL.Path == "/api/apps" || strings.HasSuffix(c.Request.URL.Path, "/package") && strings.HasPrefix(c.Request.URL.Path, "/api/apps/")) {
			limit = cfg.PackageLimits().Upload
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
	})
	api.GET("/session", h.status)
	api.POST("/session", h.login)
	private := api.Group("", h.protect)
	passive := api.Group("", h.protectWithoutRenewal)
	mountVersion(passive, private)
	passive.DELETE("/session", h.logout)
	private.GET("/account", h.getAccount)
	passive.PUT("/account", h.updateAccount)
	private.GET("/embed", h.getEmbed)
	private.PUT("/embed", h.putEmbed)
	private.GET("/footer", h.getFooter)
	private.PUT("/footer", h.putFooter)
	private.POST("/sites", h.site)
	private.POST("/sites/preflight", checkSiteEmbedding)
	private.GET("/panel", h.getPanel)
	private.PUT("/panel", h.putPanel)
	private.POST("/panel/allow-origin", h.allowPanelOrigin)
	private.POST("/panel/test", h.testPanel)
	private.GET("/panel/groups", h.panelGroups)
	private.POST("/panel/cards", h.createPanelCard)
	private.GET("/desks", h.desks)
	private.POST("/desks", h.writeDesk)
	private.PUT("/desks", h.writeDesk)
	private.DELETE("/desks", h.writeDesk)
	private.POST("/icons", h.uploadAdminIcon)
	passive.GET("/community", h.communityList)
	private.GET("/community/settings", h.communitySettings)
	private.PUT("/community/settings", h.communitySettings)
	private.DELETE("/community/settings", h.communitySettings)
	private.POST("/community/refresh", h.communityList)
	private.POST("/community/install", h.communityInstall)
	private.GET("/apps", h.list)
	private.POST("/apps", h.install)
	private.POST("/apps/:id/package", h.updatePackage)
	private.POST("/apps/:id/network", h.relayNetwork)
	private.PATCH("/apps/:id", h.change)
	private.PUT("/apps/:id/frame-permissions", h.setFramePermissions)
	private.DELETE("/apps/:id", h.change)
	mountAdminTokens(private, h)
	r.GET("/icons/:file", h.adminIcon)
	r.GET("/api/icons/:file", h.adminIcon)
	r.GET("/api/community/icons/:app", h.communityIcon)
	mountOpenAPI(r, h)
	r.GET("/run/:id/:key/*file", h.serve)
	return nil
}
