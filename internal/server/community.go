package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"sun-appbox/internal/library"
)

const (
	catalogLimit = 512 << 10
	catalogTTL   = time.Hour
	catalogRetry = 30 * time.Second
)

var releasePath = regexp.MustCompile(`^/[A-Za-z0-9-]+/sunappbox-app-[A-Za-z0-9_.-]+/releases/download/[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+\.zip$`)
var iconRevision = regexp.MustCompile(`^[0-9a-f]{40}$`)
var catalogID = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*\.[a-z][a-z0-9]*(-[a-z0-9]+)*$`)

type communityApp struct {
	ID          string `json:"appId"`
	Name        string `json:"name"`
	Author      string `json:"author"`
	Description string `json:"description"`
	Version     string `json:"version"`
	URL         string `json:"url"`
	SHA256      string `json:"sha256"`
	IconURL     string `json:"iconUrl,omitempty"`
}

type communityIndex struct {
	Version int            `json:"schemaVersion"`
	Apps    []communityApp `json:"apps"`
}

type communityStore struct {
	mu                       sync.Mutex
	source, accelerator      string
	apps                     []communityApp
	lastAttempt, lastSuccess time.Time
	settingsPath             string
	generation               uint64
	etag, modified           string
	stale                    bool
	iconCache                map[string][]byte
	iconLoads                chan struct{}
	limits                   library.Limits
	fetch                    func(context.Context, string, string, bool, http.Header) (*http.Response, error)
}

func newCommunity(catalog, accelerator string, limits ...library.Limits) *communityStore {
	source := strings.TrimSpace(catalog)
	if !storeEndpoint(source) {
		source = officialCatalog
	}
	proxy := strings.TrimSpace(accelerator)
	if !storeEndpoint(proxy) {
		proxy = ""
	}
	return &communityStore{source: source, accelerator: proxy, limits: library.LimitsOf(limits...), iconLoads: make(chan struct{}, 4), fetch: communityFetch}
}

func validCommunityURL(raw string) (*url.URL, bool) {
	u, _, err := networkURL(raw)
	return u, err == nil && u.Scheme == "https" && u.Port() == "443" && u.RawFragment == "" && u.Fragment == "" && !strings.Contains(raw, "#")
}

func isReleaseURL(raw string) bool {
	u, ok := validCommunityURL(raw)
	return ok && u.Hostname() == "github.com" && u.RawQuery == "" && !u.ForceQuery && u.EscapedPath() == u.Path && releasePath.MatchString(u.Path)
}

// The official Pages catalog is published from the repository opt-in list.
// A self-declared author or a GitHub URL in a custom catalog is insufficient.
func officialCommunityApp(source string, a communityApp) bool {
	if source != officialCatalog || !strings.EqualFold(a.Author, "SunAppBox") || !isReleaseURL(a.URL) {
		return false
	}
	u, _ := url.Parse(a.URL)
	owner, _, _ := strings.Cut(strings.TrimPrefix(u.Path, "/"), "/")
	return strings.EqualFold(owner, "SunAppBox")
}

// Only an immutable public PNG from the same repository as the release
// can be sent to the browser as an optional catalog image.
func isCommunityIcon(assetURL, iconURL string) bool {
	if !isReleaseURL(assetURL) {
		return false
	}
	asset, _ := url.Parse(assetURL)
	parts := strings.Split(asset.Path, "/")
	prefix := "https://raw.githubusercontent.com/" + parts[1] + "/" + parts[2] + "/"
	revision, ok := strings.CutPrefix(iconURL, prefix)
	if !ok {
		return false
	}
	revision, ok = strings.CutSuffix(revision, "/icon.png")
	return ok && iconRevision.MatchString(revision)
}

func communityFetch(ctx context.Context, raw, requestHost string, github bool, headers http.Header) (*http.Response, error) {
	initial, ok := validCommunityURL(raw)
	if !ok {
		return nil, invalidTarget
	}
	permitted := func(u *url.URL) bool {
		parsed, ok := validCommunityURL(u.String())
		if !ok {
			return false
		}
		name := parsed.Hostname()
		if !github {
			return name == initial.Hostname()
		}
		return name == "github.com" || name == "release-assets.githubusercontent.com" || name == "objects.githubusercontent.com"
	}
	// Pin the exact address used by the socket, including after redirects.
	transport := &http.Transport{DisableKeepAlives: true, DisableCompression: true, TLSHandshakeTimeout: 5 * time.Second, ResponseHeaderTimeout: 8 * time.Second, DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		target := &url.URL{Scheme: "https", Host: addr}
		targets, err := resolveTargetAddresses(ctx, target, requestHost, false, false, "")
		if err != nil {
			return nil, err
		}
		dialer := net.Dialer{Timeout: 2500 * time.Millisecond}
		for _, pinned := range targets {
			conn, err := dialer.DialContext(ctx, network, pinned)
			if err == nil {
				return conn, nil
			}
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
		}
		return nil, errors.New("catalog connection failed")
	}}
	client := &http.Client{Transport: transport, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if raw == officialCatalog || len(via) >= 4 || !permitted(req.URL) {
			return invalidTarget
		}
		return nil
	}}
	if !permitted(initial) {
		return nil, invalidTarget
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, initial.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header = headers.Clone()
	if req.Header == nil {
		req.Header = make(http.Header)
	}
	req.Header.Set("Accept-Encoding", "identity")
	return client.Do(req)
}

func readCommunityIndex(r io.Reader) ([]communityApp, error) {
	raw, err := io.ReadAll(io.LimitReader(r, catalogLimit+1))
	if err != nil || len(raw) > catalogLimit {
		return nil, errors.New("index size")
	}
	var index communityIndex
	if json.Unmarshal(raw, &index) != nil || index.Version != 1 || index.Apps == nil || len(index.Apps) > 500 {
		return nil, errors.New("index format")
	}
	seen := map[string]bool{}
	for _, a := range index.Apps {
		if !catalogID.MatchString(a.ID) || len(a.ID) > 65 || !strings.HasPrefix(a.ID, a.Author+".") || len(a.Author) > 32 || len(strings.TrimPrefix(a.ID, a.Author+".")) > 32 || seen[a.ID] || !nameOK(a.Name) || !nameOK(a.Author) || len([]rune(a.Description)) > 300 ||
			len(a.Version) > 64 || !library.NewerVersion(a.Version, "") ||
			!isReleaseURL(a.URL) || !digestPattern.MatchString(a.SHA256) ||
			(a.IconURL != "" && !isCommunityIcon(a.URL, a.IconURL)) {
			return nil, errors.New("index entry")
		}
		seen[a.ID] = true
	}
	return index.Apps, nil
}

func (s *communityStore) refresh(ctx context.Context, host string, force bool) {
	if (!force && time.Since(s.lastSuccess) < catalogTTL) || time.Since(s.lastAttempt) < catalogRetry {
		return
	}
	s.lastAttempt = time.Now()
	s.stale = true
	if !storeEndpoint(s.source) {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	headers := make(http.Header)
	if s.etag != "" {
		headers.Set("If-None-Match", s.etag)
	}
	if s.modified != "" {
		headers.Set("If-Modified-Since", s.modified)
	}
	resp, err := s.fetch(ctx, s.source, host, false, headers)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode == 304 && s.apps != nil {
		s.stale, s.lastSuccess = false, time.Now()
		return
	}
	if resp.StatusCode != 200 {
		return
	}
	apps, err := readCommunityIndex(resp.Body)
	if err != nil {
		return
	}
	s.lastSuccess = time.Now()
	s.apps, s.etag, s.modified, s.stale = apps, resp.Header.Get("ETag"), resp.Header.Get("Last-Modified"), false
}

func (h *host) communityList(c *gin.Context) {
	s := h.community
	s.mu.Lock()
	s.refresh(c.Request.Context(), c.Request.Host, c.Request.Method == http.MethodPost)
	entries, source, cached, stale := s.apps, s.source, s.apps != nil, s.stale
	s.mu.Unlock()
	type listing struct {
		communityApp
		InstallationID   string `json:"installationId,omitempty"`
		InstalledVersion string `json:"installedVersion,omitempty"`
		Updatable        bool   `json:"updatable"`
		IconPath         string `json:"iconPath,omitempty"`
		Official         bool   `json:"official"`
	}
	apps := make([]listing, 0, len(entries))
	h.Lock()
	defer h.Unlock()
	installed := make(map[string]library.App)
	for _, a := range h.store.Apps {
		if a.AppID != nil {
			installed[*a.AppID] = a
		}
	}
	for _, a := range entries {
		old := installed[a.ID]
		iconPath := ""
		if a.IconURL != "" {
			iconPath = "/api/community/icons/" + a.ID
		}
		apps = append(apps, listing{
			communityApp:     a,
			InstallationID:   old.ID,
			InstalledVersion: old.Version,
			Updatable:        old.PackageSource == "native" && library.NewerVersion(a.Version, old.Version),
			IconPath:         iconPath,
			Official:         officialCommunityApp(source, a),
		})
	}
	c.JSON(200, gin.H{"apps": apps, "cached": cached, "stale": stale})
}

func (s *communityStore) archive(ctx context.Context, host, accelerator string, app communityApp, out *os.File) error {
	raw := app.URL
	if !isReleaseURL(raw) {
		return invalidTarget
	}
	github := accelerator == ""
	if !github {
		u, ok := validCommunityURL(accelerator)
		if !ok || u.RawQuery != "" {
			return invalidTarget
		}
		u.RawQuery = url.Values{"url": {raw}}.Encode()
		raw = u.String()
	}
	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 {
			if ctx.Err() != nil {
				break
			}
			if err := out.Truncate(0); err != nil {
				return err
			}
			if _, err := out.Seek(0, io.SeekStart); err != nil {
				return err
			}
		}
		retry, err := s.downloadRelease(ctx, raw, host, github, app.SHA256, out)
		if !retry {
			return err
		}
	}
	return errors.New("release temporarily unavailable")
}

var releaseIntegrityError = errors.New("release integrity")

func (s *communityStore) downloadRelease(ctx context.Context, raw, host string, github bool, expected string, out io.Writer) (bool, error) {
	resp, err := s.fetch(ctx, raw, host, github, nil)
	if err != nil {
		if errors.Is(err, invalidTarget) {
			return false, err
		}
		return true, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return true, errors.New("release temporarily unavailable")
	}
	if resp.StatusCode != http.StatusOK {
		return false, errors.New("release response")
	}
	if resp.ContentLength > s.limits.Upload {
		return false, releaseIntegrityError
	}
	sum := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, sum), io.LimitReader(resp.Body, s.limits.Upload+1))
	if err != nil {
		return true, err
	}
	if n > s.limits.Upload || hex.EncodeToString(sum.Sum(nil)) != expected {
		return false, releaseIntegrityError
	}
	return false, nil
}

func (h *host) communityInstall(c *gin.Context) {
	var input struct {
		AppID           string `json:"appId"`
		SHA256          string `json:"sha256"`
		PreviousVersion string `json:"previousVersion"`
		InstallationID  string `json:"installationId"`
		Trusted         bool   `json:"trusted"`
	}
	if c.ShouldBindJSON(&input) != nil || !input.Trusted {
		fail(c, 400, "storeTrust", "")
		return
	}
	s := h.community
	s.mu.Lock()
	generation, accelerator := s.generation, s.accelerator
	var app communityApp
	for _, candidate := range s.apps {
		if candidate.ID == input.AppID && candidate.SHA256 == input.SHA256 {
			app = candidate
			break
		}
	}
	s.mu.Unlock()
	if app.ID == "" {
		fail(c, 409, "storeChanged", "")
		return
	}
	select {
	case h.uploading <- struct{}{}:
		defer func() { <-h.uploading }()
	default:
		fail(c, 429, "busy", "")
		return
	}
	dir, err := os.MkdirTemp(h.store.Root, ".community-")
	if err != nil {
		dbFailure(c)
		return
	}
	defer os.RemoveAll(dir)
	archive, err := os.Create(filepath.Join(dir, "release.zip"))
	if err != nil {
		dbFailure(c)
		return
	}
	defer archive.Close()
	if err = s.archive(c.Request.Context(), c.Request.Host, accelerator, app, archive); err != nil {
		if errors.Is(err, releaseIntegrityError) {
			fail(c, 502, "storeIntegrity", "")
		} else {
			fail(c, 502, "storeDownload", "")
		}
		return
	}
	if _, err = archive.Seek(0, io.SeekStart); err != nil {
		dbFailure(c)
		return
	}
	root := filepath.Join(dir, "package")
	if err = os.Mkdir(root, 0700); err != nil {
		dbFailure(c)
		return
	}
	bundle := library.NewBundle(root, s.limits)
	if err = bundle.ReadArchive(archive); err == nil {
		err = bundle.Finish()
	}
	if err != nil {
		packageError(c, err)
		return
	}
	m := bundle.Manifest
	if m == nil || m.AppID != app.ID || m.Version != app.Version || m.Author != app.Author {
		fail(c, 422, "storeManifest", "")
		return
	}
	png, w, ht, err := checkPackageIcon(bundle)
	if err != nil {
		packageError(c, err)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.generation != generation {
		fail(c, 409, "storeChanged", "")
		return
	}
	h.Lock()
	defer h.Unlock()
	current, err := h.current(c)
	if err != nil {
		dbFailure(c)
		return
	}
	if current == nil || current.csrf != c.GetHeader("X-CSRF") {
		fail(c, 401, "expired", "")
		return
	}
	if input.InstallationID != "" {
		old, ok := h.store.Apps[input.InstallationID]
		if !ok || old.AppID == nil || *old.AppID != app.ID || old.Version != input.PreviousVersion {
			fail(c, 409, "storeChanged", "")
			return
		}
		next, err := h.store.PrepareUpdate(old, bundle, "")
		if err == nil {
			_, err = h.store.CommitUpdate(bundle, next)
		}
		if err != nil {
			packageError(c, err)
			return
		}
		for _, session := range h.sessions {
			delete(session.keys, old.ID)
		}
		c.JSON(200, gin.H{"id": old.ID, "warnings": bundle.ManifestWarnings()})
		return
	}
	if h.store.HasAppID(app.ID) {
		fail(c, 409, "duplicateAppID", "")
		return
	}
	record := library.App{}
	if len(png) > 0 {
		icon := h.storeIconLocked(adminIconOwner, png, w, ht)
		if icon.p != nil {
			dbFailure(c)
			return
		}
		record.IconID = icon.resource
	}
	installed, err := h.store.Install(bundle, record)
	if err != nil {
		packageError(c, err)
		return
	}
	c.JSON(201, gin.H{"id": installed.ID, "warnings": bundle.ManifestWarnings()})
}
