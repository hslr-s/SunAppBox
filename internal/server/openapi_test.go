package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	mysqldriver "github.com/go-sql-driver/mysql"
	"sun-appbox/internal/config"
	"sun-appbox/internal/library"
)

type openAPIFixture struct {
	t         *testing.T
	r         *Router
	root      string
	csrf      string
	cookie    *http.Cookie
	key       int
	principal string
	token     string
}

func newOpenAPIFixture(t *testing.T, scopes []string) *openAPIFixture {
	t.Helper()
	root := t.TempDir()
	r, err := New("", root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	f := &openAPIFixture{t: t, r: r, root: root}
	req := httptest.NewRequest("POST", "http://127.0.0.1/api/session", strings.NewReader(`{"user":"admin","password":"123","setup":true}`))
	req.Header.Set("X-AppBox", "1")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("setup: %d %s", w.Code, w.Body.String())
	}
	f.cookie = w.Result().Cookies()[0]
	var s struct{ CSRF string }
	json.Unmarshal(w.Body.Bytes(), &s)
	f.csrf = s.CSRF
	f.principal, f.token = f.createPrincipal("ai-client", scopes)
	return f
}

func (f *openAPIFixture) createPrincipal(name string, scopes []string) (string, string) {
	f.t.Helper()
	body, _ := json.Marshal(map[string]any{"name": name, "scopes": scopes})
	req := httptest.NewRequest("POST", "http://127.0.0.1/api/principals", bytes.NewReader(body))
	req.Header.Set("X-AppBox", "1")
	req.Header.Set("X-CSRF", f.csrf)
	req.AddCookie(f.cookie)
	w := httptest.NewRecorder()
	f.r.ServeHTTP(w, req)
	if w.Code != 201 {
		f.t.Fatalf("create principal: %d %s", w.Code, w.Body.String())
	}
	var out struct {
		Principal struct{ ID string } `json:"principal"`
		Token     string              `json:"token"`
	}
	json.Unmarshal(w.Body.Bytes(), &out)
	return out.Principal.ID, out.Token
}

func (f *openAPIFixture) admin(method, path string, body []byte) *httptest.ResponseRecorder {
	f.t.Helper()
	req := httptest.NewRequest(method, "http://127.0.0.1"+path, bytes.NewReader(body))
	req.Header.Set("X-AppBox", "1")
	req.Header.Set("X-CSRF", f.csrf)
	req.AddCookie(f.cookie)
	w := httptest.NewRecorder()
	f.r.ServeHTTP(w, req)
	return w
}

func (f *openAPIFixture) call(method, path, token, idempotencyKey string, contentType string, body []byte, headers map[string]string) *httptest.ResponseRecorder {
	f.t.Helper()
	if idempotencyKey == "auto" {
		f.key++
		idempotencyKey = "00000000-0000-4000-8000-" + pad12(f.key)
	}
	req := httptest.NewRequest(method, "http://127.0.0.1"+path, bytes.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	f.r.ServeHTTP(w, req)
	return w
}

func pad12(n int) string {
	s := "000000000000" + itoa(n)
	return s[len(s)-12:]
}

func assertProblem(t *testing.T, w *httptest.ResponseRecorder, status int, reason string) {
	t.Helper()
	if w.Code != status {
		t.Fatalf("got %d want %d: %s", w.Code, status, w.Body.String())
	}
	if !strings.HasPrefix(w.Header().Get("Content-Type"), "application/problem+json") {
		t.Fatalf("content type: %q body: %s", w.Header().Get("Content-Type"), w.Body.String())
	}
	var p struct {
		Type, Reason, Instance string
		Status                 int
	}
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	if p.Reason != reason || p.Status != status || p.Type != "/openapi/v1/problems/"+reason || p.Instance == "" {
		t.Fatalf("unexpected problem: %+v", p)
	}
	if w.Header().Get("Request-Id") == "" || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("missing headers: %v", w.Header())
	}
}

func samplePNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x), G: uint8(y), B: 128, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func sampleJPEG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func multipartBody(t *testing.T, fields map[string]string, fileName, fileMIME string, file []byte) (string, []byte) {
	t.Helper()
	var buf bytes.Buffer
	m := multipart.NewWriter(&buf)
	for k, v := range fields {
		if err := m.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	if fileName != "" {
		h := make(textproto.MIMEHeader)
		h.Set("Content-Disposition", `form-data; name="file"; filename="`+fileName+`"`)
		h.Set("Content-Type", fileMIME)
		part, err := m.CreatePart(h)
		if err != nil {
			t.Fatal(err)
		}
		part.Write(file)
	}
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
	return m.FormDataContentType(), buf.Bytes()
}

func zipBody(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		io.WriteString(w, content)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestOpenAPIAuthAndTokenManagement(t *testing.T) {
	scopes := []string{scopeCreate, scopeDelete, scopeIconUpload}
	f := newOpenAPIFixture(t, scopes)
	key := "11111111-1111-4111-8111-111111111111"
	path := "/openapi/v1/apps"
	body := []byte(`{"kind":"online","name":"工具","url":"https://tools.example.invalid/"}`)

	assertProblem(t, f.call("POST", path, "", key, "application/json", body, nil), 401, "INVALID_TOKEN")
	assertProblem(t, f.call("POST", path, "00000000-0000-4000-8000-000000000000."+strings.Repeat("a", 64), key, "application/json", body, nil), 401, "INVALID_TOKEN")
	assertProblem(t, f.call("POST", path+"?token="+f.token, "", key, "application/json", body, map[string]string{"X-API-Token": "x"}), 401, "INVALID_TOKEN")
	w := f.call("POST", path, f.token, key, "application/json", body, map[string]string{"Cookie": "appbox=x"})
	if w.Code != 401 || w.Header().Get("WWW-Authenticate") != "Bearer" {
		t.Fatalf("cookie auth: %d %v", w.Code, w.Header())
	}
	assertProblem(t, f.call("POST", path, f.token, "", "application/json", body, nil), 400, "INVALID_REQUEST")
	assertProblem(t, f.call("POST", path, f.token, key, "application/json", body, map[string]string{"Request-Id": "bad id"}), 400, "INVALID_REQUEST")

	w = f.call("POST", path, f.token, key, "application/json", body, map[string]string{"Request-Id": "trace.1"})
	if w.Code != 201 || w.Header().Get("Request-Id") != "trace.1" {
		t.Fatalf("create: %d %s", w.Code, w.Body.String())
	}

	// Insufficient scope.
	_, limited := f.createPrincipal("delete-only", []string{scopeDelete})
	assertProblem(t, f.call("POST", path, limited, "auto", "application/json", body, nil), 403, "INSUFFICIENT_SCOPE")

	// Revoke and rotate.
	w = f.admin("POST", "/api/tokens/"+strings.Split(f.token, ".")[0]+"/revoke", nil)
	if w.Code != 204 {
		t.Fatalf("revoke: %d", w.Code)
	}
	assertProblem(t, f.call("POST", path, f.token, "auto", "application/json", body, nil), 401, "INVALID_TOKEN")
	w = f.admin("GET", "/api/principals", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), f.token[:36]) {
		t.Fatalf("list: %d %s", w.Code, w.Body.String())
	}
}

func TestOpenAPIIconLifecycle(t *testing.T) {
	f := newOpenAPIFixture(t, []string{scopeCreate, scopeDelete, scopeIconUpload})
	pngData := samplePNG(t, 1024, 512)
	ct, body := multipartBody(t, nil, "icon.png", "image/png", pngData)
	w := f.call("POST", "/openapi/v1/icons", f.token, "auto", ct, body, nil)
	if w.Code != 201 {
		t.Fatalf("upload icon: %d %s", w.Code, w.Body.String())
	}
	var icon iconResult
	json.Unmarshal(w.Body.Bytes(), &icon)
	if icon.MediaType != "image/png" || icon.Width != 512 || icon.Height != 256 || !strings.HasPrefix(icon.Path, "/icons/") {
		t.Fatalf("icon: %+v", icon)
	}
	stored, err := readStoredIcon(f.root, icon.IconID)
	if err != nil || len(stored) == 0 {
		t.Fatalf("stored icon: %v", err)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(stored))
	if err != nil || cfg.Width != 512 || cfg.Height != 256 {
		t.Fatalf("transcoded config: %v %+v", err, cfg)
	}
	// Deduplication: same bytes, different key -> same iconID.
	w = f.call("POST", "/openapi/v1/icons", f.token, "auto", ct, body, nil)
	if w.Code != 201 || !strings.Contains(w.Body.String(), icon.IconID) {
		t.Fatalf("dedup: %d %s", w.Code, w.Body.String())
	}
	// JPEG upload is transcoded to PNG.
	jct, jbody := multipartBody(t, nil, "photo.jpg", "image/jpeg", sampleJPEG(t))
	w = f.call("POST", "/openapi/v1/icons", f.token, "auto", jct, jbody, nil)
	if w.Code != 201 || !strings.Contains(w.Body.String(), `"mediaType":"image/png"`) {
		t.Fatalf("jpeg: %d %s", w.Code, w.Body.String())
	}
	// Fake SVG / mismatched magic is rejected.
	sct, sbody := multipartBody(t, nil, "x.png", "image/png", []byte("<svg xmlns='http://www.w3.org/2000/svg'></svg>"))
	assertProblem(t, f.call("POST", "/openapi/v1/icons", f.token, "auto", sct, sbody, nil), 422, "INVALID_ICON")

	// Icon read requires administrator session.
	req := httptest.NewRequest("GET", "http://127.0.0.1/api/icons/"+icon.IconID+".png", nil)
	rec := httptest.NewRecorder()
	f.r.ServeHTTP(rec, req)
	if rec.Code != 401 {
		t.Fatalf("unauth icon read: %d", rec.Code)
	}
	rec = f.admin("GET", "/api/icons/"+icon.IconID+".png", nil)
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/png" || !bytes.Equal(rec.Body.Bytes(), stored) {
		t.Fatalf("admin icon read: %d %s", rec.Code, rec.Header().Get("Content-Type"))
	}

	// Cross-principal icon references are rejected.
	_, other := f.createPrincipal("other", []string{scopeCreate})
	ob := []byte(`{"kind":"online","name":"工具","url":"https://tools.example.invalid/","iconID":"` + icon.IconID + `"}`)
	assertProblem(t, f.call("POST", "/openapi/v1/apps", other, "auto", "application/json", ob, nil), 422, "INVALID_FIELD")
}

func readStoredIcon(root, id string) ([]byte, error) {
	return os.ReadFile(filepath.Join(root, "icons", id+".png"))
}

func TestOpenAPICreateOnlineAndLocal(t *testing.T) {
	f := newOpenAPIFixture(t, []string{scopeCreate, scopeDelete, scopeIconUpload})
	// Online: reject privilege escalation, unknown fields and host aliases.
	for _, bad := range []string{
		`{"kind":"online","name":"X","url":"https://tools.example.invalid/","trustMode":true}`,
		`{"kind":"online","name":"X","url":"https://tools.example.invalid/","Compatible":true}`,
	} {
		assertProblem(t, f.call("POST", "/openapi/v1/apps", f.token, "auto", "application/json", []byte(bad), nil), 400, "INVALID_REQUEST")
	}
	for _, bad := range []string{
		`{"kind":"online","name":"X","url":"http://127.0.0.1:9999/"}`,
		`{"kind":"online","name":"X","url":"http://localhost:9999/"}`,
		`{"kind":"online","name":"X","url":"https://user:pass@tools.example.invalid/"}`,
		`{"kind":"online","name":"X","url":"file:///etc/passwd"}`,
	} {
		assertProblem(t, f.call("POST", "/openapi/v1/apps", f.token, "auto", "application/json", []byte(bad), nil), 422, "INVALID_URL")
	}
	ct, iconBody := multipartBody(t, nil, "icon.png", "image/png", samplePNG(t, 64, 64))
	w := f.call("POST", "/openapi/v1/icons", f.token, "auto", ct, iconBody, nil)
	var icon iconResult
	json.Unmarshal(w.Body.Bytes(), &icon)

	w = f.call("POST", "/openapi/v1/apps", f.token, "auto", "application/json", []byte(`{"kind":"online","name":"在线工具","url":"https://tools.example.invalid/","iconID":"`+icon.IconID+`"}`), nil)
	if w.Code != 201 {
		t.Fatalf("online create: %d %s", w.Code, w.Body.String())
	}
	var app createdApp
	json.Unmarshal(w.Body.Bytes(), &app)
	if app.Kind != "online" || app.TrustMode || app.IconID != icon.IconID || app.URL != "https://tools.example.invalid/" || app.Warnings == nil {
		t.Fatalf("online app: %+v", app)
	}

	// Single HTML with fixed root path warning.
	html := []byte(`<!doctype html><html><body><script src="/assets/app.js"></script></body></html>`)
	ct, body := multipartBody(t, map[string]string{"kind": "local", "name": "单页"}, "index.html", "text/html", html)
	w = f.call("POST", "/openapi/v1/apps", f.token, "auto", ct, body, nil)
	if w.Code != 201 {
		t.Fatalf("html create: %d %s", w.Code, w.Body.String())
	}
	app = createdApp{}
	json.Unmarshal(w.Body.Bytes(), &app)
	if app.Entry != "index.html" || len(app.Warnings) != 1 || app.Warnings[0] != "FIXED_PATH" {
		t.Fatalf("html app: %+v", app)
	}

	// Nested ZIP with explicit entry.
	z := zipBody(t, map[string]string{"dist/index.html": "<html>ok</html>", "dist/app.js": "console.log(1)"})
	ct, body = multipartBody(t, map[string]string{"kind": "local", "name": "打包应用", "entry": "dist/index.html"}, "build.zip", "application/zip", z)
	w = f.call("POST", "/openapi/v1/apps", f.token, "auto", ct, body, nil)
	if w.Code != 201 {
		t.Fatalf("zip create: %d %s", w.Code, w.Body.String())
	}
	app = createdApp{}
	json.Unmarshal(w.Body.Bytes(), &app)
	if app.Entry != "dist/index.html" {
		t.Fatalf("zip app: %+v", app)
	}

	// Ambiguous entry -> ENTRY_REQUIRED with sorted entries. Use a separate
	// principal so the per-principal create rate limit does not mask validation.
	_, extra := f.createPrincipal("extra", []string{scopeCreate})
	z = zipBody(t, map[string]string{"a.html": "<html>a</html>", "b.html": "<html>b</html>"})
	ct, body = multipartBody(t, map[string]string{"kind": "local", "name": "多入口"}, "build.zip", "application/zip", z)
	w = f.call("POST", "/openapi/v1/apps", extra, "auto", ct, body, nil)
	if w.Code != 422 || !strings.Contains(w.Body.String(), `"reason":"ENTRY_REQUIRED"`) || !strings.Contains(w.Body.String(), `"a.html"`) {
		t.Fatalf("entry required: %d %s", w.Code, w.Body.String())
	}
	ct, body = multipartBody(t, map[string]string{"kind": "local", "name": "多入口", "entry": "missing.html"}, "build.zip", "application/zip", z)
	assertProblem(t, f.call("POST", "/openapi/v1/apps", extra, "auto", ct, body, nil), 422, "INVALID_ENTRY")

	// Path traversal in ZIP.
	z = zipBody(t, map[string]string{"../escape.html": "<html>no</html>"})
	ct, body = multipartBody(t, map[string]string{"kind": "local", "name": "越界"}, "build.zip", "application/zip", z)
	assertProblem(t, f.call("POST", "/openapi/v1/apps", extra, "auto", ct, body, nil), 422, "INVALID_ARCHIVE")
}

func TestOpenAPIRateLimit(t *testing.T) {
	f := newOpenAPIFixture(t, []string{scopeCreate})
	payload := []byte(`{"kind":"online","name":"工具","url":"https://tools.example.invalid/"}`)
	for i := 0; i < 10; i++ {
		w := f.call("POST", "/openapi/v1/apps", f.token, "auto", "application/json", payload, nil)
		if w.Code != 201 {
			t.Fatalf("request %d: %d %s", i, w.Code, w.Body.String())
		}
	}
	w := f.call("POST", "/openapi/v1/apps", f.token, "auto", "application/json", payload, nil)
	assertProblem(t, w, 429, "RATE_LIMITED")
	if w.Header().Get("Retry-After") == "" {
		t.Fatal("missing Retry-After")
	}
}

func TestOpenAPIIdempotencyAndDeleteOwnership(t *testing.T) {
	f := newOpenAPIFixture(t, []string{scopeCreate, scopeDelete})
	key := "22222222-2222-4222-8222-222222222222"
	payload := []byte(`{"kind":"online","name":"工具","url":"https://tools.example.invalid/"}`)
	w := f.call("POST", "/openapi/v1/apps", f.token, key, "application/json", payload, nil)
	if w.Code != 201 {
		t.Fatalf("first: %d %s", w.Code, w.Body.String())
	}
	first := w.Body.Bytes()
	var app createdApp
	json.Unmarshal(first, &app)

	// Same key, same body -> replay same status and body with new Request-Id.
	w = f.call("POST", "/openapi/v1/apps", f.token, key, "application/json", payload, map[string]string{"Request-Id": "retry-1"})
	if w.Code != 201 || !bytes.Equal(w.Body.Bytes(), first) || w.Header().Get("Request-Id") != "retry-1" {
		t.Fatalf("replay: %d %s", w.Code, w.Body.String())
	}
	// Same key, different body -> conflict.
	assertProblem(t, f.call("POST", "/openapi/v1/apps", f.token, key, "application/json", []byte(`{"kind":"online","name":"别的","url":"https://other.example.invalid/"}`), nil), 409, "KEY_CONFLICT")

	// Cross-principal delete -> 404.
	_, other := f.createPrincipal("other", []string{scopeDelete})
	dkey := "33333333-3333-4333-8333-333333333333"
	assertProblem(t, f.call("DELETE", "/openapi/v1/apps/"+app.AppID, other, dkey, "", nil, nil), 404, "APP_NOT_FOUND")

	// Owner delete -> 204, idempotent replay -> 204, new key -> 404.
	w = f.call("DELETE", "/openapi/v1/apps/"+app.AppID, f.token, dkey, "", nil, nil)
	if w.Code != 204 {
		t.Fatalf("delete: %d %s", w.Code, w.Body.String())
	}
	// Replay of original creation must not resurrect the app.
	w = f.call("POST", "/openapi/v1/apps", f.token, key, "application/json", payload, nil)
	if w.Code != 201 || !bytes.Equal(w.Body.Bytes(), first) {
		t.Fatalf("create replay after delete: %d", w.Code)
	}
	assertProblem(t, f.call("DELETE", "/openapi/v1/apps/"+app.AppID, f.token, "auto", "", nil, nil), 404, "APP_NOT_FOUND")
	assertProblem(t, f.call("DELETE", "/openapi/v1/apps/not-a-uuid", f.token, "auto", "", nil, nil), 400, "INVALID_REQUEST")
}

func TestOpenAPIExternalClosedByDefault(t *testing.T) {
	t.Setenv("APPBOX_ALLOWED_HOSTS", "192.168.50.10")
	f := newOpenAPIFixture(t, []string{scopeCreate})
	req := httptest.NewRequest("POST", "http://192.168.50.10:8080/openapi/v1/apps", strings.NewReader(`{"kind":"online","name":"X","url":"https://tools.example.invalid/"}`))
	req.Host = "192.168.50.10:8080"
	req.Header.Set("Authorization", "Bearer "+f.token)
	req.Header.Set("Idempotency-Key", "44444444-4444-4444-8444-444444444444")
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	f.r.ServeHTTP(w, req)
	assertProblem(t, w, 503, "UNAVAILABLE")
}

func TestOpenAPIPersistenceAcrossRestart(t *testing.T) {
	testPersistenceAcrossRestart(t, nil)
}

func TestMySQLPersistenceAcrossRestart(t *testing.T) {
	dsn := os.Getenv("APPBOX_TEST_HTTP_MYSQL_DSN")
	if dsn == "" {
		t.Skip("needs a dedicated empty MySQL database")
	}
	parsed, err := mysqldriver.ParseDSN(dsn)
	if err != nil {
		t.Fatal(err)
	}
	host, portStr, err := net.SplitHostPort(parsed.Addr)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatal(err)
	}
	testPersistenceAcrossRestart(t, &config.MySQLConfig{
		Host: host, Port: port, Username: parsed.User,
		Password: parsed.Passwd, Database: parsed.DBName,
	})
}

func testPersistenceAcrossRestart(t *testing.T, mysql *config.MySQLConfig) {
	root := t.TempDir()
	start := func() *Router {
		cfg, err := config.Load(config.Options{DisableDefaultFile: true, LookupEnv: func(string) (string, bool) { return "", false }})
		if err != nil {
			t.Fatal(err)
		}
		cfg.Storage.DataDir = root
		if mysql != nil {
			cfg.Database.Driver = "mysql"
			cfg.Database.MySQL = *mysql
		} else {
			cfg.Database.SQLitePath = filepath.Join(root, "auth.sqlite")
		}
		r, err := NewWithConfig(cfg)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	r1 := start()
	f := &openAPIFixture{t: t, r: r1, root: root}
	req := httptest.NewRequest("POST", "http://127.0.0.1/api/session", strings.NewReader(`{"user":"admin","password":"123","setup":true}`))
	req.Header.Set("X-AppBox", "1")
	w := httptest.NewRecorder()
	r1.ServeHTTP(w, req)
	f.cookie = w.Result().Cookies()[0]
	var sess struct{ CSRF string }
	json.Unmarshal(w.Body.Bytes(), &sess)
	f.csrf = sess.CSRF
	f.principal, f.token = f.createPrincipal("persistent", []string{scopeCreate, scopeDelete})

	key := "55555555-5555-4555-8555-555555555555"
	payload := []byte(`{"kind":"online","name":"持久化","url":"https://tools.example.invalid/"}`)
	w = f.call("POST", "/openapi/v1/apps", f.token, key, "application/json", payload, nil)
	if w.Code != 201 {
		t.Fatalf("create: %d %s", w.Code, w.Body.String())
	}
	first := w.Body.Bytes()
	r1.Close()

	r2 := start()
	f.r = r2
	w = f.call("POST", "/openapi/v1/apps", f.token, key, "application/json", payload, nil)
	if w.Code != 201 || !bytes.Equal(w.Body.Bytes(), first) {
		t.Fatalf("replay after restart: %d %s", w.Code, w.Body.String())
	}
	w = f.admin("POST", "/api/tokens/"+strings.Split(f.token, ".")[0]+"/revoke", nil)
	if w.Code != 204 {
		t.Fatalf("revoke: %d", w.Code)
	}
	assertProblem(t, f.call("POST", "/openapi/v1/apps", f.token, "auto", "application/json", payload, nil), 401, "INVALID_TOKEN")
	r2.Close()
}

func TestOpenAPIConcurrentIdempotency(t *testing.T) {
	f := newOpenAPIFixture(t, []string{scopeCreate})
	key := "66666666-6666-4666-8666-666666666666"
	payload := []byte(`{"kind":"online","name":"并发","url":"https://tools.example.invalid/"}`)
	const n = 4
	type res struct {
		code int
		body []byte
	}
	results := make(chan res, n)
	for i := 0; i < n; i++ {
		go func() {
			req := httptest.NewRequest("POST", "http://127.0.0.1/openapi/v1/apps", bytes.NewReader(payload))
			req.Header.Set("Authorization", "Bearer "+f.token)
			req.Header.Set("Idempotency-Key", key)
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			f.r.ServeHTTP(w, req)
			results <- res{w.Code, w.Body.Bytes()}
		}()
	}
	created := 0
	var first []byte
	for i := 0; i < n; i++ {
		r := <-results
		switch r.code {
		case 201:
			created++
			if first == nil {
				first = r.body
			} else if !bytes.Equal(first, r.body) {
				t.Fatalf("inconsistent replay: %s vs %s", first, r.body)
			}
		case 409:
			if !strings.Contains(string(r.body), `"IN_PROGRESS"`) {
				t.Fatalf("unexpected conflict: %s", r.body)
			}
		default:
			t.Fatalf("unexpected status %d: %s", r.code, r.body)
		}
	}
	if created == 0 {
		t.Fatal("no successful creation")
	}
	w := f.admin("GET", "/api/apps", nil)
	var apps []map[string]any
	json.Unmarshal(w.Body.Bytes(), &apps)
	if len(apps) != 1 {
		t.Fatalf("catalog size: %d", len(apps))
	}
}

func TestOpenAPIAdminTokenProtection(t *testing.T) {
	f := newOpenAPIFixture(t, nil)
	body := []byte(`{"name":"empty","scopes":["app:delete"]}`)
	req := httptest.NewRequest("POST", "http://127.0.0.1/api/principals", bytes.NewReader(body))
	req.Header.Set("X-AppBox", "1")
	w := httptest.NewRecorder()
	f.r.ServeHTTP(w, req)
	if w.Code != 401 {
		t.Fatalf("missing session: %d", w.Code)
	}
	req.AddCookie(f.cookie)
	w = httptest.NewRecorder()
	f.r.ServeHTTP(w, req)
	if w.Code != 403 {
		t.Fatalf("missing csrf: %d", w.Code)
	}
	assertProblem(t, f.call("POST", "/openapi/v1/apps", f.token, "auto", "application/json", []byte(`{"kind":"online","name":"X","url":"https://tools.example.invalid/"}`), nil), 403, "INSUFFICIENT_SCOPE")
	// Rotate preserves principal ownership and scopes.
	_, defaultToken := f.createPrincipal("rotate-me", []string{scopeCreate})
	tokenID := strings.Split(defaultToken, ".")[0]
	w = f.admin("POST", "/api/tokens/"+tokenID+"/rotate", nil)
	if w.Code != 200 {
		t.Fatalf("rotate: %d %s", w.Code, w.Body.String())
	}
	var rotated struct{ Token string }
	json.Unmarshal(w.Body.Bytes(), &rotated)
	assertProblem(t, f.call("POST", "/openapi/v1/apps", defaultToken, "auto", "application/json", []byte(`{"kind":"online","name":"X","url":"https://tools.example.invalid/"}`), nil), 401, "INVALID_TOKEN")
	if w = f.call("POST", "/openapi/v1/apps", rotated.Token, "auto", "application/json", []byte(`{"kind":"online","name":"X","url":"https://tools.example.invalid/"}`), nil); w.Code != 201 {
		t.Fatalf("rotated token create: %d %s", w.Code, w.Body.String())
	}
}

func TestOpenAPISharedIconRetained(t *testing.T) {
	f := newOpenAPIFixture(t, []string{scopeCreate, scopeDelete, scopeIconUpload})
	ct, body := multipartBody(t, nil, "icon.png", "image/png", samplePNG(t, 32, 32))
	w := f.call("POST", "/openapi/v1/icons", f.token, "auto", ct, body, nil)
	var icon iconResult
	json.Unmarshal(w.Body.Bytes(), &icon)

	makeApp := func(name string) string {
		t.Helper()
		b := []byte(`{"kind":"online","name":"` + name + `","url":"https://` + name + `.example.invalid/","iconID":"` + icon.IconID + `"}`)
		w := f.call("POST", "/openapi/v1/apps", f.token, "auto", "application/json", b, nil)
		if w.Code != 201 {
			t.Fatalf("create %s: %d %s", name, w.Code, w.Body.String())
		}
		var app createdApp
		json.Unmarshal(w.Body.Bytes(), &app)
		return app.AppID
	}
	a, b := makeApp("first"), makeApp("second")
	// Deleting one app must not remove a shared icon.
	if w = f.call("DELETE", "/openapi/v1/apps/"+a, f.token, "auto", "", nil, nil); w.Code != 204 {
		t.Fatalf("delete first: %d", w.Code)
	}
	if _, err := readStoredIcon(f.root, icon.IconID); err != nil {
		t.Fatalf("shared icon removed early: %v", err)
	}
	if w = f.call("DELETE", "/openapi/v1/apps/"+b, f.token, "auto", "", nil, nil); w.Code != 204 {
		t.Fatalf("delete second: %d", w.Code)
	}
	// Icons are retained for 24 hours after last reference.
	if _, err := readStoredIcon(f.root, icon.IconID); err != nil {
		t.Fatalf("icon removed before retention: %v", err)
	}
}

func TestOpenAPIAdminIssueTokenWithoutName(t *testing.T) {
	f := newOpenAPIFixture(t, []string{scopeCreate})
	w := f.admin("POST", "/api/principals/"+f.principal+"/tokens", []byte(`{"scopes":["app:delete"]}`))
	if w.Code != 201 {
		t.Fatalf("issue token: %d %s", w.Code, w.Body.String())
	}
	var out struct {
		ID     string   `json:"id"`
		Token  string   `json:"token"`
		Scopes []string `json:"scopes"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || out.ID == "" || out.Token == "" || len(out.Scopes) != 1 || out.Scopes[0] != scopeDelete {
		t.Fatalf("issue token body: %s", w.Body.String())
	}
	parent := f.call("POST", "/openapi/v1/apps", f.token, "auto", "application/json",
		[]byte(`{"kind":"online","name":"Parent","url":"https://parent.example.invalid/"}`), nil)
	if parent.Code != 201 {
		t.Fatalf("parent create: %d %s", parent.Code, parent.Body.String())
	}
	var app createdApp
	json.Unmarshal(parent.Body.Bytes(), &app)
	// The new token inherits the principal's ownership but only has app:delete.
	if w = f.call("DELETE", "/openapi/v1/apps/"+app.AppID, out.Token, "auto", "", nil, nil); w.Code != 204 {
		t.Fatalf("delete with issued token: %d %s", w.Code, w.Body.String())
	}
	if w = f.call("POST", "/openapi/v1/apps", out.Token, "auto", "application/json",
		[]byte(`{"kind":"online","name":"Denied","url":"https://denied.example.invalid/"}`), nil); w.Code != 403 {
		t.Fatalf("scope check: %d %s", w.Code, w.Body.String())
	}
}

func readCatalogApp(t *testing.T, root, id string) library.App {
	t.Helper()
	db, err := library.OpenDatabase(root)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	apps, err := db.Catalog()
	if err != nil {
		t.Fatal(err)
	}
	return apps[id]
}

func TestOpenAPIUpdateApp(t *testing.T) {
	f := newOpenAPIFixture(t, []string{scopeCreate, scopeUpdate, scopeDelete, scopeIconUpload})
	ct, body := multipartBody(t, nil, "icon.png", "image/png", samplePNG(t, 16, 16))
	w := f.call("POST", "/openapi/v1/icons", f.token, "auto", ct, body, nil)
	if w.Code != 201 {
		t.Fatalf("upload icon: %d %s", w.Code, w.Body.String())
	}
	var icon iconResult
	json.Unmarshal(w.Body.Bytes(), &icon)

	w = f.call("POST", "/openapi/v1/apps", f.token, "auto", "application/json",
		[]byte(`{"kind":"online","name":"旧名称","url":"https://old.example.invalid/"}`), nil)
	if w.Code != 201 {
		t.Fatalf("create app: %d %s", w.Code, w.Body.String())
	}
	var app createdApp
	json.Unmarshal(w.Body.Bytes(), &app)

	patch := func(token, key, payload string) *httptest.ResponseRecorder {
		t.Helper()
		return f.call("PATCH", "/openapi/v1/apps/"+app.AppID, token, key, "application/json", []byte(payload), nil)
	}
	_, limited := f.createPrincipal("limited", []string{scopeCreate})
	assertProblem(t, patch(limited, "auto", `{"name":"X"}`), 403, "INSUFFICIENT_SCOPE")
	_, other := f.createPrincipal("other", []string{scopeCreate, scopeUpdate})
	assertProblem(t, patch(other, "auto", `{"name":"X"}`), 404, "APP_NOT_FOUND")
	if readCatalogApp(t, f.root, app.AppID).Name != "旧名称" {
		t.Fatal("cross-principal patch modified app")
	}

	for _, bad := range []string{
		`{"name":"新","trustMode":true}`,
		`{"Compatible":true}`,
		`{"ownerID":"x"}`,
		`{"name":"A","name":"B"}`,
	} {
		assertProblem(t, patch(f.token, "auto", bad), 400, "INVALID_REQUEST")
	}
	for _, bad := range []string{
		`{}`,
		`{"entry":"index.html"}`,
		`{"iconID":"not-a-uuid"}`,
		`{"iconID":"` + icon.IconID + `","name":"` + strings.Repeat("x", 65) + `"}`,
	} {
		assertProblem(t, patch(f.token, "auto", bad), 422, "INVALID_FIELD")
	}
	assertProblem(t, patch(f.token, "auto", `{"url":"http://127.0.0.1:9999/"}`), 422, "INVALID_URL")

	key := "55555555-5555-4555-8555-555555555555"
	payload := `{"name":"  新名称  ","description":"说明","iconID":"` + icon.IconID + `"}`
	w = patch(f.token, key, payload)
	if w.Code != 200 {
		t.Fatalf("patch: %d %s", w.Code, w.Body.String())
	}
	var updated createdApp
	json.Unmarshal(w.Body.Bytes(), &updated)
	if updated.AppID != app.AppID || updated.Name != "新名称" || updated.Description != "说明" || updated.IconID != icon.IconID || updated.URL != "https://old.example.invalid/" || updated.TrustMode {
		t.Fatalf("patched resource: %s", w.Body.String())
	}
	w = patch(f.token, key, payload)
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), mustJSON(updated)) {
		t.Fatalf("idempotent replay: %d %s", w.Code, w.Body.String())
	}
	assertProblem(t, patch(f.token, key, `{"name":"冲突"}`), 409, "KEY_CONFLICT")

	w = patch(f.token, "auto", `{"iconID":""}`)
	if w.Code != 200 || strings.Contains(w.Body.String(), `"iconID"`) {
		t.Fatalf("clear icon: %d %s", w.Code, w.Body.String())
	}

	// Admin-enabled trust must be reset when the site address changes.
	w = f.admin("PATCH", "/api/apps/"+app.AppID, []byte(`{"name":"新名称","Website":"https://old.example.invalid/","Compatible":true,"TrustConfirmed":true}`))
	if w.Code != 204 {
		t.Fatalf("admin enable trust: %d %s", w.Code, w.Body.String())
	}
	w = patch(f.token, "auto", `{"url":"https://new.example.invalid/"}`)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"url":"https://new.example.invalid/"`) || strings.Contains(w.Body.String(), `"trustMode":true`) {
		t.Fatalf("change url: %d %s", w.Code, w.Body.String())
	}
	stored := readCatalogApp(t, f.root, app.AppID)
	if stored.TrustConfirmed || stored.Compatible {
		t.Fatal("trust was not reset on URL change")
	}
}

func TestOpenAPIUpdateLocalEntry(t *testing.T) {
	f := newOpenAPIFixture(t, []string{scopeCreate, scopeUpdate, scopeDelete})
	z := zipBody(t, map[string]string{
		"a.html":    "<html><body>A</body></html>",
		"b.html":    "<html><body>B</body></html>",
		"asset.txt": "data",
	})
	ct, body := multipartBody(t, map[string]string{"kind": "local", "name": "多入口", "entry": "a.html"}, "build.zip", "application/zip", z)
	w := f.call("POST", "/openapi/v1/apps", f.token, "auto", ct, body, nil)
	if w.Code != 201 {
		t.Fatalf("create local: %d %s", w.Code, w.Body.String())
	}
	var app createdApp
	json.Unmarshal(w.Body.Bytes(), &app)
	if app.Entry != "a.html" || len(app.Warnings) != 0 {
		t.Fatalf("unexpected created app: %s", w.Body.String())
	}
	patch := func(payload string) *httptest.ResponseRecorder {
		t.Helper()
		return f.call("PATCH", "/openapi/v1/apps/"+app.AppID, f.token, "auto", "application/json", []byte(payload), nil)
	}
	if err := os.WriteFile(filepath.Join(f.root, "apps", app.AppID, "b.html"),
		[]byte(`<html><script src="/app.js"></script></html>`), 0600); err != nil {
		t.Fatal(err)
	}
	w = patch(`{"entry":"b.html"}`)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"entry":"b.html"`) || !strings.Contains(w.Body.String(), `"FIXED_PATH"`) {
		t.Fatalf("switch entry: %d %s", w.Code, w.Body.String())
	}
	assertProblem(t, patch(`{"entry":"../escape.html"}`), 422, "INVALID_ENTRY")
	assertProblem(t, patch(`{"entry":"missing.html"}`), 422, "INVALID_ENTRY")
	assertProblem(t, patch(`{"entry":"asset.txt"}`), 422, "INVALID_ENTRY")
	assertProblem(t, patch(`{"url":"https://example.invalid/"}`), 422, "INVALID_FIELD")
	if readCatalogApp(t, f.root, app.AppID).Entry != "b.html" {
		t.Fatal("failed patch altered entry")
	}
}
