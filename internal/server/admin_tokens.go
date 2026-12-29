package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

func mountAdminTokens(private *gin.RouterGroup, h *host) {
	private.GET("/principals", h.listPrincipals)
	private.POST("/principals", h.createPrincipal)
	private.POST("/principals/:id/tokens", h.issuePrincipalToken)
	private.DELETE("/principals/:id", h.removePrincipal)
	private.POST("/tokens/:id/revoke", h.revokeAPIToken)
	private.POST("/tokens/:id/rotate", h.rotateAPIToken)
}

type principalInput struct {
	Name    string   `json:"name"`
	Scopes  []string `json:"scopes"`
	TTLDays int      `json:"ttlDays"`
}

func validScopesAndTTL(in principalInput) bool {
	if len(in.Scopes) > len(validScopes) {
		return false
	}
	seen := map[string]bool{}
	for _, s := range in.Scopes {
		if !validScopes[s] || seen[s] {
			return false
		}
		seen[s] = true
	}
	return in.TTLDays == 0 || (in.TTLDays >= 1 && in.TTLDays <= maxTokenTTLDays)
}

func validPrincipalInput(in principalInput) bool {
	if strings.TrimSpace(in.Name) == "" || utf8.RuneCountInString(in.Name) > 64 || strings.IndexFunc(in.Name, unicode.IsControl) >= 0 {
		return false
	}
	return validScopesAndTTL(in)
}

func tokenInputScopes(in principalInput) []string {
	if in.Scopes == nil {
		return []string{}
	}
	return in.Scopes
}

func tokenInputTTL(in principalInput) int {
	if in.TTLDays == 0 {
		return defaultTokenTTLDays
	}
	return in.TTLDays
}

func decodeStrictJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 8192))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	var extra any
	if dec.Decode(&extra) != io.EOF {
		return errors.New("trailing data")
	}
	return nil
}

func (h *host) listPrincipals(c *gin.Context) {
	h.Lock()
	defer h.Unlock()
	list, err := h.api.db.listPrincipals()
	if err != nil {
		dbFailure(c)
		return
	}
	c.JSON(200, list)
}

func (h *host) createPrincipal(c *gin.Context) {
	var in principalInput
	if decodeStrictJSON(c.Request, &in) != nil || !validPrincipalInput(in) {
		fail(c, 400, "principal", "请检查主体名称、权限和有效期")
		return
	}
	h.Lock()
	defer h.Unlock()
	p, secret, err := h.api.db.createPrincipal(strings.TrimSpace(in.Name), tokenInputScopes(in), tokenInputTTL(in))
	if err != nil {
		dbFailure(c)
		return
	}
	c.JSON(201, gin.H{"principal": p, "token": secret})
}

func (h *host) issuePrincipalToken(c *gin.Context) {
	var in principalInput
	if decodeStrictJSON(c.Request, &in) != nil || !validScopesAndTTL(in) {
		fail(c, 400, "principal", "请检查权限和有效期")
		return
	}
	h.Lock()
	defer h.Unlock()
	var exists int
	if err := h.db.QueryRow("SELECT 1 FROM api_principals WHERE id=?", c.Param("id")).Scan(&exists); err != nil {
		fail(c, 404, "principal", "主体不存在")
		return
	}
	id, secret, err := h.api.db.issueToken(c.Param("id"), tokenInputScopes(in), tokenInputTTL(in))
	if err != nil {
		dbFailure(c)
		return
	}
	now := time.Now().Unix()
	c.JSON(201, gin.H{"id": id, "token": id + "." + secret, "scopes": tokenInputScopes(in), "createdAt": now, "expiresAt": now + int64(tokenInputTTL(in))*86400})
}

func (h *host) removePrincipal(c *gin.Context) {
	h.Lock()
	defer h.Unlock()
	if err := h.api.db.deletePrincipal(c.Param("id")); err != nil {
		fail(c, 404, "principal", "主体不存在")
		return
	}
	c.Status(204)
}

func (h *host) revokeAPIToken(c *gin.Context) {
	h.Lock()
	defer h.Unlock()
	if err := h.api.db.revokeToken(c.Param("id")); err != nil {
		fail(c, 404, "principal", "令牌不存在")
		return
	}
	c.Status(204)
}

func (h *host) rotateAPIToken(c *gin.Context) {
	h.Lock()
	defer h.Unlock()
	secret, err := h.api.db.rotateToken(c.Param("id"))
	if err != nil {
		fail(c, 404, "principal", "令牌不存在或已撤销")
		return
	}
	c.JSON(200, gin.H{"token": secret})
}
