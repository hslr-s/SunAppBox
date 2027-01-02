package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const officialCatalog = "https://sunappbox.github.io/store/catalog.json"

type communitySettings struct {
	CatalogURL     string `json:"catalogUrl"`
	AcceleratorURL string `json:"acceleratorUrl"`
}

// Validate syntax and public literal addresses here. DNS and every connection
// are checked and pinned by communityFetch, including after redirects.
func storeEndpoint(raw string) bool {
	u, ok := validCommunityURL(raw)
	if !ok || u.RawQuery != "" || u.ForceQuery {
		return false
	}
	ip, err := netip.ParseAddr(u.Hostname())
	return err != nil || allowedIP(ip, false)
}

func (s communitySettings) valid() bool {
	return storeEndpoint(s.CatalogURL) && (s.AcceleratorURL == "" || storeEndpoint(s.AcceleratorURL))
}

func (s *communityStore) loadSettings(root string) error {
	s.settingsPath = filepath.Join(root, "community-settings.json")
	file, err := os.Open(s.settingsPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer file.Close()
	var settings communitySettings
	decoder := json.NewDecoder(io.LimitReader(file, 64<<10))
	if decoder.Decode(&settings) != nil || decoder.Decode(new(any)) != io.EOF || !settings.valid() {
		return errors.New("invalid community settings file")
	}
	s.source, s.accelerator = settings.CatalogURL, settings.AcceleratorURL
	return nil
}

func (s *communityStore) saveSettings(settings communitySettings) error {
	file, err := os.CreateTemp(filepath.Dir(s.settingsPath), ".community-settings-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = json.NewEncoder(file).Encode(settings)
	if err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err := os.Rename(file.Name(), s.settingsPath); err != nil {
		return err
	}
	if s.source != settings.CatalogURL {
		s.apps, s.etag, s.modified, s.stale = nil, "", "", false
		s.lastAttempt, s.lastSuccess = time.Time{}, time.Time{}
	}
	if s.source != settings.CatalogURL || s.accelerator != settings.AcceleratorURL {
		s.generation++
	}
	s.source, s.accelerator = settings.CatalogURL, settings.AcceleratorURL
	return nil
}

func (h *host) communitySettings(c *gin.Context) {
	s := h.community
	if c.Request.Method == "GET" {
		s.mu.Lock()
		settings := communitySettings{s.source, s.accelerator}
		s.mu.Unlock()
		c.JSON(200, settings)
		return
	}
	settings := communitySettings{CatalogURL: officialCatalog}
	if c.Request.Method == "PUT" {
		var input struct {
			CatalogURL     *string `json:"catalogUrl"`
			AcceleratorURL *string `json:"acceleratorUrl"`
		}
		decoder := json.NewDecoder(c.Request.Body)
		decoder.DisallowUnknownFields()
		if decoder.Decode(&input) != nil || decoder.Decode(new(any)) != io.EOF || input.CatalogURL == nil || input.AcceleratorURL == nil {
			fail(c, 400, "storeInvalidURL", "")
			return
		}
		settings = communitySettings{strings.TrimSpace(*input.CatalogURL), strings.TrimSpace(*input.AcceleratorURL)}
		if !settings.valid() {
			fail(c, 400, "storeInvalidURL", "")
			return
		}
	}
	s.mu.Lock()
	err := s.saveSettings(settings)
	s.mu.Unlock()
	if err != nil {
		dbFailure(c)
		return
	}
	c.JSON(200, settings)
}
