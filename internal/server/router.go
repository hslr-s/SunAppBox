package server

import (
	"context"
	"github.com/gin-gonic/gin"
	"io"
	"net"
	"net/http"
	"net/netip"
	"path/filepath"
	"strconv"
	"strings"

	"sun-appbox/internal/config"
	"sun-appbox/internal/library"
)

func packageLimits(cfg config.Config) library.Limits {
	l := cfg.PackageLimits()
	return library.Limits{Upload: l.Upload, File: l.File, Total: l.Total}
}

type Router struct {
	*gin.Engine
	db             *sessionDB
	allowed        map[netip.Addr]bool
	allowedDomains map[string]bool
	dockerBridge   bool
	trustedProxies []netip.Prefix
	embed          *embedState
}

func (r *Router) Close() error { return r.db.Close() }

// Set framing policy before Gin dispatch, including redirects and error paths.
// Only validated local runtime responses may replace this with their own sandbox.
func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	ancestors, xfo := r.embed.headers(false)
	w.Header().Set("Content-Security-Policy", "frame-ancestors "+ancestors+"; frame-src https: http:; object-src 'none'; base-uri 'none'")
	if xfo != "" {
		w.Header().Set("X-Frame-Options", xfo)
	}
	w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
	if !r.acceptHost(req.Host) || (req.URL.Host != "" && req.URL.Host != req.Host) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	scheme, ok := resolveRequestScheme(req, r.trustedProxies)
	if !ok {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if scheme == "https" && req.TLS == nil {
		req = req.WithContext(context.WithValue(req.Context(), proxyHTTPSKey{}, true))
	}
	r.Engine.ServeHTTP(w, req)
}

func New(webDir, root string) (*Router, error) {
	cfg, err := config.Load(config.Options{DisableDefaultFile: true})
	if err != nil {
		return nil, err
	}
	cfg.Storage.WebDir, cfg.Storage.DataDir = webDir, root
	cfg.Database.SQLitePath = filepath.Join(root, "auth.sqlite")
	return NewWithConfig(cfg)
}

func configureLogging(level string) {
	switch level {
	case "debug":
		gin.SetMode(gin.DebugMode)
	case "warn", "error":
		gin.SetMode(gin.ReleaseMode)
		gin.DefaultWriter = io.Discard
		gin.DefaultErrorWriter = io.Discard
	default:
		gin.SetMode(gin.ReleaseMode)
	}
}

func NewWithConfig(cfg config.Config) (*Router, error) {
	if err := config.Resolve(&cfg); err != nil {
		return nil, err
	}
	trustedProxies, err := cfg.Server.TrustedProxyPrefixes()
	if err != nil {
		return nil, err
	}
	configureLogging(cfg.Log.Level)
	allowed := map[netip.Addr]bool{}
	interfaces, _ := net.InterfaceAddrs()
	for _, address := range interfaces {
		if prefix, err := netip.ParsePrefix(address.String()); err == nil {
			ip := prefix.Addr().Unmap()
			if !ip.IsUnspecified() && !ip.IsMulticast() {
				allowed[ip] = true
			}
		}
	}
	domains := map[string]bool{}
	for _, entry := range cfg.Server.AllowedHosts {
		entry = strings.TrimSpace(entry)
		if ip, err := netip.ParseAddr(entry); err == nil {
			allowed[ip] = true
		} else {
			domains[strings.ToLower(entry)] = true
		}
	}
	db, err := connectSessions(cfg)
	if err != nil {
		return nil, err
	}
	embedCfg, err := db.loadEmbedConfig()
	if err != nil {
		db.Close()
		return nil, err
	}
	embed := &embedState{}
	embed.load(embedCfg)
	r := gin.New()
	r.Use(gin.RecoveryWithWriter(io.Discard), func(c *gin.Context) {
		if !strings.HasPrefix(c.Request.URL.Path, "/run/") {
			c.Header("Cross-Origin-Resource-Policy", "same-origin")
		}
	})
	api := r.Group("/api")
	api.GET("/health", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ok"}) })
	// Only serve the trusted host UI. Imported apps require separate isolation.
	if cfg.Storage.WebDir != "" {
		index := filepath.Join(cfg.Storage.WebDir, "index.html")
		r.StaticFile("/", index)
		r.StaticFile("/workspace", index)
		r.StaticFile("/settings", index)
		r.StaticFile("/tokens", index)
		r.StaticFile("/store", index)
		r.StaticFile("/about", index)
		r.GET("/desk/:id", func(c *gin.Context) { c.File(index) })
		r.Static("/assets", filepath.Join(cfg.Storage.WebDir, "assets"))
	}

	community := newCommunity(cfg.Store.Catalog, cfg.Store.Accelerator, packageLimits(cfg))
	if err = mount(r, cfg.Storage.DataDir, db, embed, community, cfg); err != nil {
		db.Close()
		return nil, err
	}
	return &Router{Engine: r, db: db, allowed: allowed, allowedDomains: domains, dockerBridge: cfg.Server.DockerBridge, trustedProxies: trustedProxies, embed: embed}, nil
}

// Validate the actual authority, never a client-provided forwarding header.
func (r *Router) acceptHost(authority string) bool {
	host := authority
	if ap, err := netip.ParseAddrPort(authority); err == nil {
		if ap.Port() == 0 {
			return false
		}
		ip := ap.Addr()
		return r.acceptIP(ip)
	}
	if strings.HasPrefix(authority, "[") && strings.HasSuffix(authority, "]") {
		host = authority[1 : len(authority)-1]
		if !strings.Contains(host, ":") {
			return false
		}
	} else if name, p, ok := strings.Cut(authority, ":"); ok {
		if name == "" || !validPort(p) {
			return false
		}
		host = name
	}
	lower := strings.ToLower(host)
	if lower == "localhost" {
		return true
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		return r.acceptIP(ip)
	}
	return r.allowedDomains[lower]
}

func (r *Router) acceptIP(ip netip.Addr) bool {
	if ip.Zone() != "" || ip.Is4In6() {
		return false
	}
	return ip.IsLoopback() || r.allowed[ip] || (r.dockerBridge && ip.IsPrivate())
}

func validPort(raw string) bool {
	for _, digit := range raw {
		if digit < '0' || digit > '9' {
			return false
		}
	}
	n, err := strconv.Atoi(raw)
	return err == nil && n >= 1 && n <= 65535
}
