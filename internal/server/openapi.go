package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"sun-appbox/internal/library"
)

var (
	requestIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)
	authHeaderValue  = regexp.MustCompile(`^Bearer [A-Za-z0-9._-]{36}\.[0-9a-f]{64}$`)
	querySlug        = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
)

type openapiState struct {
	db         *openapiDB
	external   bool
	gatewayTLS bool
	mu         sync.Mutex
	authFails  map[string][]time.Time
	ops        map[string][]time.Time
	uploads    chan struct{}
}

func newOpenAPIState(db *openapiDB, external, gatewayTLS bool) *openapiState {
	return &openapiState{
		db:         db,
		external:   external,
		gatewayTLS: gatewayTLS,
		authFails:  map[string][]time.Time{},
		ops:        map[string][]time.Time{},
		uploads:    make(chan struct{}, 2),
	}
}

// Remove temporary extraction directories left by an interrupted process.
func cleanOpenAPITemp(root string) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), ".openapi-") {
			os.RemoveAll(filepath.Join(root, e.Name()))
		}
	}
}

func mountOpenAPI(r *gin.Engine, h *host) {
	g := r.Group("/openapi/v1", h.api.guard)
	g.GET("/apps", h.readOpenAPIApps)
	g.GET("/apps/:appID", h.readOpenAPIApps)
	g.POST("/apps/:appID/package", h.updateOpenAPIPackage)
	g.GET("/apps/:appID/network", h.openAPINetwork)
	g.PUT("/apps/:appID/network", h.openAPINetwork)
	g.POST("/apps", h.createOpenAPIApp)
	g.PATCH("/apps/:appID", h.updateOpenAPIApp)
	g.DELETE("/apps/:appID", h.deleteOpenAPIApp)
	g.POST("/icons", h.uploadOpenAPIIcon)
}

type apiProblem struct {
	status     int
	reason     string
	title      string
	detail     string
	entries    []string
	retryAfter int
}

var problemTitles = map[string]string{
	"UNSUPPORTED_MANIFEST_VERSION": "此应用需要更高版本的光匣，请升级光匣后再安装",
	"INVALID_REQUEST":              "请求无效",
	"INVALID_TOKEN":                "令牌无效",
	"INSUFFICIENT_SCOPE":           "权限不足",
	"APP_NOT_FOUND":                "应用不存在",
	"APP_ID_CONFLICT":              "应用标识冲突",
	"VERSION_CONFLICT":             "版本冲突",
	"PACKAGE_CHANGED":              "包内容或当前版本已变化",
	"KEY_CONFLICT":                 "幂等键冲突",
	"IN_PROGRESS":                  "请求处理中",
	"LIMIT_EXCEEDED":               "超出限制",
	"UNSUPPORTED_MEDIA":            "不支持的媒体类型",
	"INVALID_ENTRY":                "入口无效",
	"ENTRY_REQUIRED":               "需要指定入口",
	"INVALID_ARCHIVE":              "压缩包无效",
	"INVALID_URL":                  "网址无效",
	"INVALID_ICON":                 "图标无效",
	"INVALID_FIELD":                "字段无效",
	"RATE_LIMITED":                 "请求过于频繁",
	"INTERNAL":                     "内部错误",
	"UNAVAILABLE":                  "服务不可用",
}

func problem(status int, reason string) *apiProblem {
	return &apiProblem{status: status, reason: reason, title: problemTitles[reason]}
}

func (s *openapiState) writeProblem(c *gin.Context, p *apiProblem) {
	if p == nil {
		p = problem(500, "INTERNAL")
	}
	id := c.GetString("requestID")
	if id == "" {
		id, _ = library.NewID()
		c.Set("requestID", id)
		c.Header("Request-Id", id)
	}
	c.Header("Cache-Control", "no-store")
	if p.status == 401 {
		c.Header("WWW-Authenticate", "Bearer")
	}
	if p.retryAfter > 0 {
		c.Header("Retry-After", itoa(p.retryAfter))
	}
	body := struct {
		Type       string   `json:"type"`
		Reason     string   `json:"reason"`
		Title      string   `json:"title"`
		Status     int      `json:"status"`
		Instance   string   `json:"instance"`
		Detail     string   `json:"detail,omitempty"`
		Entries    []string `json:"entries,omitempty"`
		RetryAfter int      `json:"retryAfter,omitempty"`
	}{
		Type:       "/openapi/v1/problems/" + p.reason,
		Reason:     p.reason,
		Title:      p.title,
		Status:     p.status,
		Instance:   c.Request.URL.Path,
		Detail:     p.detail,
		Entries:    p.entries,
		RetryAfter: p.retryAfter,
	}
	c.Data(p.status, "application/problem+json; charset=utf-8", mustJSON(body))
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		return []byte(`{"type":"/openapi/v1/problems/INTERNAL","reason":"INTERNAL","title":"内部错误","status":500,"instance":"/"}`)
	}
	return b
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

func (s *openapiState) guard(c *gin.Context) {
	reqID := c.GetHeader("Request-Id")
	if reqID == "" {
		reqID, _ = library.NewID()
	} else if !requestIDPattern.MatchString(reqID) {
		generated, _ := library.NewID()
		c.Set("requestID", generated)
		c.Header("Request-Id", generated)
		s.writeProblem(c, problem(400, "INVALID_REQUEST"))
		return
	}
	c.Set("requestID", reqID)
	c.Header("Request-Id", reqID)
	c.Header("Cache-Control", "no-store")

	// Never relax the host UI's origin, CORS or CSRF boundaries.
	if !sameOrigin(c.Request) {
		s.writeProblem(c, problem(400, "INVALID_REQUEST"))
		return
	}
	if c.GetHeader("Sec-Fetch-Site") == "cross-site" {
		s.writeProblem(c, problem(400, "INVALID_REQUEST"))
		return
	}

	// External entry is closed by default. Non-loopback requires an explicit
	// switch plus HTTPS (direct TLS or a controlled trusted gateway).
	if !loopbackAuthority(c.Request.Host) {
		if !s.external || (c.Request.TLS == nil && !s.gatewayTLS) {
			s.writeProblem(c, problem(503, "UNAVAILABLE"))
			return
		}
	}

	// Reject legacy token headers, URL parameters and cookie authentication.
	values := c.Request.Header.Values("Authorization")
	if len(values) != 1 || c.Query("token") != "" || c.GetHeader("X-API-Token") != "" || c.GetHeader("X-Token") != "" || c.GetHeader("Cookie") != "" {
		s.authFail(c)
		return
	}
	raw := values[0]
	if !authHeaderValue.MatchString(raw) {
		s.authFail(c)
		return
	}
	secret := strings.TrimPrefix(raw, "Bearer ")
	info, err := s.db.lookupToken(secret)
	if err != nil {
		s.writeProblem(c, problem(503, "UNAVAILABLE"))
		return
	}
	if info == nil {
		s.authFail(c)
		return
	}
	c.Set("apiToken", info)
	c.Next()
}

func (s *openapiState) authFail(c *gin.Context) {
	ip := clientIP(c.Request)
	now := time.Now()
	s.mu.Lock()
	var recent []time.Time
	for _, t := range s.authFails[ip] {
		if now.Sub(t) < time.Minute {
			recent = append(recent, t)
		}
	}
	if len(recent) >= 10 {
		s.mu.Unlock()
		wait := 60 - int(now.Sub(recent[0]).Seconds())
		if wait < 1 {
			wait = 1
		}
		p := problem(429, "RATE_LIMITED")
		p.retryAfter = wait
		s.writeProblem(c, p)
		return
	}
	s.authFails[ip] = append(recent, now)
	s.mu.Unlock()
	s.writeProblem(c, problem(401, "INVALID_TOKEN"))
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func loopbackAuthority(authority string) bool {
	host := authority
	if ap, err := netip.ParseAddrPort(authority); err == nil {
		return ap.Addr().IsLoopback()
	}
	if strings.HasPrefix(authority, "[") && strings.HasSuffix(authority, "]") {
		host = authority[1 : len(authority)-1]
	} else if name, port, ok := strings.Cut(authority, ":"); ok {
		if _, err := netip.ParseAddrPort("127.0.0.1:" + port); err != nil {
			return false
		}
		host = name
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.IsLoopback()
}

func (s *openapiState) limit(c *gin.Context, op string, perMinute int) bool {
	info := c.MustGet("apiToken").(*tokenInfo)
	key := info.PrincipalID + "|" + op
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	var recent []time.Time
	for _, t := range s.ops[key] {
		if now.Sub(t) < time.Minute {
			recent = append(recent, t)
		}
	}
	if len(recent) >= perMinute {
		wait := 60 - int(now.Sub(recent[0]).Seconds())
		if wait < 1 {
			wait = 1
		}
		p := problem(429, "RATE_LIMITED")
		p.retryAfter = wait
		s.writeProblem(c, p)
		return false
	}
	s.ops[key] = append(recent, now)
	return true
}

type apiParse func(raw []byte) (fingerprint [32]byte, exec func() apiOutcome, p *apiProblem)
type apiOutcome struct {
	status   int
	body     []byte
	resource string
	p        *apiProblem
}

// execute enforces scope, key, rate limits and idempotency around one operation.
func (s *openapiState) execute(c *gin.Context, scope, op string, maxBody int64, upload bool, parse apiParse) {
	info := c.MustGet("apiToken").(*tokenInfo)
	if !s.db.hasScope(info, scope) {
		s.writeProblem(c, problem(403, "INSUFFICIENT_SCOPE"))
		return
	}
	if c.Request.URL.RawQuery != "" || len(c.Request.URL.Query()) > 0 {
		s.writeProblem(c, problem(400, "INVALID_REQUEST"))
		return
	}
	key := strings.ToLower(c.GetHeader("Idempotency-Key"))
	if !querySlug.MatchString(key) {
		s.writeProblem(c, problem(400, "INVALID_REQUEST"))
		return
	}
	limits := map[string]int{"package": 10, "network": 12, "create": 10, "update": 20, "delete": 20, "icon": 30}
	if !s.limit(c, op, limits[op]) {
		return
	}
	if upload {
		select {
		case s.uploads <- struct{}{}:
			defer func() { <-s.uploads }()
		default:
			p := problem(429, "RATE_LIMITED")
			p.retryAfter = 1
			s.writeProblem(c, p)
			return
		}
	}
	var raw []byte
	if maxBody > 0 {
		var err error
		raw, err = io.ReadAll(io.LimitReader(c.Request.Body, maxBody+1))
		if err != nil {
			s.writeProblem(c, problem(400, "INVALID_REQUEST"))
			return
		}
		if int64(len(raw)) > maxBody {
			s.writeProblem(c, problem(413, "LIMIT_EXCEEDED"))
			return
		}
	} else if c.Request.ContentLength > 0 || c.GetHeader("Transfer-Encoding") != "" {
		s.writeProblem(c, problem(400, "INVALID_REQUEST"))
		return
	}
	fingerprint, exec, p := parse(raw)
	if p != nil {
		s.writeProblem(c, p)
		return
	}
	path := c.Request.URL.Path
	now := time.Now()
	replay, state, err := s.db.beginIdempotency(info.PrincipalID, c.Request.Method, path, key, fingerprint, now)
	if err != nil {
		s.writeProblem(c, problem(503, "UNAVAILABLE"))
		return
	}
	if replay != nil {
		writeAPIResult(c, replay.StatusCode, replay.Body)
		return
	}
	if state == "KEY_CONFLICT" || state == "IN_PROGRESS" {
		s.writeProblem(c, problem(409, state))
		return
	}
	out := exec()
	if out.p != nil {
		s.abort(c, info.PrincipalID, path, key)
		s.writeProblem(c, out.p)
		return
	}
	if err := s.db.completeIdempotency(info.PrincipalID, c.Request.Method, path, key, out.status, out.body, out.resource); err != nil {
		s.writeProblem(c, problem(503, "UNAVAILABLE"))
		return
	}
	writeAPIResult(c, out.status, out.body)
}

func (s *openapiState) abort(c *gin.Context, principalID, path, key string) {
	if err := s.db.abortIdempotency(principalID, c.Request.Method, path, key); err != nil {
		// Best-effort cleanup; a stale slot expires or is reconciled at restart.
	}
}

func writeAPIResult(c *gin.Context, status int, body []byte) {
	if status == http.StatusNoContent || len(body) == 0 {
		c.Status(status)
		return
	}
	c.Data(status, "application/json; charset=utf-8", body)
}

// canonicalFingerprint hashes sorted multipart fields and file digests without
// multipart boundaries, trace headers or credentials.
func canonicalFingerprint(fields map[string]string, fileName string, fileDigest [32]byte, fileSize int64) [32]byte {
	h := sha256.New()
	h.Write([]byte("multipart\n"))
	for _, k := range sortedKeys(fields) {
		h.Write([]byte(k))
		h.Write([]byte{0})
		h.Write([]byte(fields[k]))
		h.Write([]byte{0})
	}
	h.Write([]byte("file\n"))
	h.Write([]byte(fileName))
	h.Write([]byte{0})
	h.Write([]byte(hex.EncodeToString(fileDigest[:])))
	h.Write([]byte{0})
	h.Write([]byte(itoa64(fileSize)))
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}

func jsonFingerprint(v any) [32]byte {
	b, _ := json.Marshal(v)
	sum := sha256.Sum256(append([]byte("json\n"), b...))
	return sum
}

func itoa64(n int64) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0 && keys[j] < keys[j-1]; j-- {
			keys[j], keys[j-1] = keys[j-1], keys[j]
		}
	}
	return keys
}
