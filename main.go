package main

import (
	"context"
	"embed"
	"encoding/csv"
	"encoding/json"
	"flag"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

//go:embed all:web/dist
var embeddedWeb embed.FS

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}

func envCSV(key string) []string {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	var out []string
	for _, p := range parts {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func main() {
	mode := flag.String("mode", envOr("LANTERN_MODE", "hub"), "run mode: hub or agent")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if strings.EqualFold(*mode, "agent") {
		runAgent(ctx)
		return
	}

	dataDir := envOr("PANEL_DATA_DIR", "/mnt/storage/apps/b860h-panel")
	cfg := Config{
		ListenAddr:  envOr("PANEL_ADDR", ":8095"),
		DataDir:     dataDir,
		MountPoint:  envOr("PANEL_MOUNT_POINT", "/mnt/storage"),
		BackupRoot:  envOr("PANEL_BACKUP_ROOT", "/mnt/storage/backups/adora"),
		BackupLog:   envOr("PANEL_BACKUP_LOG", "/mnt/storage/backups/logs/pg-backup.log"),
		TelegramLog: envOr("PANEL_TELEGRAM_LOG", "/mnt/storage/backups/logs/telegram.log"),
		EnvFile:     envOr("PANEL_BACKUP_ENV", "/etc/backup-vps.env"),
		TimerPath:   envOr("PANEL_TIMER_PATH", "/etc/systemd/system/backup-vps-pg.timer"),
		SmartDevice: envOr("PANEL_SMART_DEVICE", "/dev/sda"),
		TimerUnit:   envOr("PANEL_TIMER_UNIT", "backup-vps-pg.timer"),
		ServiceUnit: envOr("PANEL_SERVICE_UNIT", "backup-vps-pg.service"),
		DBName:      envOr("PANEL_DB_NAME", "adora_dev"),
		DailyKeep:   envInt("PANEL_DAILY_KEEP", 30),
		WeeklyKeep:  envInt("PANEL_WEEKLY_KEEP", 84),
		PanelToken:  envOr("PANEL_TOKEN", ""),
		Services:    envCSV("PANEL_SERVICES"),
	}

	panelPassword := envOr("PANEL_PASSWORD", cfg.PanelToken)
	cookieSecure := envOr("PANEL_COOKIE_SECURE", "0") == "1"
	security := NewSecurityManager(panelPassword, filepath.Join(dataDir, "audit.json"), cookieSecure)
	security.SetTrustedProxies(envCSV("PANEL_TRUSTED_PROXIES"))
	collector := NewCollector(cfg)
	nodeStore := NewNodeStore(dataDir)
	notifier := NewNotifier(cfg, collector, nodeStore)

	go collector.Start(ctx)
	go notifier.Start(ctx)

	mux := http.NewServeMux()

	guard := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet && r.Method != http.MethodHead && !security.isSameOrigin(r) {
				security.RecordAudit(r, "csrf_blocked", "warn", r.Method+" "+r.URL.Path)
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "origin not allowed"})
				return
			}
			if !security.IsAuthenticated(r) {
				writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
				return
			}
			next(w, r)
		}
	}

	// Auth endpoints (always accessible)
	mux.HandleFunc("GET /api/auth/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"auth_enabled":  security.Enabled(),
			"authenticated": security.IsAuthenticated(r),
		})
	})

	mux.HandleFunc("POST /api/auth/login", func(w http.ResponseWriter, r *http.Request) {
		if !security.isSameOrigin(r) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "origin not allowed"})
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		var body struct {
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid payload"})
			return
		}
		status, err := security.Login(w, r, body.Password)
		if err != nil {
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	mux.HandleFunc("POST /api/auth/logout", func(w http.ResponseWriter, r *http.Request) {
		if !security.isSameOrigin(r) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "origin not allowed"})
			return
		}
		security.Logout(w, r)
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	mux.HandleFunc("GET /api/auth/settings", guard(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]bool{
			"auth_enabled": security.Enabled(),
			"has_password": security.HasPassword(),
		})
	}))

	mux.HandleFunc("POST /api/auth/password", guard(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		var body struct {
			CurrentPassword string `json:"current_password"`
			NewPassword     string `json:"new_password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid payload"})
			return
		}
		status, err := security.ChangePassword(w, r, body.CurrentPassword, body.NewPassword)
		if err != nil {
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"status":       "ok",
			"auth_enabled": security.Enabled(),
			"has_password": security.HasPassword(),
		})
	}))

	mux.HandleFunc("POST /api/auth/toggle", guard(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		var body struct {
			Enabled         bool   `json:"enabled"`
			CurrentPassword string `json:"current_password"`
			NewPassword     string `json:"new_password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid payload"})
			return
		}
		status, err := security.SetAuthEnabled(w, r, body.Enabled, body.CurrentPassword, body.NewPassword)
		if err != nil {
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"status":       "ok",
			"auth_enabled": security.Enabled(),
			"has_password": security.HasPassword(),
		})
	}))

	// Agent ingest endpoint (per-node Bearer token, rate-limited per IP)
	mux.HandleFunc("POST /api/agents/report", func(w http.ResponseWriter, r *http.Request) {
		if !security.AllowAgentReport(security.ClientIP(r)) {
			writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "rate limit exceeded"})
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 131072)
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		var payload AgentReportPayload
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid payload"})
			return
		}
		if payload.AgentVersion != "" && payload.Overview.AgentVersion == "" {
			payload.Overview.AgentVersion = payload.AgentVersion
		}
		if err := nodeStore.VerifyAndIngest(payload.NodeID, token, payload.Overview); err != nil {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]string{"status": "ok"})
	})

	// Multi-server node management endpoints
	mux.HandleFunc("GET /api/nodes", guard(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, nodeStore.ListNodes(collector.GetOverview()))
	}))

	mux.HandleFunc("GET /api/fleet", guard(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"nodes": nodeStore.ListFleet(collector.GetOverview()),
		})
	}))

	mux.HandleFunc("GET /api/alerts", guard(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, notifier.GetAlertsReport())
	}))

	mux.HandleFunc("POST /api/alerts/ack", guard(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		var body struct {
			Key          string `json:"key"`
			Acknowledged *bool  `json:"acknowledged"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid payload"})
			return
		}
		ack := true
		if body.Acknowledged != nil {
			ack = *body.Acknowledged
		}
		if err := notifier.AcknowledgeAlert(body.Key, ack); err != nil {
			security.RecordAudit(r, "alert_ack", "fail", body.Key+": "+err.Error())
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		state := "acknowledged"
		if !ack {
			state = "unacknowledged"
		}
		security.RecordAudit(r, "alert_ack", "ok", body.Key+" ("+state+")")
		writeJSON(w, http.StatusOK, notifier.GetAlertsReport())
	}))

	mux.HandleFunc("POST /api/services/probe", guard(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		var body struct {
			Kind   string `json:"kind"`
			Target string `json:"target"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid payload"})
			return
		}
		allowedIPs := nodeStore.KnownNodeIPs(collector.GetOverview())
		res, err := collector.ProbeService(body.Kind, body.Target, allowedIPs)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, res)
	}))

	mux.HandleFunc("POST /api/nodes", guard(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		var body struct {
			ID   string `json:"id"`
			Name string `json:"name"`
			Role string `json:"role"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid payload"})
			return
		}
		rec, token, err := nodeStore.CreateNodeWithRole(body.ID, body.Name, body.Role)
		if err != nil {
			security.RecordAudit(r, "node_create", "fail", err.Error())
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		security.RecordAudit(r, "node_create", "ok", "Created remote node "+rec.ID+" ("+rec.Role+")")
		writeJSON(w, http.StatusCreated, map[string]any{
			"id":    rec.ID,
			"name":  rec.Name,
			"role":  rec.Role,
			"token": token,
		})
	}))

	mux.HandleFunc("PATCH /api/nodes/{id}", guard(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		var body struct {
			Name string `json:"name"`
			Role string `json:"role"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid payload"})
			return
		}
		rec, err := nodeStore.UpdateNode(r.PathValue("id"), body.Name, body.Role)
		if err != nil {
			security.RecordAudit(r, "node_rename", "fail", err.Error())
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		security.RecordAudit(r, "node_rename", "ok", rec.ID+" -> "+rec.Name)
		writeJSON(w, http.StatusOK, map[string]string{"id": rec.ID, "name": rec.Name, "role": rec.Role})
	}))

	mux.HandleFunc("POST /api/nodes/{id}/rotate", guard(func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		rec, token, err := nodeStore.RotateToken(id)
		if err != nil {
			security.RecordAudit(r, "node_token_rotate", "fail", id+": "+err.Error())
			writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		security.RecordAudit(r, "node_token_rotate", "ok", "Rotated token for "+rec.ID)
		writeJSON(w, http.StatusOK, map[string]any{
			"id":    rec.ID,
			"name":  rec.Name,
			"token": token,
		})
	}))

	mux.HandleFunc("DELETE /api/nodes/{id}", guard(func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if err := nodeStore.DeleteNode(id); err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		security.RecordAudit(r, "node_delete", "ok", "Removed remote node "+id)
		writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
	}))

	// Protected API endpoints
	mux.HandleFunc("GET /api/overview", guard(func(w http.ResponseWriter, r *http.Request) {
		nodeID := strings.TrimSpace(r.URL.Query().Get("node"))
		if nodeID != "" && nodeID != "local" {
			ov, ok := nodeStore.GetOverview(nodeID)
			if !ok {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "waiting for first agent report"})
				return
			}
			writeJSON(w, http.StatusOK, ov)
			return
		}
		writeJSON(w, http.StatusOK, collector.GetOverview())
	}))

	mux.HandleFunc("GET /api/processes", guard(func(w http.ResponseWriter, r *http.Request) {
		nodeID := strings.TrimSpace(r.URL.Query().Get("node"))
		sortBy := strings.TrimSpace(r.URL.Query().Get("sort"))
		var procs []ProcessInfo
		if nodeID != "" && nodeID != "local" {
			ov, ok := nodeStore.GetOverview(nodeID)
			if !ok {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "waiting for first agent report"})
				return
			}
			procs = ov.TopProcesses
		} else {
			procs = collector.readTopProcessesCached()
		}
		writeJSON(w, http.StatusOK, sortProcesses(procs, sortBy))
	}))

	mux.HandleFunc("GET /api/history", guard(func(w http.ResponseWriter, r *http.Request) {
		rng := r.URL.Query().Get("range")
		if rng == "" {
			rng = "24h"
		}
		nodeID := strings.TrimSpace(r.URL.Query().Get("node"))
		if nodeID != "" && nodeID != "local" {
			writeJSON(w, http.StatusOK, nodeStore.GetHistory(nodeID, rng))
			return
		}
		writeJSON(w, http.StatusOK, collector.GetHistory(rng))
	}))

	// Configurable systemd services endpoints
	mux.HandleFunc("GET /api/services/config", guard(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"units": collector.GetServiceUnits()})
	}))

	mux.HandleFunc("POST /api/services/config", guard(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 8192)
		var body struct {
			Units []string `json:"units"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid payload"})
			return
		}
		saved, err := collector.SaveServiceUnits(body.Units)
		if err != nil {
			security.RecordAudit(r, "services_config", "fail", err.Error())
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		security.RecordAudit(r, "services_config", "ok", "Updated monitored units ("+strconv.Itoa(len(saved))+")")
		writeJSON(w, http.StatusOK, map[string]any{"units": saved})
	}))

	mux.HandleFunc("GET /api/services/logs", guard(func(w http.ResponseWriter, r *http.Request) {
		unit := r.URL.Query().Get("unit")
		tail, _ := strconv.Atoi(r.URL.Query().Get("tail"))
		lines, err := collector.GetServiceLogs(unit, tail)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"unit": unit, "lines": lines})
	}))

	mux.HandleFunc("POST /api/services/restart", guard(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		var body struct {
			Unit     string `json:"unit"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid payload"})
			return
		}
		if status, err := security.VerifyPassword(r, body.Password); err != nil {
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		if err := collector.RestartService(body.Unit); err != nil {
			security.RecordAudit(r, "service_restart", "fail", body.Unit+": "+err.Error())
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		security.RecordAudit(r, "service_restart", "ok", body.Unit)
		writeJSON(w, http.StatusOK, map[string]string{"status": "restarted"})
	}))

	mux.HandleFunc("GET /api/smart", guard(func(w http.ResponseWriter, r *http.Request) {
		force := r.URL.Query().Get("refresh") == "1"
		writeJSON(w, http.StatusOK, collector.GetSmart(force))
	}))

	mux.HandleFunc("POST /api/smart/test", guard(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		var body struct {
			Type     string `json:"type"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid payload"})
			return
		}
		if status, err := security.VerifyPassword(r, body.Password); err != nil {
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		if err := collector.StartSmartTest(body.Type); err != nil {
			security.RecordAudit(r, "smart_test_start", "fail", body.Type+": "+err.Error())
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		security.RecordAudit(r, "smart_test_start", "ok", "SMART "+body.Type+" self-test started")
		writeJSON(w, http.StatusAccepted, map[string]string{"status": "started", "type": body.Type})
	}))

	mux.HandleFunc("POST /api/smart/abort", guard(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		var body struct {
			Password string `json:"password"`
		}
		if r.Body != nil {
			_ = json.NewDecoder(r.Body).Decode(&body)
		}
		if status, err := security.VerifyPassword(r, body.Password); err != nil {
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		if err := collector.AbortSmartTest(); err != nil {
			security.RecordAudit(r, "smart_test_abort", "fail", err.Error())
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		security.RecordAudit(r, "smart_test_abort", "ok", "SMART self-test aborted")
		writeJSON(w, http.StatusOK, map[string]string{"status": "aborted"})
	}))

	mux.HandleFunc("GET /api/backups", guard(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, collector.GetBackups())
	}))

	mux.HandleFunc("POST /api/backups/config", guard(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 8192)
		var body struct {
			OnCalendar     string `json:"on_calendar"`
			DailyKeepDays  int    `json:"daily_keep_days"`
			WeeklyKeepDays int    `json:"weekly_keep_days"`
			Password       string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid payload"})
			return
		}
		if status, err := security.VerifyPassword(r, body.Password); err != nil {
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		if err := collector.UpdateBackupConfig(body.OnCalendar, body.DailyKeepDays, body.WeeklyKeepDays); err != nil {
			security.RecordAudit(r, "backup_config", "fail", err.Error())
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		security.RecordAudit(r, "backup_config", "ok", body.OnCalendar+" (daily="+strconv.Itoa(body.DailyKeepDays)+", weekly="+strconv.Itoa(body.WeeklyKeepDays)+")")
		writeJSON(w, http.StatusOK, map[string]string{"status": "saved"})
	}))

	mux.HandleFunc("POST /api/backups/verify", guard(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		var body struct {
			Tier string `json:"tier"`
			File string `json:"file"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid payload"})
			return
		}
		ok, msg := collector.VerifyBackup(body.Tier, body.File)
		if ok {
			security.RecordAudit(r, "backup_verify", "ok", body.Tier+"/"+filepath.Base(body.File))
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": msg})
			return
		}
		security.RecordAudit(r, "backup_verify", "fail", body.Tier+"/"+filepath.Base(body.File))
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "message": msg})
	}))

	mux.HandleFunc("DELETE /api/backups/file", guard(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		var body struct {
			Tier     string `json:"tier"`
			File     string `json:"file"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid payload"})
			return
		}
		if status, err := security.VerifyPassword(r, body.Password); err != nil {
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		if err := collector.DeleteBackup(body.Tier, body.File); err != nil {
			security.RecordAudit(r, "backup_delete", "fail", body.Tier+"/"+filepath.Base(body.File)+": "+err.Error())
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		security.RecordAudit(r, "backup_delete", "ok", body.Tier+"/"+filepath.Base(body.File))
		writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
	}))

	mux.HandleFunc("GET /api/backups/download", guard(func(w http.ResponseWriter, r *http.Request) {
		tier := r.URL.Query().Get("tier")
		if tier != "daily" && tier != "weekly" {
			http.Error(w, "invalid tier", http.StatusBadRequest)
			return
		}
		name := filepath.Base(r.URL.Query().Get("file"))
		if !strings.HasSuffix(name, ".sql.zst") || strings.Contains(name, "..") {
			http.Error(w, "invalid filename", http.StatusBadRequest)
			return
		}
		full := filepath.Join(cfg.BackupRoot, tier, name)
		realTarget, err := isRegularContainedFile(cfg.BackupRoot, full)
		if err != nil {
			if os.IsNotExist(err) {
				http.Error(w, "file not found", http.StatusNotFound)
				return
			}
			http.Error(w, "forbidden path", http.StatusForbidden)
			return
		}
		security.RecordAudit(r, "backup_download", "ok", tier+"/"+name)
		cd := mime.FormatMediaType("attachment", map[string]string{"filename": name})
		if cd == "" {
			cd = "attachment"
		}
		w.Header().Set("Content-Disposition", cd)
		w.Header().Set("Content-Type", "application/zstd")
		http.ServeFile(w, r, realTarget)
	}))

	mux.HandleFunc("GET /api/backups/logs/export", guard(func(w http.ResponseWriter, r *http.Request) {
		lines := collector.GetBackupLogLines(1000)
		if r.URL.Query().Get("format") == "json" {
			w.Header().Set("Content-Disposition", `attachment; filename="lantern-backup-logs.json"`)
			writeJSON(w, http.StatusOK, map[string]any{"lines": lines})
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="lantern-backup-logs.txt"`)
		_, _ = w.Write([]byte(strings.Join(lines, "\n") + "\n"))
	}))

	mux.HandleFunc("POST /api/backups/run", guard(func(w http.ResponseWriter, r *http.Request) {
		if err := collector.TriggerBackup(); err != nil {
			security.RecordAudit(r, "backup_run", "fail", err.Error())
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		security.RecordAudit(r, "backup_run", "ok", "Manual backup triggered")
		writeJSON(w, http.StatusAccepted, map[string]string{"status": "started"})
	}))

	mux.HandleFunc("GET /api/notifications", guard(func(w http.ResponseWriter, r *http.Request) {
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		if page > 0 || limit > 0 {
			writeJSON(w, http.StatusOK, collector.GetTelegramLogsPage(page, limit))
			return
		}
		writeJSON(w, http.StatusOK, collector.GetTelegramLogs())
	}))

	mux.HandleFunc("GET /api/notifications/export", guard(func(w http.ResponseWriter, r *http.Request) {
		entries := collector.GetTelegramLogs()
		if r.URL.Query().Get("format") == "csv" {
			w.Header().Set("Content-Type", "text/csv; charset=utf-8")
			w.Header().Set("Content-Disposition", `attachment; filename="lantern-notifications.csv"`)
			cw := csv.NewWriter(w)
			_ = cw.Write([]string{"time", "type", "status", "message"})
			for _, e := range entries {
				_ = cw.Write([]string{csvSafe(e.Time), csvSafe(e.Type), csvSafe(e.Status), csvSafe(e.Message)})
			}
			cw.Flush()
			return
		}
		w.Header().Set("Content-Disposition", `attachment; filename="lantern-notifications.json"`)
		writeJSON(w, http.StatusOK, entries)
	}))

	mux.HandleFunc("GET /api/notifications/settings", guard(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, notifier.GetSettings())
	}))

	mux.HandleFunc("POST /api/notifications/settings", guard(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 8192)
		var body NotificationSettings
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid payload"})
			return
		}
		if err := notifier.SaveSettings(body); err != nil {
			security.RecordAudit(r, "notif_settings", "fail", err.Error())
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		security.RecordAudit(r, "notif_settings", "ok", "Updated Telegram notification settings")
		writeJSON(w, http.StatusOK, notifier.GetSettings())
	}))

	mux.HandleFunc("GET /api/notifications/telegram", guard(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, notifier.GetTelegramConfig())
	}))

	mux.HandleFunc("POST /api/notifications/telegram", guard(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		var body struct {
			BotToken string `json:"bot_token"`
			ChatID   string `json:"chat_id"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid payload"})
			return
		}
		if status, err := security.VerifyPassword(r, body.Password); err != nil {
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		if err := notifier.SaveTelegramConfig(body.BotToken, body.ChatID); err != nil {
			security.RecordAudit(r, "telegram_config", "fail", err.Error())
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		security.RecordAudit(r, "telegram_config", "ok", "Updated Telegram credentials via UI")
		writeJSON(w, http.StatusOK, notifier.GetTelegramConfig())
	}))

	mux.HandleFunc("POST /api/notifications/test", guard(func(w http.ResponseWriter, r *http.Request) {
		if err := notifier.Send("test", "lantern test notification: Telegram delivery is working."); err != nil {
			security.RecordAudit(r, "notif_test", "fail", err.Error())
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		security.RecordAudit(r, "notif_test", "ok", "Sent Telegram test notification")
		writeJSON(w, http.StatusOK, map[string]string{"status": "sent"})
	}))

	mux.HandleFunc("POST /api/notifications/digest", guard(func(w http.ResponseWriter, r *http.Request) {
		if err := notifier.SendDailyDigest(); err != nil {
			security.RecordAudit(r, "notif_digest", "fail", err.Error())
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		security.RecordAudit(r, "notif_digest", "ok", "Sent Telegram daily digest")
		writeJSON(w, http.StatusOK, map[string]string{"status": "sent"})
	}))

	mux.HandleFunc("GET /api/audit", guard(func(w http.ResponseWriter, r *http.Request) {
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		if page > 0 || limit > 0 {
			writeJSON(w, http.StatusOK, security.GetAuditPage(page, limit))
			return
		}
		writeJSON(w, http.StatusOK, security.GetAudit())
	}))

	mux.HandleFunc("GET /api/audit/export", guard(func(w http.ResponseWriter, r *http.Request) {
		entries := security.GetAudit()
		if r.URL.Query().Get("format") == "csv" {
			w.Header().Set("Content-Type", "text/csv; charset=utf-8")
			w.Header().Set("Content-Disposition", `attachment; filename="lantern-audit.csv"`)
			cw := csv.NewWriter(w)
			_ = cw.Write([]string{"time", "action", "status", "ip", "details"})
			for _, e := range entries {
				_ = cw.Write([]string{csvSafe(e.Time), csvSafe(e.Action), csvSafe(e.Status), csvSafe(e.IP), csvSafe(e.Details)})
			}
			cw.Flush()
			return
		}
		w.Header().Set("Content-Disposition", `attachment; filename="lantern-audit.json"`)
		writeJSON(w, http.StatusOK, entries)
	}))

	mux.HandleFunc("GET /api/docker/logs", guard(func(w http.ResponseWriter, r *http.Request) {
		name := r.URL.Query().Get("container")
		tail, _ := strconv.Atoi(r.URL.Query().Get("tail"))
		lines, err := collector.GetDockerLogs(name, tail)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"container": name, "lines": lines})
	}))

	mux.HandleFunc("POST /api/docker/action", guard(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		var body struct {
			Container string `json:"container"`
			Action    string `json:"action"`
			Password  string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid payload"})
			return
		}
		if body.Action == "stop" || body.Action == "restart" {
			if status, err := security.VerifyPassword(r, body.Password); err != nil {
				writeJSON(w, status, map[string]string{"error": err.Error()})
				return
			}
		}
		if err := collector.DockerAction(body.Container, body.Action); err != nil {
			security.RecordAudit(r, "docker_"+body.Action, "fail", body.Container+": "+err.Error())
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		security.RecordAudit(r, "docker_"+body.Action, "ok", body.Container)
		writeJSON(w, http.StatusOK, map[string]string{"status": body.Action})
	}))

	mux.HandleFunc("GET /api/links", guard(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, collector.GetQuickLinks())
	}))

	mux.HandleFunc("POST /api/links", guard(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 16384)
		var links []QuickLink
		if err := json.NewDecoder(r.Body).Decode(&links); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid payload"})
			return
		}
		for _, l := range links {
			if !isSafeHTTPURL(l.URL) {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "URL must start with http:// or https://"})
				return
			}
		}
		_ = collector.SaveQuickLinks(links)
		security.RecordAudit(r, "links_update", "ok", strconv.Itoa(len(links))+" links")
		writeJSON(w, http.StatusOK, links)
	}))

	distFS, err := fs.Sub(embeddedWeb, "web/dist")
	if err != nil {
		log.Fatalf("embedded web/dist error: %v", err)
	}
	fileServer := http.FileServer(http.FS(distFS))

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			http.NotFound(w, r)
			return
		}
		path := strings.TrimPrefix(r.URL.Path, "/")
		if path != "" {
			if _, err := fs.Stat(distFS, path); err == nil {
				if strings.HasPrefix(path, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				fileServer.ServeHTTP(w, r)
				return
			}
		}
		r.URL.Path = "/"
		fileServer.ServeHTTP(w, r)
	})

	srv := &http.Server{
		Addr:         cfg.ListenAddr,
		Handler:      withSecurityHeaders(mux),
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 60 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		log.Printf("lantern %s listening on %s (auth: %v, data: %s)", AppVersion, cfg.ListenAddr, security.Enabled(), cfg.DataDir)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
