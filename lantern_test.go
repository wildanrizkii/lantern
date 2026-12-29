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

func TestProcParsersAndBackwardCompat(t *testing.T) {
	statSample := `cpu  1000 50 500 8000 100 0 20 0 0 0
cpu0 250 10 125 2000 25 0 5 0 0 0
cpu1 300 20 150 1900 30 0 5 0 0 0
cpu2 220 10 110 2100 20 0 5 0 0 0
cpu3 230 10 115 2000 25 0 5 0 0 0
intr 12345
`
	agg, cores := parseProcStatCores(statSample)
	if agg.total != 9670 || agg.idle != 8100 {
		t.Fatalf("unexpected aggregate cpuSample: %+v", agg)
	}
	if len(cores) != 4 {
		t.Fatalf("expected 4 per-core samples, got %d", len(cores))
	}
	if cores[1].total != 2405 || cores[1].idle != 1930 {
		t.Fatalf("unexpected cpu1 sample: %+v", cores[1])
	}

	sockSample := `sockets: used 240
TCP: inuse 142 orphan 0 tw 18 alloc 160 mem 12
UDP: inuse 6 mem 2
UDPLITE: inuse 0
RAW: inuse 0
`
	if got := parseSockstat(sockSample); got != 148 {
		t.Fatalf("expected 148 active sockets, got %d", got)
	}

	mountsSample := `/dev/mmcblk2p2 / ext4 rw,noatime 0 0
/dev/sda1 /mnt/storage ext4 rw,relatime 0 0
tmpfs /run tmpfs rw,nosuid 0 0
`
	fsTypes := parseMountFSTypes(mountsSample)
	if fsTypes["/"] != "ext4" || fsTypes["/mnt/storage"] != "ext4" || fsTypes["/run"] != "tmpfs" {
		t.Fatalf("unexpected mount fs types: %+v", fsTypes)
	}

	// Legacy agent payload without new optional fields must unmarshal and ingest cleanly.
	legacyJSON := `{"node_id":"vps-legacy","agent_version":"2.0.0","overview":{"hostname":"vps-legacy","os":"Ubuntu 24.04","arch":"amd64","uptime_sec":900,"cpu_percent":12.5,"mem_total_b":4096,"mem_used_b":1024,"disks":[{"label":"Root","mount_point":"/","device":"/dev/vda1","total_b":1000,"used_b":400,"free_b":600,"percent":40}]}}`
	var payload AgentReportPayload
	if err := json.Unmarshal([]byte(legacyJSON), &payload); err != nil {
		t.Fatalf("legacy payload failed to unmarshal: %v", err)
	}
	dir := t.TempDir()
	store := NewNodeStore(dir)
	_, tok, err := store.CreateNode("vps-legacy", "VPS Legacy")
	if err != nil {
		t.Fatalf("create node failed: %v", err)
	}
	if err := store.VerifyAndIngest(payload.NodeID, tok, payload.Overview); err != nil {
		t.Fatalf("legacy payload ingest failed: %v", err)
	}
	ov, ok := store.GetOverview("vps-legacy")
	if !ok || ov.Hostname != "vps-legacy" || len(ov.CPUPerCore) != 0 || ov.ActiveSockets != 0 {
		t.Fatalf("unexpected ingested legacy overview: ok=%v ov=%+v", ok, ov)
	}
}

func TestHistory7dRetentionAndFallback(t *testing.T) {
	dir := t.TempDir()
	c := NewCollector(Config{DataDir: dir})
	now := time.Now()
	c.mu.Lock()
	c.history7d = nil
	c.mu.Unlock()
	for i := 350; i >= 1; i-- {
		pt := HistoryPoint{
			Time:       now.Add(-time.Duration(i*30) * time.Minute).Format("02/01 15:04"),
			TS:         now.Add(-time.Duration(i*30) * time.Minute).Unix(),
			CPUPercent: 20,
		}
		c.appendHistory7dLocked(pt)
	}
	pts7d := c.GetHistory("7d")
	if len(pts7d) > 336 {
		t.Fatalf("expected collector 7d history <= 336 points, got %d", len(pts7d))
	}
	if len(pts7d) < 300 {
		t.Fatalf("expected collector 7d history populated, got %d", len(pts7d))
	}

	// NodeStore 7d fallback when history7d is empty uses existing 24h history.
	ns := NewNodeStore(dir)
	_, tok, err := ns.CreateNode("vps-hist", "VPS Hist")
	if err != nil {
		t.Fatalf("create node failed: %v", err)
	}
	if err := ns.VerifyAndIngest("vps-hist", tok, SystemOverview{Hostname: "vps-hist", CPUPercent: 33.3, MemTotalB: 1000, MemUsedB: 500}); err != nil {
		t.Fatalf("ingest failed: %v", err)
	}
	node7d := ns.GetHistory("vps-hist", "7d")
	if len(node7d) != 1 {
		t.Fatalf("expected 1 point in node 7d history, got %d", len(node7d))
	}
}

func TestFleetAggregation(t *testing.T) {
	dir := t.TempDir()
	ns := NewNodeStore(dir)
	_, tok1, err := ns.CreateNode("vps-prod", "VPS Production")
	if err != nil {
		t.Fatalf("create vps-prod failed: %v", err)
	}
	if _, _, err := ns.CreateNode("vps-pending", "VPS Pending"); err != nil {
		t.Fatalf("create vps-pending failed: %v", err)
	}
	if err := ns.VerifyAndIngest("vps-prod", tok1, SystemOverview{
		Hostname:   "vps-prod",
		OS:         "Ubuntu 24.04",
		Arch:       "amd64",
		CPUPercent: 31.4,
		MemTotalB:  8192,
		MemUsedB:   4096,
		NetworkInfo: NetworkInfo{
			IPs: []NetworkIP{{Iface: "tailscale0", IP: "100.64.0.12", Kind: "tailscale"}},
		},
	}); err != nil {
		t.Fatalf("ingest vps-prod failed: %v", err)
	}

	localOV := SystemOverview{
		Hostname: "b860h-server",
		Arch:     "arm64",
		NetworkInfo: NetworkInfo{
			IPs: []NetworkIP{{Iface: "tailscale0", IP: "100.64.0.24", Kind: "tailscale"}},
		},
	}
	fleet := ns.ListFleet(localOV)
	if len(fleet) != 3 {
		t.Fatalf("expected 3 fleet nodes, got %d", len(fleet))
	}
	if fleet[0].Overview == nil || !fleet[0].Summary.IsLocal {
		t.Fatalf("expected local node first with overview: %+v", fleet[0])
	}
	if fleet[1].Overview == nil || fleet[1].Summary.ID != "vps-prod" {
		t.Fatalf("expected vps-prod with overview: %+v", fleet[1])
	}
	if fleet[2].Overview != nil || fleet[2].Summary.ID != "vps-pending" {
		t.Fatalf("expected vps-pending with nil overview: %+v", fleet[2])
	}

	ips := ns.KnownNodeIPs(localOV)
	foundLocal, foundRemote := false, false
	for _, ip := range ips {
		if ip == "100.64.0.24" {
			foundLocal = true
		}
		if ip == "100.64.0.12" {
			foundRemote = true
		}
	}
	if !foundLocal || !foundRemote {
		t.Fatalf("expected both local and remote IPs in KnownNodeIPs, got %v", ips)
	}
}

func TestAlertsReportAndUIOnlyAck(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{DataDir: dir, DBName: "adora_dev"}
	c := NewCollector(cfg)
	ns := NewNodeStore(dir)
	n := NewNotifier(cfg, c, ns)

	// Lower SoC threshold below demo SoC temp (48.5°C) to trigger a real active alert.
	s := defaultNotificationSettings()
	s.SoCTempThreshold = 45
	if err := n.SaveSettings(s); err != nil {
		t.Fatalf("save settings failed: %v", err)
	}

	rep := n.GetAlertsReport()
	if rep.ActiveCount == 0 || rep.UnackedCount == 0 {
		t.Fatalf("expected active unacked SoC temp alert, got %+v", rep)
	}
	foundSoC := false
	for _, a := range rep.Active {
		if a.Key == "soc_temp" {
			foundSoC = true
			if a.Acknowledged || a.TriggeredAt.IsZero() {
				t.Fatalf("unexpected soc_temp alert state: %+v", a)
			}
		}
	}
	if !foundSoC {
		t.Fatalf("expected soc_temp in active alerts, got %+v", rep.Active)
	}

	if err := n.AcknowledgeAlert("soc_temp", true); err != nil {
		t.Fatalf("ack failed: %v", err)
	}
	if err := n.AcknowledgeAlert("bad key;rm", true); err == nil {
		t.Fatal("expected invalid alert key to fail")
	}

	// Reload Notifier to verify persistence of UI-only ack.
	n2 := NewNotifier(cfg, c, ns)
	rep2 := n2.GetAlertsReport()
	if rep2.ActiveCount != rep.ActiveCount || rep2.UnackedCount != 0 {
		t.Fatalf("expected acked alert to persist with 0 unacked, got %+v", rep2)
	}

	// Raise threshold so alert resolves -> ack should auto-clear.
	s.SoCTempThreshold = 75
	if err := n2.SaveSettings(s); err != nil {
		t.Fatalf("save settings failed: %v", err)
	}
	repResolved := n2.GetAlertsReport()
	if repResolved.ActiveCount != 0 {
		t.Fatalf("expected 0 active alerts after raising threshold, got %+v", repResolved)
	}

	// Re-trigger -> must appear unacknowledged again.
	s.SoCTempThreshold = 45
	if err := n2.SaveSettings(s); err != nil {
		t.Fatalf("save settings failed: %v", err)
	}
	repRefired := n2.GetAlertsReport()
	if repRefired.UnackedCount == 0 {
		t.Fatalf("expected re-fired alert to be unacknowledged, got %+v", repRefired)
	}
}

func TestServiceProbeAllowlist(t *testing.T) {
	dir := t.TempDir()
	c := NewCollector(Config{DataDir: dir})

	if _, err := c.ProbeService("ping", "8.8.8.8", []string{"100.64.0.12"}); err == nil {
		t.Fatal("expected arbitrary ping IP to be rejected (SSRF guard)")
	}
	if _, err := c.ProbeService("tcp", "evil.example:443", nil); err == nil {
		t.Fatal("expected arbitrary tcp host to be rejected (SSRF guard)")
	}
	if _, err := c.ProbeService("systemd", "nginx;rm -rf /", nil); err == nil {
		t.Fatal("expected shell metacharacters in unit to be rejected")
	}
	if _, err := c.ProbeService("systemd", "unlisted.service", nil); err == nil {
		t.Fatal("expected unlisted systemd unit to be rejected")
	}

	resSvc, err := c.ProbeService("systemd", "docker.service", nil)
	if err != nil || !resSvc.OK || resSvc.Target != "docker.service" {
		t.Fatalf("expected docker.service probe ok, got res=%+v err=%v", resSvc, err)
	}
	resVPS, err := c.ProbeService("tcp", "vps", nil)
	if err != nil || !resVPS.OK || resVPS.Target != "vps" {
		t.Fatalf("expected vps tcp probe ok in demo mode, got res=%+v err=%v", resVPS, err)
	}
	resPing, err := c.ProbeService("ping", "100.64.0.12", []string{"100.64.0.12"})
	if err != nil || !resPing.OK {
		t.Fatalf("expected allowlisted node IP ping ok in demo mode, got res=%+v err=%v", resPing, err)
	}
}

func TestGetVPSCheckLightweight(t *testing.T) {
	dir := t.TempDir()
	c := NewCollector(Config{DataDir: dir})
	vc := c.GetVPSCheck()
	if vc.Host == "" || !vc.Reachable || vc.CheckedAt.IsZero() {
		t.Fatalf("expected valid demo VPSCheck from GetVPSCheck(), got %+v", vc)
	}
}

func TestNodeRolePersistenceAndAlertNodeID(t *testing.T) {
	dir := t.TempDir()
	ns := NewNodeStore(dir)

	// Invalid role must be rejected.
	if _, _, err := ns.CreateNodeWithRole("bad-role", "Bad", "router"); err == nil {
		t.Fatal("expected invalid node role to fail")
	}

	// Create STB and VPS remote nodes explicitly.
	recSTB, _, err := ns.CreateNodeWithRole("stb-2", "STB Garage", "stb")
	if err != nil || recSTB.Role != "stb" {
		t.Fatalf("expected stb role, got rec=%+v err=%v", recSTB, err)
	}
	recVPS, _, err := ns.CreateNodeWithRole("vps-sg", "VPS SG", "vps")
	if err != nil || recVPS.Role != "vps" {
		t.Fatalf("expected vps role, got rec=%+v err=%v", recVPS, err)
	}

	// Update role & name on both local and remote nodes.
	if _, err := ns.UpdateNode("local", "My Hub", "vps"); err != nil {
		t.Fatalf("update local node failed: %v", err)
	}
	if _, err := ns.UpdateNode("stb-2", "STB Kitchen", "vps"); err != nil {
		t.Fatalf("update remote node failed: %v", err)
	}

	// Reload store from disk and verify roles persisted.
	ns2 := NewNodeStore(dir)
	list := ns2.ListNodes(SystemOverview{Hostname: "host-a", Arch: "arm64"})
	roleByID := map[string]string{}
	for _, item := range list {
		roleByID[item.ID] = item.Role
	}
	if roleByID["local"] != "vps" || roleByID["stb-2"] != "vps" || roleByID["vps-sg"] != "vps" {
		t.Fatalf("unexpected persisted roles: %+v", roleByID)
	}

	// AlertItem must carry NodeID so frontend can filter alerts per active node.
	cfg := Config{DataDir: dir, DBName: "adora_dev"}
	c := NewCollector(cfg)
	n := NewNotifier(cfg, c, ns2)
	s := defaultNotificationSettings()
	s.SoCTempThreshold = 45
	if err := n.SaveSettings(s); err != nil {
		t.Fatalf("save settings failed: %v", err)
	}
	rep := n.GetAlertsReport()
	found := false
	for _, a := range rep.Active {
		if a.Key == "soc_temp" {
			found = true
			if a.NodeID != "local" {
				t.Fatalf("expected soc_temp NodeID='local', got %q", a.NodeID)
			}
		}
	}
	if !found {
		t.Fatalf("expected soc_temp alert in report: %+v", rep.Active)
	}
}

func TestProcMountsUnifiedParsing(t *testing.T) {
	raw := `/dev/mmcblk2p2 / ext4 rw,noatime 0 0
/dev/sda1 /mnt/storage ext4 ro,relatime 0 0
tmpfs /run tmpfs rw,nosuid 0 0
`
	mounts := parseProcMounts(raw)
	if mounts["/"].FSType != "ext4" || mounts["/"].Mode != "rw" {
		t.Fatalf("unexpected root mount info: %+v", mounts["/"])
	}
	if mounts["/mnt/storage"].FSType != "ext4" || mounts["/mnt/storage"].Mode != "ro" {
		t.Fatalf("unexpected storage mount info: %+v", mounts["/mnt/storage"])
	}
	if !hasMountpoint(mounts, "/mnt/storage/") {
		t.Fatal("expected trailing slash mountpoint to match /mnt/storage")
	}
	if hasMountpoint(mounts, "/mnt/missing") {
		t.Fatal("expected /mnt/missing to be absent")
	}
}

func TestParseCPUModel(t *testing.T) {
	armInfo := `processor	: 0
CPU implementer	: 0x41
CPU part	: 0xd03
processor	: 1
CPU implementer	: 0x41
CPU part	: 0xd03
processor	: 2
CPU implementer	: 0x41
CPU part	: 0xd03
processor	: 3
CPU implementer	: 0x41
CPU part	: 0xd03
`
	if got := parseCPUModel(armInfo, "zte,b860h\x00amlogic,s905x\x00amlogic,meson-gxl\x00", "ZTE B860H"); got != "Amlogic S905X (4x ARM Cortex-A53)" {
		t.Fatalf("expected Amlogic S905X (4x ARM Cortex-A53), got %q", got)
	}
	if got := parseCPUModel(armInfo, "amlogic,meson-gxl\x00", "ZTE B860H"); got != "4x ARM Cortex-A53" {
		t.Fatalf("expected 4x ARM Cortex-A53 when only meson-gxl present, got %q", got)
	}
	if got := parseCPUModel("processor\t: 0\nmodel name\t: AMD EPYC 7763 64-Core Processor\n", "", ""); got != "AMD EPYC 7763 64-Core Processor" {
		t.Fatalf("expected x86 model name, got %q", got)
	}
	if got := parseCPUModel("", "", "ZTE B860H"); got != "ZTE B860H" {
		t.Fatalf("expected fallback to dtModel, got %q", got)
	}
}

func TestReadLastLinesBoundedTail(t *testing.T) {
	dir := t.TempDir()

	// Missing file returns empty slice.
	if got := readLastLines(filepath.Join(dir, "missing.log"), 10); len(got) != 0 {
		t.Fatalf("expected empty slice for missing file, got %v", got)
	}

	// Small file returns exact last N lines.
	smallPath := filepath.Join(dir, "small.log")
	if err := os.WriteFile(smallPath, []byte("l1\nl2\nl3\nl4\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gotSmall := readLastLines(smallPath, 2)
	if len(gotSmall) != 2 || gotSmall[0] != "l3" || gotSmall[1] != "l4" {
		t.Fatalf("unexpected small tail: %v", gotSmall)
	}

	// Large file > maxLogReadBytes seeks from end and drops truncated leading line.
	bigPath := filepath.Join(dir, "big.log")
	var b strings.Builder
	for i := 0; i < 12000; i++ {
		fmt.Fprintf(&b, "line-%05d %s\n", i, strings.Repeat("x", 60))
	}
	if err := os.WriteFile(bigPath, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	gotBig := readLastLines(bigPath, 5)
	if len(gotBig) != 5 {
		t.Fatalf("expected 5 lines from large log, got %d", len(gotBig))
	}
	if !strings.HasPrefix(gotBig[0], "line-11995 ") || !strings.HasPrefix(gotBig[4], "line-11999 ") {
		t.Fatalf("unexpected large log tail: first=%q last=%q", gotBig[0], gotBig[4])
	}

	// When asking for more lines than fit in the bounded tail window, first partial line must be dropped.
	gotMany := readLastLines(bigPath, 20000)
	if len(gotMany) == 0 || !strings.HasPrefix(gotMany[0], "line-") {
		t.Fatalf("expected partial leading line to be dropped, got %q", gotMany[0])
	}
}

func TestUpsertSmartHistorySkipsUnchanged(t *testing.T) {
	base := []SmartHistoryPoint{
		{Date: "28/12", TempC: 36, LoadCycleCount: 100, StartStopCount: 10},
	}
	entry := SmartHistoryPoint{Date: "29/12", TempC: 37, LoadCycleCount: 105, StartStopCount: 10}

	// New date appends and reports changed.
	hist, changed := upsertSmartHistory(base, entry, 3)
	if !changed || len(hist) != 2 {
		t.Fatalf("expected append changed=true len=2, got changed=%v len=%d", changed, len(hist))
	}

	// Same date with identical metrics reports unchanged.
	hist2, changed := upsertSmartHistory(hist, entry, 3)
	if changed || len(hist2) != 2 {
		t.Fatalf("expected unchanged skip, got changed=%v len=%d", changed, len(hist2))
	}

	// Same date with modified temperature updates in place and reports changed.
	hotter := entry
	hotter.TempC = 39
	hist3, changed := upsertSmartHistory(hist2, hotter, 3)
	if !changed || len(hist3) != 2 || hist3[1].TempC != 39 {
		t.Fatalf("expected in-place update to 39C, got changed=%v hist=%+v", changed, hist3)
	}

	// Enforces maxEntries cap.
	hist4, changed := upsertSmartHistory(hist3, SmartHistoryPoint{Date: "30/12", TempC: 35}, 2)
	if !changed || len(hist4) != 2 || hist4[0].Date != "29/12" || hist4[1].Date != "30/12" {
		t.Fatalf("expected cap to 2 entries, got %+v", hist4)
	}
}

func TestCollectorBackupCacheInvalidation(t *testing.T) {
	dir := t.TempDir()
	c := NewCollector(Config{DataDir: dir})
	c.mu.Lock()
	c.backupsCache = BackupReport{DBName: "cached"}
	c.backupsExpiry = time.Now().Add(time.Minute)
	c.mu.Unlock()

	cached, ok := c.getCachedBackups(time.Now())
	if !ok || cached.DBName != "cached" {
		t.Fatalf("expected fresh cached backup report, got ok=%v rep=%+v", ok, cached)
	}

	c.invalidateBackupsCache()
	if _, ok := c.getCachedBackups(time.Now()); ok {
		t.Fatal("expected backup cache to be invalidated")
	}
}

func TestCollectorBufferedHistoryFlush(t *testing.T) {
	dir := t.TempDir()
	c := NewCollector(Config{DataDir: dir})
	c.historyFlushInterval = 15 * time.Minute
	before := len(c.GetHistory("24h"))

	c.recordPoint()
	if got := len(c.GetHistory("24h")); got != before+1 {
		t.Fatalf("expected %d in-memory history points, got %d", before+1, got)
	}
	if _, err := os.Stat(c.historyPath()); !os.IsNotExist(err) {
		t.Fatalf("expected metrics-history.json not to be written immediately, stat err=%v", err)
	}

	c.FlushHistory()
	b, err := os.ReadFile(c.historyPath())
	if err != nil {
		t.Fatalf("expected FlushHistory to persist metrics-history.json: %v", err)
	}
	var pts []HistoryPoint
	if err := json.Unmarshal(b, &pts); err != nil || len(pts) != before+1 {
		t.Fatalf("expected %d persisted points, got len=%d err=%v", before+1, len(pts), err)
	}

	// Second FlushHistory while clean should not touch the file.
	if err := os.Remove(c.historyPath()); err != nil {
		t.Fatal(err)
	}
	c.FlushHistory()
	if _, err := os.Stat(c.historyPath()); !os.IsNotExist(err) {
		t.Fatalf("expected clean FlushHistory to skip disk write, stat err=%v", err)
	}

	// Once flush interval elapses, recordPoint persists automatically.
	c.mu.Lock()
	c.lastHistoryFlush = time.Now().Add(-16 * time.Minute)
	c.mu.Unlock()
	c.recordPoint()
	b2, err := os.ReadFile(c.historyPath())
	if err != nil {
		t.Fatalf("expected recordPoint after flush interval to persist: %v", err)
	}
	pts = nil
	if err := json.Unmarshal(b2, &pts); err != nil || len(pts) != before+2 {
		t.Fatalf("expected %d persisted points after interval flush, got len=%d err=%v", before+2, len(pts), err)
	}
}

func TestNodeStoreBufferedHistoryFlush(t *testing.T) {
	dir := t.TempDir()
	s := NewNodeStore(dir)
	s.historyFlushInterval = 15 * time.Minute

	_, token, err := s.CreateNodeWithRole("vps-flush", "VPS Flush", "vps")
	if err != nil {
		t.Fatal(err)
	}
	ov := SystemOverview{Hostname: "vps-flush", CPUPercent: 22.5, MemTotalB: 1024, MemUsedB: 512}
	if err := s.VerifyAndIngest("vps-flush", token, ov); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.nodeHistoryPath("vps-flush")); !os.IsNotExist(err) {
		t.Fatalf("expected node history not to be written immediately, stat err=%v", err)
	}
	if pts := s.GetHistory("vps-flush", "24h"); len(pts) != 1 {
		t.Fatalf("expected 1 in-memory node history point, got %d", len(pts))
	}

	s.FlushHistories()
	b, err := os.ReadFile(s.nodeHistoryPath("vps-flush"))
	if err != nil {
		t.Fatalf("expected FlushHistories to persist node history: %v", err)
	}
	var pts []HistoryPoint
	if err := json.Unmarshal(b, &pts); err != nil || len(pts) != 1 {
		t.Fatalf("expected 1 persisted node point, got len=%d err=%v", len(pts), err)
	}

	// Clean FlushHistories should skip disk writes.
	if err := os.Remove(s.nodeHistoryPath("vps-flush")); err != nil {
		t.Fatal(err)
	}
	s.FlushHistories()
	if _, err := os.Stat(s.nodeHistoryPath("vps-flush")); !os.IsNotExist(err) {
		t.Fatalf("expected clean FlushHistories to skip disk write, stat err=%v", err)
	}

	// Simulate elapsed time for both 45s append gate and 15m flush gate.
	s.mu.Lock()
	s.histories["vps-flush"][0].TS = time.Now().Add(-60 * time.Second).Unix()
	s.lastHistoryFlush["vps-flush"] = time.Now().Add(-16 * time.Minute)
	s.mu.Unlock()
	if err := s.VerifyAndIngest("vps-flush", token, ov); err != nil {
		t.Fatal(err)
	}
	b2, err := os.ReadFile(s.nodeHistoryPath("vps-flush"))
	if err != nil {
		t.Fatalf("expected VerifyAndIngest after flush interval to persist: %v", err)
	}
	pts = nil
	if err := json.Unmarshal(b2, &pts); err != nil || len(pts) != 2 {
		t.Fatalf("expected 2 persisted node points after interval flush, got len=%d err=%v", len(pts), err)
	}
}
