package main

import (
	"encoding/csv"
	"encoding/json"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func registerOpsRoutes(mux *http.ServeMux, d *serverDeps) {
	mux.HandleFunc("GET /api/alerts", d.guard(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, d.notifier.GetAlertsReport())
	}))

	mux.HandleFunc("POST /api/alerts/ack", d.guard(func(w http.ResponseWriter, r *http.Request) {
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
		if err := d.notifier.AcknowledgeAlert(body.Key, ack); err != nil {
			d.security.RecordAudit(r, "alert_ack", "fail", body.Key+": "+err.Error())
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		state := "acknowledged"
		if !ack {
			state = "unacknowledged"
		}
		d.security.RecordAudit(r, "alert_ack", "ok", body.Key+" ("+state+")")
		writeJSON(w, http.StatusOK, d.notifier.GetAlertsReport())
	}))

	mux.HandleFunc("GET /api/backups", d.guard(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, d.collector.GetBackups())
	}))

	mux.HandleFunc("POST /api/backups/config", d.guard(func(w http.ResponseWriter, r *http.Request) {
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
		if status, err := d.security.VerifyPassword(r, body.Password); err != nil {
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		if err := d.collector.UpdateBackupConfig(body.OnCalendar, body.DailyKeepDays, body.WeeklyKeepDays); err != nil {
			d.security.RecordAudit(r, "backup_config", "fail", err.Error())
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		d.security.RecordAudit(r, "backup_config", "ok", body.OnCalendar+" (daily="+strconv.Itoa(body.DailyKeepDays)+", weekly="+strconv.Itoa(body.WeeklyKeepDays)+")")
		writeJSON(w, http.StatusOK, map[string]string{"status": "saved"})
	}))

	mux.HandleFunc("POST /api/backups/verify", d.guard(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		var body struct {
			Tier string `json:"tier"`
			File string `json:"file"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid payload"})
			return
		}
		ok, msg := d.collector.VerifyBackup(body.Tier, body.File)
		if ok {
			d.security.RecordAudit(r, "backup_verify", "ok", body.Tier+"/"+filepath.Base(body.File))
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": msg})
			return
		}
		d.security.RecordAudit(r, "backup_verify", "fail", body.Tier+"/"+filepath.Base(body.File))
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "message": msg})
	}))

	mux.HandleFunc("DELETE /api/backups/file", d.guard(func(w http.ResponseWriter, r *http.Request) {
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
		if status, err := d.security.VerifyPassword(r, body.Password); err != nil {
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		if err := d.collector.DeleteBackup(body.Tier, body.File); err != nil {
			d.security.RecordAudit(r, "backup_delete", "fail", body.Tier+"/"+filepath.Base(body.File)+": "+err.Error())
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		d.security.RecordAudit(r, "backup_delete", "ok", body.Tier+"/"+filepath.Base(body.File))
		writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
	}))

	mux.HandleFunc("GET /api/backups/download", d.guard(func(w http.ResponseWriter, r *http.Request) {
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
		full := filepath.Join(d.cfg.BackupRoot, tier, name)
		realTarget, err := isRegularContainedFile(d.cfg.BackupRoot, full)
		if err != nil {
			if os.IsNotExist(err) {
				http.Error(w, "file not found", http.StatusNotFound)
				return
			}
			http.Error(w, "forbidden path", http.StatusForbidden)
			return
		}
		d.security.RecordAudit(r, "backup_download", "ok", tier+"/"+name)
		cd := mime.FormatMediaType("attachment", map[string]string{"filename": name})
		if cd == "" {
			cd = "attachment"
		}
		w.Header().Set("Content-Disposition", cd)
		w.Header().Set("Content-Type", "application/zstd")
		http.ServeFile(w, r, realTarget)
	}))

	mux.HandleFunc("GET /api/backups/logs/export", d.guard(func(w http.ResponseWriter, r *http.Request) {
		lines := d.collector.GetBackupLogLines(1000)
		if r.URL.Query().Get("format") == "json" {
			w.Header().Set("Content-Disposition", `attachment; filename="lantern-backup-logs.json"`)
			writeJSON(w, http.StatusOK, map[string]any{"lines": lines})
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="lantern-backup-logs.txt"`)
		_, _ = w.Write([]byte(strings.Join(lines, "\n") + "\n"))
	}))

	mux.HandleFunc("POST /api/backups/run", d.guard(func(w http.ResponseWriter, r *http.Request) {
		if err := d.collector.TriggerBackup(); err != nil {
			d.security.RecordAudit(r, "backup_run", "fail", err.Error())
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		d.security.RecordAudit(r, "backup_run", "ok", "Manual backup triggered")
		writeJSON(w, http.StatusAccepted, map[string]string{"status": "started"})
	}))

	mux.HandleFunc("GET /api/notifications", d.guard(func(w http.ResponseWriter, r *http.Request) {
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		if page > 0 || limit > 0 {
			writeJSON(w, http.StatusOK, d.collector.GetTelegramLogsPage(page, limit))
			return
		}
		writeJSON(w, http.StatusOK, d.collector.GetTelegramLogs())
	}))

	mux.HandleFunc("GET /api/notifications/export", d.guard(func(w http.ResponseWriter, r *http.Request) {
		entries := d.collector.GetTelegramLogs()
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

	mux.HandleFunc("GET /api/notifications/settings", d.guard(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, d.notifier.GetSettings())
	}))

	mux.HandleFunc("POST /api/notifications/settings", d.guard(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 8192)
		var body NotificationSettings
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid payload"})
			return
		}
		if err := d.notifier.SaveSettings(body); err != nil {
			d.security.RecordAudit(r, "notif_settings", "fail", err.Error())
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		d.security.RecordAudit(r, "notif_settings", "ok", "Updated Telegram notification settings")
		writeJSON(w, http.StatusOK, d.notifier.GetSettings())
	}))

	mux.HandleFunc("GET /api/notifications/telegram", d.guard(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, d.notifier.GetTelegramConfig())
	}))

	mux.HandleFunc("POST /api/notifications/telegram", d.guard(func(w http.ResponseWriter, r *http.Request) {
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
		if status, err := d.security.VerifyPassword(r, body.Password); err != nil {
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		if err := d.notifier.SaveTelegramConfig(body.BotToken, body.ChatID); err != nil {
			d.security.RecordAudit(r, "telegram_config", "fail", err.Error())
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		d.security.RecordAudit(r, "telegram_config", "ok", "Updated Telegram credentials via UI")
		writeJSON(w, http.StatusOK, d.notifier.GetTelegramConfig())
	}))

	mux.HandleFunc("POST /api/notifications/test", d.guard(func(w http.ResponseWriter, r *http.Request) {
		if err := d.notifier.Send("test", "lantern test notification: Telegram delivery is working."); err != nil {
			d.security.RecordAudit(r, "notif_test", "fail", err.Error())
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		d.security.RecordAudit(r, "notif_test", "ok", "Sent Telegram test notification")
		writeJSON(w, http.StatusOK, map[string]string{"status": "sent"})
	}))

	mux.HandleFunc("POST /api/notifications/digest", d.guard(func(w http.ResponseWriter, r *http.Request) {
		if err := d.notifier.SendDailyDigest(); err != nil {
			d.security.RecordAudit(r, "notif_digest", "fail", err.Error())
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		d.security.RecordAudit(r, "notif_digest", "ok", "Sent Telegram daily digest")
		writeJSON(w, http.StatusOK, map[string]string{"status": "sent"})
	}))
}
