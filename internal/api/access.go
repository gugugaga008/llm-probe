package api

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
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
}

func (s *Server) BasePath() string { return s.basePath }

func (s *Server) ConfigureAccess(base, user, password, secret string) error {
	base = strings.TrimSuffix(path.Clean("/"+strings.TrimSpace(base)), "/")
	if !regexp.MustCompile(`^[a-zA-Z0-9/._~-]*$`).MatchString(base) {
		return fmt.Errorf("invalid base path")
	}
	s.basePath = base
	s.auth = nil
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

func (auth *authState) checkLogin(ip, user, password string, now time.Time) int {
	auth.mu.Lock()
	defer auth.mu.Unlock()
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
	if len(times) >= loginLimit {
		return http.StatusTooManyRequests
	}
	if !auth.matches(user, password) {
		auth.failures[ip] = append(times, now)
		return http.StatusUnauthorized
	}
	delete(auth.failures, ip)
	return http.StatusOK
}

func (auth *authState) token(expiry string) string {
	mac := hmac.New(sha256.New, auth.key)
	mac.Write([]byte(expiry))
	return expiry + "." + hex.EncodeToString(mac.Sum(nil))
}

func (auth *authState) authenticated(r *http.Request) bool {
	if auth == nil {
		return true
	}
	cookie, err := r.Cookie(sessionName)
	if err != nil {
		return false
	}
	expiry, _, _ := strings.Cut(cookie.Value, ".")
	seconds, err := strconv.ParseInt(expiry, 10, 64)
	return err == nil && seconds > time.Now().Unix() && hmac.Equal([]byte(cookie.Value), []byte(auth.token(expiry)))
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

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var input struct{ Username, Password string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求格式错误"})
		return
	}
	status := s.auth.checkLogin(clientIP(r), input.Username, input.Password, time.Now())
	switch status {
	case http.StatusTooManyRequests:
		writeJSON(w, status, map[string]string{"error": "登录尝试过多，请 5 分钟后重试"})
	case http.StatusUnauthorized:
		writeJSON(w, status, map[string]string{"error": "用户名或密码错误"})
	default:
		s.setSession(w, r, sessionAge)
		writeJSON(w, status, map[string]any{"ok": true, "username": s.auth.username})
	}
}

func (s *Server) withAccess(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api" && !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		valid := s.auth.authenticated(r)
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/auth/status":
			status := map[string]any{"enabled": s.auth != nil, "authenticated": valid}
			if valid && s.auth != nil {
				status["username"] = s.auth.username
			}
			writeJSON(w, http.StatusOK, status)
		case s.auth != nil && r.Method == http.MethodPost && r.URL.Path == "/api/auth/login":
			s.login(w, r)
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
