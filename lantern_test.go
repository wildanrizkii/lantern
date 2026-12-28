package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSecurityPBKDF2AndPersistentSessions(t *testing.T) {
	dir := t.TempDir()
	auditPath := filepath.Join(dir, "audit.json")
	sm := NewSecurityManager("secret-pin", auditPath, false)

	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	req.RemoteAddr = "127.0.0.1:12345"
	rec := httptest.NewRecorder()
	if status, err := sm.Login(rec, req, "secret-pin"); err != nil || status != http.StatusOK {
		t.Fatalf("expected login ok, got status=%d err=%v", status, err)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("expected session cookie")
	}
	rawToken := cookies[0].Value

	// Raw session token must not be written to disk.
	rawFile, err := os.ReadFile(filepath.Join(dir, "sessions.json"))
	if err != nil {
		t.Fatalf("expected sessions.json to exist: %v", err)
	}
	if strings.Contains(string(rawFile), rawToken) {
		t.Fatal("sessions.json leaked raw session token")
	}

	// Simulate server restart and confirm session persists.
	sm2 := NewSecurityManager("secret-pin", auditPath, false)
	checkReq := httptest.NewRequest(http.MethodGet, "/api/overview", nil)
	checkReq.AddCookie(cookies[0])
	if !sm2.IsAuthenticated(checkReq) {
		t.Fatal("expected session to remain valid after restart")
	}

	// Logout should remove session persistently.
	outRec := httptest.NewRecorder()
	sm2.Logout(outRec, checkReq)
	sm3 := NewSecurityManager("secret-pin", auditPath, false)
	if sm3.IsAuthenticated(checkReq) {
		t.Fatal("expected session to be invalidated after logout")
	}
}

func TestSecurityLegacySHA256Upgrade(t *testing.T) {
	dir := t.TempDir()
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	legacyHash := hashLegacySHA256(salt, "old-pass")
	cfg := AuthConfigFile{
		Enabled: true,
		SaltHex: hex.EncodeToString(salt),
		HashHex: hex.EncodeToString(legacyHash[:]),
	}
	b, _ := json.Marshal(cfg)
	if err := os.WriteFile(filepath.Join(dir, "auth.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}

	sm := NewSecurityManager("", filepath.Join(dir, "audit.json"), false)
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	req.RemoteAddr = "10.0.0.1:9999"
	rec := httptest.NewRecorder()
	if status, err := sm.Login(rec, req, "old-pass"); err != nil || status != http.StatusOK {
		t.Fatalf("legacy SHA-256 login failed: status=%d err=%v", status, err)
	}

	updatedBytes, err := os.ReadFile(filepath.Join(dir, "auth.json"))
	if err != nil {
		t.Fatal(err)
	}
	var updated AuthConfigFile
	if err := json.Unmarshal(updatedBytes, &updated); err != nil {
		t.Fatal(err)
	}
	if updated.KDF != kdfPBKDF2SHA256 {
		t.Fatalf("expected transparent upgrade to %s, got %q", kdfPBKDF2SHA256, updated.KDF)
	}
}

func TestSecurityRateLimitAndHelpers(t *testing.T) {
	dir := t.TempDir()
	sm := NewSecurityManager("correct", filepath.Join(dir, "audit.json"), false)
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	req.RemoteAddr = "192.168.1.10:5555"

	for i := 0; i < maxLoginFailures; i++ {
		rec := httptest.NewRecorder()
		if status, _ := sm.Login(rec, req, "wrong"); status != http.StatusUnauthorized {
			t.Fatalf("attempt %d: expected 401, got %d", i+1, status)
		}
	}
	rec := httptest.NewRecorder()
	if status, _ := sm.Login(rec, req, "correct"); status != http.StatusTooManyRequests {
		t.Fatalf("expected 429 lockout, got %d", status)
	}

	if !isContainedPath("/mnt/backups", "/mnt/backups/daily/a.sql.zst") {
		t.Fatal("expected valid nested path to be contained")
	}
	if isContainedPath("/mnt/backups", "/mnt/backups/../etc/passwd") {
		t.Fatal("expected traversal path to be rejected")
	}
	if !isSafeHTTPURL("https://example.com") || isSafeHTTPURL("javascript:alert(1)") {
		t.Fatal("unexpected URL safety check result")
	}

	sameReq := httptest.NewRequest(http.MethodDelete, "http://panel.local/api/nodes/x", nil)
	sameReq.Header.Set("Origin", "http://panel.local")
	if !isSameOrigin(sameReq) {
		t.Fatal("expected same-origin request to pass")
	}
	crossReq := httptest.NewRequest(http.MethodDelete, "http://panel.local/api/nodes/x", nil)
	crossReq.Header.Set("Origin", "https://evil.example")
	if isSameOrigin(crossReq) {
		t.Fatal("expected cross-origin request to fail")
	}

	for i := 0; i < agentRateMaxPerMin; i++ {
		if !sm.AllowAgentReport("10.0.0.5") {
			t.Fatalf("expected agent report %d to be allowed", i+1)
		}
	}
	if sm.AllowAgentReport("10.0.0.5") {
		t.Fatal("expected agent rate limiter to block excess request")
	}
}

func TestNodeStoreLifecycle(t *testing.T) {
	dir := t.TempDir()
	store := NewNodeStore(dir)

	if _, _, err := store.CreateNode("local", "Local"); err == nil {
		t.Fatal("expected reserved 'local' ID to fail")
	}
	rec, token, err := store.CreateNode("vps-1", "VPS One")
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}
	if len(token) != 64 {
		t.Fatalf("expected 64-char token, got %d", len(token))
	}

	ov := SystemOverview{
		Hostname:     "vps-1",
		OS:           "Ubuntu 24.04",
		Arch:         "amd64",
		AgentVersion: "2.1.0",
		UptimeSec:    3600,
		CPUPercent:   25.5,
		MemTotalB:    2000,
		MemUsedB:     1000,
		Disks:        []DiskInfo{{MountPoint: "/", Percent: 42.3}},
	}
	if err := store.VerifyAndIngest(rec.ID, "bad-token", ov); err == nil {
		t.Fatal("expected bad token to be rejected")
	}
	if err := store.VerifyAndIngest(rec.ID, token, ov); err != nil {
		t.Fatalf("expected valid ingest, got %v", err)
	}

	list := store.ListNodes(SystemOverview{Hostname: "hub", MemTotalB: 100, MemUsedB: 50})
	if len(list) != 2 {
		t.Fatalf("expected 2 nodes, got %d", len(list))
	}
	remote := list[1]
	if remote.Status != "online" || remote.AgentVersion != "2.1.0" || remote.DiskPct != 42.3 || remote.MemPct != 50 {
		t.Fatalf("unexpected remote summary: %+v", remote)
	}

	if _, err := store.RenameNode("vps-1", "VPS Primary"); err != nil {
		t.Fatalf("rename failed: %v", err)
	}
	if _, newTok, err := store.RotateToken("vps-1"); err != nil || newTok == token {
		t.Fatalf("rotate failed: err=%v", err)
	}
	if err := store.VerifyAndIngest("vps-1", token, ov); err == nil {
		t.Fatal("expected old token to be invalidated after rotate")
	}
	if err := store.DeleteNode("vps-1"); err != nil {
		t.Fatalf("delete failed: %v", err)
	}
}

func TestCollectorParsersAndBackupAge(t *testing.T) {
	rawPS := `
  101 root     12.3  4.5 204800 dockerd
  202 www-data  3.1  8.0 409600 nginx
  bad line
`
	procs := parsePSOutput(rawPS, 10)
	if len(procs) != 2 {
		t.Fatalf("expected 2 parsed processes, got %d", len(procs))
	}
	byMem := sortProcesses(procs, "mem")
	if byMem[0].Command != "nginx" {
		t.Fatalf("expected nginx first by mem, got %s", byMem[0].Command)
	}

	rawWithSelf := `
113589 root    400.0  0.1   3686 ps
  1448 root      5.5 10.1 198656 uptime-kuma
   844 root      3.7  2.0  40857 cloudflared
`
	filtered := parsePSOutputExcluding(rawWithSelf, 2, 113589)
	if len(filtered) != 2 || filtered[0].Command != "uptime-kuma" || filtered[1].Command != "cloudflared" {
		t.Fatalf("expected collector ps PID to be excluded, got %+v", filtered)
	}

	units := sanitizeServiceUnits([]string{"docker.service", "bad;rm -rf /", "docker.service", "backup.timer"})
	if len(units) != 2 || units[0] != "docker.service" || units[1] != "backup.timer" {
		t.Fatalf("unexpected sanitized units: %v", units)
	}

	now := time.Now()
	if age, stale := computeBackupAge(nil, now); age != -1 || !stale {
		t.Fatalf("expected empty backup list to be stale, got age=%d stale=%v", age, stale)
	}
	if age, stale := computeBackupAge([]BackupFile{{Tier: "daily", ModTime: now.Add(-3 * time.Hour)}}, now); age != 3 || stale {
		t.Fatalf("expected 3h backup to be fresh, got age=%d stale=%v", age, stale)
	}
	if age, stale := computeBackupAge([]BackupFile{{Tier: "daily", ModTime: now.Add(-30 * time.Hour)}}, now); age != 30 || !stale {
		t.Fatalf("expected 30h backup to be stale, got age=%d stale=%v", age, stale)
	}

	dir := t.TempDir()
	c := NewCollector(Config{DataDir: dir, DailyKeep: 30, WeeklyKeep: 84})
	if err := c.DockerAction("bad;name", "restart"); err == nil {
		t.Fatal("expected invalid container name to fail")
	}
	if err := c.DockerAction("beszel", "nuke"); err == nil {
		t.Fatal("expected invalid docker action to fail")
	}
	if err := c.DeleteBackup("monthly", "a.sql.zst"); err == nil {
		t.Fatal("expected invalid tier to fail")
	}
	if err := c.DeleteBackup("daily", "../evil.txt"); err == nil {
		t.Fatal("expected invalid filename to fail")
	}
}

func TestNotifierSettingsTelegramAndBackoff(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{DataDir: dir, DBName: "adora_dev"}
	c := NewCollector(cfg)
	ns := NewNodeStore(dir)
	n := NewNotifier(cfg, c, ns)

	s := defaultNotificationSettings()
	s.RemoteCPUThreshold = 10
	if err := n.SaveSettings(s); err == nil {
		t.Fatal("expected out-of-range remote CPU threshold to fail")
	}
	s.RemoteCPUThreshold = 85
	s.DailyDigestEnabled = true
	s.DailyDigestHour = 9
	if err := n.SaveSettings(s); err != nil {
		t.Fatalf("save settings failed: %v", err)
	}

	validToken := "123456:ABCDEF-SECRET_TOKEN_0123456789"
	if err := n.SaveTelegramConfig(validToken, "987654321"); err != nil {
		t.Fatalf("save telegram config failed: %v", err)
	}
	status := n.GetTelegramConfig()
	if !status.Configured || status.Source != "ui" {
		t.Fatalf("unexpected telegram status: %+v", status)
	}
	if strings.Contains(status.TokenMasked, "ABCDEF-SECRET_TOKEN") {
		t.Fatalf("token was not masked: %s", status.TokenMasked)
	}

	digest := n.BuildDailyDigest()
	if !strings.Contains(digest, "lantern daily digest") || !strings.Contains(digest, "Backup (adora_dev)") {
		t.Fatalf("unexpected daily digest: %s", digest)
	}

	n.fireAlert("test_key", "ALERT: test")
	if !n.activeAlerts["test_key"] {
		t.Fatal("expected alert key to be active")
	}
	n.clearOrRecover("test_key", "RECOVERY: test", true)
	if n.activeAlerts["test_key"] {
		t.Fatal("expected alert key to clear after recovery")
	}

	if nextBackoff(0, 15*time.Second) != 15*time.Second {
		t.Fatal("expected base interval when failures=0")
	}
	if nextBackoff(1, 15*time.Second) != 5*time.Second {
		t.Fatal("expected 5s backoff on first failure")
	}
	if nextBackoff(10, 15*time.Second) != 60*time.Second {
		t.Fatal("expected 60s max backoff")
	}
}

func TestSecurityAuditRegressions(t *testing.T) {
	// F-01: Untrusted clients cannot spoof X-Forwarded-For; trusted proxies can forward real client IP.
	dir := t.TempDir()
	sm := NewSecurityManager("secret-pass-123", filepath.Join(dir, "audit.json"), true)

	spoofReq := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	spoofReq.RemoteAddr = "192.168.1.50:4000"
	spoofReq.Header.Set("X-Forwarded-For", "10.0.0.99")
	if got := sm.ClientIP(spoofReq); got != "192.168.1.50" {
		t.Fatalf("expected untrusted XFF to be ignored, got %s", got)
	}

	sm.SetTrustedProxies([]string{"127.0.0.1", "10.0.0.0/24"})
	proxyReq := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	proxyReq.RemoteAddr = "127.0.0.1:4000"
	proxyReq.Header.Set("X-Forwarded-For", "1.2.3.4, 203.0.113.7, 10.0.0.5")
	if got := sm.ClientIP(proxyReq); got != "203.0.113.7" {
		t.Fatalf("expected rightmost untrusted IP from trusted proxy, got %s", got)
	}

	// F-03: Rate-limit maps stay bounded and prune expired keys.
	for i := 0; i < maxRateLimitKeys+50; i++ {
		sm.AllowAgentReport(fmt.Sprintf("198.51.100.%d-%d", i%250, i))
	}
	sm.mu.Lock()
	if len(sm.agentRequests) > maxRateLimitKeys {
		sm.mu.Unlock()
		t.Fatalf("expected agentRequests map <= %d, got %d", maxRateLimitKeys, len(sm.agentRequests))
	}
	sm.mu.Unlock()

	// F-04: Reject shell metacharacters in Telegram token & chat ID.
	n := NewNotifier(Config{DataDir: dir, DBName: "adora_dev"}, NewCollector(Config{DataDir: dir}), NewNodeStore(dir))
	for _, bad := range []struct{ tok, chat string }{
		{"$(id)", "123456"},
		{"123456:ABCDEF-SECRET_TOKEN_0123456789`id`", "123456"},
		{"123456:ABCDEF-SECRET_TOKEN_0123456789", "123;reboot"},
		{"123456:ABCDEF-SECRET_TOKEN_0123456789", "123\t$(id)"},
		{"123456:ABCDEF-SECRET_TOKEN_0123456789", "-1001234567890\"$(id)"},
	} {
		if err := n.SaveTelegramConfig(bad.tok, bad.chat); err == nil {
			t.Fatalf("expected SaveTelegramConfig(%q, %q) to fail", bad.tok, bad.chat)
		}
	}
	if err := n.SaveTelegramConfig("123456:ABCDEF-SECRET_TOKEN_0123456789", "-1001234567890"); err != nil {
		t.Fatalf("expected valid group chat ID to pass: %v", err)
	}
	if err := n.SaveTelegramConfig("123456:ABCDEF-SECRET_TOKEN_0123456789", "@my_alerts_channel"); err != nil {
		t.Fatalf("expected valid channel handle to pass: %v", err)
	}

	// F-05: Changing password invalidates previously issued sessions.
	loginRec := httptest.NewRecorder()
	loginReq := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	loginReq.RemoteAddr = "192.168.1.20:1234"
	if status, err := sm.Login(loginRec, loginReq, "secret-pass-123"); err != nil || status != http.StatusOK {
		t.Fatalf("login failed: status=%d err=%v", status, err)
	}
	oldCookie := loginRec.Result().Cookies()[0]
	pwRec := httptest.NewRecorder()
	pwReq := httptest.NewRequest(http.MethodPost, "/api/auth/password", nil)
	pwReq.RemoteAddr = "192.168.1.20:1234"
	if status, err := sm.ChangePassword(pwRec, pwReq, "secret-pass-123", "new-strong-pass-456"); err != nil || status != http.StatusOK {
		t.Fatalf("change password failed: status=%d err=%v", status, err)
	}
	newCookie := pwRec.Result().Cookies()[0]
	checkOld := httptest.NewRequest(http.MethodGet, "/api/overview", nil)
	checkOld.AddCookie(oldCookie)
	if sm.IsAuthenticated(checkOld) {
		t.Fatal("expected old session to be revoked after password change")
	}
	checkNew := httptest.NewRequest(http.MethodGet, "/api/overview", nil)
	checkNew.AddCookie(newCookie)
	if !sm.IsAuthenticated(checkNew) {
		t.Fatal("expected new session to stay valid after password change")
	}

	// F-11: Logout clears cookie with Secure flag when cookieSecure is enabled.
	outRec := httptest.NewRecorder()
	sm.Logout(outRec, checkNew)
	if !outRec.Result().Cookies()[0].Secure {
		t.Fatal("expected Secure flag on logout cookie when cookieSecure=true")
	}

	// F-06: isRegularContainedFile rejects symlinks pointing outside baseDir and accepts regular files inside.
	baseDir := filepath.Join(dir, "backups")
	dailyDir := filepath.Join(baseDir, "daily")
	if err := os.MkdirAll(dailyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	goodFile := filepath.Join(dailyDir, "ok.sql.zst")
	if err := os.WriteFile(goodFile, []byte("zst"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := isRegularContainedFile(baseDir, goodFile); err != nil {
		t.Fatalf("expected regular contained file to pass: %v", err)
	}
	outsideFile := filepath.Join(dir, "secret.txt")
	if err := os.WriteFile(outsideFile, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	linkFile := filepath.Join(dailyDir, "escape.sql.zst")
	if err := os.Symlink(outsideFile, linkFile); err == nil {
		if _, err := isRegularContainedFile(baseDir, linkFile); err == nil {
			t.Fatal("expected symlink escaping backup root to be rejected")
		}
	}

	// F-08 & F-11: Regexes reject leading dashes and newlines.
	if containerNameRe.MatchString("-f") || !containerNameRe.MatchString("uptime-kuma") {
		t.Fatal("containerNameRe did not enforce safe leading char")
	}
	if serviceUnitRe.MatchString("-bad.service") || !serviceUnitRe.MatchString("backup-vps-pg.timer") {
		t.Fatal("serviceUnitRe did not enforce safe leading char")
	}
	if onCalendarRe.MatchString("Mon\n*-*-* 02:00:00") || !onCalendarRe.MatchString("Mon *-*-* 02:00:00") {
		t.Fatal("onCalendarRe should reject newlines and allow literal spaces")
	}

	// F-09: csvSafe neutralizes formula prefixes.
	for _, bad := range []string{"=CMD()", "+1+1", "-2+3", "@SUM(A1)", "\t=1", "\r=1"} {
		if got := csvSafe(bad); !strings.HasPrefix(got, "'") {
			t.Fatalf("expected csvSafe(%q) to be prefixed with quote, got %q", bad, got)
		}
	}
	if got := csvSafe("normal value"); got != "normal value" {
		t.Fatalf("unexpected csvSafe result for safe text: %q", got)
	}

	// F-10: isSameOriginCheck rejects cross-site Sec-Fetch-Site and http origin on https mode.
	crossFetch := httptest.NewRequest(http.MethodPost, "https://panel.local/api/backups/run", nil)
	crossFetch.Header.Set("Sec-Fetch-Site", "cross-site")
	if isSameOriginCheck(crossFetch, true) {
		t.Fatal("expected Sec-Fetch-Site: cross-site to be rejected")
	}
	downgrade := httptest.NewRequest(http.MethodPost, "https://panel.local/api/backups/run", nil)
	downgrade.Header.Set("Origin", "http://panel.local")
	if isSameOriginCheck(downgrade, true) {
		t.Fatal("expected http origin downgrade on https mode to be rejected")
	}
	httpsOK := httptest.NewRequest(http.MethodPost, "https://panel.local/api/backups/run", nil)
	httpsOK.Header.Set("Origin", "https://panel.local")
	if !isSameOriginCheck(httpsOK, true) {
		t.Fatal("expected matching https origin to pass")
	}

	// F-11: updateKeyValueFile updates atomically and preserves file.
	envFile := filepath.Join(dir, "test.env")
	if err := os.WriteFile(envFile, []byte("A=1\nB=2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := updateKeyValueFile(envFile, map[string]string{"B": "3", "C": "4"}); err != nil {
		t.Fatalf("updateKeyValueFile failed: %v", err)
	}
	rawEnv, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(rawEnv) != "A=1\nB=3\nC=4\n" {
		t.Fatalf("unexpected updated env file: %q", string(rawEnv))
	}
}
