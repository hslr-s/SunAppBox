package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
)

const maxEmbedOrigins = 20

type embedConfig struct {
	Enabled bool     `json:"enabled"`
	Origins []string `json:"origins"`
}

// embedState caches the persisted framing policy. The database is authoritative
// on startup and on every settings update.
type embedState struct {
	mu      sync.RWMutex
	enabled bool
	origins []string
}

func (s *embedState) load(cfg embedConfig) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.enabled = cfg.Enabled
	s.origins = append([]string{}, cfg.Origins...)
}

func (s *embedState) snapshot() embedConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return embedConfig{Enabled: s.enabled, Origins: append([]string{}, s.origins...)}
}

// headers returns the CSP frame-ancestors source list and the legacy
// X-Frame-Options value. X-Frame-Options cannot express a list of origins, so
// it is omitted when embedding is allowed and CSP frame-ancestors becomes the
// sole framing guard. self=true is used for internal /run/ responses, which
// must remain framable by their own AppBox document.
func (s *embedState) headers(self bool) (ancestors, xfo string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !s.enabled {
		if self {
			return "'self'", "SAMEORIGIN"
		}
		return "'none'", "DENY"
	}
	parts := []string{}
	if self {
		parts = append(parts, "'self'")
	}
	parts = append(parts, s.origins...)
	return strings.Join(parts, " "), ""
}

func (db *sessionDB) loadEmbedConfig() (embedConfig, error) {
	row, err := db.Embed()
	if err != nil {
		return embedConfig{}, err
	}
	var origins []string
	if err := json.Unmarshal([]byte(row.Origins), &origins); err != nil {
		return embedConfig{}, err
	}
	if origins == nil {
		origins = []string{}
	}
	return embedConfig{Enabled: row.Enabled, Origins: origins}, nil
}

func (db *sessionDB) saveEmbedConfig(cfg embedConfig) error {
	raw, err := json.Marshal(cfg.Origins)
	if err != nil {
		return err
	}
	return db.SetEmbed(cfg.Enabled, string(raw))
}

func decodeEmbedJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 8192))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	var extra any
	if dec.Decode(&extra) != io.EOF {
		return errors.New("trailing data")
	}
	return nil
}

// normalizeOrigin accepts only explicit http(s) origins with a domain or IP
// host and an optional port. It rejects wildcards, paths, userinfo and control
// characters so the result is safe inside a CSP frame-ancestors directive.
func normalizeOrigin(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 253 || strings.ContainsAny(raw, "*\\?#@ ") || strings.IndexFunc(raw, func(r rune) bool { return r < 0x20 || r == 0x7f }) >= 0 {
		return "", errors.New("invalid origin")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.Host == "" {
		return "", errors.New("invalid origin")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", errors.New("invalid origin")
	}
	host, port := u.Hostname(), u.Port()
	var canonicalHost string
	if strings.Contains(host, ":") {
		ip, err := netip.ParseAddr(host)
		if err != nil || ip.Zone() != "" || !ip.Is6() {
			return "", errors.New("invalid origin")
		}
		canonicalHost = "[" + ip.String() + "]"
	} else if host != "" && strings.IndexFunc(host, func(r rune) bool { return r < '0' || r > '9' }) < 0 && strings.Contains(host, ".") {
		ip, err := netip.ParseAddr(host)
		if err != nil || !ip.Is4() {
			return "", errors.New("invalid origin")
		}
		canonicalHost = ip.String()
	} else {
		name := strings.ToLower(host)
		if len(name) > 253 || strings.HasSuffix(name, ".") {
			return "", errors.New("invalid origin")
		}
		for _, label := range strings.Split(name, ".") {
			if len(label) < 1 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
				return "", errors.New("invalid origin")
			}
			for i := 0; i < len(label); i++ {
				c := label[i]
				if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-') {
					return "", errors.New("invalid origin")
				}
			}
		}
		canonicalHost = name
	}
	var canonicalPort string
	if port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 || strconv.Itoa(n) != port {
			return "", errors.New("invalid origin")
		}
		if !(scheme == "http" && n == 80) && !(scheme == "https" && n == 443) {
			canonicalPort = ":" + port
		}
	}
	return scheme + "://" + canonicalHost + canonicalPort, nil
}

func (h *host) getEmbed(c *gin.Context) {
	c.JSON(200, h.embed.snapshot())
}

func (h *host) putEmbed(c *gin.Context) {
	var in embedConfig
	if decodeEmbedJSON(c.Request, &in) != nil || in.Origins == nil {
		fail(c, 400, "embedOrigin", "请检查内嵌设置格式")
		return
	}
	origins := make([]string, 0, len(in.Origins))
	seen := map[string]bool{}
	for _, raw := range in.Origins {
		if len(origins) >= maxEmbedOrigins {
			fail(c, 400, "embedOrigin", "最多允许 20 个内嵌来源")
			return
		}
		norm, err := normalizeOrigin(raw)
		if err != nil || seen[norm] {
			fail(c, 400, "embedOrigin", "请填写有效的 HTTP(S) 来源，不含路径或通配符")
			return
		}
		seen[norm] = true
		origins = append(origins, norm)
	}
	if in.Enabled && len(origins) == 0 {
		fail(c, 400, "embedOrigin", "开启前请至少添加一个允许的来源")
		return
	}
	cfg := embedConfig{Enabled: in.Enabled, Origins: origins}
	h.Lock()
	defer h.Unlock()
	if err := h.db.saveEmbedConfig(cfg); err != nil {
		dbFailure(c)
		return
	}
	h.embed.load(cfg)
	c.JSON(200, cfg)
}
