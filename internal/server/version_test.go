package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"sun-appbox/internal/version"
)

type versionRoundTripper func(*http.Request) (*http.Response, error)

func (f versionRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func availableIndex(now time.Time, tag string) versionIndex {
	return versionIndex{
		SchemaVersion: 1, Status: "available", CheckedAt: now, ProjectURL: version.ProjectURL,
		Version: tag, ReleaseURL: version.ProjectURL + "/releases/tag/" + tag,
	}
}

func indexResponse(body string, status int) *http.Response {
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

func TestOfficialVersionIndexValidation(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct {
		name  string
		index versionIndex
	}{
		{"wrong project", versionIndex{SchemaVersion: 1, Status: "no-release", CheckedAt: now, ProjectURL: "https://example.com"}},
		{"stale", availableIndex(now.Add(-48*time.Hour), "v2.1.0")},
		{"future timestamp", availableIndex(now.Add(time.Hour), "v2.1.0")},
		{"prerelease", availableIndex(now, "v2.1.0-rc.1")},
		{"release URL", versionIndex{SchemaVersion: 1, Status: "available", CheckedAt: now, ProjectURL: version.ProjectURL, Version: "v2.1.0", ReleaseURL: "https://example.com/v2.1.0"}},
		{"unknown schema", versionIndex{SchemaVersion: 2, Status: "no-release", CheckedAt: now, ProjectURL: version.ProjectURL}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body, _ := json.Marshal(tc.index)
			client := &http.Client{Transport: versionRoundTripper(func(req *http.Request) (*http.Response, error) {
				if req.URL.String() != version.IndexURL {
					t.Fatalf("unexpected index URL: %s", req.URL)
				}
				return indexResponse(string(body), http.StatusOK), nil
			})}
			if _, err := fetchVersion(context.Background(), client, now); err == nil {
				t.Fatal("accepted invalid index")
			}
		})
	}
	oversized := &http.Client{Transport: versionRoundTripper(func(*http.Request) (*http.Response, error) {
		return indexResponse(strings.Repeat(" ", maxVersionIndex+1), http.StatusOK), nil
	})}
	if _, err := fetchVersion(context.Background(), oversized, now); err == nil {
		t.Fatal("accepted oversized index")
	}
}

func TestVersionCacheAndManualRefresh(t *testing.T) {
	previous := version.BuildTag
	version.BuildTag = "v1.9.0"
	t.Cleanup(func() { version.BuildTag = previous })
	now := time.Now()
	result := availableIndex(now, "v1.10.0")
	calls := 0
	networkError := false
	checker := newVersionChecker()
	checker.client.Transport = versionRoundTripper(func(*http.Request) (*http.Response, error) {
		calls++
		if networkError {
			return nil, errors.New("fixture network failure")
		}
		body, _ := json.Marshal(result)
		return indexResponse(string(body), http.StatusOK), nil
	})
	ctx := context.Background()
	info := checker.info(ctx, false)
	if info.Current != "v1.9.0" || info.Latest != "v1.10.0" || !info.Update {
		t.Fatalf("unexpected version info: %+v", info)
	}
	checker.info(ctx, true)
	if calls != 1 {
		t.Fatal("manual refresh was not rate limited")
	}

	checker.attempted = now.Add(-2 * versionRetryInterval)
	result.RefreshError = true
	info = checker.info(ctx, true)
	if info.Update || info.Latest != "v1.10.0" || info.Status != "unavailable" {
		t.Fatalf("collector failure did not suppress the update: %+v", info)
	}
	checker.attempted = now.Add(-2 * versionRefreshInterval)
	networkError = true
	info = checker.info(ctx, false)
	if calls != 3 || info.Update || info.Latest != "v1.10.0" || info.Status != "unavailable" {
		t.Fatalf("network failure did not preserve the known version: %+v", info)
	}
	checker.attempted = now.Add(-2 * versionRetryInterval)
	networkError = false
	result = versionIndex{SchemaVersion: 1, Status: "no-release", CheckedAt: now, ProjectURL: version.ProjectURL}
	info = checker.info(ctx, false)
	if calls != 4 || info.Update || info.Latest != "" || info.Status != "no-release" {
		t.Fatalf("expected fresh no-release result: %+v", info)
	}
}
