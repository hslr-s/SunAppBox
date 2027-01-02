package server

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"sun-appbox/internal/library"
)

type sitePreflight struct {
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
}

var unknownEmbedding = sitePreflight{Status: "unknown"}
var siteProbeLimiter struct {
	sync.Mutex
	running bool
	last    time.Time
}
var sensitiveSitePath = regexp.MustCompile(`(?i)(?:^|[/._=-])(?:token|access[_-]?key|api[_-]?key|secret|password|passwd|signature|credential|session|auth|bearer|otp|ticket|signed|invite)(?:$|[/._=-])|[a-z0-9_%-]{32,}`)

func checkSiteEmbedding(c *gin.Context) {
	var input struct {
		URL string `json:"url"`
	}
	if c.ShouldBindJSON(&input) != nil {
		fail(c, 400, "invalidSite", "")
		return
	}
	ancestor, err := url.Parse(requestScheme(c.Request) + "://" + c.Request.Host)
	target, errTarget := siteProbeURL(input.URL)
	if err != nil || errTarget != nil {
		c.JSON(200, unknownEmbedding)
		return
	}
	siteProbeLimiter.Lock()
	if siteProbeLimiter.running || time.Since(siteProbeLimiter.last) < time.Second {
		siteProbeLimiter.Unlock()
		c.JSON(200, unknownEmbedding)
		return
	}
	siteProbeLimiter.last = time.Now()
	siteProbeLimiter.running = true
	siteProbeLimiter.Unlock()
	defer func() {
		siteProbeLimiter.Lock()
		siteProbeLimiter.running = false
		siteProbeLimiter.Unlock()
	}()
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()
	pinned, err := resolvePinnedTarget(ctx, target, c.Request.Host, false)
	if err != nil {
		c.JSON(200, unknownEmbedding)
		return
	}
	dialer := &net.Dialer{}
	transport := &http.Transport{
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, network, pinned)
		},
		DisableKeepAlives: true, DisableCompression: true,
		MaxResponseHeaderBytes: 32 << 10,
	}
	defer transport.CloseIdleConnections()
	c.JSON(200, probeSiteHeaders(ctx, transport, target, ancestor))
}

func siteProbeURL(raw string) (*url.URL, error) {
	u, _, err := networkURL(raw)
	if err != nil || library.SiteHost(raw) == "" || u.ForceQuery || u.RawQuery != "" ||
		sensitiveSitePath.MatchString(u.Path) || strings.ContainsAny(u.Path, "@%=") ||
		(u.Scheme == "http" && u.Port() != "80") || (u.Scheme == "https" && u.Port() != "443") {
		return nil, invalidTarget
	}
	return u, nil
}

func probeSiteHeaders(ctx context.Context, rt http.RoundTripper, target, ancestor *url.URL) sitePreflight {
	// GET reflects normal navigation more closely than HEAD. RoundTrip never
	// follows redirects. Close immediately and inspect headers only.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return unknownEmbedding
	}
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	resp, err := rt.RoundTrip(req)
	if err != nil {
		return unknownEmbedding
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return unknownEmbedding
	}
	return evaluateEmbedding(resp.Header, target, ancestor)
}

func evaluateEmbedding(headers http.Header, target, ancestor *url.URL) sitePreflight {
	hasCSP, ambiguous := false, false
	for _, field := range headers.Values("Content-Security-Policy") {
		for _, policy := range strings.Split(field, ",") {
			for _, directive := range strings.Split(policy, ";") {
				parts := strings.Fields(directive)
				if len(parts) == 0 || !strings.EqualFold(parts[0], "frame-ancestors") {
					continue
				}
				hasCSP = true
				match, known := ancestorMatch(parts[1:], target, ancestor)
				if known && !match {
					return sitePreflight{"blocked", "csp"}
				}
				ambiguous = ambiguous || !known
				break // First occurrence of a directive in each policy wins.
			}
		}
	}
	if hasCSP {
		if ambiguous {
			return unknownEmbedding
		}
		return sitePreflight{Status: "likely_allowed"}
	}
	xfo := headers.Values("X-Frame-Options")
	if len(xfo) == 1 {
		switch strings.ToUpper(strings.TrimSpace(xfo[0])) {
		case "DENY":
			return sitePreflight{"blocked", "deny"}
		case "SAMEORIGIN":
			if !equalSiteOrigin(target, ancestor) {
				return sitePreflight{"blocked", "sameorigin"}
			}
		default:
			return unknownEmbedding
		}
	} else if len(xfo) != 0 {
		return unknownEmbedding
	}
	return sitePreflight{Status: "likely_allowed"}
}

func ancestorMatch(sources []string, target, ancestor *url.URL) (matched, known bool) {
	if len(sources) == 0 || len(sources) == 1 && strings.EqualFold(sources[0], "'none'") {
		return false, true
	}
	known = true
	for _, src := range sources {
		src = strings.ToLower(src)
		switch src {
		case "*":
			return true, true
		case "'self'":
			if equalSiteOrigin(target, ancestor) {
				return true, true
			}
			if strings.EqualFold(target.Hostname(), ancestor.Hostname()) {
				known = false
			}
		case "http:", "https:":
			if src == "http:" || ancestor.Scheme == "https" {
				return true, true
			}
		default:
			u, _, err := networkURL(src)
			if err != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery {
				known = false // Wildcards, paths and scheme-less hosts are conservative unknowns.
			} else if strings.EqualFold(u.Hostname(), ancestor.Hostname()) {
				// Similar sources may match after CSP scheme/port upgrades.
				if equalSiteOrigin(u, ancestor) {
					return true, true
				}
				known = false
			}
		}
	}
	return false, known
}

func equalSiteOrigin(a, b *url.URL) bool {
	effectivePort := func(u *url.URL) string {
		if u.Port() != "" {
			return u.Port()
		}
		if u.Scheme == "https" {
			return "443"
		}
		return "80"
	}
	return a.Scheme == b.Scheme && strings.EqualFold(a.Hostname(), b.Hostname()) && effectivePort(a) == effectivePort(b)
}
