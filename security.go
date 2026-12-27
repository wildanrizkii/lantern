package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	sessionCookieName = "b860h_session"
	sessionTTL        = 24 * time.Hour
	maxLoginFailures  = 5
	lockoutWindow     = 5 * time.Minute
	maxAuditEntries   = 200
)

type AuditEntry struct {
	Time    string `json:"time"`
	Action  string `json:"action"`
	Status  string `json:"status"` // ok, fail, warn
	IP      string `json:"ip"`
	Details string `json:"details"`
}

type AuthConfigFile struct {
	Enabled bool   `json:"enabled"`
	SaltHex string `json:"salt_hex,omitempty"`
	HashHex string `json:"hash_hex,omitempty"`
}

type SecurityManager struct {
	passwordEnabled bool
	hasPassword     bool
	passwordSalt    []byte
	passwordHash    [32]byte
	cookieSecure    bool
	auditPath       string
	authConfigPath  string

	mu       sync.Mutex
	sessions map[string]time.Time
	failures map[string][]time.Time
	audit    []AuditEntry
}

func NewSecurityManager(password, auditPath string, cookieSecure bool) *SecurityManager {
	authConfigPath := filepath.Join(filepath.Dir(auditPath), "auth.json")
	sm := &SecurityManager{
		cookieSecure:   cookieSecure,
		auditPath:      auditPath,
		authConfigPath: authConfigPath,
		sessions:       make(map[string]time.Time),
		failures:       make(map[string][]time.Time),
	}
	if !sm.loadAuthConfig() && strings.TrimSpace(password) != "" {
		salt := make([]byte, 16)
		_, _ = rand.Read(salt)
		sm.passwordEnabled = true
		sm.hasPassword = true
		sm.passwordSalt = salt
		sm.passwordHash = hashWithSalt(salt, password)
	}
	sm.loadAudit()
	return sm
}

func (sm *SecurityManager) loadAuthConfig() bool {
	b, err := os.ReadFile(sm.authConfigPath)
	if err != nil {
		return false
	}
	var cfg AuthConfigFile
	if err := json.Unmarshal(b, &cfg); err != nil {
		return false
	}
	if cfg.SaltHex != "" && cfg.HashHex != "" {
		salt, err1 := hex.DecodeString(cfg.SaltHex)
		hash, err2 := hex.DecodeString(cfg.HashHex)
		if err1 == nil && err2 == nil && len(salt) > 0 && len(hash) == 32 {
			sm.passwordSalt = salt
			copy(sm.passwordHash[:], hash)
			sm.hasPassword = true
		}
	}
	sm.passwordEnabled = cfg.Enabled && sm.hasPassword
	return true
}

func (sm *SecurityManager) saveAuthConfigLocked() error {
	dir := filepath.Dir(sm.authConfigPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	cfg := AuthConfigFile{
		Enabled: sm.passwordEnabled,
	}
	if sm.hasPassword && len(sm.passwordSalt) > 0 {
		cfg.SaltHex = hex.EncodeToString(sm.passwordSalt)
		cfg.HashHex = hex.EncodeToString(sm.passwordHash[:])
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := sm.authConfigPath + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, sm.authConfigPath)
}

func hashWithSalt(salt []byte, password string) [32]byte {
	h := sha256.New()
	h.Write(salt)
	h.Write([]byte(password))
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}

func (sm *SecurityManager) Enabled() bool {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	return sm.passwordEnabled
}

func (sm *SecurityManager) HasPassword() bool {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	return sm.hasPassword
}

func (sm *SecurityManager) issueSessionLocked(w http.ResponseWriter, r *http.Request) error {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return err
	}
	token := hex.EncodeToString(raw)
	now := time.Now()
	for k, exp := range sm.sessions {
		if now.After(exp) {
			delete(sm.sessions, k)
		}
	}
	sm.sessions[token] = now.Add(sessionTTL)
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   sm.cookieSecure || r.TLS != nil,
		MaxAge:   int(sessionTTL.Seconds()),
	})
	return nil
}

func (sm *SecurityManager) ChangePassword(w http.ResponseWriter, r *http.Request, currentPassword, newPassword string) (int, error) {
	if len(strings.TrimSpace(newPassword)) < 4 {
		return http.StatusBadRequest, fmt.Errorf("new password/PIN must be at least 4 characters")
	}
	if sm.Enabled() {
		if status, err := sm.VerifyPassword(r, currentPassword); err != nil {
			return status, err
		}
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return http.StatusInternalServerError, fmt.Errorf("failed to generate salt")
	}
	sm.mu.Lock()
	sm.passwordSalt = salt
	sm.passwordHash = hashWithSalt(salt, newPassword)
	sm.hasPassword = true
	sm.passwordEnabled = true
	if err := sm.saveAuthConfigLocked(); err != nil {
		sm.mu.Unlock()
		return http.StatusInternalServerError, fmt.Errorf("failed to persist auth settings")
	}
	_ = sm.issueSessionLocked(w, r)
	sm.mu.Unlock()
	sm.RecordAudit(r, "password_change", "ok", "Password/PIN updated")
	return http.StatusOK, nil
}

func (sm *SecurityManager) SetAuthEnabled(w http.ResponseWriter, r *http.Request, enabled bool, currentPassword, newPassword string) (int, error) {
	if !enabled {
		if sm.Enabled() {
			if status, err := sm.VerifyPassword(r, currentPassword); err != nil {
				return status, err
			}
		}
		sm.mu.Lock()
		sm.passwordEnabled = false
		if err := sm.saveAuthConfigLocked(); err != nil {
			sm.mu.Unlock()
			return http.StatusInternalServerError, fmt.Errorf("failed to persist auth settings")
		}
		sm.mu.Unlock()
		sm.RecordAudit(r, "auth_disabled", "warn", "Password/PIN protection disabled")
		return http.StatusOK, nil
	}

	sm.mu.Lock()
	if strings.TrimSpace(newPassword) != "" {
		if len(strings.TrimSpace(newPassword)) < 4 {
			sm.mu.Unlock()
			return http.StatusBadRequest, fmt.Errorf("new password/PIN must be at least 4 characters")
		}
		salt := make([]byte, 16)
		if _, err := rand.Read(salt); err != nil {
			sm.mu.Unlock()
			return http.StatusInternalServerError, fmt.Errorf("failed to generate salt")
		}
		sm.passwordSalt = salt
		sm.passwordHash = hashWithSalt(salt, newPassword)
		sm.hasPassword = true
	} else if !sm.hasPassword {
		sm.mu.Unlock()
		return http.StatusBadRequest, fmt.Errorf("please set a password/PIN of at least 4 characters")
	}
	sm.passwordEnabled = true
	if err := sm.saveAuthConfigLocked(); err != nil {
		sm.mu.Unlock()
		return http.StatusInternalServerError, fmt.Errorf("failed to persist auth settings")
	}
	_ = sm.issueSessionLocked(w, r)
	sm.mu.Unlock()
	sm.RecordAudit(r, "auth_enabled", "ok", "Password/PIN protection enabled")
	return http.StatusOK, nil
}

func (sm *SecurityManager) loadAudit() {
	b, err := os.ReadFile(sm.auditPath)
	if err != nil {
		return
	}
	var entries []AuditEntry
	if err := json.Unmarshal(b, &entries); err == nil {
		sm.audit = entries
	}
}

func (sm *SecurityManager) saveAuditLocked() {
	dir := filepath.Dir(sm.auditPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	b, err := json.Marshal(sm.audit)
	if err != nil {
		return
	}
	tmp := sm.auditPath + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err == nil {
		_ = os.Rename(tmp, sm.auditPath)
	}
}

func (sm *SecurityManager) RecordAudit(r *http.Request, action, status, details string) {
	ip := clientIP(r)
	entry := AuditEntry{
		Time:    time.Now().Format("2006-01-02 15:04:05"),
		Action:  action,
		Status:  status,
		IP:      ip,
		Details: details,
	}
	sm.mu.Lock()
	sm.audit = append(sm.audit, entry)
	if len(sm.audit) > maxAuditEntries {
		sm.audit = sm.audit[len(sm.audit)-maxAuditEntries:]
	}
	sm.saveAuditLocked()
	sm.mu.Unlock()
}

type PaginatedAudit struct {
	Items      []AuditEntry `json:"items"`
	Total      int          `json:"total"`
	Page       int          `json:"page"`
	Limit      int          `json:"limit"`
	TotalPages int          `json:"total_pages"`
}

func (sm *SecurityManager) GetAuditPage(page, limit int) PaginatedAudit {
	if limit < 1 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	sm.mu.Lock()
	defer sm.mu.Unlock()
	total := len(sm.audit)
	totalPages := (total + limit - 1) / limit
	if totalPages < 1 {
		totalPages = 1
	}
	if page < 1 {
		page = 1
	}
	if page > totalPages {
		page = totalPages
	}
	out := make([]AuditEntry, 0, limit)
	startIdx := total - 1 - (page-1)*limit
	for i := startIdx; i >= 0 && len(out) < limit; i-- {
		out = append(out, sm.audit[i])
	}
	return PaginatedAudit{
		Items:      out,
		Total:      total,
		Page:       page,
		Limit:      limit,
		TotalPages: totalPages,
	}
}

func (sm *SecurityManager) GetAudit() []AuditEntry {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	out := make([]AuditEntry, 0, len(sm.audit))
	for i := len(sm.audit) - 1; i >= 0; i-- {
		out = append(out, sm.audit[i])
	}
	return out
}

func (sm *SecurityManager) IsAuthenticated(r *http.Request) bool {
	sm.mu.Lock()
	enabled := sm.passwordEnabled
	sm.mu.Unlock()
	if !enabled {
		return true
	}
	c, err := r.Cookie(sessionCookieName)
	if err != nil || c.Value == "" {
		return false
	}
	sm.mu.Lock()
	defer sm.mu.Unlock()
	exp, ok := sm.sessions[c.Value]
	if !ok {
		return false
	}
	if time.Now().After(exp) {
		delete(sm.sessions, c.Value)
		return false
	}
	return true
}

func (sm *SecurityManager) isRateLimitedLocked(ip string) bool {
	cutoff := time.Now().Add(-lockoutWindow)
	var recent []time.Time
	for _, t := range sm.failures[ip] {
		if t.After(cutoff) {
			recent = append(recent, t)
		}
	}
	sm.failures[ip] = recent
	return len(recent) >= maxLoginFailures
}

func (sm *SecurityManager) Login(w http.ResponseWriter, r *http.Request, password string) (int, error) {
	if !sm.passwordEnabled {
		return http.StatusOK, nil
	}
	ip := clientIP(r)
	sm.mu.Lock()
	enabled := sm.passwordEnabled
	salt := append([]byte(nil), sm.passwordSalt...)
	hash := sm.passwordHash
	if !enabled {
		sm.mu.Unlock()
		return http.StatusOK, nil
	}
	if sm.isRateLimitedLocked(ip) {
		sm.mu.Unlock()
		sm.RecordAudit(r, "login_blocked", "warn", "Terlalu banyak percobaan gagal (rate limit 5 menit)")
		return http.StatusTooManyRequests, fmt.Errorf("terlalu banyak percobaan gagal, coba lagi dalam 5 menit")
	}
	sm.mu.Unlock()

	candidate := hashWithSalt(salt, password)
	if subtle.ConstantTimeCompare(candidate[:], hash[:]) != 1 {
		sm.mu.Lock()
		sm.failures[ip] = append(sm.failures[ip], time.Now())
		sm.mu.Unlock()
		sm.RecordAudit(r, "login_fail", "fail", "Password/PIN salah")
		return http.StatusUnauthorized, fmt.Errorf("password atau PIN salah")
	}

	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return http.StatusInternalServerError, fmt.Errorf("gagal membuat sesi")
	}
	token := hex.EncodeToString(raw)

	sm.mu.Lock()
	delete(sm.failures, ip)
	// Clean expired sessions opportunistically
	now := time.Now()
	for k, exp := range sm.sessions {
		if now.After(exp) {
			delete(sm.sessions, k)
		}
	}
	sm.sessions[token] = now.Add(sessionTTL)
	sm.mu.Unlock()

	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   sm.cookieSecure || r.TLS != nil,
		MaxAge:   int(sessionTTL.Seconds()),
	})
	sm.RecordAudit(r, "login_ok", "ok", "Login berhasil")
	return http.StatusOK, nil
}

func (sm *SecurityManager) VerifyPassword(r *http.Request, password string) (int, error) {
	if !sm.passwordEnabled {
		return http.StatusOK, nil
	}
	ip := clientIP(r)
	sm.mu.Lock()
	enabled := sm.passwordEnabled
	salt := append([]byte(nil), sm.passwordSalt...)
	hash := sm.passwordHash
	if !enabled {
		sm.mu.Unlock()
		return http.StatusOK, nil
	}
	if sm.isRateLimitedLocked(ip) {
		sm.mu.Unlock()
		sm.RecordAudit(r, "reauth_blocked", "warn", "Rate limit triggered on sensitive action")
		return http.StatusTooManyRequests, fmt.Errorf("too many failed attempts, try again in 5 minutes")
	}
	sm.mu.Unlock()

	if strings.TrimSpace(password) == "" {
		return http.StatusUnauthorized, fmt.Errorf("password or PIN is required")
	}
	candidate := hashWithSalt(salt, password)
	if subtle.ConstantTimeCompare(candidate[:], hash[:]) != 1 {
		sm.mu.Lock()
		sm.failures[ip] = append(sm.failures[ip], time.Now())
		sm.mu.Unlock()
		sm.RecordAudit(r, "reauth_fail", "fail", "Invalid password/PIN on "+r.URL.Path)
		return http.StatusUnauthorized, fmt.Errorf("invalid password or PIN")
	}
	return http.StatusOK, nil
}

func (sm *SecurityManager) Logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookieName); err == nil && c.Value != "" {
		sm.mu.Lock()
		delete(sm.sessions, c.Value)
		sm.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
	if sm.passwordEnabled {
		sm.RecordAudit(r, "logout", "ok", "Logout")
	}
}

func isSameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	return strings.EqualFold(u.Host, r.Host)
}

func isSafeHTTPURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func isContainedPath(baseDir, target string) bool {
	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		return false
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(absBase, absTarget)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func clientIP(r *http.Request) string {
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		parts := strings.Split(xff, ",")
		return strings.TrimSpace(parts[0])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

func withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}
