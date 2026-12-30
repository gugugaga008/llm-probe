package api

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	sessionName = "modellens_session"
	sessionAge  = 7 * 24 * 60 * 60
	rememberAge = 30 * 24 * 60 * 60
	loginWindow = 5 * time.Minute
	loginLimit  = 10
)

type authState struct {
	username string
	userHash [32]byte
	passHash [32]byte
	key      []byte
	mu       sync.Mutex
	failures map[string][]time.Time
	nextGC   time.Time
	totp     *totpState
	pending  *pendingSetup
	epoch    string
	totpKey  []byte
}

func (s *Server) BasePath() string { return s.basePath }

func (s *Server) ConfigureAccess(base, user, password, secret string) error {
	base = strings.TrimSuffix(path.Clean("/"+strings.TrimSpace(base)), "/")
	if !regexp.MustCompile(`^[a-zA-Z0-9/._~-]*$`).MatchString(base) {
		return fmt.Errorf("invalid base path")
	}
	s.basePath = base
	s.auth = nil
	if reset := os.Getenv("MODELLENS_TOTP_RESET"); reset == "1" || strings.EqualFold(reset, "true") {
		if err := os.Remove(filepath.Join(s.isolatedDir, ".totp.json")); err != nil && !os.IsNotExist(err) {
			return err
		}
		log.Print("WARNING: TOTP reset; remove MODELLENS_TOTP_RESET or -totp-reset before the next restart")
	}
	if user == "" || password == "" {
		return nil
	}
	if secret == "" {
		var err error
		secret, err = sessionSecret(filepath.Join(s.isolatedDir, ".auth_secret"))
		if err != nil {
			return err
		}
	}
	auth := &authState{
		username: user,
		userHash: sha256.Sum256([]byte(user)),
		passHash: sha256.Sum256([]byte(password)),
		failures: make(map[string][]time.Time),
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(auth.userHash[:])
	mac.Write(auth.passHash[:])
	mac.Write([]byte(base))
	auth.key = mac.Sum(nil)
	mac.Reset()
	mac.Write([]byte("ModelLens/totp-storage/v1"))
	auth.totpKey = mac.Sum(nil)
	if err := auth.loadTOTP(s.isolatedDir); err != nil {
		return fmt.Errorf("load TOTP: %w", err)
	}
	s.auth = auth
	return nil
}

func sessionSecret(filename string) (string, error) {
	data, err := os.ReadFile(filename)
	if os.IsNotExist(err) {
		var random [32]byte
		rand.Read(random[:])
		secret := hex.EncodeToString(random[:])
		file, err := os.OpenFile(filename, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return "", err
		}
		if _, err := file.WriteString(secret); err != nil {
			file.Close()
			return "", err
		}
		return secret, file.Close()
	}
	if err != nil {
		return "", err
	}
	secret := strings.TrimSpace(string(data))
	if decoded, err := hex.DecodeString(secret); err != nil || len(decoded) != 32 {
		return "", fmt.Errorf("invalid .auth_secret")
	}
	return secret, os.Chmod(filename, 0600)
}

func (auth *authState) matches(user, password string) bool {
	userHash := sha256.Sum256([]byte(user))
	passHash := sha256.Sum256([]byte(password))
	userOK := subtle.ConstantTimeCompare(auth.userHash[:], userHash[:])
	passOK := subtle.ConstantTimeCompare(auth.passHash[:], passHash[:])
	return userOK&passOK == 1
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if net.ParseIP(host).IsLoopback() {
		forwarded := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
		for _, candidate := range []string{r.Header.Get("X-Real-IP"), forwarded[len(forwarded)-1]} {
			if ip := net.ParseIP(strings.TrimSpace(candidate)); ip != nil {
				return ip.String()
			}
		}
	}
	return host
}

func (auth *authState) limited(ip string, now time.Time) bool {
	cutoff := now.Add(-loginWindow)
	if !now.Before(auth.nextGC) {
		for addr, times := range auth.failures {
			if !times[len(times)-1].After(cutoff) {
				delete(auth.failures, addr)
			}
		}
		auth.nextGC = now.Add(loginWindow)
	}
	times := auth.failures[ip]
	for len(times) > 0 && !times[0].After(cutoff) {
		times = times[1:]
	}
	if len(times) == 0 {
		delete(auth.failures, ip)
	} else {
		auth.failures[ip] = times
	}
	return len(times) >= loginLimit
}

func (auth *authState) checkLogin(ip, user, password string, now time.Time) int {
	if auth.limited(ip, now) {
		return http.StatusTooManyRequests
	}
	if !auth.matches(user, password) {
		auth.failures[ip] = append(auth.failures[ip], now)
		return http.StatusUnauthorized
	}
	if auth.totp == nil {
		delete(auth.failures, ip)
	}
	return http.StatusOK
}

func (auth *authState) sign(domain, payload string) string {
	mac := hmac.New(sha256.New, auth.key)
	mac.Write([]byte(domain + ":" + auth.epoch + ":" + payload))
	return payload + "." + hex.EncodeToString(mac.Sum(nil))
}

func (auth *authState) token(expiry string) string {
	return auth.sign("session", expiry+"."+randomHex(16))
}

func (auth *authState) session(r *http.Request, now time.Time) (string, int) {
	cookie, err := r.Cookie(sessionName)
	if err != nil {
		return "", 0
	}
	expiry, rest, _ := strings.Cut(cookie.Value, ".")
	nonce, _, _ := strings.Cut(rest, ".")
	seconds, err := strconv.ParseInt(expiry, 10, 64)
	if err != nil || seconds <= now.Unix() || !hmac.Equal([]byte(cookie.Value), []byte(auth.sign("session", expiry+"."+nonce))) {
		return "", 0
	}
	return nonce, int(seconds - now.Unix())
}

func (s *Server) setSession(w http.ResponseWriter, r *http.Request, age int) {
	cookie := &http.Cookie{
		Name: sessionName, Path: s.basePath + "/", MaxAge: age,
		HttpOnly: true, SameSite: http.SameSiteLaxMode,
		Secure: r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https"),
	}
	if age > 0 {
		cookie.Value = s.auth.token(strconv.FormatInt(time.Now().Unix()+int64(age), 10))
	}
	http.SetCookie(w, cookie)
}

func sessionTTL(remember bool) int {
	if remember {
		return rememberAge
	}
	return sessionAge
}

type authInput struct {
	Username, Password, Code, ChallengeToken string
	RememberDevice, IsRecovery               bool
}

func (s *Server) authPost(w http.ResponseWriter, r *http.Request) {
	var input authInput
	if r.URL.Path != "/api/auth/totp/setup" && json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&input) != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求格式错误"})
		return
	}
	auth := s.auth
	auth.mu.Lock()
	status, result := s.handleAuth(w, r, input, time.Now())
	auth.mu.Unlock()
	writeJSON(w, status, result)
}

func authError(status int, message string) (int, map[string]any) {
	return status, map[string]any{"error": message}
}

func (s *Server) handleAuth(w http.ResponseWriter, r *http.Request, input authInput, now time.Time) (int, map[string]any) {
	auth, ip := s.auth, clientIP(r)
	if r.URL.Path == "/api/auth/login" {
		switch auth.checkLogin(ip, input.Username, input.Password, now) {
		case http.StatusTooManyRequests:
			return authError(429, "登录尝试过多，请 5 分钟后重试")
		case http.StatusUnauthorized:
			return authError(401, "用户名或密码错误")
		}
		result := map[string]any{"ok": true, "username": auth.username}
		if auth.totp != nil {
			result["requiresTotp"] = true
			result["challengeToken"] = auth.challenge(now, input.RememberDevice)
		} else {
			s.setSession(w, r, sessionTTL(input.RememberDevice))
		}
		return 200, result
	}
	nonce, age := auth.session(r, now)
	if r.URL.Path != "/api/auth/totp/verify" && age == 0 {
		return authError(401, "请先登录")
	}
	if auth.limited(ip, now) {
		return authError(429, "验证尝试过多，请 5 分钟后重试")
	}
	status, result := s.handleTOTP(w, r, input, now, nonce, age)
	if status == 401 || status == 403 {
		auth.failures[ip] = append(auth.failures[ip], now)
	} else if status == 200 && r.URL.Path != "/api/auth/totp/setup" {
		delete(auth.failures, ip)
	}
	return status, result
}

func (auth *authState) status(r *http.Request) map[string]any {
	if auth == nil {
		return map[string]any{"enabled": false, "authenticated": true}
	}
	auth.mu.Lock()
	defer auth.mu.Unlock()
	_, age := auth.session(r, time.Now())
	status := map[string]any{"enabled": true, "authenticated": age > 0}
	if age > 0 {
		status["username"] = auth.username
		status["totpEnabled"] = auth.totp != nil
		status["remainingRecoveryCodes"] = 0
		if auth.totp != nil {
			status["remainingRecoveryCodes"] = len(auth.totp.RecoveryHashes)
		}
	}
	return status
}

func (s *Server) withAccess(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api" && !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		if r.Method == http.MethodGet && r.URL.Path == "/api/auth/status" {
			writeJSON(w, http.StatusOK, s.auth.status(r))
			return
		}
		valid := s.auth == nil
		if s.auth != nil {
			s.auth.mu.Lock()
			_, age := s.auth.session(r, time.Now())
			s.auth.mu.Unlock()
			valid = age > 0
		}
		switch {
		case s.auth != nil && r.Method == http.MethodPost && (r.URL.Path == "/api/auth/login" || r.URL.Path == "/api/auth/totp/verify" || (valid && strings.HasPrefix(r.URL.Path, "/api/auth/totp/"))):
			s.authPost(w, r)
		case r.Method == http.MethodPost && r.URL.Path == "/api/auth/logout":
			s.setSession(w, r, -1)
			writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		case valid:
			next.ServeHTTP(w, r)
		case r.Method == http.MethodGet && r.URL.Path == "/api/health":
			writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		default:
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "请先登录"})
		}
	})
}
