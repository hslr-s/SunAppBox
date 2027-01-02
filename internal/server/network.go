package server

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type networkPolicy struct {
	Enabled bool     `json:"enabled"`
	Origins []string `json:"origins"`
}

var hostLabel = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
var invalidTarget = errors.New("network target denied")

// Origins include their scheme and effective port. A bare domain means HTTPS;
// explicit LAN origins require IP literals rather than DNS names.
func networkURL(raw string) (*url.URL, string, error) {
	if len(raw) > 4096 || strings.ContainsAny(raw, "\\\r\n\t ") {
		return nil, "", invalidTarget
	}
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || u.User != nil || u.Fragment != "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, "", invalidTarget
	}
	name := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	port := u.Port()
	if port == "" {
		port = "443"
		if u.Scheme == "http" {
			port = "80"
		}
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 || name == "" || strings.HasSuffix(u.Host, ":") {
		return nil, "", invalidTarget
	}
	if ip, err := netip.ParseAddr(name); err == nil {
		if ip.Zone() != "" {
			return nil, "", invalidTarget
		}
		name = ip.Unmap().String()
	} else {
		if len(name) > 253 || !strings.Contains(name, ".") || strings.HasSuffix(name, ".localhost") {
			return nil, "", invalidTarget
		}
		for _, label := range strings.Split(name, ".") {
			if !hostLabel.MatchString(label) {
				return nil, "", invalidTarget
			}
		}
	}
	u.Host = net.JoinHostPort(name, strconv.Itoa(n))
	return u, u.Scheme + "://" + u.Host, nil
}
func normalizeNetwork(p networkPolicy) (networkPolicy, error) {
	if len(p.Origins) > 12 || p.Enabled && len(p.Origins) == 0 {
		return networkPolicy{}, invalidTarget
	}
	out := networkPolicy{Enabled: p.Enabled, Origins: []string{}}
	for _, raw := range p.Origins {
		raw = strings.TrimSpace(raw)
		if !strings.Contains(raw, "://") {
			raw = "https://" + raw
		}
		u, origin, err := networkURL(raw)
		if err != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.ForceQuery {
			return networkPolicy{}, invalidTarget
		}
		if ip, e := netip.ParseAddr(u.Hostname()); e == nil && !allowedIP(ip, true) {
			return networkPolicy{}, invalidTarget
		}
		if !slices.Contains(out.Origins, origin) {
			out.Origins = append(out.Origins, origin)
		}
	}
	return out, nil
}

var reservedIPs = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"), netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("168.63.129.16/32"),
	netip.MustParsePrefix("100::/64"), netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("64:ff9b::/32"), netip.MustParsePrefix("fd00:ec2::254/128"),
}

func allowedIP(ip netip.Addr, literal bool) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return false
	}
	if ip.IsPrivate() && !literal {
		return false
	}
	for _, p := range reservedIPs {
		if p.Contains(ip) {
			return false
		}
	}
	return ip.Is4() || ip.IsPrivate() || netip.MustParsePrefix("2000::/3").Contains(ip)
}
func pinnedTarget(ctx context.Context, u *url.URL, requestHost string) (string, error) {
	return resolvePinnedTarget(ctx, u, requestHost, true)
}

func resolvePinnedTarget(ctx context.Context, u *url.URL, requestHost string, allowLAN bool) (string, error) {
	return resolveTarget(ctx, u, requestHost, allowLAN, false, "")
}

func resolveTarget(ctx context.Context, u *url.URL, requestHost string, allowLAN, allowPanelLocalPort bool, appPort string) (string, error) {
	targets, err := resolveTargetAddresses(ctx, u, requestHost, allowLAN, allowPanelLocalPort, appPort)
	if err != nil {
		return "", err
	}
	return targets[0], nil
}

func resolveTargetAddresses(ctx context.Context, u *url.URL, requestHost string, allowLAN, allowPanelLocalPort bool, appPort string) ([]string, error) {
	own, ownPort, err := net.SplitHostPort(requestHost)
	if err != nil {
		own = strings.Trim(requestHost, "[]")
	}
	name := u.Hostname()
	sameHost := strings.EqualFold(strings.TrimSuffix(own, "."), name)
	ip, err := netip.ParseAddr(name)
	literal := err == nil
	// This exception applies only to explicitly configured Sun-Panel private IPs.
	// Browser and listener ports are both reserved for AppBox.
	panelLocal := allowPanelLocalPort && literal && ip.IsPrivate() &&
		appPort != "" && u.Port() != appPort && u.Port() != ownPort
	if sameHost && !panelLocal {
		return nil, invalidTarget
	}
	interfaces, err := net.InterfaceAddrs()
	if err != nil {
		return nil, invalidTarget
	}
	local := map[netip.Addr]bool{}
	for _, addr := range interfaces {
		if prefix, err := netip.ParsePrefix(addr.String()); err == nil {
			local[prefix.Addr().Unmap()] = true
		}
	}
	targets := []netip.Addr{ip}
	if !literal {
		targets, err = net.DefaultResolver.LookupNetIP(ctx, "ip", name+".")
		if err != nil {
			return nil, invalidTarget
		}
	}
	if len(targets) == 0 {
		return nil, invalidTarget
	}
	for _, ip := range targets {
		if (local[ip.Unmap()] && !panelLocal) || !allowedIP(ip, literal && allowLAN) {
			return nil, invalidTarget
		}
	}
	out := make([]string, 0, len(targets))
	for _, ip := range targets {
		out = append(out, net.JoinHostPort(ip.Unmap().String(), u.Port()))
	}
	return out, nil
}

type networkCall struct {
	RuntimeKey string
	Request    struct {
		TargetURL string
		Method    string
		Headers   map[string]string
		Body      string
	}
}

func (h *host) networkAllowed(c *gin.Context, key, origin string) bool {
	h.Lock()
	defer h.Unlock()
	a, ok := h.store.Apps[c.Param("id")]
	current, err := h.current(c)
	if !ok || a.Kind != "local" || err != nil || current == nil || current.csrf != c.GetHeader("X-CSRF") || key == "" || current.keys[a.ID] != key {
		return false
	}
	var policy networkPolicy
	return json.Unmarshal([]byte(a.NetworkPolicy), &policy) == nil && policy.Enabled && slices.Contains(policy.Origins, origin)
}
func (h *host) relayNetwork(c *gin.Context) {
	var in networkCall
	if c.ShouldBindJSON(&in) != nil {
		fail(c, 400, "invalidNetworkRequest", "")
		return
	}
	req := in.Request
	u, origin, err := networkURL(req.TargetURL)
	if err != nil {
		fail(c, 400, "invalidNetworkRequest", "")
		return
	}
	if !h.networkAllowed(c, in.RuntimeKey, origin) {
		fail(c, 403, "networkDenied", "")
		return
	}
	switch req.Method {
	case "":
		req.Method = http.MethodGet
	case http.MethodGet, http.MethodHead, http.MethodPost:
	default:
		fail(c, 400, "invalidNetworkRequest", "")
		return
	}
	if len(req.Body) > 64<<10 || (req.Method == http.MethodPost && !json.Valid([]byte(req.Body))) || (req.Method != http.MethodPost && req.Body != "") || len(req.Headers) > 4 {
		fail(c, 400, "invalidNetworkRequest", "")
		return
	}
	select {
	case h.relaying <- struct{}{}:
		defer func() { <-h.relaying }()
	default:
		fail(c, 429, "busy", "")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 8*time.Second)
	defer cancel()
	target, err := pinnedTarget(ctx, u, c.Request.Host)
	if err != nil || !h.networkAllowed(c, in.RuntimeKey, origin) {
		fail(c, 403, "networkDenied", "")
		return
	}
	outbound, err := http.NewRequestWithContext(ctx, req.Method, u.String(), strings.NewReader(req.Body))
	if err != nil {
		fail(c, 400, "invalidNetworkRequest", "")
		return
	}
	outbound.Header.Set("Accept", "application/json, text/plain")
	if req.Method == http.MethodPost {
		outbound.Header.Set("Content-Type", "application/json")
	}
	for k, v := range req.Headers {
		if len(v) > 4096 || strings.ContainsAny(v, "\r\n") {
			fail(c, 400, "invalidNetworkRequest", "")
			return
		}
		switch strings.ToLower(k) {
		case "authorization":
			outbound.Header.Set("Authorization", v)
		case "accept":
			outbound.Header.Set("Accept", v)
		case "content-type":
			if req.Method != http.MethodPost || v != "application/json" {
				fail(c, 400, "invalidNetworkRequest", "")
				return
			}
		default:
			fail(c, 400, "invalidNetworkRequest", "")
			return
		}
	}
	transport := &http.Transport{
		Proxy: nil, DisableKeepAlives: true, DisableCompression: true, MaxResponseHeaderBytes: 32 << 10,
		TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12, ServerName: u.Hostname()},
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, network, target)
		},
	}
	defer transport.CloseIdleConnections()
	client := http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(outbound)
	if err != nil {
		fail(c, 502, "networkFailed", "")
		return
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 && res.StatusCode < 400 {
		fail(c, 502, "networkRedirect", "")
		return
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, (1<<20)+1))
	if err != nil || len(data) > 1<<20 {
		fail(c, 502, "networkFailed", "")
		return
	}
	if !h.networkAllowed(c, in.RuntimeKey, origin) {
		fail(c, 403, "networkDenied", "")
		return
	}
	c.JSON(200, gin.H{"status": res.StatusCode, "body": string(data)})
}
