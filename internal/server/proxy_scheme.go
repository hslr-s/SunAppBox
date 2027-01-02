package server

import (
	"net"
	"net/http"
	"net/netip"
)

type proxyHTTPSKey struct{}

func requestScheme(req *http.Request) string {
	if req.TLS != nil || req.Context().Value(proxyHTTPSKey{}) == true {
		return "https"
	}
	return "http"
}

func resolveRequestScheme(req *http.Request, proxies []netip.Prefix) (string, bool) {
	direct := requestScheme(req)
	host, _, err := net.SplitHostPort(req.RemoteAddr)
	if err != nil {
		return direct, true
	}
	ip, err := netip.ParseAddr(host)
	if err != nil || ip.Zone() != "" {
		return direct, true
	}
	for _, proxy := range proxies {
		if !proxy.Contains(ip.Unmap()) {
			continue
		}
		// Proxy contract: overwrite the single authoritative header and strip
		// alternate scheme headers. Never use any forwarded authority.
		for _, name := range []string{"Forwarded", "X-Forwarded-Scheme", "X-Forwarded-Ssl", "Front-End-Https", "X-Url-Scheme", "X-Scheme"} {
			if len(req.Header.Values(name)) != 0 {
				return "", false
			}
		}
		values := req.Header.Values("X-Forwarded-Proto")
		if len(values) == 0 {
			return direct, true
		}
		if len(values) != 1 || (values[0] != "http" && values[0] != "https") ||
			(req.TLS != nil && values[0] != "https") {
			return "", false
		}
		return values[0], true
	}
	return direct, true
}

func sameOrigin(req *http.Request) bool {
	origins := req.Header.Values("Origin")
	return len(origins) == 0 || (len(origins) == 1 && origins[0] == requestScheme(req)+"://"+req.Host)
}
