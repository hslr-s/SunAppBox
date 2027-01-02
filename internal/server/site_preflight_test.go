package server

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestSiteEmbeddingHeaders(t *testing.T) {
	target, _ := url.Parse("https://site.example/")
	ancestor, _ := url.Parse("https://host.example/")
	for _, tc := range []struct {
		policy, report, xfo []string
		want                sitePreflight
	}{
		{nil, nil, []string{"DENY"}, sitePreflight{"blocked", "deny"}},
		{nil, nil, []string{"sameorigin"}, sitePreflight{"blocked", "sameorigin"}},
		{[]string{"frame-ancestors 'none'"}, nil, nil, sitePreflight{"blocked", "csp"}},
		{[]string{"frame-ancestors https://host.example", "frame-ancestors 'self'"}, nil, nil, sitePreflight{"blocked", "csp"}},
		{[]string{"frame-ancestors https://host.example"}, nil, []string{"DENY"}, sitePreflight{"likely_allowed", ""}},
		{nil, []string{"frame-ancestors 'none'"}, nil, sitePreflight{"likely_allowed", ""}},
		{[]string{"frame-ancestors *.example"}, nil, []string{"DENY"}, unknownEmbedding},
	} {
		h := http.Header{"Content-Security-Policy": tc.policy, "Content-Security-Policy-Report-Only": tc.report, "X-Frame-Options": tc.xfo}
		// Header.Values canonicalizes the lookup key.
		h = canonicalHeaders(h)
		if got := evaluateEmbedding(h, target, ancestor); got != tc.want {
			t.Errorf("%v: got %+v, want %+v", h, got, tc.want)
		}
	}
}

func canonicalHeaders(in http.Header) http.Header {
	out := make(http.Header)
	for key, vals := range in {
		for _, value := range vals {
			out.Add(key, value)
		}
	}
	return out
}

type fixtureProbe func(*http.Request) (*http.Response, error)

func (f fixtureProbe) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestSiteEmbeddingProbeAndProtectedRoute(t *testing.T) {
	for _, raw := range []string{"http://user:password@example.org", "https://example.org/?access_token=x", "https://example.org/token/abc", "http://example.org:3306", "https://example.org/#secret"} {
		if _, err := siteProbeURL(raw); err == nil {
			t.Errorf("accepted sensitive target %q", raw)
		}
	}
	first, _ := url.Parse("https://site.example/")
	parent, _ := url.Parse("http://127.0.0.1:8300")
	for _, code := range []int{302, 200, 0} {
		calls := 0
		got := probeSiteHeaders(context.Background(), fixtureProbe(func(r *http.Request) (*http.Response, error) {
			calls++
			if r.Method != "GET" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
				t.Fatal("unexpected outbound request")
			}
			if code == 0 {
				return nil, context.DeadlineExceeded
			}
			return &http.Response{StatusCode: code, Header: http.Header{"Location": {"http://169.254.169.254/"}, "X-Frame-Options": {"DENY"}}, Body: io.NopCloser(strings.NewReader("unread response"))}, nil
		}), first, parent)
		want := unknownEmbedding
		if code == 200 {
			want = sitePreflight{"blocked", "deny"}
		}
		if got != want || calls != 1 {
			t.Fatalf("%d: %+v (%d calls)", code, got, calls)
		}
	}
	router, err := New("", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer router.Close()
	cookie, csrf := loginFixture(t, router)
	for _, tc := range []struct {
		session, token bool
		want           int
	}{{false, false, 401}, {true, false, 403}, {true, true, 200}} {
		r := httptest.NewRequest("POST", "http://127.0.0.1/api/sites/preflight", strings.NewReader(fmt.Sprintf(`{"url":%q}`, "http://192.168.1.20/")))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-AppBox", "1")
		if tc.session {
			r.AddCookie(cookie)
		}
		if tc.token {
			r.Header.Set("X-CSRF", csrf)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != tc.want || tc.want == 200 && w.Body.String() != `{"status":"unknown"}` {
			t.Fatalf("%d: %s", w.Code, w.Body.String())
		}
	}
}
