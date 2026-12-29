package server

import (
	"crypto/subtle"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

func (h *host) getAccount(c *gin.Context) {
	h.Lock()
	defer h.Unlock()
	c.Header("Cache-Control", "no-store")
	c.JSON(200, gin.H{"user": h.account.User})
}

func (h *host) updateAccount(c *gin.Context) {
	var in struct{ User, CurrentPassword, Password, ConfirmPassword string }
	if c.ShouldBindJSON(&in) != nil {
		fail(c, 400, "metadata", "")
		return
	}
	if !validPassword(in.CurrentPassword) || (in.Password != "" && !validPassword(in.Password)) {
		fail(c, 400, "passwordRule", "")
		return
	}
	if in.Password != in.ConfirmPassword {
		fail(c, 400, "passwordMismatch", "")
		return
	}
	if strings.TrimSpace(in.User) == "" || len(in.User) > 80 {
		fail(c, 400, "accountNameRule", "")
		return
	}
	h.Lock()
	defer h.Unlock()
	// Another request may have revoked this session since the middleware ran.
	current, err := h.current(c)
	if err != nil {
		dbFailure(c)
		return
	}
	if current == nil {
		fail(c, 401, "expired", "")
		return
	}
	if subtle.ConstantTimeCompare([]byte(c.GetHeader("X-CSRF")), []byte(current.csrf)) != 1 {
		fail(c, 403, "forbidden", "")
		return
	}
	if !h.allowPasswordAttempt(c, time.Now()) {
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(h.account.Hash), []byte(in.CurrentPassword)) != nil {
		fail(c, 403, "currentPasswordWrong", "")
		return
	}
	h.attempts = nil
	if in.User == h.account.User && in.Password == "" {
		fail(c, 400, "accountNoChange", "")
		return
	}
	next := h.account
	next.User = in.User
	// Refresh the hash even for username-only changes so the optimistic write
	// can detect intervening updates and always updates one row on MySQL.
	password := in.Password
	if password == "" {
		password = in.CurrentPassword
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	if err != nil {
		dbFailure(c)
		return
	}
	next.Hash = string(hash)
	if err := h.db.UpdateAdminAndRevoke(h.account, next); err != nil {
		dbFailure(c)
		return
	}
	h.account = next
	clear(h.sessions)
	c.SetSameSite(http.SameSiteStrictMode)
	c.SetCookie("appbox", "", -1, "/api", "", c.Request.TLS != nil, true)
	c.Status(204)
}
