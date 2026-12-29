package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	backupStaleHours = 26
	backupsCacheTTL  = 30 * time.Second
	maxLogReadBytes  = 512 * 1024
)

func (c *Collector) getCachedBackups(now time.Time) (BackupReport, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if now.Before(c.backupsExpiry) && !c.backupsExpiry.IsZero() {
		return c.backupsCache, true
	}
	return BackupReport{}, false
}

func (c *Collector) invalidateBackupsCache() {
	c.mu.Lock()
	c.backupsExpiry = time.Time{}
	c.mu.Unlock()
}

func (c *Collector) GetBackups() BackupReport {
	if runtime.GOOS != "linux" {
		return c.demoBackups()
	}
	if cached, ok := c.getCachedBackups(time.Now()); ok {
		return cached
	}
	mounted := isMountpoint(c.cfg.MountPoint)
	onCal := readOnCalendar(c.cfg.TimerPath)
	dailyKeep, weeklyKeep := readRetention(c.cfg.EnvFile, c.cfg.DailyKeep, c.cfg.WeeklyKeep)
	rep := BackupReport{
		CheckedAt:     time.Now(),
		DBName:        c.cfg.DBName,
		HDDMounted:    mounted,
		OnCalendar:    onCal,
		ScheduleLabel: formatScheduleLabel(onCal),
		DailyKeepDays: dailyKeep,
		WeeklyKeepDay: weeklyKeep,
		Files:         []BackupFile{},
		Trend:         []BackupTrendPoint{},
		Logs:          []string{},
	}

	if mounted {
		for _, tier := range []string{"daily", "weekly"} {
			dir := filepath.Join(c.cfg.BackupRoot, tier)
			entries, err := os.ReadDir(dir)
			if err != nil {
				continue
			}
			for _, e := range entries {
				if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql.zst") {
					continue
				}
				info, err := e.Info()
				if err != nil {
					continue
				}
				rep.Files = append(rep.Files, BackupFile{
					Name:    e.Name(),
					Tier:    tier,
					SizeB:   info.Size(),
					ModTime: info.ModTime(),
				})
				rep.TotalSizeB += info.Size()
				if tier == "daily" {
					rep.DailyCount++
				} else {
					rep.WeeklyCount++
				}
			}
		}
		sort.Slice(rep.Files, func(i, j int) bool {
			return rep.Files[i].ModTime.After(rep.Files[j].ModTime)
		})
		for i := len(rep.Files) - 1; i >= 0; i-- {
			f := rep.Files[i]
			rep.Trend = append(rep.Trend, BackupTrendPoint{
				Time:   f.ModTime.Format("02/01 15:04"),
				Name:   f.Name,
				SizeMB: round1(float64(f.SizeB) / (1024 * 1024)),
				Tier:   f.Tier,
			})
		}
		rep.Logs = readLastLines(c.cfg.BackupLog, 80)
	}

	rep.LastBackupAge, rep.BackupStale = computeBackupAge(rep.Files, time.Now())

	active, nextRun, lastRun := readTimerStatus(c.cfg.TimerUnit)
	rep.TimerActive = active
	rep.NextRun = nextRun
	rep.LastRun = lastRun
	rep.VPSCheck = c.readVPSCheck()
	c.mu.Lock()
	c.backupsCache = rep
	c.backupsExpiry = time.Now().Add(backupsCacheTTL)
	c.mu.Unlock()
	return rep
}

func computeBackupAge(files []BackupFile, now time.Time) (ageHours int, stale bool) {
	var newestDaily time.Time
	for _, f := range files {
		if f.Tier == "daily" && f.ModTime.After(newestDaily) {
			newestDaily = f.ModTime
		}
	}
	if newestDaily.IsZero() {
		return -1, true
	}
	hours := int(now.Sub(newestDaily).Hours())
	if hours < 0 {
		hours = 0
	}
	return hours, hours > backupStaleHours
}

func (c *Collector) UpdateBackupConfig(onCalendar string, dailyKeep, weeklyKeep int) error {
	onCalendar = strings.TrimSpace(onCalendar)
	if !onCalendarRe.MatchString(onCalendar) {
		return fmt.Errorf("invalid OnCalendar format (example: *-*-* 00,12,18:00:00)")
	}
	if dailyKeep < 1 || dailyKeep > 365 || weeklyKeep < 1 || weeklyKeep > 365 {
		return fmt.Errorf("retention must be between 1 and 365 days")
	}

	if runtime.GOOS != "linux" {
		c.mu.Lock()
		c.demoOnCalendar = onCalendar
		c.demoDailyKeep = dailyKeep
		c.demoWeeklyKeep = weeklyKeep
		c.mu.Unlock()
		return nil
	}

	if err := updateKeyValueFile(c.cfg.TimerPath, map[string]string{
		"OnCalendar": onCalendar,
	}); err != nil {
		return err
	}
	if err := updateKeyValueFile(c.cfg.EnvFile, map[string]string{
		"DAILY_KEEP_DAYS":  strconv.Itoa(dailyKeep),
		"WEEKLY_KEEP_DAYS": strconv.Itoa(weeklyKeep),
	}); err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(ctx, "systemctl", "daemon-reload").CombinedOutput(); err != nil {
		return fmt.Errorf("daemon-reload failed: %s", strings.TrimSpace(string(out)))
	}
	if out, err := exec.CommandContext(ctx, "systemctl", "restart", c.cfg.TimerUnit).CombinedOutput(); err != nil {
		return fmt.Errorf("timer restart failed: %s", strings.TrimSpace(string(out)))
	}
	c.invalidateBackupsCache()
	return nil
}

func updateKeyValueFile(path string, updates map[string]string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if len(lines) == 1 && lines[0] == "" {
		lines = nil
	}
	seen := make(map[string]bool)
	for i, line := range lines {
		for k, v := range updates {
			if strings.HasPrefix(line, k+"=") {
				lines[i] = k + "=" + v
				seen[k] = true
			}
		}
	}
	for k, v := range updates {
		if !seen[k] {
			lines = append(lines, k+"="+v)
		}
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func readOnCalendar(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return "*-*-* 00,12,18:00:00"
	}
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "OnCalendar=") {
			return strings.TrimSpace(strings.TrimPrefix(line, "OnCalendar="))
		}
	}
	return "*-*-* 00,12,18:00:00"
}

func readRetention(envPath string, defDaily, defWeekly int) (int, int) {
	daily, weekly := defDaily, defWeekly
	b, err := os.ReadFile(envPath)
	if err != nil {
		return daily, weekly
	}
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "DAILY_KEEP_DAYS=") {
			if n, err := strconv.Atoi(strings.Trim(strings.TrimPrefix(line, "DAILY_KEEP_DAYS="), `" `)); err == nil {
				daily = n
			}
		}
		if strings.HasPrefix(line, "WEEKLY_KEEP_DAYS=") {
			if n, err := strconv.Atoi(strings.Trim(strings.TrimPrefix(line, "WEEKLY_KEEP_DAYS="), `" `)); err == nil {
				weekly = n
			}
		}
	}
	return daily, weekly
}

func formatScheduleLabel(onCal string) string {
	switch onCal {
	case "*-*-* 00,12,18:00:00":
		return "00:00, 12:00, 18:00 WIB"
	case "*-*-* 02,14:00:00":
		return "02:00 & 14:00 WIB"
	case "*-*-* 02:00:00":
		return "Daily 02:00 WIB"
	case "*-*-* 00/6:00:00":
		return "Every 6 hours"
	default:
		return onCal
	}
}

func (c *Collector) VerifyBackup(tier, name string) (bool, string) {
	if tier != "daily" && tier != "weekly" {
		return false, "invalid tier"
	}
	base := filepath.Base(name)
	if !strings.HasSuffix(base, ".sql.zst") || strings.Contains(base, "..") {
		return false, "invalid filename"
	}
	if runtime.GOOS != "linux" {
		return true, "[DEMO] zstd integrity check OK — valid archive"
	}
	full := filepath.Join(c.cfg.BackupRoot, tier, base)
	realTarget, err := isRegularContainedFile(c.cfg.BackupRoot, full)
	if err != nil {
		if os.IsNotExist(err) {
			return false, "file not found"
		}
		return false, "forbidden path"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "zstd", "-t", "--", realTarget).CombinedOutput()
	if err != nil {
		return false, fmt.Sprintf("FAILED: %s", strings.TrimSpace(string(out)))
	}
	return true, fmt.Sprintf("VALID: %s passed zstd integrity check", base)
}

func (c *Collector) DeleteBackup(tier, name string) error {
	if tier != "daily" && tier != "weekly" {
		return fmt.Errorf("invalid tier")
	}
	base := filepath.Base(name)
	if !strings.HasSuffix(base, ".sql.zst") || strings.Contains(base, "..") {
		return fmt.Errorf("invalid filename")
	}
	if runtime.GOOS != "linux" {
		c.mu.Lock()
		c.demoDeleted[tier+"/"+base] = true
		c.mu.Unlock()
		return nil
	}
	full := filepath.Join(c.cfg.BackupRoot, tier, base)
	realTarget, err := isRegularContainedFile(c.cfg.BackupRoot, full)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("file not found")
		}
		return fmt.Errorf("forbidden path")
	}
	if err := os.Remove(realTarget); err != nil {
		return err
	}
	c.invalidateBackupsCache()
	return nil
}

type PaginatedTelegramLogs struct {
	Items      []TelegramLogEntry `json:"items"`
	Total      int                `json:"total"`
	Page       int                `json:"page"`
	Limit      int                `json:"limit"`
	TotalPages int                `json:"total_pages"`
}

func (c *Collector) GetTelegramLogsPage(page, limit int) PaginatedTelegramLogs {
	if limit < 1 {
		limit = 10
	}
	if limit > 100 {
		limit = 100
	}
	all := c.GetTelegramLogs()
	total := len(all)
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
	start := (page - 1) * limit
	if start > total {
		start = total
	}
	end := start + limit
	if end > total {
		end = total
	}
	items := make([]TelegramLogEntry, 0, end-start)
	items = append(items, all[start:end]...)
	return PaginatedTelegramLogs{
		Items:      items,
		Total:      total,
		Page:       page,
		Limit:      limit,
		TotalPages: totalPages,
	}
}

func (c *Collector) GetTelegramLogs() []TelegramLogEntry {
	if runtime.GOOS != "linux" {
		return demoTelegramLogs()
	}
	lines := readLastLines(c.cfg.TelegramLog, 500)
	var out []TelegramLogEntry
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		var e TelegramLogEntry
		if err := json.Unmarshal([]byte(line), &e); err == nil && e.Message != "" {
			out = append(out, e)
		} else {
			out = append(out, TelegramLogEntry{
				Time:    "-",
				Type:    "backup",
				Status:  "ok",
				Message: line,
			})
		}
	}
	return out
}

func (c *Collector) GetBackupLogLines(maxLines int) []string {
	if maxLines <= 0 || maxLines > 2000 {
		maxLines = 500
	}
	if runtime.GOOS != "linux" {
		return c.demoBackups().Logs
	}
	return readLastLines(c.cfg.BackupLog, maxLines)
}

func readTimerStatus(unit string) (active bool, nextRun, lastRun string) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "systemctl", "show", unit,
		"--property=ActiveState,NextElapseUSecRealtime,LastTriggerUSec").Output()
	if err != nil {
		return false, "-", "-"
	}
	for _, line := range strings.Split(string(out), "\n") {
		kv := strings.SplitN(strings.TrimSpace(line), "=", 2)
		if len(kv) != 2 {
			continue
		}
		switch kv[0] {
		case "ActiveState":
			active = kv[1] == "active"
		case "NextElapseUSecRealtime":
			if kv[1] != "" {
				nextRun = kv[1]
			}
		case "LastTriggerUSec":
			if kv[1] != "" {
				lastRun = kv[1]
			}
		}
	}
	if nextRun == "" {
		nextRun = "-"
	}
	if lastRun == "" {
		lastRun = "-"
	}
	return
}

func readLastLines(path string, n int) []string {
	if n <= 0 {
		return []string{}
	}
	f, err := os.Open(path)
	if err != nil {
		return []string{}
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil || info.Size() == 0 {
		return []string{}
	}

	start := info.Size() - maxLogReadBytes
	if start < 0 {
		start = 0
	}
	if start > 0 {
		if _, err := f.Seek(start, io.SeekStart); err != nil {
			return []string{}
		}
	}

	b, err := io.ReadAll(io.LimitReader(f, maxLogReadBytes))
	if err != nil {
		return []string{}
	}

	var lines []string
	sc := bufio.NewScanner(bytes.NewReader(b))
	// Skip the first line when reading mid-file so callers never see a truncated line.
	if start > 0 && !sc.Scan() {
		return []string{}
	}
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines
}

func (c *Collector) TriggerBackup() error {
	if runtime.GOOS != "linux" {
		return nil
	}
	if !isMountpoint(c.cfg.MountPoint) {
		return fmt.Errorf("%s is not mounted", c.cfg.MountPoint)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := exec.CommandContext(ctx, "systemctl", "start", "--no-block", c.cfg.ServiceUnit).Run(); err != nil {
		return err
	}
	c.invalidateBackupsCache()
	return nil
}
