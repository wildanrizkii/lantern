package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
)

var (
	telegramBotTokenRe = regexp.MustCompile(`^\d+:[A-Za-z0-9_-]{20,}$`)
	telegramChatIDRe   = regexp.MustCompile(`^(-?\d+|@[A-Za-z0-9_]{5,})$`)
)

type NotificationSettings struct {
	BackupSuccess       bool `json:"backup_success"`
	BackupFailure       bool `json:"backup_failure"`
	SoCTempAlert        bool `json:"soc_temp_alert"`
	SoCTempThreshold    int  `json:"soc_temp_threshold"`
	HDDTempAlert        bool `json:"hdd_temp_alert"`
	HDDTempThreshold    int  `json:"hdd_temp_threshold"`
	EMMCDiskAlert       bool `json:"emmc_disk_alert"`
	EMMCThreshold       int  `json:"emmc_threshold"`
	HDDUnmountedAlert   bool `json:"hdd_unmounted_alert"`
	USBResetAlert       bool `json:"usb_reset_alert"`
	SmartErrorAlert     bool `json:"smart_error_alert"`
	VPSUnreachableAlert bool `json:"vps_unreachable_alert"`
	NodeOfflineAlert    bool `json:"node_offline_alert"`
	RemoteCPUAlert      bool `json:"remote_cpu_alert"`
	RemoteCPUThreshold  int  `json:"remote_cpu_threshold"`
	RemoteMemAlert      bool `json:"remote_mem_alert"`
	RemoteMemThreshold  int  `json:"remote_mem_threshold"`
	RemoteDiskAlert     bool `json:"remote_disk_alert"`
	RemoteDiskThreshold int  `json:"remote_disk_threshold"`
	RecoveryAlerts      bool `json:"recovery_alerts"`
	DailyDigestEnabled  bool `json:"daily_digest_enabled"`
	DailyDigestHour     int  `json:"daily_digest_hour"`
}

type TelegramConfigFile struct {
	BotToken string `json:"bot_token"`
	ChatID   string `json:"chat_id"`
}

type TelegramConfigStatus struct {
	Configured   bool   `json:"configured"`
	TokenMasked  string `json:"token_masked"`
	ChatIDMasked string `json:"chat_id_masked"`
	Source       string `json:"source"` // ui, env, none
}

func defaultNotificationSettings() NotificationSettings {
	return NotificationSettings{
		BackupSuccess:       true,
		BackupFailure:       true,
		SoCTempAlert:        true,
		SoCTempThreshold:    70,
		HDDTempAlert:        true,
		HDDTempThreshold:    45,
		EMMCDiskAlert:       true,
		EMMCThreshold:       85,
		HDDUnmountedAlert:   true,
		USBResetAlert:       true,
		SmartErrorAlert:     true,
		VPSUnreachableAlert: true,
		NodeOfflineAlert:    true,
		RemoteCPUAlert:      true,
		RemoteCPUThreshold:  90,
		RemoteMemAlert:      true,
		RemoteMemThreshold:  90,
		RemoteDiskAlert:     true,
		RemoteDiskThreshold: 85,
		RecoveryAlerts:      true,
		DailyDigestEnabled:  false,
		DailyDigestHour:     8,
	}
}

type Notifier struct {
	cfg            Config
	collector      *Collector
	nodeStore      *NodeStore
	settingsPath   string
	telegramPath   string
	digestState    string
	mu             sync.Mutex
	settings       NotificationSettings
	lastAlertTime  map[string]time.Time
	activeAlerts   map[string]bool
	lastDigestDate string
	lastUSBResets  int
}

func NewNotifier(cfg Config, collector *Collector, nodeStore *NodeStore) *Notifier {
	n := &Notifier{
		cfg:           cfg,
		collector:     collector,
		nodeStore:     nodeStore,
		settingsPath:  filepath.Join(cfg.DataDir, "notifications.json"),
		telegramPath:  filepath.Join(cfg.DataDir, "telegram.json"),
		digestState:   filepath.Join(cfg.DataDir, "digest-state.json"),
		settings:      defaultNotificationSettings(),
		lastAlertTime: make(map[string]time.Time),
		activeAlerts:  make(map[string]bool),
	}
	n.load()
	return n
}

func (n *Notifier) load() {
	if b, err := os.ReadFile(n.settingsPath); err == nil {
		s := defaultNotificationSettings()
		if err := json.Unmarshal(b, &s); err == nil {
			n.settings = s
		}
	}
	if b, err := os.ReadFile(n.digestState); err == nil {
		var st struct {
			LastDate string `json:"last_date"`
		}
		if json.Unmarshal(b, &st) == nil {
			n.lastDigestDate = st.LastDate
		}
	}
}

func (n *Notifier) GetSettings() NotificationSettings {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.settings
}

func (n *Notifier) SaveSettings(s NotificationSettings) error {
	if s.SoCTempThreshold < 40 || s.SoCTempThreshold > 95 {
		return fmt.Errorf("SoC temperature threshold must be between 40 and 95°C")
	}
	if s.HDDTempThreshold < 30 || s.HDDTempThreshold > 65 {
		return fmt.Errorf("HDD temperature threshold must be between 30 and 65°C")
	}
	if s.EMMCThreshold < 50 || s.EMMCThreshold > 98 {
		return fmt.Errorf("eMMC usage threshold must be between 50 and 98%%")
	}
	if s.RemoteCPUThreshold < 50 || s.RemoteCPUThreshold > 99 {
		return fmt.Errorf("remote CPU threshold must be between 50 and 99%%")
	}
	if s.RemoteMemThreshold < 50 || s.RemoteMemThreshold > 99 {
		return fmt.Errorf("remote memory threshold must be between 50 and 99%%")
	}
	if s.RemoteDiskThreshold < 50 || s.RemoteDiskThreshold > 98 {
		return fmt.Errorf("remote disk threshold must be between 50 and 98%%")
	}
	if s.DailyDigestHour < 0 || s.DailyDigestHour > 23 {
		return fmt.Errorf("daily digest hour must be between 0 and 23")
	}

	if err := os.MkdirAll(filepath.Dir(n.settingsPath), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := n.settingsPath + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, n.settingsPath); err != nil {
		return err
	}

	// Sync backup script flags into /etc/backup-vps.env when running on Linux
	if runtime.GOOS == "linux" {
		bs := "0"
		if s.BackupSuccess {
			bs = "1"
		}
		bf := "0"
		if s.BackupFailure {
			bf = "1"
		}
		if _, err := os.Stat(n.cfg.EnvFile); err == nil {
			_ = updateKeyValueFile(n.cfg.EnvFile, map[string]string{
				"NOTIFY_BACKUP_SUCCESS": bs,
				"NOTIFY_BACKUP_FAILURE": bf,
			})
		}
	}

	n.mu.Lock()
	n.settings = s
	n.mu.Unlock()
	return nil
}

func maskSecret(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if len(s) <= 6 {
		return strings.Repeat("*", len(s))
	}
	return s[:3] + "..." + s[len(s)-3:]
}

func (n *Notifier) readTelegramCredsWithSource() (token, chatID, source string) {
	if b, err := os.ReadFile(n.telegramPath); err == nil {
		var cfg TelegramConfigFile
		if json.Unmarshal(b, &cfg) == nil && strings.TrimSpace(cfg.BotToken) != "" && strings.TrimSpace(cfg.ChatID) != "" {
			return strings.TrimSpace(cfg.BotToken), strings.TrimSpace(cfg.ChatID), "ui"
		}
	}
	b, err := os.ReadFile(n.cfg.EnvFile)
	if err != nil {
		return "", "", "none"
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "TG_BOT_TOKEN=") {
			token = strings.Trim(strings.TrimPrefix(line, "TG_BOT_TOKEN="), `" '`)
		}
		if strings.HasPrefix(line, "TG_CHAT_ID=") {
			chatID = strings.Trim(strings.TrimPrefix(line, "TG_CHAT_ID="), `" '`)
		}
	}
	if token != "" && chatID != "" {
		return token, chatID, "env"
	}
	return token, chatID, "none"
}

func (n *Notifier) GetTelegramConfig() TelegramConfigStatus {
	tok, chat, src := n.readTelegramCredsWithSource()
	return TelegramConfigStatus{
		Configured:   tok != "" && chat != "",
		TokenMasked:  maskSecret(tok),
		ChatIDMasked: maskSecret(chat),
		Source:       src,
	}
}

func (n *Notifier) SaveTelegramConfig(botToken, chatID string) error {
	botToken = strings.TrimSpace(botToken)
	chatID = strings.TrimSpace(chatID)
	if !telegramBotTokenRe.MatchString(botToken) {
		return fmt.Errorf("invalid Telegram bot token format")
	}
	if !telegramChatIDRe.MatchString(chatID) {
		return fmt.Errorf("invalid Telegram chat ID format")
	}
	if err := os.MkdirAll(filepath.Dir(n.telegramPath), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(TelegramConfigFile{BotToken: botToken, ChatID: chatID}, "", "  ")
	if err != nil {
		return err
	}
	tmp := n.telegramPath + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, n.telegramPath); err != nil {
		return err
	}

	if runtime.GOOS == "linux" {
		if _, err := os.Stat(n.cfg.EnvFile); err == nil {
			if err := updateKeyValueFile(n.cfg.EnvFile, map[string]string{
				"TG_BOT_TOKEN": botToken,
				"TG_CHAT_ID":   chatID,
			}); err != nil {
				return fmt.Errorf("saved UI config, but failed to sync %s: %w", n.cfg.EnvFile, err)
			}
		}
	}
	return nil
}

func (n *Notifier) appendTelegramLog(kind, status, msg string) {
	if runtime.GOOS != "linux" || !isMountpoint(n.cfg.MountPoint) {
		return
	}
	_ = os.MkdirAll(filepath.Dir(n.cfg.TelegramLog), 0o755)
	entry := TelegramLogEntry{
		Time:    time.Now().Format("2006-01-02 15:04:05"),
		Type:    kind,
		Status:  status,
		Message: msg,
	}
	b, err := json.Marshal(entry)
	if err != nil {
		return
	}
	f, err := os.OpenFile(n.cfg.TelegramLog, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.Write(append(b, '\n'))
}

func (n *Notifier) Send(kind, msg string) error {
	if runtime.GOOS != "linux" {
		return nil
	}
	token, chatID, _ := n.readTelegramCredsWithSource()
	if token == "" || chatID == "" {
		return fmt.Errorf("Telegram bot token or chat ID is not configured")
	}
	client := &http.Client{Timeout: 15 * time.Second}
	form := url.Values{}
	form.Set("chat_id", chatID)
	form.Set("text", msg)
	resp, err := client.PostForm("https://api.telegram.org/bot"+token+"/sendMessage", form)
	if err != nil {
		n.appendTelegramLog(kind, "fail", msg)
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		n.appendTelegramLog(kind, "fail", msg)
		return fmt.Errorf("telegram returned HTTP %d", resp.StatusCode)
	}
	n.appendTelegramLog(kind, "ok", msg)
	return nil
}

func (n *Notifier) Start(ctx context.Context) {
	if runtime.GOOS != "linux" {
		return
	}
	// Initial baseline so existing USB resets don't spam immediately on startup
	ov := n.collector.GetOverview()
	n.mu.Lock()
	n.lastUSBResets = ov.USBWatchdog.ResetCount + ov.USBWatchdog.ErrorCount
	n.mu.Unlock()

	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			n.evaluate()
		}
	}
}

func (n *Notifier) fireAlert(key, msg string) {
	n.mu.Lock()
	n.activeAlerts[key] = true
	last, ok := n.lastAlertTime[key]
	if ok && time.Since(last) < time.Hour {
		n.mu.Unlock()
		return
	}
	n.lastAlertTime[key] = time.Now()
	n.mu.Unlock()
	_ = n.Send("alert", msg)
}

func (n *Notifier) clearOrRecover(key, msg string, sendRecovery bool) {
	n.mu.Lock()
	wasActive := n.activeAlerts[key]
	if wasActive {
		delete(n.activeAlerts, key)
		delete(n.lastAlertTime, key)
	}
	n.mu.Unlock()
	if wasActive && sendRecovery {
		_ = n.Send("recovery", msg)
	}
}

func (n *Notifier) BuildDailyDigest() string {
	ov := n.collector.GetOverview()
	bk := n.collector.GetBackups()
	var lines []string
	lines = append(lines, fmt.Sprintf("lantern daily digest (%s)", time.Now().Format("2006-01-02")))
	lines = append(lines, "")

	if n.nodeStore != nil {
		for _, node := range n.nodeStore.ListNodes(ov) {
			statusLabel := strings.ToUpper(node.Status)
			lines = append(lines, fmt.Sprintf("- %s [%s] CPU %.1f%% | RAM %.1f%% | Disk %.1f%%",
				node.Name, statusLabel, node.CPUPct, node.MemPct, node.DiskPct))
		}
	} else {
		lines = append(lines, fmt.Sprintf("- %s [ONLINE] CPU %.1f%% | SoC %.1f°C", ov.Hostname, ov.CPUPercent, ov.SoCTempC))
	}

	lines = append(lines, "")
	if bk.LastBackupAge >= 0 {
		state := "OK"
		if bk.BackupStale {
			state = "STALE"
		}
		lines = append(lines, fmt.Sprintf("Backup (%s): %s · %d daily / %d weekly · last %dh ago",
			bk.DBName, state, bk.DailyCount, bk.WeeklyCount, bk.LastBackupAge))
	} else {
		lines = append(lines, fmt.Sprintf("Backup (%s): no daily archives found", bk.DBName))
	}
	return strings.Join(lines, "\n")
}

func (n *Notifier) SendDailyDigest() error {
	return n.Send("digest", n.BuildDailyDigest())
}

func (n *Notifier) maybeSendDailyDigest(now time.Time, s NotificationSettings) {
	if !s.DailyDigestEnabled || now.Hour() < s.DailyDigestHour {
		return
	}
	today := now.Format("2006-01-02")
	n.mu.Lock()
	if n.lastDigestDate == today {
		n.mu.Unlock()
		return
	}
	n.lastDigestDate = today
	n.mu.Unlock()

	if err := os.MkdirAll(filepath.Dir(n.digestState), 0o755); err == nil {
		b, _ := json.Marshal(map[string]string{"last_date": today})
		tmp := n.digestState + ".tmp"
		if os.WriteFile(tmp, b, 0o600) == nil {
			_ = os.Rename(tmp, n.digestState)
		}
	}
	_ = n.SendDailyDigest()
}

func (n *Notifier) evaluate() {
	s := n.GetSettings()
	ov := n.collector.GetOverview()

	if s.SoCTempAlert {
		if ov.SoCTempC >= float64(s.SoCTempThreshold) {
			n.fireAlert("soc_temp", fmt.Sprintf("ALERT: %s SoC temperature is %.1f°C (threshold %d°C)", ov.Hostname, ov.SoCTempC, s.SoCTempThreshold))
		} else {
			n.clearOrRecover("soc_temp", fmt.Sprintf("RECOVERY: %s SoC temperature returned to %.1f°C", ov.Hostname, ov.SoCTempC), s.RecoveryAlerts)
		}
	}

	if s.HDDUnmountedAlert {
		if !ov.HDDMounted {
			n.fireAlert("hdd_unmounted", fmt.Sprintf("ALERT: %s — %s is not mounted!", ov.Hostname, n.cfg.MountPoint))
		} else {
			n.clearOrRecover("hdd_unmounted", fmt.Sprintf("RECOVERY: %s — %s is mounted again.", ov.Hostname, n.cfg.MountPoint), s.RecoveryAlerts)
			if ov.HDDMountMode == "ro" {
				n.fireAlert("hdd_readonly", fmt.Sprintf("ALERT: %s — %s is mounted read-only (ro)!", ov.Hostname, n.cfg.MountPoint))
			} else {
				n.clearOrRecover("hdd_readonly", fmt.Sprintf("RECOVERY: %s — %s is back to read-write (rw).", ov.Hostname, n.cfg.MountPoint), s.RecoveryAlerts)
			}
		}
	}

	if s.EMMCDiskAlert {
		for _, d := range ov.Disks {
			if d.MountPoint == "/" {
				if d.Percent >= float64(s.EMMCThreshold) {
					n.fireAlert("emmc_full", fmt.Sprintf("ALERT: %s eMMC usage is %.1f%% (threshold %d%%)", ov.Hostname, d.Percent, s.EMMCThreshold))
				} else {
					n.clearOrRecover("emmc_full", fmt.Sprintf("RECOVERY: %s eMMC usage dropped to %.1f%%", ov.Hostname, d.Percent), s.RecoveryAlerts)
				}
			}
		}
	}

	if s.USBResetAlert {
		total := ov.USBWatchdog.ResetCount + ov.USBWatchdog.ErrorCount
		n.mu.Lock()
		prev := n.lastUSBResets
		n.lastUSBResets = total
		n.mu.Unlock()
		if total > prev {
			n.fireAlert("usb_reset", fmt.Sprintf("ALERT: %s detected new USB reset/I/O errors (%d -> %d)", ov.Hostname, prev, total))
		}
	}

	if s.HDDTempAlert || s.SmartErrorAlert {
		sm := n.collector.GetSmart(false)
		if sm.Error == "" && sm.Model != "" {
			if s.HDDTempAlert {
				if sm.TempC >= s.HDDTempThreshold {
					n.fireAlert("hdd_temp", fmt.Sprintf("ALERT: %s HDD temperature is %d°C (threshold %d°C)", ov.Hostname, sm.TempC, s.HDDTempThreshold))
				} else {
					n.clearOrRecover("hdd_temp", fmt.Sprintf("RECOVERY: %s HDD temperature returned to %d°C", ov.Hostname, sm.TempC), s.RecoveryAlerts)
				}
			}
			if s.SmartErrorAlert {
				for _, a := range sm.Attributes {
					if (a.Name == "Reallocated_Sector_Ct" || a.Name == "Current_Pending_Sector" || a.Name == "Offline_Uncorrectable") && a.RawValue > 0 {
						n.fireAlert("smart_"+a.Name, fmt.Sprintf("ALERT: %s SMART %s increased to %d", ov.Hostname, a.Name, a.RawValue))
					}
				}
			}
		}
	}

	if s.VPSUnreachableAlert {
		vc := n.collector.readVPSCheck()
		if vc.Host != ":" {
			if !vc.Reachable {
				n.fireAlert("vps_down", fmt.Sprintf("ALERT: %s cannot reach VPS %s (%s)", ov.Hostname, vc.Host, vc.Error))
			} else {
				n.clearOrRecover("vps_down", fmt.Sprintf("RECOVERY: %s can reach VPS %s again (%d ms)", ov.Hostname, vc.Host, vc.LatencyMs), s.RecoveryAlerts)
			}
		}
	}

	if n.nodeStore != nil {
		for _, node := range n.nodeStore.ListNodes(ov) {
			if node.IsLocal || node.LastSeen.IsZero() {
				continue
			}
			if s.NodeOfflineAlert {
				key := "node_offline_" + node.ID
				if node.Status == "offline" {
					n.fireAlert(key, fmt.Sprintf("ALERT: Remote node '%s' (%s) is offline (last seen %s)", node.Name, node.ID, node.LastSeen.Format("15:04:05")))
				} else {
					n.clearOrRecover(key, fmt.Sprintf("RECOVERY: Remote node '%s' (%s) is back online.", node.Name, node.ID), s.RecoveryAlerts)
				}
			}
			if node.Status == "offline" {
				continue
			}
			if s.RemoteCPUAlert {
				key := "remote_cpu_" + node.ID
				if node.CPUPct >= float64(s.RemoteCPUThreshold) {
					n.fireAlert(key, fmt.Sprintf("ALERT: Remote node '%s' CPU is %.1f%% (threshold %d%%)", node.Name, node.CPUPct, s.RemoteCPUThreshold))
				} else {
					n.clearOrRecover(key, fmt.Sprintf("RECOVERY: Remote node '%s' CPU dropped to %.1f%%", node.Name, node.CPUPct), s.RecoveryAlerts)
				}
			}
			if s.RemoteMemAlert {
				key := "remote_mem_" + node.ID
				if node.MemPct >= float64(s.RemoteMemThreshold) {
					n.fireAlert(key, fmt.Sprintf("ALERT: Remote node '%s' memory is %.1f%% (threshold %d%%)", node.Name, node.MemPct, s.RemoteMemThreshold))
				} else {
					n.clearOrRecover(key, fmt.Sprintf("RECOVERY: Remote node '%s' memory dropped to %.1f%%", node.Name, node.MemPct), s.RecoveryAlerts)
				}
			}
			if s.RemoteDiskAlert && node.DiskPct > 0 {
				key := "remote_disk_" + node.ID
				if node.DiskPct >= float64(s.RemoteDiskThreshold) {
					n.fireAlert(key, fmt.Sprintf("ALERT: Remote node '%s' disk usage is %.1f%% (threshold %d%%)", node.Name, node.DiskPct, s.RemoteDiskThreshold))
				} else {
					n.clearOrRecover(key, fmt.Sprintf("RECOVERY: Remote node '%s' disk usage dropped to %.1f%%", node.Name, node.DiskPct), s.RecoveryAlerts)
				}
			}
		}
	}

	n.maybeSendDailyDigest(time.Now(), s)
}
