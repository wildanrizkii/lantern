package main

import (
	"crypto/pbkdf2"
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
	sessionCookieName  = "b860h_session"
	sessionTTL         = 24 * time.Hour
	maxLoginFailures   = 5
	lockoutWindow      = 5 * time.Minute
	maxAuditEntries    = 200
	pbkdf2Iterations   = 100000
	pbkdf2KeyLen       = 32
	kdfPBKDF2SHA256    = "pbkdf2-sha256"
	agentRateMaxPerMin = 120
	maxRateLimitKeys   = 2048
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
	KDF     string `json:"kdf,omitempty"`
	SaltHex string `json:"salt_hex,omitempty"`
	HashHex string `json:"hash_hex,omitempty"`
}

type SecurityManager struct {
	passwordEnabled bool
	hasPassword     bool
	passwordKDF     string
	passwordSalt    []byte
	passwordHash    [32]byte
	cookieSecure    bool
	trustedProxies  []net.IPNet
	auditPath       string
	authConfigPath  string
	sessionsPath    string

	mu            sync.Mutex
	sessions      map[string]time.Time // key = SHA-256 hex digest of raw cookie token
	failures      map[string][]time.Time
	agentRequests map[string][]time.Time
	audit         []AuditEntry
}

func (sm *SecurityManager) SetTrustedProxies(entries []string) {
	var parsed []net.IPNet
	for _, raw := range entries {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if strings.Contains(raw, "/") {
			if _, ipNet, err := net.ParseCIDR(raw); err == nil {
				parsed = append(parsed, *ipNet)
			}
			continue
		}
		if ip := net.ParseIP(raw); ip != nil {
			bits := 32
			if ip.To4() == nil {
				bits = 128
			}
			parsed = append(parsed, net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})
		}
	}
	sm.mu.Lock()
	sm.trustedProxies = parsed
	sm.mu.Unlock()
}

func isTrustedProxyIP(trusted []net.IPNet, raw string) bool {
	if len(trusted) == 0 {
		return false
	}
	ip := net.ParseIP(strings.TrimSpace(raw))
	if ip == nil {
		return false
	}
	for _, n := range trusted {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

func pruneRateLimitMapLocked(m map[string][]time.Time, cutoff time.Time) {
	for k, ts := range m {
		var keep []time.Time
		for _, t := range ts {
			if t.After(cutoff) {
				keep = append(keep, t)
			}
		}
		if len(keep) == 0 {
			delete(m, k)
		} else {
			m[k] = keep
		}
	}
	for len(m) > maxRateLimitKeys {
		for k := range m {
			delete(m, k)
			break
		}
	}
}

func NewSecurityManager(password, auditPath string, cookieSecure bool) *SecurityManager {
	baseDir := filepath.Dir(auditPath)
	sm := &SecurityManager{
		cookieSecure:   cookieSecure,
		auditPath:      auditPath,
		authConfigPath: filepath.Join(baseDir, "auth.json"),
		sessionsPath:   filepath.Join(baseDir, "sessions.json"),
		sessions:       make(map[string]time.Time),
		failures:       make(map[string][]time.Time),
		agentRequests:  make(map[string][]time.Time),
	}
	if !sm.loadAuthConfig() && strings.TrimSpace(password) != "" {
		salt := make([]byte, 16)
		_, _ = rand.Read(salt)
		sm.passwordEnabled = true
		sm.hasPassword = true
		sm.passwordKDF = kdfPBKDF2SHA256
		sm.passwordSalt = salt
		sm.passwordHash = hashPasswordPBKDF2(salt, password)
	}
	sm.loadSessions()
	sm.loadAudit()
	return sm
}

func hashTokenDigest(rawToken string) string {
	sum := sha256.Sum256([]byte(rawToken))
	return hex.EncodeToString(sum[:])
}

func hashPasswordPBKDF2(salt []byte, password string) [32]byte {
	var out [32]byte
	dk, err := pbkdf2.Key(sha256.New, password, salt, pbkdf2Iterations, pbkdf2KeyLen)
	if err != nil {
		return hashLegacySHA256(salt, password)
	}
	copy(out[:], dk)
	return out
}

func hashLegacySHA256(salt []byte, password string) [32]byte {
	h := sha256.New()
	h.Write(salt)
	h.Write([]byte(password))
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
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
			sm.passwordKDF = cfg.KDF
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
		KDF:     sm.passwordKDF,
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

func (sm *SecurityManager) loadSessions() {
	b, err := os.ReadFile(sm.sessionsPath)
	if err != nil {
		return
	}
	var saved map[string]time.Time
	if err := json.Unmarshal(b, &saved); err != nil {
		return
	}
	now := time.Now()
	for k, exp := range saved {
		if now.Before(exp) && len(k) == 64 {
			sm.sessions[k] = exp
		}
	}
}

func (sm *SecurityManager) saveSessionsLocked() {
	dir := filepath.Dir(sm.sessionsPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	b, err := json.Marshal(sm.sessions)
	if err != nil {
		return
	}
	tmp := sm.sessionsPath + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err == nil {
		_ = os.Rename(tmp, sm.sessionsPath)
	}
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

func (sm *SecurityManager) AllowAgentReport(key string) bool {
	if key == "" {
		key = "unknown"
	}
	now := time.Now()
	cutoff := now.Add(-time.Minute)
	sm.mu.Lock()
	defer sm.mu.Unlock()
	if len(sm.agentRequests) >= maxRateLimitKeys/2 {
		pruneRateLimitMapLocked(sm.agentRequests, cutoff)
	}
	var recent []time.Time
	for _, t := range sm.agentRequests[key] {
		if t.After(cutoff) {
			recent = append(recent, t)
		}
	}
	if len(recent) >= agentRateMaxPerMin {
		sm.agentRequests[key] = recent
		return false
	}
	if _, exists := sm.agentRequests[key]; !exists && len(sm.agentRequests) >= maxRateLimitKeys {
		pruneRateLimitMapLocked(sm.agentRequests, cutoff)
		if len(sm.agentRequests) >= maxRateLimitKeys {
			return false
		}
	}
	sm.agentRequests[key] = append(recent, now)
	return true
}

func (sm *SecurityManager) issueSessionLocked(w http.ResponseWriter, r *http.Request) error {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return err
	}
	token := hex.EncodeToString(raw)
	digest := hashTokenDigest(token)
	now := time.Now()
	for k, exp := range sm.sessions {
		if now.After(exp) {
			delete(sm.sessions, k)
		}
	}
	sm.sessions[digest] = now.Add(sessionTTL)
	sm.saveSessionsLocked()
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

func (sm *SecurityManager) verifyCandidate(salt []byte, expected [32]byte, kdf, password string) bool {
	var candidate [32]byte
	if kdf == kdfPBKDF2SHA256 {
		candidate = hashPasswordPBKDF2(salt, password)
	} else {
		candidate = hashLegacySHA256(salt, password)
	}
	return subtle.ConstantTimeCompare(candidate[:], expected[:]) == 1
}

// Re-hash legacy SHA-256 credentials to PBKDF2 transparently after verification.
func (sm *SecurityManager) maybeUpgradeKDFLocked(password string) {
	if sm.passwordKDF == kdfPBKDF2SHA256 || !sm.hasPassword {
		return
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return
	}
	sm.passwordSalt = salt
	sm.passwordHash = hashPasswordPBKDF2(salt, password)
	sm.passwordKDF = kdfPBKDF2SHA256
	_ = sm.saveAuthConfigLocked()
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
	sm.passwordHash = hashPasswordPBKDF2(salt, newPassword)
	sm.passwordKDF = kdfPBKDF2SHA256
	sm.hasPassword = true
	sm.passwordEnabled = true
	if err := sm.saveAuthConfigLocked(); err != nil {
		sm.mu.Unlock()
		return http.StatusInternalServerError, fmt.Errorf("failed to persist auth settings")
	}
	// Revoke all previous sessions so stolen cookies cannot survive a password change.
	sm.sessions = make(map[string]time.Time)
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
		sm.passwordHash = hashPasswordPBKDF2(salt, newPassword)
		sm.passwordKDF = kdfPBKDF2SHA256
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
	sm.sessions = make(map[string]time.Time)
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
	ip := sm.ClientIP(r)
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
	digest := hashTokenDigest(c.Value)
	sm.mu.Lock()
	defer sm.mu.Unlock()
	exp, ok := sm.sessions[digest]
	if !ok {
		return false
	}
	if time.Now().After(exp) {
		delete(sm.sessions, digest)
		sm.saveSessionsLocked()
		return false
	}
	return true
}

func (sm *SecurityManager) recordFailureLocked(ip string) {
	cutoff := time.Now().Add(-lockoutWindow)
	if len(sm.failures) >= maxRateLimitKeys/2 {
		pruneRateLimitMapLocked(sm.failures, cutoff)
	}
	if _, exists := sm.failures[ip]; !exists && len(sm.failures) >= maxRateLimitKeys {
		pruneRateLimitMapLocked(sm.failures, cutoff)
	}
	sm.failures[ip] = append(sm.failures[ip], time.Now())
}

func (sm *SecurityManager) isRateLimitedLocked(ip string) bool {
	cutoff := time.Now().Add(-lockoutWindow)
	if len(sm.failures) >= maxRateLimitKeys/2 {
		pruneRateLimitMapLocked(sm.failures, cutoff)
	}
	var recent []time.Time
	for _, t := range sm.failures[ip] {
		if t.After(cutoff) {
			recent = append(recent, t)
		}
	}
	if len(recent) == 0 {
		delete(sm.failures, ip)
		return false
	}
	sm.failures[ip] = recent
	return len(recent) >= maxLoginFailures
}

func (sm *SecurityManager) Login(w http.ResponseWriter, r *http.Request, password string) (int, error) {
	if !sm.passwordEnabled {
		return http.StatusOK, nil
	}
	ip := sm.ClientIP(r)
	sm.mu.Lock()
	enabled := sm.passwordEnabled
	kdf := sm.passwordKDF
	salt := append([]byte(nil), sm.passwordSalt...)
	hash := sm.passwordHash
	if !enabled {
		sm.mu.Unlock()
		return http.StatusOK, nil
	}
	if sm.isRateLimitedLocked(ip) {
		sm.mu.Unlock()
		sm.RecordAudit(r, "login_blocked", "warn", "Rate limit triggered (5 min lockout)")
		return http.StatusTooManyRequests, fmt.Errorf("too many failed attempts, try again in 5 minutes")
	}
	sm.mu.Unlock()

	if !sm.verifyCandidate(salt, hash, kdf, password) {
		sm.mu.Lock()
		sm.recordFailureLocked(ip)
		sm.mu.Unlock()
		sm.RecordAudit(r, "login_fail", "fail", "Invalid password/PIN")
		return http.StatusUnauthorized, fmt.Errorf("invalid password or PIN")
	}

	sm.mu.Lock()
	delete(sm.failures, ip)
	sm.maybeUpgradeKDFLocked(password)
	if err := sm.issueSessionLocked(w, r); err != nil {
		sm.mu.Unlock()
		return http.StatusInternalServerError, fmt.Errorf("failed to create session")
	}
	sm.mu.Unlock()
	sm.RecordAudit(r, "login_ok", "ok", "Signed in")
	return http.StatusOK, nil
}

func (sm *SecurityManager) VerifyPassword(r *http.Request, password string) (int, error) {
	if !sm.passwordEnabled {
		return http.StatusOK, nil
	}
	ip := sm.ClientIP(r)
	sm.mu.Lock()
	enabled := sm.passwordEnabled
	kdf := sm.passwordKDF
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
	if !sm.verifyCandidate(salt, hash, kdf, password) {
		sm.mu.Lock()
		sm.recordFailureLocked(ip)
		sm.mu.Unlock()
		sm.RecordAudit(r, "reauth_fail", "fail", "Invalid password/PIN on "+r.URL.Path)
		return http.StatusUnauthorized, fmt.Errorf("invalid password or PIN")
	}
	sm.mu.Lock()
	sm.maybeUpgradeKDFLocked(password)
	sm.mu.Unlock()
	return http.StatusOK, nil
}

func (sm *SecurityManager) Logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookieName); err == nil && c.Value != "" {
		digest := hashTokenDigest(c.Value)
		sm.mu.Lock()
		delete(sm.sessions, digest)
		sm.saveSessionsLocked()
		sm.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   sm.cookieSecure || r.TLS != nil,
		MaxAge:   -1,
	})
	if sm.passwordEnabled {
		sm.RecordAudit(r, "logout", "ok", "Signed out")
	}
}

func (sm *SecurityManager) isSameOrigin(r *http.Request) bool {
	return isSameOriginCheck(r, sm.cookieSecure)
}

func isSameOriginCheck(r *http.Request, requireHTTPS bool) bool {
	if strings.EqualFold(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")), "cross-site") {
		return false
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	if (requireHTTPS || r.TLS != nil) && !strings.EqualFold(u.Scheme, "https") {
		return false
	}
	return strings.EqualFold(u.Host, r.Host)
}

func isSameOrigin(r *http.Request) bool {
	return isSameOriginCheck(r, false)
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

func isRegularContainedFile(baseDir, target string) (string, error) {
	if !isContainedPath(baseDir, target) {
		return "", fmt.Errorf("forbidden path")
	}
	info, err := os.Lstat(target)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("target is not a regular file")
	}
	realBase, err := filepath.EvalSymlinks(baseDir)
	if err != nil {
		return "", err
	}
	realTarget, err := filepath.EvalSymlinks(target)
	if err != nil {
		return "", err
	}
	if !isContainedPath(realBase, realTarget) {
		return "", fmt.Errorf("forbidden path")
	}
	return realTarget, nil
}

func csvSafe(s string) string {
	if s == "" {
		return s
	}
	switch s[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + s
	}
	return s
}

func (sm *SecurityManager) ClientIP(r *http.Request) string {
	remoteHost, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		remoteHost = r.RemoteAddr
	}
	sm.mu.Lock()
	trusted := sm.trustedProxies
	sm.mu.Unlock()
	if isTrustedProxyIP(trusted, remoteHost) {
		if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
			parts := strings.Split(xff, ",")
			var lastValid string
			for i := len(parts) - 1; i >= 0; i-- {
				cand := strings.TrimSpace(parts[i])
				if net.ParseIP(cand) == nil {
					continue
				}
				lastValid = cand
				if !isTrustedProxyIP(trusted, cand) {
					return cand
				}
			}
			if lastValid != "" {
				return lastValid
			}
		}
	}
	return remoteHost
}

func clientIP(r *http.Request) string {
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
