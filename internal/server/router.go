package server

import (
	"fmt"
	"github.com/gin-gonic/gin"
	"io"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
)

type Router struct {
	*gin.Engine
	db      *sessionDB
	allowed map[netip.Addr]bool
	embed   *embedState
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
	r.Engine.ServeHTTP(w, req)
}

func New(webDir, root string) (*Router, error) {
	return NewWithDatabase(webDir, root, "")
}
func NewWithDatabase(webDir, root, mysqlDSN string) (*Router, error) {
	allowed := map[netip.Addr]bool{}
	if raw := os.Getenv("APPBOX_ALLOWED_HOSTS"); raw != "" {
		for _, entry := range strings.Split(raw, ",") {
			ip, err := netip.ParseAddr(strings.TrimSpace(entry))
			if err != nil || ip.Zone() != "" || !ip.IsPrivate() || ip.Is4In6() {
				return nil, fmt.Errorf("APPBOX_ALLOWED_HOSTS requires comma-separated private IP addresses")
			}
			allowed[ip] = true
		}
	}
	db, err := connectSessions(root, mysqlDSN)
	if err != nil {
		return nil, err
	}
	cfg, err := db.loadEmbedConfig()
	if err != nil {
		db.Close()
		return nil, err
	}
	embed := &embedState{}
	embed.load(cfg)
	r := gin.New()
	r.Use(gin.RecoveryWithWriter(io.Discard), func(c *gin.Context) {
		if !strings.HasPrefix(c.Request.URL.Path, "/run/") {
			c.Header("Cross-Origin-Resource-Policy", "same-origin")
		}
	})
	api := r.Group("/api")
	api.GET("/health", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ok"}) })
	// Only serve the trusted host UI. Imported apps require separate isolation.
	if webDir != "" {
		index := filepath.Join(webDir, "index.html")
		r.StaticFile("/", index)
		r.StaticFile("/workspace", index)
		r.StaticFile("/settings", index)
		r.StaticFile("/tokens", index)
		r.GET("/desk/:id", func(c *gin.Context) { c.File(index) })
		r.Static("/assets", filepath.Join(webDir, "assets"))
	}

	if err = mount(r, root, db, embed); err != nil {
		db.Close()
		return nil, err
	}
	return &Router{r, db, allowed, embed}, nil
}

// Validate the actual authority, never a client-provided forwarding header.
func (r *Router) acceptHost(authority string) bool {
	host := authority
	if ap, err := netip.ParseAddrPort(authority); err == nil {
		if ap.Port() == 0 {
			return false
		}
		ip := ap.Addr()
		return ip.Zone() == "" && (ip.IsLoopback() || r.allowed[ip])
	}
	if strings.HasPrefix(authority, "[") && strings.HasSuffix(authority, "]") {
		host = authority[1 : len(authority)-1]
		if !strings.Contains(host, ":") {
			return false
		}
	} else if name, port, ok := strings.Cut(authority, ":"); ok {
		if !strings.EqualFold(name, "localhost") {
			return false
		}
		ap, err := netip.ParseAddrPort("127.0.0.1:" + port)
		return err == nil && ap.Port() != 0
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.Zone() == "" && (ip.IsLoopback() || r.allowed[ip])
}
