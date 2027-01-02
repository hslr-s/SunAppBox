package server

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"net/http"
	"sun-appbox/internal/config"
	"sun-appbox/internal/model"

	"strings"
	"sun-appbox/internal/library"
	"sync"
	"time"
	"unicode/utf8"
)

type admin = model.Admin
type session struct {
	csrf    string
	expires time.Time
	keys    map[string]string
}
type host struct {
	sync.Mutex
	store     *library.Store
	account   admin
	db        *sessionDB
	sessions  map[digest]*session
	attempts  []time.Time
	uploading chan struct{}
	relaying  chan struct{}
	embed     *embedState
	api       *openapiState
	community *communityStore
	cfg       config.Config
}

func token() string {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}
func fail(c *gin.Context, status int, code, msg string) {
	c.AbortWithStatusJSON(status, gin.H{"error": msg, "code": code})
}

func setSessionCookie(c *gin.Context, sid string, maxAge int) {
	// SameSite=Strict still sends cookies on same-site LAN embedding (same IP or
	// hostname, different port) and on same-origin API calls from inside an
	// embedded AppBox. Do not relax it to Lax/None for cross-site HTTP framing:
	// Lax does not send cookies in third-party iframes, and None requires Secure
	// and would weaken CSRF protection without bypassing browser restrictions.
	c.SetSameSite(http.SameSiteStrictMode)
	c.SetCookie("appbox", sid, maxAge, "/api", "", requestScheme(c.Request) == "https", true)
}

// The database is authoritative. Only per-app runtime keys are process-local.
func (h *host) current(c *gin.Context) (*session, error) {
	sid, _ := c.Cookie("appbox")
	if len(sid) != 64 || h.account.Hash == "" {
		return nil, nil
	}
	hash := tokenHash(sid)
	s, err := h.db.lookup(hash)
	if err != nil {
		return nil, err
	}
	if s == nil {
		delete(h.sessions, hash)
		return nil, nil
	}
	if old := h.sessions[hash]; old != nil {
		s.keys = old.keys
	} else {
		s.keys = map[string]string{}
	}
	h.sessions[hash] = s
	return s, nil
}
func dbFailure(c *gin.Context) { fail(c, 503, "storage", "无法访问会话数据库") }
func (h *host) status(c *gin.Context) {
	h.Lock()
	defer h.Unlock()
	csrf := ""
	s, err := h.current(c)
	if err != nil {
		dbFailure(c)
		return
	}
	if s != nil {
		csrf = s.csrf
	}
	c.JSON(200, gin.H{"setup": h.account.Hash == "", "csrf": csrf})
}

// Caller holds the host lock.
func (h *host) allowPasswordAttempt(c *gin.Context, now time.Time) bool {
	for len(h.attempts) > 0 && now.Sub(h.attempts[0]) > time.Minute {
		h.attempts = h.attempts[1:]
	}
	if len(h.attempts) >= 5 {
		fail(c, 429, "retry", "尝试过多，请稍后再试")
		return false
	}
	h.attempts = append(h.attempts, now)
	return true
}
func validPassword(password string) bool {
	return len(password) <= 72 && utf8.RuneCountInString(password) >= 3
}
func (h *host) login(c *gin.Context) {
	var in struct {
		User, Password string
		Setup          bool
	}
	if c.ShouldBindJSON(&in) != nil || !validPassword(in.Password) || strings.TrimSpace(in.User) == "" || len(in.User) > 80 {
		fail(c, 400, "passwordRule", "请填写用户名，密码至少 3 个字符，最多 72 字节")
		return
	}
	h.Lock()
	defer h.Unlock()
	now := time.Now()
	if !h.allowPasswordAttempt(c, now) {
		return
	}
	if in.Setup && h.account.Hash == "" {
		hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), 12)
		a := admin{ID: 1, User: in.User, Hash: string(hash)}
		if err != nil || h.db.CreateAdmin(a) != nil {
			fail(c, 500, "storage", "管理员保存失败")
			return
		}
		h.account = a
	} else if in.Setup || bcrypt.CompareHashAndPassword([]byte(h.account.Hash), []byte(in.Password)) != nil || h.account.User != in.User {
		fail(c, 401, "credentials", "账户或密码错误，首次设置状态变更请刷新")
		return
	}
	h.attempts = nil
	sid, s, err := h.db.issue(now)
	if err != nil {
		dbFailure(c)
		return
	}
	for k, v := range h.sessions {
		if v.expires.Before(now) {
			delete(h.sessions, k)
		}
	}
	h.sessions[tokenHash(sid)] = s
	setSessionCookie(c, sid, int(h.db.ttl.Seconds()))
	c.JSON(200, gin.H{"csrf": s.csrf})
}
func (h *host) protect(c *gin.Context) {
	h.authorize(c, true)
}

func (h *host) protectWithoutRenewal(c *gin.Context) {
	h.authorize(c, false)
}

func (h *host) authorize(c *gin.Context, renew bool) {
	h.Lock()
	defer h.Unlock()
	s, err := h.current(c)
	if err != nil {
		dbFailure(c)
		return
	}
	if s == nil {
		fail(c, 401, "expired", "请重新登录")
		return
	}
	if subtle.ConstantTimeCompare([]byte(c.GetHeader("X-CSRF")), []byte(s.csrf)) != 1 {
		fail(c, 403, "forbidden", "请求验证失败")
		return
	}
	if renew {
		sid, _ := c.Cookie("appbox")
		hash := tokenHash(sid)
		expires, err := h.db.renew(hash, s.expires.Unix(), time.Now())
		if err != nil {
			dbFailure(c)
			return
		}
		if expires == 0 {
			delete(h.sessions, hash)
			fail(c, 401, "expired", "请重新登录")
			return
		}
		if expires != s.expires.Unix() {
			s.expires = time.Unix(expires, 0)
			setSessionCookie(c, sid, int(h.db.ttl.Seconds()))
		}
	}
	c.Set("session", s)
}
func (h *host) logout(c *gin.Context) {
	h.Lock()
	defer h.Unlock()
	sid, _ := c.Cookie("appbox")
	hash := tokenHash(sid)
	if err := h.db.revoke(hash); err != nil {
		dbFailure(c)
		return
	}
	delete(h.sessions, hash)
	setSessionCookie(c, "", -1)
	c.Status(204)
}
