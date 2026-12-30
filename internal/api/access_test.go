package api

import (
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func accessRequest(handler http.Handler, method, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("X-Forwarded-Proto", "https")
	if cookie != nil {
		request.AddCookie(cookie)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func TestAccessDisabled(t *testing.T) {
	backend := newTestBackend(t)
	for _, pair := range [][2]string{{}, {"tester", ""}, {"", "example"}} {
		if err := backend.ConfigureAccess("/", pair[0], pair[1], ""); err != nil {
			t.Fatal(err)
		}
		handler := backend.Handler()
		status := accessRequest(handler, "GET", "/api/auth/status", "", nil)
		if strings.TrimSpace(status.Body.String()) != `{"authenticated":true,"enabled":false}` {
			t.Fatal(status.Body.String())
		}
		if accessRequest(handler, "GET", "/api/settings", "", nil).Code != 200 ||
			!strings.Contains(accessRequest(handler, "GET", "/api/health", "", nil).Body.String(), "isolatedDir") {
			t.Fatal("desktop API should remain accessible")
		}
	}
	if _, err := os.Stat(filepath.Join(backend.isolatedDir, ".auth_secret")); !os.IsNotExist(err) {
		t.Fatal("unexpected secret file")
	}
}

func TestSessionFlow(t *testing.T) {
	backend := newTestBackend(t)
	configure := func(password string) http.Handler {
		if err := backend.ConfigureAccess("modellens/", "tester", password, ""); err != nil {
			t.Fatal(err)
		}
		return backend.Handler()
	}
	handler := configure("example")
	filename := filepath.Join(backend.isolatedDir, ".auth_secret")
	data, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	if raw, err := hex.DecodeString(string(data)); err != nil || len(raw) != 32 {
		t.Fatal("expected a hex-encoded 32-byte secret")
	}
	if info, err := os.Stat(filename); err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0600) {
		t.Fatal("incorrect secret permissions")
	}
	for _, route := range []string{"settings", "channels", "schedules", "logs/download", "records", "audits/1/events", "advanced-tests/2/events", "unknown"} {
		response := accessRequest(handler, "GET", "/api/"+route, "", nil)
		if response.Code != 401 || !strings.Contains(response.Header().Get("Content-Type"), "application/json") {
			t.Errorf("%s: expected JSON 401, got %d", route, response.Code)
		}
	}
	if accessRequest(handler, "PUT", "/modellens/api/settings", "{}", nil).Code != 401 {
		t.Fatal("prefixed writes must require authentication")
	}
	health := accessRequest(handler, "GET", "/api/health", "", nil)
	if health.Code != 200 || strings.TrimSpace(health.Body.String()) != `{"ok":true}` {
		t.Fatal("public health must be minimal")
	}
	if status := accessRequest(handler, "GET", "/api/auth/status", "", nil); strings.TrimSpace(status.Body.String()) != `{"authenticated":false,"enabled":true}` {
		t.Fatal(status.Body.String())
	}
	for _, pair := range [][2]string{{"tester", "examplE"}, {"Tester", "example"}, {"", ""}, {"tester", "example!"}} {
		if backend.auth.matches(pair[0], pair[1]) {
			t.Error("constant-time credential comparison accepted mismatch")
		}
	}
	login := accessRequest(handler, "POST", "/api/auth/login", `{"username":"tester","password":"example"}`, nil)
	if login.Code != 200 || len(login.Result().Cookies()) != 1 {
		t.Fatal("login failed", login.Code)
	}
	cookie := login.Result().Cookies()[0]
	if cookie.Name != sessionName || !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode || cookie.MaxAge != 604800 || cookie.Path != "/modellens/" {
		t.Fatal("incorrect cookie attributes")
	}
	handler = configure("example")
	if accessRequest(handler, "GET", "/api/settings", "", cookie).Code != 200 ||
		!strings.Contains(accessRequest(handler, "GET", "/api/auth/status", "", cookie).Body.String(), `"username":"tester"`) ||
		!strings.Contains(accessRequest(handler, "GET", "/api/health", "", cookie).Body.String(), "isolatedDir") {
		t.Fatal("session did not survive restart")
	}
	for _, token := range []string{cookie.Value + "0", backend.auth.token(strconv.FormatInt(time.Now().Unix()-1, 10))} {
		if accessRequest(handler, "GET", "/api/settings", "", &http.Cookie{Name: sessionName, Value: token}).Code != 401 {
			t.Error("invalid session accepted")
		}
	}
	logout := accessRequest(handler, "POST", "/api/auth/logout", "", cookie)
	cleared := logout.Result().Cookies()[0]
	if logout.Code != 200 || cleared.Path != cookie.Path || cleared.MaxAge >= 0 || accessRequest(handler, "GET", "/api/settings", "", cleared).Code != 401 {
		t.Fatal("logout did not clear session")
	}
	if accessRequest(configure("changed"), "GET", "/api/settings", "", cookie).Code != 401 {
		t.Fatal("session survived password change")
	}
}

func TestLoginLimit(t *testing.T) {
	backend := newTestBackend(t)
	if err := backend.ConfigureAccess("", "tester", "example", "test-only"); err != nil {
		t.Fatal(err)
	}
	handler := backend.Handler()
	login := func(peer, real, forwarded string) int {
		request := httptest.NewRequest("POST", "/api/auth/login", strings.NewReader(`{"username":"tester","password":"wrong"}`))
		request.RemoteAddr = peer
		request.Header.Set("X-Real-IP", real)
		request.Header.Set("X-Forwarded-For", forwarded)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response.Code
	}
	for range 10 {
		if login("127.0.0.1:8888", "192.0.2.1", "192.0.2.2") != 401 {
			t.Fatal("unexpected limit before ten failures")
		}
	}
	if login("192.0.2.1:9999", "192.0.2.2", "") != 429 || login("[::1]:1234", "", "192.0.2.2, 192.0.2.1") != 429 || login("127.0.0.1:1234", "192.0.2.2", "") != 401 {
		t.Fatal("incorrect client IP isolation")
	}
	if backend.auth.checkLogin("192.0.2.1", "tester", "example", time.Now().Add(loginWindow)) != 200 {
		t.Fatal("limit did not expire")
	}
}

func TestBasePath(t *testing.T) {
	backend := newTestBackend(t)
	backend.staticFS = fstest.MapFS{
		"index.html":    {Data: []byte(`<html><head><script src="./assets/app.js"></script></head></html>`)},
		"assets/app.js": {Data: []byte(`app()`)},
	}
	if !strings.Contains(accessRequest(backend.Handler(), "GET", "/records/1", "", nil).Body.String(), `<base href="/">`) {
		t.Fatal("nested desktop route requires root assets")
	}
	if err := backend.ConfigureAccess("//modellens///", "", "", ""); err != nil {
		t.Fatal(err)
	}
	handler := backend.Handler()
	for _, route := range []string{"/", "/records/1", "/modellens/advanced"} {
		response := accessRequest(handler, "GET", route, "", nil)
		if response.Code != 200 || !strings.Contains(response.Body.String(), `<base href="/modellens/"><script>window.__MODELLENS_BASE__="/modellens";</script>`) {
			t.Fatal(route, response.Body.String())
		}
	}
	if accessRequest(handler, "GET", "/modellens", "", nil).Header().Get("Location") != "/modellens/" ||
		accessRequest(handler, "GET", "/modellens/assets/app.js", "", nil).Body.String() != "app()" {
		t.Fatal("redirect or asset routing failed")
	}
	if backend.ConfigureAccess(`/<script>`, "", "", "") == nil {
		t.Fatal("unsafe prefix accepted")
	}
}
