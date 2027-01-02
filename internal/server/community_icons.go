package server

import (
	"context"
	"io"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

func (h *host) communityIcon(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cross-Origin-Resource-Policy", "same-origin")
	c.Header("Content-Security-Policy", "default-src 'none'; sandbox")
	if site := c.GetHeader("Sec-Fetch-Site"); site == "cross-site" || site == "same-site" {
		c.Status(http.StatusForbidden)
		return
	}
	h.Lock()
	session, err := h.current(c)
	h.Unlock()
	if err != nil || session == nil {
		c.Status(http.StatusUnauthorized)
		return
	}

	s := h.community
	s.mu.Lock()
	var source string
	for _, a := range s.apps {
		if a.ID == c.Param("app") && a.IconURL != "" && isCommunityIcon(a.URL, a.IconURL) {
			source = a.IconURL
			break
		}
	}
	icon := s.iconCache[source]
	s.mu.Unlock()
	if source == "" {
		c.Status(http.StatusNotFound)
		return
	}
	if icon == nil {
		select {
		case s.iconLoads <- struct{}{}:
			defer func() { <-s.iconLoads }()
		default:
			c.Status(http.StatusTooManyRequests)
			return
		}
		icon = s.fetchCommunityIcon(c.Request.Context(), c.Request.Host, source)
		if icon == nil {
			c.Status(http.StatusBadGateway)
			return
		}
		s.mu.Lock()
		if len(s.iconCache) >= 32 || s.iconCache == nil {
			s.iconCache = make(map[string][]byte)
		}
		s.iconCache[source] = icon
		s.mu.Unlock()
	}
	c.Header("Cache-Control", "private, max-age=300")
	c.Data(http.StatusOK, "image/png", icon)
}

func (s *communityStore) fetchCommunityIcon(ctx context.Context, host, source string) []byte {
	const limit = 128 << 10
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	response, err := s.fetch(ctx, source, host, false, nil)
	if err != nil {
		return nil
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil || len(raw) > limit {
		return nil
	}
	icon, _, _, problem := transcodeIcon(raw, "image/png", "image/png")
	if problem != nil {
		return nil
	}
	return icon
}
