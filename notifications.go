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
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	telegramBotTokenRe = regexp.MustCompile(`^\d+:[A-Za-z0-9_-]{20,}$`)
	telegramChatIDRe   = regexp.MustCompile(`^(-?\d+|@[A-Za-z0-9_]{5,})$`)
	alertKeyRe         = regexp.MustCompile(`^[a-zA-Z0-9_.:-]{1,64}$`)
)

type AlertItem struct {
	ID           string    `json:"id"`
	Key          string    `json:"key"`
	NodeID       string    `json:"node_id,omitempty"`
	Severity     string    `json:"severity"` // warning, critical, info
	Source       string    `json:"source"`
	Title        string    `json:"title"`
	Message      string    `json:"message"`
	MetricValue  string    `json:"metric_value,omitempty"`
	Threshold    string    `json:"threshold,omitempty"`
	TriggeredAt  time.Time `json:"triggered_at"`
	Acknowledged bool      `json:"acknowledged"`
}

type AlertRuleStatus struct {
	Key       string `json:"key"`
	Name      string `json:"name"`
	Condition string `json:"condition"`
	Enabled   bool   `json:"enabled"`
	Firing    bool   `json:"firing"`
}

type AlertsReport struct {
	ActiveCount      int               `json:"active_count"`
	UnackedCount     int               `json:"unacked_count"`
	CriticalCount    int               `json:"critical_count"`
	Active           []AlertItem       `json:"active"`
	Rules            []AlertRuleStatus `json:"rules"`
	AcknowledgedKeys []string          `json:"acknowledged_keys"`
}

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
	ackPath        string
	mu             sync.Mutex
	settings       NotificationSettings
	lastAlertTime  map[string]time.Time
	activeAlerts   map[string]bool
	ackedAlerts    map[string]bool
	alertFirstSeen map[string]time.Time
	lastDigestDate string
	lastUSBResets  int
}

func NewNotifier(cfg Config, collector *Collector, nodeStore *NodeStore) *Notifier {
	n := &Notifier{
		cfg:            cfg,
		collector:      collector,
		nodeStore:      nodeStore,
		settingsPath:   filepath.Join(cfg.DataDir, "notifications.json"),
		telegramPath:   filepath.Join(cfg.DataDir, "telegram.json"),
		digestState:    filepath.Join(cfg.DataDir, "digest-state.json"),
		ackPath:        filepath.Join(cfg.DataDir, "alerts-ack.json"),
		settings:       defaultNotificationSettings(),
		lastAlertTime:  make(map[string]time.Time),
		activeAlerts:   make(map[string]bool),
		ackedAlerts:    make(map[string]bool),
		alertFirstSeen: make(map[string]time.Time),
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
	if b, err := os.ReadFile(n.ackPath); err == nil {
		var keys []string
		if json.Unmarshal(b, &keys) == nil {
			for _, k := range keys {
				if alertKeyRe.MatchString(k) {
					n.ackedAlerts[k] = true
				}
			}
		}
	}
}

func (n *Notifier) saveAcksLocked() error {
	if err := os.MkdirAll(filepath.Dir(n.ackPath), 0o755); err != nil {
		return err
	}
	keys := make([]string, 0, len(n.ackedAlerts))
	for k, v := range n.ackedAlerts {
		if v {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	b, err := json.MarshalIndent(keys, "", "  ")
	if err != nil {
		return err
	}
	tmp := n.ackPath + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, n.ackPath)
}

func (n *Notifier) AcknowledgeAlert(key string, ack bool) error {
	key = strings.TrimSpace(key)
	if !alertKeyRe.MatchString(key) {
		return fmt.Errorf("invalid alert key")
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if ack {
		n.ackedAlerts[key] = true
	} else {
		delete(n.ackedAlerts, key)
	}
	return n.saveAcksLocked()
}

func (n *Notifier) GetAlertsReport() AlertsReport {
	s := n.GetSettings()
	ov := n.collector.GetOverview()
	sm := n.collector.GetSmart(false)
	vc := n.collector.GetVPSCheck()

	now := time.Now()
	var active []AlertItem
	firingKeys := make(map[string]bool)

	addAlert := func(key, nodeID, severity, source, title, msg, metricVal, threshold string) {
		firingKeys[key] = true
		active = append(active, AlertItem{
			ID:          key,
			Key:         key,
			NodeID:      nodeID,
			Severity:    severity,
			Source:      source,
			Title:       title,
			Message:     msg,
			MetricValue: metricVal,
			Threshold:   threshold,
		})
	}

	localName := ov.Hostname
	if localName == "" {
		localName = "local"
	}

	if s.SoCTempAlert && ov.SoCTempC >= float64(s.SoCTempThreshold) {
		addAlert(
			"soc_temp",
			"local",
			"warning",
			localName,
			"High SoC Temperature",
			fmt.Sprintf("Thermal sensor reached %.1f°C (threshold %d°C).", ov.SoCTempC, s.SoCTempThreshold),
			fmt.Sprintf("%.1f°C", ov.SoCTempC),
			fmt.Sprintf("%d°C", s.SoCTempThreshold),
		)
	}

	if s.HDDUnmountedAlert {
		if !ov.HDDMounted {
			addAlert(
				"hdd_unmounted",
				"local",
				"critical",
				localName,
				"Storage Volume Unmounted",
				fmt.Sprintf("%s is not mounted. Verify USB HDD power and cable.", n.cfg.MountPoint),
				"unmounted",
				"mounted",
			)
		} else if ov.HDDMountMode == "ro" {
			addAlert(
				"hdd_readonly",
				"local",
				"critical",
				localName,
				"Storage Mounted Read-Only",
				fmt.Sprintf("%s switched to read-only (ro). Inspect dmesg and run fsck.", n.cfg.MountPoint),
				"ro",
				"rw",
			)
		}
	}

	emmcFiring := false
	if s.EMMCDiskAlert {
		for _, d := range ov.Disks {
			if d.MountPoint == "/" && d.Percent >= float64(s.EMMCThreshold) {
				emmcFiring = true
				addAlert(
					"emmc_full",
					"local",
					"warning",
					localName,
					"Root Storage Usage High",
					fmt.Sprintf("Root filesystem usage reached %.1f%% (threshold %d%%).", d.Percent, s.EMMCThreshold),
					fmt.Sprintf("%.1f%%", d.Percent),
					fmt.Sprintf("%d%%", s.EMMCThreshold),
				)
			}
		}
	}

	usbFiring := false
	if s.USBResetAlert && (ov.USBWatchdog.ResetCount > 0 || ov.USBWatchdog.ErrorCount > 0) {
		usbFiring = true
		addAlert(
			"usb_reset",
			"local",
			"warning",
			localName,
			"USB Watchdog Errors Detected",
			fmt.Sprintf("Detected %d USB reset(s) and %d I/O error(s) in kernel log.", ov.USBWatchdog.ResetCount, ov.USBWatchdog.ErrorCount),
			fmt.Sprintf("%d/%d", ov.USBWatchdog.ResetCount, ov.USBWatchdog.ErrorCount),
			"0",
		)
	}

	hddTempFiring := false
	smartFiring := false
	if sm.Error == "" && sm.Model != "" {
		if s.HDDTempAlert && sm.TempC >= s.HDDTempThreshold {
			hddTempFiring = true
			addAlert(
				"hdd_temp",
				"local",
				"warning",
				localName,
				"High Drive Temperature",
				fmt.Sprintf("HDD %s reached %d°C (threshold %d°C).", sm.Device, sm.TempC, s.HDDTempThreshold),
				fmt.Sprintf("%d°C", sm.TempC),
				fmt.Sprintf("%d°C", s.HDDTempThreshold),
			)
		}
		if s.SmartErrorAlert {
			for _, a := range sm.Attributes {
				if (a.Name == "Reallocated_Sector_Ct" || a.Name == "Current_Pending_Sector" || a.Name == "Offline_Uncorrectable") && a.RawValue > 0 {
					smartFiring = true
					addAlert(
						"smart_"+a.Name,
						"local",
						"critical",
						localName,
						"SMART Bad Sector Warning",
						fmt.Sprintf("%s raw value is %d on %s.", a.Name, a.RawValue, sm.Device),
						fmt.Sprintf("%d", a.RawValue),
						"0",
					)
				}
			}
		}
	}

	vpsFiring := false
	if s.VPSUnreachableAlert && vc.Host != "" && vc.Host != ":" && !vc.Reachable {
		vpsFiring = true
		addAlert(
			"vps_down",
			"local",
			"critical",
			localName,
			"Backup VPS Unreachable",
			fmt.Sprintf("Cannot reach %s (%s).", vc.Host, vc.Error),
			"unreachable",
			"reachable",
		)
	}

	remoteOfflineFiring := false
	remoteCPUFiring := false
	remoteMemFiring := false
	remoteDiskFiring := false
	if n.nodeStore != nil {
		for _, node := range n.nodeStore.ListNodes(ov) {
			if node.IsLocal || node.LastSeen.IsZero() {
				continue
			}
			if s.NodeOfflineAlert && node.Status == "offline" {
				remoteOfflineFiring = true
				addAlert(
					"node_offline_"+node.ID,
					node.ID,
					"critical",
					node.Name,
					"Remote Node Offline",
					fmt.Sprintf("No heartbeat from %s since %s.", node.Name, node.LastSeen.Format("15:04:05")),
					"offline",
					"online",
				)
				continue
			}
			if node.Status == "offline" {
				continue
			}
			if s.RemoteCPUAlert && node.CPUPct >= float64(s.RemoteCPUThreshold) {
				remoteCPUFiring = true
				addAlert(
					"remote_cpu_"+node.ID,
					node.ID,
					"warning",
					node.Name,
					"High Remote CPU Load",
					fmt.Sprintf("%s CPU utilization reached %.1f%% (threshold %d%%).", node.Name, node.CPUPct, s.RemoteCPUThreshold),
					fmt.Sprintf("%.1f%%", node.CPUPct),
					fmt.Sprintf("%d%%", s.RemoteCPUThreshold),
				)
			}
			if s.RemoteMemAlert && node.MemPct >= float64(s.RemoteMemThreshold) {
				remoteMemFiring = true
				addAlert(
					"remote_mem_"+node.ID,
					node.ID,
					"warning",
					node.Name,
					"High Remote Memory Usage",
					fmt.Sprintf("%s memory usage reached %.1f%% (threshold %d%%).", node.Name, node.MemPct, s.RemoteMemThreshold),
					fmt.Sprintf("%.1f%%", node.MemPct),
					fmt.Sprintf("%d%%", s.RemoteMemThreshold),
				)
			}
			if s.RemoteDiskAlert && node.DiskPct >= float64(s.RemoteDiskThreshold) {
				remoteDiskFiring = true
				addAlert(
					"remote_disk_"+node.ID,
					node.ID,
					"warning",
					node.Name,
					"High Remote Disk Usage",
					fmt.Sprintf("%s disk usage reached %.1f%% (threshold %d%%).", node.Name, node.DiskPct, s.RemoteDiskThreshold),
					fmt.Sprintf("%.1f%%", node.DiskPct),
					fmt.Sprintf("%d%%", s.RemoteDiskThreshold),
				)
			}
		}
	}

	n.mu.Lock()
	acksChanged := false
	for k := range n.ackedAlerts {
		if !firingKeys[k] {
			delete(n.ackedAlerts, k)
			acksChanged = true
		}
	}
	for k := range n.alertFirstSeen {
		if !firingKeys[k] {
			delete(n.alertFirstSeen, k)
		}
	}
	if acksChanged {
		_ = n.saveAcksLocked()
	}

	unackedCount := 0
	criticalCount := 0
	var ackedKeys []string
	for i := range active {
		k := active[i].Key
		ts, ok := n.alertFirstSeen[k]
		if !ok {
			ts = now
			n.alertFirstSeen[k] = ts
		}
		active[i].TriggeredAt = ts
		if n.ackedAlerts[k] {
			active[i].Acknowledged = true
			ackedKeys = append(ackedKeys, k)
		} else {
			unackedCount++
		}
		if active[i].Severity == "critical" {
			criticalCount++
		}
	}
	n.mu.Unlock()

	if active == nil {
		active = []AlertItem{}
	}
	if ackedKeys == nil {
		ackedKeys = []string{}
	}
	sort.Strings(ackedKeys)

	rules := []AlertRuleStatus{
		{Key: "soc_temp", Name: "SoC Thermal Limit", Condition: fmt.Sprintf("soc_temp_c >= %d°C", s.SoCTempThreshold), Enabled: s.SoCTempAlert, Firing: firingKeys["soc_temp"]},
		{Key: "hdd_temp", Name: "HDD Thermal Limit", Condition: fmt.Sprintf("hdd_temp_c >= %d°C", s.HDDTempThreshold), Enabled: s.HDDTempAlert, Firing: hddTempFiring},
		{Key: "emmc_full", Name: "eMMC Storage Limit", Condition: fmt.Sprintf("root_usage >= %d%%", s.EMMCThreshold), Enabled: s.EMMCDiskAlert, Firing: emmcFiring},
		{Key: "hdd_mount", Name: "External HDD Mount", Condition: "mounted == true && mode == rw", Enabled: s.HDDUnmountedAlert, Firing: firingKeys["hdd_unmounted"] || firingKeys["hdd_readonly"]},
		{Key: "usb_reset", Name: "USB Kernel Watchdog", Condition: "usb_resets == 0 && io_errors == 0", Enabled: s.USBResetAlert, Firing: usbFiring},
		{Key: "smart_error", Name: "SMART Bad Sectors", Condition: "bad_sectors == 0", Enabled: s.SmartErrorAlert, Firing: smartFiring},
		{Key: "vps_down", Name: "VPS Backup Endpoint", Condition: "tcp_reachable == true", Enabled: s.VPSUnreachableAlert, Firing: vpsFiring},
		{Key: "node_offline", Name: "Remote Node Heartbeat", Condition: "heartbeat_age < 5m", Enabled: s.NodeOfflineAlert, Firing: remoteOfflineFiring},
		{Key: "remote_cpu", Name: "Remote CPU Saturation", Condition: fmt.Sprintf("remote_cpu >= %d%%", s.RemoteCPUThreshold), Enabled: s.RemoteCPUAlert, Firing: remoteCPUFiring},
		{Key: "remote_mem", Name: "Remote Memory Pressure", Condition: fmt.Sprintf("remote_mem >= %d%%", s.RemoteMemThreshold), Enabled: s.RemoteMemAlert, Firing: remoteMemFiring},
		{Key: "remote_disk", Name: "Remote Disk Capacity", Condition: fmt.Sprintf("remote_disk >= %d%%", s.RemoteDiskThreshold), Enabled: s.RemoteDiskAlert, Firing: remoteDiskFiring},
	}

	return AlertsReport{
		ActiveCount:      len(active),
		UnackedCount:     unackedCount,
		CriticalCount:    criticalCount,
		Active:           active,
		Rules:            rules,
		AcknowledgedKeys: ackedKeys,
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
