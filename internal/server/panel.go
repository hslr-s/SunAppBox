package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"sun-appbox/internal/model"
)

type panelConfig struct {
	APIOrigin   string `json:"apiOrigin"`
	PanelOrigin string `json:"panelOrigin"`
	BoxOrigin   string `json:"boxOrigin"`
}

func (h *host) panelView(c *gin.Context, row model.PanelSettings) {
	cfg := h.embed.snapshot()
	c.JSON(200, struct {
		panelConfig
		Configured bool `json:"configured"`
		Allowed    bool `json:"allowed"`
	}{panelConfig{row.APIOrigin, row.PanelOrigin, row.BoxOrigin}, row.AccessToken != "",
		cfg.Enabled && slices.Contains(cfg.Origins, row.PanelOrigin)})
}
func (h *host) getPanel(c *gin.Context) {
	row, err := h.db.Panel()
	if err != nil {
		dbFailure(c)
		return
	}
	h.panelView(c, row)
}
func panelOrigin(raw string) (string, error) {
	return normalizeOrigin(strings.TrimSuffix(strings.TrimSpace(raw), "/"))
}
func (h *host) putPanel(c *gin.Context) {
	var in struct {
		panelConfig
		Token string `json:"token"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, 400, "panelInvalid", "")
		return
	}
	if strings.TrimSpace(in.PanelOrigin) == "" {
		in.PanelOrigin = in.APIOrigin
	}
	var err error
	for _, field := range []struct {
		value   *string
		message string
	}{
		{&in.APIOrigin, "panelAPIInvalid"}, {&in.PanelOrigin, "panelBrowserInvalid"}, {&in.BoxOrigin, "panelBoxInvalid"},
	} {
		*field.value, err = panelOrigin(*field.value)
		if err != nil {
			fail(c, 400, field.message, "")
			return
		}
	}
	api, err := panelTarget(in.APIOrigin, in.BoxOrigin)
	if err != nil {
		fail(c, 400, "panelAPIInvalid", "")
		return
	}
	if in.PanelOrigin == in.BoxOrigin {
		fail(c, 400, "panelBrowserInvalid", "")
		return
	}
	if net.ParseIP(api.Hostname()) != nil {
		if _, err := pinPanelTarget(c.Request.Context(), api, c.Request, h.cfg.Server.Address); err != nil {
			fail(c, 400, "panelTargetDenied", "")
			return
		}
	}
	value := strings.TrimSpace(in.Token)
	if len(value) > 1024 || strings.IndexFunc(value, func(r rune) bool { return r <= 32 || r >= 127 }) >= 0 {
		fail(c, 400, "panelTokenInvalid", "")
		return
	}
	h.Lock()
	defer h.Unlock()
	row, err := h.db.Panel()
	if err != nil {
		dbFailure(c)
		return
	}
	if value == "" && (row.AccessToken == "" || row.APIOrigin != in.APIOrigin) {
		fail(c, 400, "panelTokenNeeded", "")
		return
	}
	if value != "" {
		row.AccessToken = value
	}
	if row.InstallKey == "" {
		row.InstallKey = token()[:32]
	}
	row.APIOrigin, row.PanelOrigin, row.BoxOrigin = in.APIOrigin, in.PanelOrigin, in.BoxOrigin
	if err = h.db.SetPanel(row); err != nil {
		dbFailure(c)
		return
	}
	h.panelView(c, row)
}
func (h *host) allowPanelOrigin(c *gin.Context) {
	var in struct {
		Origin string `json:"origin"`
	}
	if c.ShouldBindJSON(&in) != nil {
		fail(c, 400, "panelInvalid", "")
		return
	}
	h.Lock()
	defer h.Unlock()
	row, err := h.db.Panel()
	if err != nil {
		dbFailure(c)
		return
	}
	if row.AccessToken == "" {
		fail(c, 409, "panelSetupNeeded", "")
		return
	}
	if in.Origin != row.PanelOrigin {
		fail(c, 409, "panelInvalid", "")
		return
	}
	cfg := h.embed.snapshot()
	if !slices.Contains(cfg.Origins, row.PanelOrigin) {
		if len(cfg.Origins) >= maxEmbedOrigins {
			fail(c, 409, "embedOrigin", "")
			return
		}
		cfg.Origins = append(cfg.Origins, row.PanelOrigin)
	}
	cfg.Enabled = true
	if err = h.db.saveEmbedConfig(cfg); err != nil {
		dbFailure(c)
		return
	}
	h.embed.load(cfg)
	h.panelView(c, row)
}

type panelGroup struct {
	ID    uint   `json:"id"`
	Title string `json:"title"`
}
type panelCard struct {
	ID         uint       `json:"id,omitempty"`
	OnlyName   string     `json:"onlyName"`
	Title      string     `json:"title"`
	URL        string     `json:"url"`
	Group      uint       `json:"itemCardGroupId"`
	OpenMethod string     `json:"openMethod"`
	ShowTitle  bool       `json:"showTitle"`
	Size       string     `json:"cardSize,omitempty"`
	Icon       *panelIcon `json:"icon,omitempty"`
}
type panelClient struct {
	base, token string
	send        *http.Client
}

func (p panelClient) request(ctx context.Context, method, path string, input, output any) (int, error) {
	var body io.Reader
	contentType := ""
	if input != nil {
		raw, err := json.Marshal(input)
		if err != nil {
			return 0, err
		}
		body = bytes.NewReader(raw)
		contentType = "application/json"
	}
	return p.requestBody(ctx, method, path, contentType, body, output)
}

func (p panelClient) requestBody(ctx context.Context, method, path, contentType string, body io.Reader, output any) (int, error) {
	req, err := http.NewRequestWithContext(ctx, method, p.base+"/openapi/v2/"+path, body)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+p.token)
	req.Header.Set("Accept", "application/json")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	res, err := p.send.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	if res.StatusCode >= 200 && res.StatusCode < 300 && output != nil {
		err = json.NewDecoder(io.LimitReader(res.Body, 256<<10)).Decode(output)
	}
	return res.StatusCode, err
}
func (p panelClient) create(ctx context.Context, card panelCard) (int, error) {
	var returned panelCard
	code, err := p.request(ctx, http.MethodPost, "itemCards", card, &returned)
	if code == 201 && err == nil && samePanelCard(card, returned) {
		return 201, nil
	}
	if err != nil || code == 409 || code == 201 {
		// Separate budget so a timed-out POST can be reconciled without retrying it.
		verify, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		returned, status, readErr := p.findCard(verify, card.OnlyName)
		if readErr == nil && status == 200 {
			if samePanelCard(card, returned) {
				return 200, nil
			}
			return 409, nil
		}
	}
	return code, errors.New("panel request unsuccessful")
}
func (p panelClient) findCard(ctx context.Context, name string) (panelCard, int, error) {
	var card panelCard
	status, err := p.request(ctx, http.MethodGet, "itemCards?onlyName="+url.QueryEscape(name), nil, &card)
	return card, status, err
}
func samePanelCard(a, b panelCard) bool {
	return b.ID > 0 && a.OnlyName == b.OnlyName && a.URL == b.URL && a.Group == b.Group && b.OpenMethod == "modal" && (a.Size == "" || a.Size == b.Size)
}

func panelTarget(apiOrigin, boxOrigin string) (*url.URL, error) {
	api, _, err := networkURL(apiOrigin)
	if err != nil {
		return nil, err
	}
	box, err := url.Parse(boxOrigin)
	if err != nil {
		return nil, err
	}
	boxPort := box.Port()
	if boxPort == "" {
		boxPort = "80"
		if box.Scheme == "https" {
			boxPort = "443"
		}
	}
	if strings.EqualFold(api.Hostname(), box.Hostname()) && api.Port() == boxPort {
		return nil, invalidTarget
	}
	return api, nil
}

func pinPanelTarget(ctx context.Context, target *url.URL, request *http.Request, address string) (string, error) {
	_, appPort, _ := net.SplitHostPort(address)
	authority := request.Host
	if _, _, err := net.SplitHostPort(authority); err != nil {
		port := "80"
		if request.TLS != nil {
			port = "443"
		}
		authority = net.JoinHostPort(strings.Trim(authority, "[]"), port)
	}
	return resolveTarget(ctx, target, authority, true, true, appPort)
}

var panelSlots = make(chan struct{}, 2)

func (h *host) withPanel(c *gin.Context, action func(panelClient, model.PanelSettings)) {
	select {
	case panelSlots <- struct{}{}:
		defer func() { <-panelSlots }()
	default:
		fail(c, 429, "busy", "")
		return
	}
	row, err := h.db.Panel()
	if err != nil {
		dbFailure(c)
		return
	}
	if row.AccessToken == "" {
		fail(c, 409, "panelSetupNeeded", "")
		return
	}
	u, err := panelTarget(row.APIOrigin, row.BoxOrigin)
	if err != nil {
		fail(c, 400, "panelInvalid", "")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()
	pinned, err := pinPanelTarget(ctx, u, c.Request, h.cfg.Server.Address)
	if err != nil {
		fail(c, 502, "panelConnection", "")
		return
	}
	dialer := net.Dialer{}
	rt := &http.Transport{DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return dialer.DialContext(ctx, network, pinned)
	},
		DisableKeepAlives: true, DisableCompression: true, MaxResponseHeaderBytes: 32 << 10}
	defer rt.CloseIdleConnections()
	client := &http.Client{Transport: rt, Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	action(panelClient{row.APIOrigin, row.AccessToken, client}, row)
}
func (h *host) testPanel(c *gin.Context) {
	h.withPanel(c, func(p panelClient, _ model.PanelSettings) {
		var identity struct {
			ID uint `json:"id"`
		}
		status, err := p.request(c.Request.Context(), http.MethodGet, "me", nil, &identity)
		if status == http.StatusUnauthorized || status == http.StatusForbidden {
			fail(c, 502, "panelTokenRejected", "")
			return
		}
		if status != 200 || err != nil || identity.ID == 0 {
			fail(c, 502, "panelConnection", "")
			return
		}
		c.Status(204)
	})
}
func (h *host) panelGroups(c *gin.Context) {
	h.withPanel(c, func(p panelClient, _ model.PanelSettings) {
		groups := []panelGroup{}
		if status, err := p.request(c.Request.Context(), http.MethodGet, "itemCardGroups", nil, &groups); status != 200 || err != nil {
			fail(c, 502, "panelConnection", "")
			return
		}
		c.JSON(200, groups)
	})
}

var panelPublishing = make(chan struct{}, 1)

func (h *host) createPanelCard(c *gin.Context) {
	var in struct {
		AppID  string `json:"appId"`
		Group  uint   `json:"group"`
		Origin string `json:"origin"`
		Size   string `json:"cardSize"`
	}
	if c.ShouldBindJSON(&in) != nil || in.Group == 0 {
		fail(c, 400, "panelInvalid", "")
		return
	}
	if in.Size == "" {
		in.Size = "1x1"
	}
	if !slices.Contains([]string{"1x1", "1x2", "2x2"}, in.Size) {
		fail(c, 400, "panelInvalidSize", "")
		return
	}
	select {
	case panelPublishing <- struct{}{}:
		defer func() { <-panelPublishing }()
	default:
		fail(c, 429, "busy", "")
		return
	}
	h.withPanel(c, func(p panelClient, row model.PanelSettings) {
		if in.Origin != row.PanelOrigin {
			fail(c, 409, "panelInvalid", "")
			return
		}
		cfg := h.embed.snapshot()
		if !cfg.Enabled || !slices.Contains(cfg.Origins, row.PanelOrigin) {
			fail(c, 409, "panelAllowNeeded", "")
			return
		}
		h.Lock()
		app, exists := h.store.Apps[in.AppID]
		h.Unlock()
		if !exists {
			fail(c, 404, "missing", "")
			return
		}
		query := url.Values{"app": {app.ID}, "panel": {"1"}}
		card := panelCard{OnlyName: "sunappbox_" + row.InstallKey + "_" + app.ID, Title: panelTextLimit(app.Name, 50),
			URL: row.BoxOrigin + "/workspace?" + query.Encode(), Group: in.Group, OpenMethod: "modal", ShowTitle: true, Size: in.Size}
		ctx := c.Request.Context()
		existing, status, err := p.findCard(ctx, card.OnlyName)
		if err != nil || status != 200 && status != 404 {
			fail(c, 502, "panelConnection", "")
			return
		}
		if status == 200 {
			if !samePanelCard(card, existing) {
				fail(c, 409, "panelConflict", "")
				return
			}
			c.JSON(200, gin.H{"existing": true})
			return
		}
		card.Icon, err = h.panelAppIcon(ctx, p, app)
		if err != nil {
			fail(c, 502, "panelIconUpload", "")
			return
		}
		code, err := p.create(ctx, card)
		if code == 409 {
			fail(c, 409, "panelConflict", "")
			return
		}
		if err != nil {
			fail(c, 502, "panelConnection", "")
			return
		}
		c.JSON(200, gin.H{"existing": code == 200})
	})
}
