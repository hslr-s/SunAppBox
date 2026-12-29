package library

import (
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// Accept canonical ASCII hosts only. The UI converts international domains to
// punycode. Reject legacy numeric host spellings interpreted as IPv4 by browsers.
var domainLabel = regexp.MustCompile("^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$")
var numericEnd = regexp.MustCompile("(?i)^([0-9]+|0x[0-9a-f]*)$")

func SiteHost(raw string) string {
	if len(raw) > 4096 || strings.Contains(raw, "\\") || strings.IndexFunc(raw, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.User != nil || strings.HasSuffix(u.Host, ":") {
		return ""
	}
	if p := u.Port(); p != "" {
		if n, err := strconv.ParseUint(p, 10, 16); err != nil || n == 0 {
			return ""
		}
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "" || len(host) > 253 {
		return ""
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		if ip.Zone() != "" || ip.Is6() != strings.HasPrefix(u.Host, "[") {
			return ""
		}
		return ip.Unmap().String()
	}
	if strings.HasPrefix(u.Host, "[") {
		return ""
	}
	labels := strings.Split(host, ".")
	for _, label := range labels {
		if !domainLabel.MatchString(label) {
			return ""
		}
	}
	if numericEnd.MatchString(labels[len(labels)-1]) {
		return ""
	}
	return host
}
