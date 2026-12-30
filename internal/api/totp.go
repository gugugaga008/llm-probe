package api

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const recoveryAlphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"

type totpState struct {
	Secret         []byte    `json:"secret"`
	Epoch          string    `json:"epoch"`
	EnabledAt      time.Time `json:"enabled_at"`
	LastUsedStep   int64     `json:"last_used_step"`
	RecoveryHashes []string  `json:"recovery_hashes"`
}

type pendingSetup struct {
	secret  []byte
	nonce   string
	expires time.Time
}

func randomHex(size int) string {
	data := make([]byte, size)
	rand.Read(data)
	return hex.EncodeToString(data)
}

func totpCode(secret []byte, step int64) string {
	mac := hmac.New(sha1.New, secret)
	mac.Write(binary.BigEndian.AppendUint64(nil, uint64(step)))
	digest := mac.Sum(nil)
	offset := digest[len(digest)-1] & 15
	value := binary.BigEndian.Uint32(digest[offset:]) & 0x7fffffff
	return fmt.Sprintf("%06d", value%1000000)
}

func (state *totpState) acceptCode(code string, now time.Time) bool {
	current := now.Unix() / 30
	matched := int64(-1)
	for step := current - 1; step <= current+1; step++ {
		if hmac.Equal([]byte(code), []byte(totpCode(state.Secret, step))) {
			matched = step
		}
	}
	if matched < 0 || matched <= state.LastUsedStep {
		return false
	}
	state.LastUsedStep = matched
	return true
}

func recoveryHash(salt, code string) string {
	digest := sha256.Sum256([]byte(salt + ":" + code))
	return salt + ":" + hex.EncodeToString(digest[:])
}

func (state *totpState) newRecoveryCodes() []string {
	codes := make([]string, 0, 8)
	state.RecoveryHashes = make([]string, 0, 8)
	seen := make(map[string]bool)
	for len(codes) < 8 {
		var raw [8]byte
		rand.Read(raw[:])
		for index, value := range raw {
			raw[index] = recoveryAlphabet[value&31]
		}
		code := string(raw[:])
		if !seen[code] {
			seen[code] = true
			codes = append(codes, code[:4]+"-"+code[4:])
			state.RecoveryHashes = append(state.RecoveryHashes, recoveryHash(randomHex(16), code))
		}
	}
	return codes
}

func (state *totpState) consumeRecovery(code string) bool {
	code = strings.ToUpper(strings.ReplaceAll(strings.ReplaceAll(code, "-", ""), " ", ""))
	if len(code) != 8 {
		return false
	}
	matched := -1
	for index, hash := range state.RecoveryHashes {
		salt, _, _ := strings.Cut(hash, ":")
		if subtle.ConstantTimeCompare([]byte(hash), []byte(recoveryHash(salt, code))) == 1 {
			matched = index
		}
	}
	if matched < 0 {
		return false
	}
	hashes := state.RecoveryHashes
	state.RecoveryHashes = append(hashes[:matched:matched], hashes[matched+1:]...)
	return true
}

func writePrivate(filename string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(filename), ".auth-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err = file.Write(data); err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err != nil {
		return err
	} else if closeErr != nil {
		return closeErr
	}
	if err := os.Chmod(file.Name(), 0600); err != nil {
		return err
	}
	return os.Rename(file.Name(), filename)
}

func (auth *authState) storageCipher() (cipher.AEAD, error) {
	block, err := aes.NewCipher(auth.totpKey)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func (state totpState) metadata() ([]byte, error) {
	state.Secret = nil
	return json.Marshal(state)
}

func (auth *authState) loadTOTP(dir string) error {
	filename := filepath.Join(dir, ".totp.json")
	data, err := os.ReadFile(filename)
	if os.IsNotExist(err) {
		epoch, err := os.ReadFile(filepath.Join(dir, ".auth_epoch"))
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if len(epoch) != 32 {
			return errors.New("invalid .auth_epoch")
		}
		auth.epoch = string(epoch)
		return nil
	}
	if err != nil {
		return err
	}
	var state totpState
	if err := json.Unmarshal(data, &state); err != nil {
		return err
	}
	box, err := auth.storageCipher()
	if err != nil {
		return err
	}
	metadata, err := state.metadata()
	if err != nil {
		return err
	}
	state.Secret, err = box.Open(nil, nil, state.Secret, metadata)
	if err != nil || len(state.Secret) != 20 || len(state.Epoch) != 32 {
		return errors.New("invalid .totp.json or signing secret")
	}
	if err := os.Chmod(filename, 0600); err != nil {
		return err
	}
	auth.totp, auth.epoch = &state, state.Epoch
	return nil
}

func (auth *authState) saveTOTP(dir string, state totpState) error {
	box, err := auth.storageCipher()
	if err != nil {
		return err
	}
	metadata, err := state.metadata()
	if err != nil {
		return err
	}
	disk := state
	disk.Secret = box.Seal(nil, nil, state.Secret, metadata)
	data, err := json.Marshal(disk)
	if err != nil {
		return err
	}
	if auth.totp == nil {
		if err := writePrivate(filepath.Join(dir, ".auth_epoch"), []byte(randomHex(16))); err != nil {
			return err
		}
	}
	if err := writePrivate(filepath.Join(dir, ".totp.json"), data); err != nil {
		return err
	}
	auth.totp, auth.epoch = &state, state.Epoch
	return nil
}

func (auth *authState) disableTOTP(dir string) error {
	epoch := randomHex(16)
	if err := writePrivate(filepath.Join(dir, ".auth_epoch"), []byte(epoch)); err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(dir, ".totp.json")); err != nil && !os.IsNotExist(err) {
		return err
	}
	auth.totp, auth.epoch = nil, epoch
	return nil
}

func (auth *authState) challenge(now time.Time, remember bool) string {
	flag := "0"
	if remember {
		flag = "1"
	}
	return auth.sign("totp-challenge", fmt.Sprintf("%d.%s.%s", now.Add(5*time.Minute).Unix(), flag, auth.epoch))
}

func (auth *authState) challengeTTL(token string, now time.Time) int {
	parts := strings.SplitN(token, ".", 4)
	if len(parts) != 4 || parts[2] != auth.epoch || (parts[1] != "0" && parts[1] != "1") {
		return 0
	}
	expiry, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || expiry <= now.Unix() || !hmac.Equal([]byte(token), []byte(auth.sign("totp-challenge", strings.Join(parts[:3], ".")))) {
		return 0
	}
	return sessionTTL(parts[1] == "1")
}

func (s *Server) handleTOTP(w http.ResponseWriter, r *http.Request, input authInput, now time.Time, nonce string, age int) (int, map[string]any) {
	auth := s.auth
	action := strings.TrimPrefix(r.URL.Path, "/api/auth/totp/")
	code := strings.TrimSpace(input.Code)
	const storageError = "无法保存双因素认证设置，请检查数据目录权限"
	switch action {
	case "setup", "enable":
		if auth.totp != nil {
			return authError(409, "双因素认证已开启")
		}
		if action == "setup" {
			secret := make([]byte, 20)
			rand.Read(secret)
			auth.pending = &pendingSetup{secret, nonce, now.Add(10 * time.Minute)}
			encoded := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(secret)
			uri := "otpauth://totp/ModelLens:" + url.PathEscape(auth.username) + "?secret=" + encoded + "&issuer=ModelLens&algorithm=SHA1&digits=6&period=30"
			return 200, map[string]any{"secret": encoded, "otpauthUrl": uri, "issuer": "ModelLens", "account": auth.username}
		}
		if auth.pending != nil && !now.Before(auth.pending.expires) {
			auth.pending = nil
		}
		pending := auth.pending
		if pending == nil || pending.nonce != nonce {
			return authError(409, "绑定已失效，请取消后重新扫码")
		}
		state := totpState{Secret: pending.secret, Epoch: randomHex(16), EnabledAt: now.UTC()}
		if !state.acceptCode(code, now) {
			return authError(403, "动态码错误，请检查手机时间后重试")
		}
		codes := state.newRecoveryCodes()
		if err := auth.saveTOTP(s.isolatedDir, state); err != nil {
			return authError(500, storageError)
		}
		auth.pending = nil
		s.setSession(w, r, age)
		return recoveryResult(codes)
	case "verify":
		age = auth.challengeTTL(input.ChallengeToken, now)
		if age == 0 || auth.totp == nil {
			return authError(401, "登录验证已失效，请返回上一步重新登录")
		}
	case "disable", "recovery-codes":
		if auth.totp == nil {
			return authError(409, "尚未开启双因素认证")
		}
		if !auth.matches(auth.username, input.Password) {
			return authError(403, "当前密码或验证码错误")
		}
	default:
		return authError(404, "API route not found")
	}

	state := *auth.totp
	recovery := action != "recovery-codes" && (input.IsRecovery || len(code) != 6)
	if (recovery && !state.consumeRecovery(code)) || (!recovery && !state.acceptCode(code, now)) {
		if action == "verify" {
			return authError(401, "验证码错误或已使用，请重试")
		}
		return authError(403, "验证码错误或已使用，请等待新的动态码或检查输入")
	}
	if action == "disable" {
		if err := auth.disableTOTP(s.isolatedDir); err != nil {
			return authError(500, storageError)
		}
		s.setSession(w, r, age)
		return 200, map[string]any{"ok": true}
	}
	var codes []string
	if action == "recovery-codes" {
		codes = state.newRecoveryCodes()
	}
	if err := auth.saveTOTP(s.isolatedDir, state); err != nil {
		return authError(500, storageError)
	}
	if action == "recovery-codes" {
		return recoveryResult(codes)
	}
	s.setSession(w, r, age)
	return 200, map[string]any{"ok": true, "username": auth.username, "usedRecoveryCode": recovery, "remainingRecoveryCodes": len(state.RecoveryHashes)}
}

func recoveryResult(codes []string) (int, map[string]any) {
	return 200, map[string]any{"ok": true, "recoveryCodes": codes, "remainingRecoveryCodes": len(codes)}
}
