package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"sun-appbox/internal/version"
)

const (
	maxVersionIndex        = 8192
	versionRefreshInterval = time.Hour
	versionRetryInterval   = time.Minute
	maxVersionIndexAge     = 36 * time.Hour
)

type versionIndex struct {
	SchemaVersion int       `json:"schemaVersion"`
	Status        string    `json:"status"`
	CheckedAt     time.Time `json:"checkedAt"`
	ProjectURL    string    `json:"projectUrl"`
	Version       string    `json:"version,omitempty"`
	ReleaseURL    string    `json:"releaseUrl,omitempty"`
	RefreshError  bool      `json:"refreshError,omitempty"`
}

type versionInfo struct {
	Current   string     `json:"current"`
	Latest    string     `json:"latest,omitempty"`
	Status    string     `json:"status"`
	Update    bool       `json:"updateAvailable"`
	CheckedAt *time.Time `json:"checkedAt,omitempty"`
	Project   string     `json:"projectUrl"`
	Guide     string     `json:"guideUrl"`
}

type versionChecker struct {
	mu        sync.Mutex
	client    *http.Client
	index     versionIndex
	attempted time.Time
	failed    bool
}

func newVersionChecker() *versionChecker {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	return &versionChecker{client: &http.Client{
		Timeout: 4 * time.Second, Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func fetchVersion(ctx context.Context, client *http.Client, now time.Time) (versionIndex, error) {
	index := versionIndex{}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, version.IndexURL, nil)
	if err != nil {
		return index, err
	}
	req.Header.Set("Accept", "application/json")
	response, err := client.Do(req)
	if err != nil {
		return index, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return index, errors.New("version index not available")
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxVersionIndex+1))
	if err != nil || len(data) > maxVersionIndex {
		return index, errors.New("invalid version index size")
	}
	if err := json.Unmarshal(data, &index); err != nil {
		return versionIndex{}, err
	}
	if index.SchemaVersion != 1 || index.ProjectURL != version.ProjectURL ||
		index.CheckedAt.IsZero() || index.CheckedAt.After(now.Add(5*time.Minute)) ||
		now.Sub(index.CheckedAt) > maxVersionIndexAge {
		return versionIndex{}, errors.New("invalid or stale version index")
	}
	switch index.Status {
	case "available":
		if version.Stable(index.Version) && index.ReleaseURL == version.ProjectURL+"/releases/tag/"+index.Version {
			return index, nil
		}
	case "no-release", "unavailable":
		if index.Version == "" && index.ReleaseURL == "" {
			return index, nil
		}
	}
	return versionIndex{}, errors.New("invalid release metadata")
}

func (checker *versionChecker) info(ctx context.Context, force bool) versionInfo {
	// One request per process, including simultaneous checks from several browsers.
	checker.mu.Lock()
	defer checker.mu.Unlock()

	now := time.Now()
	elapsed := now.Sub(checker.attempted)
	if elapsed >= versionRefreshInterval || ((force || checker.failed) && elapsed >= versionRetryInterval) {
		// A disconnected browser must not poison the shared cache for other users.
		index, err := fetchVersion(context.WithoutCancel(ctx), checker.client, now)
		checker.attempted = time.Now()
		checker.failed = err != nil
		if err == nil {
			checker.index = index
		}
	}

	info := versionInfo{
		Current: version.Current(), Latest: checker.index.Version, Status: "unavailable",
		Project: version.ProjectURL, Guide: version.GuideURL,
	}
	if !checker.index.CheckedAt.IsZero() {
		checkedAt := checker.index.CheckedAt
		info.CheckedAt = &checkedAt
	}
	if !checker.failed && !checker.index.RefreshError && now.Sub(checker.index.CheckedAt) <= maxVersionIndexAge {
		info.Status = checker.index.Status
		info.Update = info.Status == "available" && version.Newer(info.Current, info.Latest)
	}
	return info
}

func mountVersion(passive, active *gin.RouterGroup) {
	checker := newVersionChecker()
	passive.GET("/version", func(c *gin.Context) {
		c.JSON(http.StatusOK, checker.info(c.Request.Context(), false))
	})
	active.POST("/version/check", func(c *gin.Context) {
		c.JSON(http.StatusOK, checker.info(c.Request.Context(), true))
	})
}
