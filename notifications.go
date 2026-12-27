package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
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
	}
}

type Notifier struct {
	cfg           Config
	collector     *Collector
	nodeStore     *NodeStore
	settingsPath  string
	mu            sync.Mutex
	settings      NotificationSettings
	lastAlertTime map[string]time.Time
	lastUSBResets int
}

func NewNotifier(cfg Config, collector *Collector, nodeStore *NodeStore) *Notifier {
	n := &Notifier{
		cfg:           cfg,
		collector:     collector,
		nodeStore:     nodeStore,
		settingsPath:  filepath.Join(cfg.DataDir, "notifications.json"),
		settings:      defaultNotificationSettings(),
		lastAlertTime: make(map[string]time.Time),
	}
	n.load()
	return n
}

func (n *Notifier) load() {
	b, err := os.ReadFile(n.settingsPath)
	if err != nil {
		return
	}
	s := defaultNotificationSettings()
	if err := json.Unmarshal(b, &s); err == nil {
		n.settings = s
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

func (n *Notifier) readTelegramCreds() (token, chatID string) {
	b, err := os.ReadFile(n.cfg.EnvFile)
	if err != nil {
		return "", ""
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
	return token, chatID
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
	token, chatID := n.readTelegramCreds()
	if token == "" || chatID == "" {
		return fmt.Errorf("TG_BOT_TOKEN or TG_CHAT_ID is not configured in %s", n.cfg.EnvFile)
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
	last, ok := n.lastAlertTime[key]
	if ok && time.Since(last) < time.Hour {
		n.mu.Unlock()
		return
	}
	n.lastAlertTime[key] = time.Now()
	n.mu.Unlock()
	_ = n.Send("alert", msg)
}

func (n *Notifier) evaluate() {
	s := n.GetSettings()
	ov := n.collector.GetOverview()

	if s.SoCTempAlert && ov.SoCTempC >= float64(s.SoCTempThreshold) {
		n.fireAlert("soc_temp", fmt.Sprintf("ALERT: %s SoC temperature is %.1f°C (threshold %d°C)", ov.Hostname, ov.SoCTempC, s.SoCTempThreshold))
	}

	if s.HDDUnmountedAlert {
		if !ov.HDDMounted {
			n.fireAlert("hdd_unmounted", fmt.Sprintf("ALERT: %s — %s is not mounted!", ov.Hostname, n.cfg.MountPoint))
		} else if ov.HDDMountMode == "ro" {
			n.fireAlert("hdd_readonly", fmt.Sprintf("ALERT: %s — %s is mounted read-only (ro)!", ov.Hostname, n.cfg.MountPoint))
		}
	}

	if s.EMMCDiskAlert {
		for _, d := range ov.Disks {
			if d.MountPoint == "/" && d.Percent >= float64(s.EMMCThreshold) {
				n.fireAlert("emmc_full", fmt.Sprintf("ALERT: %s eMMC usage is %.1f%% (threshold %d%%)", ov.Hostname, d.Percent, s.EMMCThreshold))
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
			n.fireAlert("usb_reset", fmt.Sprintf("ALERT: %s detected new USB reset/I/O errors (%d → %d)", ov.Hostname, prev, total))
		}
	}

	if s.HDDTempAlert || s.SmartErrorAlert {
		sm := n.collector.GetSmart(false)
		if sm.Error == "" && sm.Model != "" {
			if s.HDDTempAlert && sm.TempC >= s.HDDTempThreshold {
				n.fireAlert("hdd_temp", fmt.Sprintf("ALERT: %s HDD temperature is %d°C (threshold %d°C)", ov.Hostname, sm.TempC, s.HDDTempThreshold))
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
		if vc.Host != ":" && !vc.Reachable {
			n.fireAlert("vps_down", fmt.Sprintf("ALERT: %s cannot reach VPS %s (%s)", ov.Hostname, vc.Host, vc.Error))
		}
	}

	if s.NodeOfflineAlert && n.nodeStore != nil {
		for _, node := range n.nodeStore.ListNodes(ov) {
			if !node.IsLocal && !node.LastSeen.IsZero() && node.Status == "offline" {
				n.fireAlert("node_offline_"+node.ID, fmt.Sprintf("ALERT: Remote node '%s' (%s) is offline (last seen %s)", node.Name, node.ID, node.LastSeen.Format("15:04:05")))
			}
		}
	}
}
