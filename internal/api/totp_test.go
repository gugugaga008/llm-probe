package api

import (
	"bytes"
	"encoding/base32"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

func TestTOTPVectorAndWindow(t *testing.T) {
	secret := []byte("12345678901234567890")
	for timestamp, expected := range map[int64]string{
		59: "287082", 1111111109: "081804", 1111111111: "050471",
		1234567890: "005924", 2000000000: "279037", 20000000000: "353130",
	} {
		if got := totpCode(secret, timestamp/30); got != expected {
			t.Errorf("RFC 6238 at %d: got %s, want %s", timestamp, got, expected)
		}
	}
	now := time.Unix(1234567890, 0)
	step := now.Unix() / 30
	for offset := int64(-2); offset <= 2; offset++ {
		state := totpState{Secret: secret}
		code := totpCode(secret, step+offset)
		if state.acceptCode(code, now) != (offset >= -1 && offset <= 1) || state.acceptCode(code, now) {
			t.Errorf("unexpected acceptance or replay at offset %d", offset)
		}
	}
}

type totpFlow struct {
	t             *testing.T
	server        *Server
	handler       http.Handler
	filename      string
	secret        []byte
	before, after *http.Cookie
	codes         []string
}

func newFlow(t *testing.T) *totpFlow {
	t.Helper()
	t.Setenv("MODELLENS_TOTP_RESET", "")
	dir := t.TempDir()
	flow := &totpFlow{t: t, server: &Server{isolatedDir: dir}, filename: filepath.Join(dir, ".totp.json")}
	flow.restart()
	return flow
}

func (flow *totpFlow) restart() {
	flow.t.Helper()
	if err := flow.server.ConfigureAccess("/lens", "test /用户", "password", ""); err != nil {
		flow.t.Fatal(err)
	}
	flow.handler = flow.server.Handler()
}

func (flow *totpFlow) post(route string, input authInput, cookie *http.Cookie, want int) *httptest.ResponseRecorder {
	flow.t.Helper()
	body, err := json.Marshal(input)
	if err != nil {
		flow.t.Fatal(err)
	}
	response := accessRequest(flow.handler, "POST", "/lens/api/auth/"+route, string(body), cookie)
	if response.Code != want {
		flow.t.Fatalf("%s: got HTTP %d, want %d", route, response.Code, want)
	}
	return response
}

func (flow *totpFlow) login(remember bool) *httptest.ResponseRecorder {
	flow.t.Helper()
	return flow.post("login", authInput{Username: "test /用户", Password: "password", RememberDevice: remember}, nil, 200)
}

func (flow *totpFlow) challenge(remember bool) string {
	flow.t.Helper()
	response := flow.login(remember)
	var result struct {
		RequiresTotp   bool
		ChallengeToken string
	}
	if json.Unmarshal(response.Body.Bytes(), &result) != nil || !result.RequiresTotp || result.ChallengeToken == "" || len(response.Result().Cookies()) != 0 {
		flow.t.Fatal("expected challenge without session")
	}
	return result.ChallengeToken
}

func (flow *totpFlow) status(cookie *http.Cookie, valid, enabled bool, count int) {
	flow.t.Helper()
	response := accessRequest(flow.handler, "GET", "/lens/api/auth/status", "", cookie)
	var result map[string]any
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &result) != nil || result["enabled"] != true || result["authenticated"] != valid {
		flow.t.Fatal("wrong authentication state")
	}
	if !valid && len(result) != 2 {
		flow.t.Fatal("public status leaked private fields")
	}
	if valid && (result["totpEnabled"] != enabled || result["remainingRecoveryCodes"] != float64(count)) {
		flow.t.Fatal("wrong TOTP status")
	}
}

func (flow *totpFlow) setup() string {
	flow.t.Helper()
	flow.before = flow.login(true).Result().Cookies()[0]
	if flow.before.MaxAge != rememberAge {
		flow.t.Fatal("remember-device TTL")
	}
	response := flow.post("totp/setup", authInput{}, flow.before, 200)
	var result struct{ Secret, OtpauthURL string }
	if json.Unmarshal(response.Body.Bytes(), &result) != nil || result.OtpauthURL != "otpauth://totp/ModelLens:test%20%2F%E7%94%A8%E6%88%B7?secret="+result.Secret+"&issuer=ModelLens&algorithm=SHA1&digits=6&period=30" {
		flow.t.Fatal("invalid authenticator URI")
	}
	secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(result.Secret)
	if err != nil || len(secret) != 20 {
		flow.t.Fatal("incorrect secret format")
	}
	flow.secret = secret
	if _, err := os.Stat(flow.filename); !os.IsNotExist(err) {
		flow.t.Fatal("setup persisted before confirmation")
	}
	return totpCode(secret, time.Now().Unix()/30)
}

func (flow *totpFlow) readCodes(response *httptest.ResponseRecorder) []string {
	flow.t.Helper()
	var result struct {
		RecoveryCodes          []string
		RemainingRecoveryCodes int
	}
	if json.Unmarshal(response.Body.Bytes(), &result) != nil || len(result.RecoveryCodes) != 8 || result.RemainingRecoveryCodes != 8 {
		flow.t.Fatal("missing recovery codes")
	}
	info, err := os.Stat(flow.filename)
	if err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0600) {
		flow.t.Fatal("incorrect TOTP file permissions")
	}
	data, err := os.ReadFile(flow.filename)
	var stored totpState
	if err != nil || json.Unmarshal(data, &stored) != nil || bytes.Equal(stored.Secret, flow.secret) || len(stored.RecoveryHashes) != 8 {
		flow.t.Fatal("invalid stored state")
	}
	pattern := regexp.MustCompile(`^[` + recoveryAlphabet + `]{4}-[` + recoveryAlphabet + `]{4}$`)
	seen := map[string]bool{}
	for _, code := range result.RecoveryCodes {
		if seen[code] || !pattern.MatchString(code) || strings.Contains(string(data), code) || strings.Contains(string(data), strings.ReplaceAll(code, "-", "")) {
			flow.t.Fatal("duplicate, malformed or plaintext code")
		}
		seen[code] = true
	}
	return result.RecoveryCodes
}

func (flow *totpFlow) enable() string {
	flow.t.Helper()
	code := flow.setup()
	flow.post("totp/enable", authInput{Code: code}, flow.login(false).Result().Cookies()[0], 409)
	flow.post("totp/enable", authInput{Code: "bad"}, flow.before, 403)
	response := flow.post("totp/enable", authInput{Code: code}, flow.before, 200)
	flow.after = response.Result().Cookies()[0]
	flow.codes = flow.readCodes(response)
	if flow.after.MaxAge < rememberAge-10 || flow.after.MaxAge > rememberAge || flow.server.auth.pending != nil {
		flow.t.Fatal("session TTL changed or setup retained")
	}
	flow.status(flow.before, false, false, 0)
	flow.status(flow.after, true, true, 8)
	flow.status(nil, false, false, 0)
	return code
}

func TestTotpLoginAndManagement(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		flow := newFlow(t)
		for _, action := range []string{"setup", "enable", "disable", "recovery-codes"} {
			flow.post("totp/"+action, authInput{}, nil, 401)
		}
		setupCode := flow.setup()
		time.Sleep(10 * time.Minute)
		flow.post("totp/enable", authInput{Code: setupCode}, flow.before, 409)
		setupCode = flow.enable()
		flow.restart()
		flow.post("totp/setup", authInput{}, flow.after, 409)
		challenge := flow.challenge(false)
		flow.status(&http.Cookie{Name: sessionName, Value: challenge}, false, false, 0)
		verify := func(token, code string, want int) *httptest.ResponseRecorder {
			t.Helper()
			return flow.post("totp/verify", authInput{ChallengeToken: token, Code: code}, nil, want)
		}
		verify(challenge, setupCode, 401)
		verify(challenge, "abcdef", 401)
		verify(challenge+"0", flow.codes[0], 401)
		time.Sleep(5 * time.Minute)
		verify(challenge, flow.codes[0], 401)
		for _, remember := range []bool{false, true} {
			challenge = flow.challenge(remember)
			code := totpCode(flow.secret, time.Now().Unix()/30)
			response := verify(challenge, code, 200)
			cookie := response.Result().Cookies()[0]
			if cookie.MaxAge != sessionTTL(remember) || !strings.Contains(response.Body.String(), `"usedRecoveryCode":false`) {
				t.Fatal("wrong second-step session")
			}
			flow.status(cookie, true, true, 8)
			flow.restart()
			verify(challenge, code, 401)
			time.Sleep(30 * time.Second)
		}
		response := verify(challenge, strings.ReplaceAll(strings.ToLower(flow.codes[0]), "-", " "), 200)
		if !strings.Contains(response.Body.String(), `"usedRecoveryCode":true`) || !strings.Contains(response.Body.String(), `"remainingRecoveryCodes":7`) {
			t.Fatal("recovery result")
		}
		flow.restart()
		verify(challenge, flow.codes[0], 401)
		flow.status(flow.after, true, true, 7)
		code := totpCode(flow.secret, time.Now().Unix()/30)
		flow.post("totp/recovery-codes", authInput{Password: "wrong", Code: code}, flow.after, 403)
		flow.post("totp/recovery-codes", authInput{Password: "password", Code: flow.codes[1]}, flow.after, 403)
		fresh := flow.readCodes(flow.post("totp/recovery-codes", authInput{Password: "password", Code: code}, flow.after, 200))
		verify(challenge, flow.codes[1], 401)
		flow.post("totp/disable", authInput{Password: "password", Code: code}, flow.after, 403)
		flow.post("totp/disable", authInput{Password: "wrong", Code: fresh[0]}, flow.after, 403)
		disabled := flow.post("totp/disable", authInput{Password: "password", Code: fresh[0]}, flow.after, 200)
		if _, err := os.Stat(flow.filename); !os.IsNotExist(err) {
			t.Fatal("TOTP file not removed")
		}
		flow.restart()
		flow.status(flow.before, false, false, 0)
		flow.status(flow.after, false, false, 0)
		flow.status(disabled.Result().Cookies()[0], true, false, 0)
		flow.enable()
		verify(challenge, flow.codes[0], 401)
		time.Sleep(30 * time.Second)
		flow.post("totp/disable", authInput{Password: "password", Code: totpCode(flow.secret, time.Now().Unix()/30)}, flow.after, 200)
	})
}

func TestTotpLimitAndConcurrentConsumption(t *testing.T) {
	flow := newFlow(t)
	flow.enable()
	token := flow.challenge(true)
	body, err := json.Marshal(authInput{ChallengeToken: token, Code: flow.codes[0], IsRecovery: true})
	if err != nil {
		t.Fatal(err)
	}
	var group sync.WaitGroup
	results := make(chan int, 5)
	for range 5 {
		group.Go(func() {
			results <- accessRequest(flow.handler, "POST", "/api/auth/totp/verify", string(body), nil).Code
		})
	}
	group.Wait()
	close(results)
	var successes int
	for result := range results {
		if result == 200 {
			successes++
		} else if result != 401 {
			t.Fatal(result)
		}
	}
	if successes != 1 {
		t.Fatal("recovery code should succeed exactly once")
	}
	flow.post("totp/verify", authInput{ChallengeToken: token, Code: flow.codes[1]}, nil, 200)
	for range loginLimit {
		flow.post("totp/verify", authInput{ChallengeToken: flow.challenge(false), Code: "wrong"}, nil, 401)
	}
	flow.post("totp/verify", authInput{ChallengeToken: token, Code: flow.codes[2]}, nil, 429)
	flow.post("login", authInput{Username: "test /用户", Password: "password"}, nil, 429)
}

func TestTotpEmergencyReset(t *testing.T) {
	for _, reset := range []string{"1", "true", "manual"} {
		t.Run(reset, func(t *testing.T) {
			flow := newFlow(t)
			flow.enable()
			if reset == "manual" {
				if err := os.Remove(flow.filename); err != nil {
					t.Fatal(err)
				}
			} else {
				t.Setenv("MODELLENS_TOTP_RESET", reset)
			}
			flow.restart()
			if _, err := os.Stat(flow.filename); !os.IsNotExist(err) {
				t.Fatal("reset failed")
			}
			flow.status(flow.before, false, false, 0)
			flow.status(flow.after, false, false, 0)
			flow.status(flow.login(false).Result().Cookies()[0], true, false, 0)
		})
	}
}

func TestTotpStorageFailure(t *testing.T) {
	flow := newFlow(t)
	flow.enable()
	input := authInput{ChallengeToken: flow.challenge(false), Code: flow.codes[0]}
	dir := flow.server.isolatedDir
	flow.server.isolatedDir = filepath.Join(dir, "missing")
	if response := flow.post("totp/verify", input, nil, 500); len(response.Result().Cookies()) > 0 {
		t.Fatal("login despite storage error")
	}
	flow.server.isolatedDir = dir
	flow.post("totp/verify", input, nil, 200)
	if err := flow.server.ConfigureAccess("/lens", "test /用户", "password", "wrong-key"); err == nil {
		t.Fatal("unreadable TOTP state must prevent startup")
	}
}
