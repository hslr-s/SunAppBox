package server

import (
	"github.com/gin-gonic/gin"
	"sun-appbox/internal/model"
)

type frameSettings struct {
	Selected  []string `json:"selected"`
	Available []string `json:"available"`
	Sandbox   string   `json:"sandbox"`
	Allow     string   `json:"allow"`
	Custom    bool     `json:"custom"`
}

// The first release runs iframe content without sandbox or feature restrictions.
func framePolicy(a model.App) frameSettings {
	return frameSettings{}
}

func (h *host) setFramePermissions(c *gin.Context) {
	h.Lock()
	defer h.Unlock()
	active, err := h.current(c)
	if err != nil {
		dbFailure(c)
		return
	}
	if active == nil || active.csrf != c.GetHeader("X-CSRF") {
		fail(c, 401, "expired", "")
		return
	}
	c.Status(204)
}
