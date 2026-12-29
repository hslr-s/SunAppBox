package server

import (
	"context"
	"net/netip"
	"slices"
	"testing"
)

func TestNetworkPolicyBoundary(t *testing.T) {
	p, e := normalizeNetwork(networkPolicy{Enabled: true, Origins: []string{"API.Example.COM.", "https://api.example.com:443", "http://192.168.10.25:8080"}})
	if e != nil || !slices.Equal(p.Origins, []string{"https://api.example.com:443", "http://192.168.10.25:8080"}) {
		t.Fatal(p, e)
	}
	for _, raw := range []string{"*", "*.example.com", "http://localhost", "http://127.0.0.1:8300", "http://[::ffff:127.0.0.1]", "https://user:pass@example.com", "http://169.254.169.254", "http://168.63.129.16", "http://[fd00:ec2::254]", "https://api.example.com/path", "https://api.example.com?x=y", "file:///tmp/x", "http://10.0.0.0/8", "http://api.example.com:0"} {
		if _, err := normalizeNetwork(networkPolicy{Enabled: true, Origins: []string{raw}}); err == nil {
			t.Error("allowed invalid origin", raw)
		}
	}
	for _, address := range []string{"::1", "10.0.0.1", "172.20.0.1", "192.168.1.1", "100.64.0.1", "::ffff:127.0.0.1", "169.254.169.254", "192.0.2.1", "fd00:ec2::254"} {
		if allowedIP(netip.MustParseAddr(address), false) {
			t.Error("allowed nonpublic DNS result", address)
		}
	}
	u, origin, err := networkURL("http://192.168.10.25:8080/v1")
	if err != nil || origin != "http://192.168.10.25:8080" {
		t.Fatal(origin, err)
	}
	if _, err = pinnedTarget(context.Background(), u, "192.168.10.25:8300"); err == nil {
		t.Error("did not block current host across ports")
	}
	_, other, _ := networkURL("http://192.168.10.25:8081/v1")
	if slices.Contains(p.Origins, other) {
		t.Error("port mismatch was allowed")
	}
}
