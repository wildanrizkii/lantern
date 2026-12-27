package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type SystemOverview struct {
	DemoMode     bool            `json:"demo_mode"`
	Timestamp    time.Time       `json:"timestamp"`
	Hostname     string          `json:"hostname"`
	OS           string          `json:"os"`
	Kernel       string          `json:"kernel"`
	Arch         string          `json:"arch"`
	UptimeSec    uint64          `json:"uptime_sec"`
	CPUPercent   float64         `json:"cpu_percent"`
	CPUCores     int             `json:"cpu_cores"`
	CPUFreqMHz   int             `json:"cpu_freq_mhz"`
	LoadAvg      [3]float64      `json:"load_avg"`
	SoCTempC     float64         `json:"soc_temp_c"`
	MemTotalB    uint64          `json:"mem_total_b"`
	MemUsedB     uint64          `json:"mem_used_b"`
	SwapTotalB   uint64          `json:"swap_total_b"`
	SwapUsedB    uint64          `json:"swap_used_b"`
	Disks        []DiskInfo      `json:"disks"`
	NetRxBps     float64         `json:"net_rx_bps"`
	NetTxBps     float64         `json:"net_tx_bps"`
	DiskReadBps  float64         `json:"disk_read_bps"`
	DiskWriteBps float64         `json:"disk_write_bps"`
	Containers   []ContainerInfo `json:"containers"`
	Services     []ServiceStatus `json:"services"`
	NetworkInfo  NetworkInfo     `json:"network_info"`
	LazyInitRun  bool            `json:"lazy_init_running"`
	HDDMounted   bool            `json:"hdd_mounted"`
	HDDMountMode string          `json:"hdd_mount_mode"`
	USBDriver    string          `json:"usb_driver"`
	USBWatchdog  USBWatchdog     `json:"usb_watchdog"`
}

type ServiceStatus struct {
	Name  string `json:"name"`
	State string `json:"state"`
}

type NetworkIP struct {
	Iface string `json:"iface"`
	IP    string `json:"ip"`
	Kind  string `json:"kind"` // lan, tailscale
}

type NetworkInfo struct {
	IPs        []NetworkIP `json:"ips"`
	InternetOK bool        `json:"internet_ok"`
	PingMs     float64     `json:"ping_ms"`
}

type VPSCheck struct {
	Reachable bool      `json:"reachable"`
	LatencyMs int64     `json:"latency_ms"`
	Host      string    `json:"host"`
	CheckedAt time.Time `json:"checked_at"`
	Error     string    `json:"error,omitempty"`
}

type USBWatchdog struct {
	CheckedAt  time.Time `json:"checked_at"`
	ResetCount int       `json:"reset_count"`
	ErrorCount int       `json:"error_count"`
	LastEvents []string  `json:"last_events"`
}

type DiskInfo struct {
	Label      string  `json:"label"`
	MountPoint string  `json:"mount_point"`
	Device     string  `json:"device"`
	TotalB     uint64  `json:"total_b"`
	UsedB      uint64  `json:"used_b"`
	FreeB      uint64  `json:"free_b"`
	Percent    float64 `json:"percent"`
}

type ContainerInfo struct {
	Name     string `json:"name"`
	Image    string `json:"image"`
	Status   string `json:"status"`
	State    string `json:"state"`
	CPUPerc  string `json:"cpu_perc,omitempty"`
	MemUsage string `json:"mem_usage,omitempty"`
}

type HistoryPoint struct {
	Time           string  `json:"time"`
	TS             int64   `json:"ts"`
	CPUPercent     float64 `json:"cpu_percent"`
	MemPercent     float64 `json:"mem_percent"`
	SoCTempC       float64 `json:"soc_temp_c"`
	HDDTempC       int     `json:"hdd_temp_c"`
	NetRxKBps      float64 `json:"net_rx_kbps"`
	NetTxKBps      float64 `json:"net_tx_kbps"`
	DiskReadKBps   float64 `json:"disk_read_kbps"`
	DiskWriteKBps  float64 `json:"disk_write_kbps"`
}

type SmartHistoryPoint struct {
	Date           string `json:"date"`
	TempC          int    `json:"temp_c"`
	LoadCycleCount int64  `json:"load_cycle_count"`
	StartStopCount int64  `json:"start_stop_count"`
	Reallocated    int64  `json:"reallocated"`
	Pending        int64  `json:"pending"`
}

type SmartAttribute struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	Value     int    `json:"value"`
	Worst     int    `json:"worst"`
	Threshold int    `json:"threshold"`
	RawValue  int64  `json:"raw_value"`
	RawString string `json:"raw_string"`
	Severity  string `json:"severity"` // ok, watch, warn
	Note      string `json:"note,omitempty"`
}

type SelfTestEntry struct {
	Num         int    `json:"num"`
	Description string `json:"description"`
	Status      string `json:"status"`
	Remaining   int    `json:"remaining"`
	LifetimeHrs int    `json:"lifetime_hrs"`
}

type SmartActiveTest struct {
	Running   bool   `json:"running"`
	Status    string `json:"status"`
	Remaining int    `json:"remaining"`
}

type SmartReport struct {
	DemoMode    bool                `json:"demo_mode"`
	CheckedAt   time.Time           `json:"checked_at"`
	Device      string              `json:"device"`
	Model       string              `json:"model"`
	Serial      string              `json:"serial"`
	CapacityB   uint64              `json:"capacity_b"`
	RPM         int                 `json:"rpm"`
	Passed      bool                `json:"passed"`
	TempC       int                 `json:"temp_c"`
	PowerOnHrs  int64               `json:"power_on_hrs"`
	PowerCycles int64               `json:"power_cycles"`
	ErrorCount  int                 `json:"error_count"`
	Attributes  []SmartAttribute    `json:"attributes"`
	SelfTests   []SelfTestEntry     `json:"self_tests"`
	History     []SmartHistoryPoint `json:"history"`
	ActiveTest  *SmartActiveTest    `json:"active_test,omitempty"`
	Error       string              `json:"error,omitempty"`
}

type BackupFile struct {
	Name    string    `json:"name"`
	Tier    string    `json:"tier"`
	SizeB   int64     `json:"size_b"`
	ModTime time.Time `json:"mod_time"`
}

type BackupTrendPoint struct {
	Time   string  `json:"time"`
	Name   string  `json:"name"`
	SizeMB float64 `json:"size_mb"`
	Tier   string  `json:"tier"`
}

type BackupReport struct {
	DemoMode      bool               `json:"demo_mode"`
	CheckedAt     time.Time          `json:"checked_at"`
	DBName        string             `json:"db_name"`
	HDDMounted    bool               `json:"hdd_mounted"`
	TimerActive   bool               `json:"timer_active"`
	ScheduleLabel string             `json:"schedule_label"`
	OnCalendar    string             `json:"on_calendar"`
	NextRun       string             `json:"next_run"`
	LastRun       string             `json:"last_run"`
	DailyKeepDays int                `json:"daily_keep_days"`
	WeeklyKeepDay int                `json:"weekly_keep_days"`
	TotalSizeB    int64              `json:"total_size_b"`
	DailyCount    int                `json:"daily_count"`
	WeeklyCount   int                `json:"weekly_count"`
	Files         []BackupFile       `json:"files"`
	Trend         []BackupTrendPoint `json:"trend"`
	Logs          []string           `json:"logs"`
	VPSCheck      VPSCheck           `json:"vps_check"`
}

type TelegramLogEntry struct {
	Time    string `json:"time"`
	Type    string `json:"type"`   // backup, alert, test
	Status  string `json:"status"` // ok, fail, warn
	Message string `json:"message"`
}

type QuickLink struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

type Config struct {
	ListenAddr   string
	DataDir      string
	MountPoint   string
	BackupRoot   string
	BackupLog    string
	TelegramLog  string
	EnvFile      string
	TimerPath    string
	SmartDevice  string
	TimerUnit    string
	ServiceUnit  string
	DBName       string
	DailyKeep    int
	WeeklyKeep   int
	PanelToken   string
}

type cpuSample struct {
	idle  uint64
	total uint64
}

type netSample struct {
	rx uint64
	tx uint64
	ts time.Time
}

type diskIOSample struct {
	readSectors  uint64
	writeSectors uint64
	ts           time.Time
}

type Collector struct {
	cfg Config

	mu             sync.RWMutex
	lastCPU        cpuSample
	hasCPU         bool
	lastCPUPct     float64
	lastCPUTS      time.Time
	lastNet        netSample
	hasNet         bool
	lastNetRx      float64
	lastNetTx      float64
	lastDiskIO     diskIOSample
	hasDiskIO      bool
	lastDiskRead   float64
	lastDiskWrite  float64
	history        []HistoryPoint
	smartHistory   []SmartHistoryPoint
	smartCache     SmartReport
	smartExpiry    time.Time
	watchdogCache  USBWatchdog
	watchdogExpiry time.Time
	dockerCache    []ContainerInfo
	dockerExpiry   time.Time
	svcCache       []ServiceStatus
	svcExpiry      time.Time
	netInfoCache   NetworkInfo
	netInfoExpiry  time.Time
	vpsCache       VPSCheck
	vpsExpiry      time.Time
	demoOnCalendar string
	demoDailyKeep  int
	demoWeeklyKeep int
}

var (
	containerNameRe = regexp.MustCompile(`^[a-zA-Z0-9_.-]+$`)
	onCalendarRe    = regexp.MustCompile(`^([A-Za-z]{3}\s+)?[\d*,/-]+\s+[\d*,/-]+:[\d*,/-]+:[\d*,/-]+$`)
)

func NewCollector(cfg Config) *Collector {
	c := &Collector{
		cfg:            cfg,
		demoOnCalendar: "*-*-* 00,12,18:00:00",
		demoDailyKeep:  cfg.DailyKeep,
		demoWeeklyKeep: cfg.WeeklyKeep,
	}
	c.loadHistory()
	c.loadSmartHistory()
	return c
}

func (c *Collector) historyPath() string {
	return filepath.Join(c.cfg.DataDir, "metrics-history.json")
}

func (c *Collector) smartHistoryPath() string {
	return filepath.Join(c.cfg.DataDir, "smart-history.json")
}

func (c *Collector) linksPath() string {
	return filepath.Join(c.cfg.DataDir, "links.json")
}

func (c *Collector) loadHistory() {
	b, err := os.ReadFile(c.historyPath())
	if err != nil {
		if runtime.GOOS != "linux" {
			c.seedDemoHistory()
		}
		return
	}
	var pts []HistoryPoint
	if err := json.Unmarshal(b, &pts); err == nil && len(pts) > 0 {
		c.history = pts
		return
	}
	if runtime.GOOS != "linux" {
		c.seedDemoHistory()
	}
}

func (c *Collector) loadSmartHistory() {
	b, err := os.ReadFile(c.smartHistoryPath())
	if err != nil {
		if runtime.GOOS != "linux" {
			c.seedDemoSmartHistory()
		}
		return
	}
	var pts []SmartHistoryPoint
	if err := json.Unmarshal(b, &pts); err == nil && len(pts) > 0 {
		c.smartHistory = pts
		return
	}
	if runtime.GOOS != "linux" {
		c.seedDemoSmartHistory()
	}
}

func (c *Collector) saveJSONFileLocked(path string, data any) {
	if err := os.MkdirAll(c.cfg.DataDir, 0o755); err != nil {
		return
	}
	b, err := json.Marshal(data)
	if err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err == nil {
		_ = os.Rename(tmp, path)
	}
}

func (c *Collector) seedDemoHistory() {
	now := time.Now()
	c.history = make([]HistoryPoint, 0, 96)
	for i := 95; i >= 0; i-- {
		t := now.Add(-time.Duration(i*15) * time.Minute)
		wave := float64((i * 7) % 11)
		ioSpike := 0.0
		if i%16 == 0 {
			ioSpike = 1420.0
		}
		c.history = append(c.history, HistoryPoint{
			Time:          t.Format("15:04"),
			TS:            t.Unix(),
			CPUPercent:    round1(8.0 + wave*1.3),
			MemPercent:    round1(31.0 + wave*0.55),
			SoCTempC:      round1(46.0 + wave*0.35),
			HDDTempC:      28 + (i % 3),
			NetRxKBps:     round1(12.0 + wave*3.5),
			NetTxKBps:     round1(5.5 + wave*1.9),
			DiskReadKBps:  round1(2.0 + wave*6.0),
			DiskWriteKBps: round1(18.0 + wave*14.0 + ioSpike),
		})
	}
}

func (c *Collector) seedDemoSmartHistory() {
	now := time.Now()
	c.smartHistory = make([]SmartHistoryPoint, 0, 14)
	for i := 13; i >= 0; i-- {
		d := now.AddDate(0, 0, -i)
		c.smartHistory = append(c.smartHistory, SmartHistoryPoint{
			Date:           d.Format("02/01"),
			TempC:          28 + (i % 3),
			LoadCycleCount: 104740 + int64((13-i)*4),
			StartStopCount: 33768 + int64((13-i)/2),
			Reallocated:    0,
			Pending:        0,
		})
	}
}

func (c *Collector) Start(ctx context.Context) {
	c.recordPoint()
	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.recordPoint()
		}
	}
}

func (c *Collector) recordPoint() {
	ov := c.GetOverview()
	sm := c.GetSmart(false)
	memPct := 0.0
	if ov.MemTotalB > 0 {
		memPct = float64(ov.MemUsedB) / float64(ov.MemTotalB) * 100
	}
	now := time.Now()
	pt := HistoryPoint{
		Time:          now.Format("15:04"),
		TS:            now.Unix(),
		CPUPercent:    round1(ov.CPUPercent),
		MemPercent:    round1(memPct),
		SoCTempC:      round1(ov.SoCTempC),
		HDDTempC:      sm.TempC,
		NetRxKBps:     round1(ov.NetRxBps / 1024),
		NetTxKBps:     round1(ov.NetTxBps / 1024),
		DiskReadKBps:  round1(ov.DiskReadBps / 1024),
		DiskWriteKBps: round1(ov.DiskWriteBps / 1024),
	}

	c.mu.Lock()
	c.history = append(c.history, pt)
	if len(c.history) > 1440 {
		c.history = c.history[len(c.history)-1440:]
	}
	c.saveJSONFileLocked(c.historyPath(), c.history)

	if sm.Error == "" && sm.Model != "" {
		today := now.Format("02/01")
		var lc, ss, ra, pd int64
		for _, a := range sm.Attributes {
			switch a.Name {
			case "Load_Cycle_Count":
				lc = a.RawValue
			case "Start_Stop_Count":
				ss = a.RawValue
			case "Reallocated_Sector_Ct":
				ra = a.RawValue
			case "Current_Pending_Sector":
				pd = a.RawValue
			}
		}
		entry := SmartHistoryPoint{
			Date:           today,
			TempC:          sm.TempC,
			LoadCycleCount: lc,
			StartStopCount: ss,
			Reallocated:    ra,
			Pending:        pd,
		}
		if n := len(c.smartHistory); n > 0 && c.smartHistory[n-1].Date == today {
			c.smartHistory[n-1] = entry
		} else {
			c.smartHistory = append(c.smartHistory, entry)
			if len(c.smartHistory) > 180 {
				c.smartHistory = c.smartHistory[len(c.smartHistory)-180:]
			}
		}
		c.saveJSONFileLocked(c.smartHistoryPath(), c.smartHistory)
	}
	c.mu.Unlock()
}

func (c *Collector) GetHistory(rangeStr string) []HistoryPoint {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if len(c.history) == 0 {
		return []HistoryPoint{}
	}
	var dur time.Duration
	switch rangeStr {
	case "1h":
		dur = time.Hour
	case "6h":
		dur = 6 * time.Hour
	default:
		dur = 24 * time.Hour
	}
	cutoff := time.Now().Add(-dur).Unix()
	var out []HistoryPoint
	for _, pt := range c.history {
		if pt.TS >= cutoff {
			out = append(out, pt)
		}
	}
	if len(out) == 0 {
		out = make([]HistoryPoint, len(c.history))
		copy(out, c.history)
	}
	return out
}

func (c *Collector) GetOverview() SystemOverview {
	if runtime.GOOS != "linux" {
		return demoOverview()
	}
	host, _ := os.Hostname()
	memT, memU, swapT, swapU := readMeminfo()
	cpuPct := c.readCPUPercent()
	rx, tx := c.readNetRates()
	dRead, dWrite := c.readDiskIORates("sda")
	hddMounted := isMountpoint(c.cfg.MountPoint)

	disks := []DiskInfo{
		readDiskStat("eMMC Root", "/", "/dev/mmcblk2p2"),
	}
	if hddMounted {
		disks = append(disks, readDiskStat("HDD Storage", c.cfg.MountPoint, "/dev/sda1"))
	}

	return SystemOverview{
		DemoMode:     false,
		Timestamp:    time.Now(),
		Hostname:     host,
		OS:           readOSPrettyName(),
		Kernel:       readTrim("/proc/sys/kernel/osrelease"),
		Arch:         runtime.GOARCH,
		UptimeSec:    readUptime(),
		CPUPercent:   round1(cpuPct),
		CPUCores:     runtime.NumCPU(),
		CPUFreqMHz:   readCPUFreqMHz(),
		LoadAvg:      readLoadAvg(),
		SoCTempC:     round1(readSoCTemp()),
		MemTotalB:    memT,
		MemUsedB:     memU,
		SwapTotalB:   swapT,
		SwapUsedB:    swapU,
		Disks:        disks,
		NetRxBps:     rx,
		NetTxBps:     tx,
		DiskReadBps:  dRead,
		DiskWriteBps: dWrite,
		Containers:   c.readDockerContainersCached(),
		Services:     c.readCoreServices(),
		NetworkInfo:  c.readNetworkInfo(),
		LazyInitRun:  isProcRunning("ext4lazyinit"),
		HDDMounted:   hddMounted,
		HDDMountMode: readMountMode(c.cfg.MountPoint),
		USBDriver:    readUSBDriver(),
		USBWatchdog:  c.readUSBWatchdog(),
	}
}

func (c *Collector) readCPUPercent() float64 {
	f, err := os.Open("/proc/stat")
	if err != nil {
		return 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	if !sc.Scan() {
		return 0
	}
	fields := strings.Fields(sc.Text())
	if len(fields) < 5 {
		return 0
	}
	var vals []uint64
	for _, s := range fields[1:] {
		v, _ := strconv.ParseUint(s, 10, 64)
		vals = append(vals, v)
	}
	var total uint64
	for _, v := range vals {
		total += v
	}
	idle := vals[3]
	if len(vals) > 4 {
		idle += vals[4]
	}
	cur := cpuSample{idle: idle, total: total}

	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	if !c.hasCPU {
		c.lastCPU = cur
		c.lastCPUTS = now
		c.hasCPU = true
		return 0
	}
	if now.Sub(c.lastCPUTS) < 2*time.Second {
		return c.lastCPUPct
	}
	if cur.total < c.lastCPU.total || cur.idle < c.lastCPU.idle {
		c.lastCPU = cur
		c.lastCPUTS = now
		return c.lastCPUPct
	}
	dt := cur.total - c.lastCPU.total
	di := cur.idle - c.lastCPU.idle
	c.lastCPU = cur
	c.lastCPUTS = now
	if dt == 0 {
		return c.lastCPUPct
	}
	pct := float64(dt-di) / float64(dt) * 100
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	c.lastCPUPct = pct
	return pct
}

func (c *Collector) readNetRates() (float64, float64) {
	f, err := os.Open("/proc/net/dev")
	if err != nil {
		return 0, 0
	}
	defer f.Close()
	var rx, tx uint64
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.Contains(line, ":") {
			continue
		}
		parts := strings.SplitN(line, ":", 2)
		iface := strings.TrimSpace(parts[0])
		if iface == "lo" || strings.HasPrefix(iface, "veth") || strings.HasPrefix(iface, "docker") || strings.HasPrefix(iface, "br-") {
			continue
		}
		cols := strings.Fields(parts[1])
		if len(cols) >= 9 {
			r, _ := strconv.ParseUint(cols[0], 10, 64)
			t, _ := strconv.ParseUint(cols[8], 10, 64)
			rx += r
			tx += t
		}
	}
	now := time.Now()
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.hasNet {
		c.lastNet = netSample{rx: rx, tx: tx, ts: now}
		c.hasNet = true
		return 0, 0
	}
	secs := now.Sub(c.lastNet.ts).Seconds()
	if secs < 2 {
		return c.lastNetRx, c.lastNetTx
	}
	var dr, dt float64
	if secs > 0 && rx >= c.lastNet.rx && tx >= c.lastNet.tx {
		dr = float64(rx-c.lastNet.rx) / secs
		dt = float64(tx-c.lastNet.tx) / secs
	}
	c.lastNet = netSample{rx: rx, tx: tx, ts: now}
	c.lastNetRx = dr
	c.lastNetTx = dt
	return dr, dt
}

func (c *Collector) readDiskIORates(dev string) (float64, float64) {
	f, err := os.Open("/proc/diskstats")
	if err != nil {
		return 0, 0
	}
	defer f.Close()
	var rSec, wSec uint64
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		cols := strings.Fields(sc.Text())
		if len(cols) >= 10 && cols[2] == dev {
			rSec, _ = strconv.ParseUint(cols[5], 10, 64)
			wSec, _ = strconv.ParseUint(cols[9], 10, 64)
			break
		}
	}
	now := time.Now()
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.hasDiskIO {
		c.lastDiskIO = diskIOSample{readSectors: rSec, writeSectors: wSec, ts: now}
		c.hasDiskIO = true
		return 0, 0
	}
	secs := now.Sub(c.lastDiskIO.ts).Seconds()
	if secs < 2 {
		return c.lastDiskRead, c.lastDiskWrite
	}
	var dr, dw float64
	if secs > 0 && rSec >= c.lastDiskIO.readSectors && wSec >= c.lastDiskIO.writeSectors {
		dr = float64(rSec-c.lastDiskIO.readSectors) * 512 / secs
		dw = float64(wSec-c.lastDiskIO.writeSectors) * 512 / secs
	}
	c.lastDiskIO = diskIOSample{readSectors: rSec, writeSectors: wSec, ts: now}
	c.lastDiskRead = dr
	c.lastDiskWrite = dw
	return dr, dw
}

func (c *Collector) readUSBWatchdog() USBWatchdog {
	c.mu.RLock()
	if time.Now().Before(c.watchdogExpiry) {
		w := c.watchdogCache
		c.mu.RUnlock()
		return w
	}
	c.mu.RUnlock()

	w := USBWatchdog{CheckedAt: time.Now(), LastEvents: []string{}}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "dmesg", "-T").Output()
	if err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			low := strings.ToLower(line)
			if strings.Contains(low, "uas_eh_") || strings.Contains(low, "cmd cmplt err") ||
				(strings.Contains(low, "usb ") && strings.Contains(low, "reset")) {
				w.ResetCount++
				w.LastEvents = append(w.LastEvents, strings.TrimSpace(line))
			} else if strings.Contains(low, "i/o error") && strings.Contains(low, "sda") {
				w.ErrorCount++
				w.LastEvents = append(w.LastEvents, strings.TrimSpace(line))
			}
		}
		if len(w.LastEvents) > 8 {
			w.LastEvents = w.LastEvents[len(w.LastEvents)-8:]
		}
	}

	c.mu.Lock()
	c.watchdogCache = w
	c.watchdogExpiry = time.Now().Add(60 * time.Second)
	c.mu.Unlock()
	return w
}

func readMeminfo() (memTotal, memUsed, swapTotal, swapUsed uint64) {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return
	}
	defer f.Close()
	var memAvail, swapFree uint64
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 2 {
			continue
		}
		v, _ := strconv.ParseUint(fields[1], 10, 64)
		v *= 1024
		switch fields[0] {
		case "MemTotal:":
			memTotal = v
		case "MemAvailable:":
			memAvail = v
		case "SwapTotal:":
			swapTotal = v
		case "SwapFree:":
			swapFree = v
		}
	}
	if memTotal > memAvail {
		memUsed = memTotal - memAvail
	}
	if swapTotal > swapFree {
		swapUsed = swapTotal - swapFree
	}
	return
}

func readUptime() uint64 {
	s := readTrim("/proc/uptime")
	parts := strings.Fields(s)
	if len(parts) == 0 {
		return 0
	}
	v, _ := strconv.ParseFloat(parts[0], 64)
	return uint64(v)
}

func readLoadAvg() [3]float64 {
	var out [3]float64
	parts := strings.Fields(readTrim("/proc/loadavg"))
	for i := 0; i < 3 && i < len(parts); i++ {
		out[i], _ = strconv.ParseFloat(parts[i], 64)
	}
	return out
}

func readSoCTemp() float64 {
	matches, _ := filepath.Glob("/sys/class/thermal/thermal_zone*/temp")
	var best float64
	for _, p := range matches {
		raw := readTrim(p)
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			continue
		}
		if v > 1000 {
			v /= 1000
		}
		if v > best && v < 120 {
			best = v
		}
	}
	return best
}

func readOSPrettyName() string {
	f, err := os.Open("/etc/os-release")
	if err != nil {
		return "Linux"
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "PRETTY_NAME=") {
			return strings.Trim(strings.TrimPrefix(line, "PRETTY_NAME="), `"`)
		}
	}
	return "Linux"
}

func isMountpoint(path string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "mountpoint", "-q", path).Run() == nil
}

func isProcRunning(name string) bool {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if _, err := strconv.Atoi(e.Name()); err != nil {
			continue
		}
		if readTrim(filepath.Join("/proc", e.Name(), "comm")) == name {
			return true
		}
	}
	return false
}

func readUSBDriver() string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "lsusb", "-t").Output()
	if err != nil {
		return "unknown"
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.Contains(line, "Class=Mass Storage") {
			if idx := strings.Index(line, "Driver="); idx >= 0 {
				rest := line[idx+len("Driver="):]
				if comma := strings.Index(rest, ","); comma >= 0 {
					return rest[:comma]
				}
				return strings.TrimSpace(rest)
			}
		}
	}
	return "unknown"
}

func readCPUFreqMHz() int {
	raw := readTrim("/sys/devices/system/cpu/cpu0/cpufreq/scaling_cur_freq")
	if raw == "" {
		return 0
	}
	khz, err := strconv.Atoi(raw)
	if err != nil {
		return 0
	}
	return khz / 1000
}

func readMountMode(mountPoint string) string {
	b, err := os.ReadFile("/proc/mounts")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(b), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 4 && fields[1] == mountPoint {
			for _, opt := range strings.Split(fields[3], ",") {
				if opt == "ro" {
					return "ro"
				}
				if opt == "rw" {
					return "rw"
				}
			}
		}
	}
	return ""
}

func (c *Collector) readDockerContainersCached() []ContainerInfo {
	c.mu.RLock()
	if time.Now().Before(c.dockerExpiry) && c.dockerCache != nil {
		out := make([]ContainerInfo, len(c.dockerCache))
		copy(out, c.dockerCache)
		c.mu.RUnlock()
		return out
	}
	c.mu.RUnlock()

	list := readDockerContainers()
	if len(list) > 0 {
		statsMap := readDockerStats()
		for i := range list {
			if st, ok := statsMap[list[i].Name]; ok {
				list[i].CPUPerc = st[0]
				list[i].MemUsage = st[1]
			}
		}
	}
	c.mu.Lock()
	c.dockerCache = list
	c.dockerExpiry = time.Now().Add(15 * time.Second)
	c.mu.Unlock()
	return list
}

func readDockerStats() map[string][2]string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "docker", "stats", "--no-stream", "--format", "{{.Name}}\t{{.CPUPerc}}\t{{.MemUsage}}").Output()
	res := make(map[string][2]string)
	if err != nil {
		return res
	}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		parts := strings.Split(line, "\t")
		if len(parts) >= 3 {
			res[parts[0]] = [2]string{parts[1], parts[2]}
		}
	}
	return res
}

func (c *Collector) readCoreServices() []ServiceStatus {
	c.mu.RLock()
	if time.Now().Before(c.svcExpiry) && c.svcCache != nil {
		out := make([]ServiceStatus, len(c.svcCache))
		copy(out, c.svcCache)
		c.mu.RUnlock()
		return out
	}
	c.mu.RUnlock()

	units := []string{
		"docker.service",
		"ssh.service",
		"b860h-panel.service",
		"backup-vps-pg.timer",
		"backup-vps-catchup.service",
	}
	list := make([]ServiceStatus, 0, len(units))
	for _, u := range units {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		out, _ := exec.CommandContext(ctx, "systemctl", "is-active", u).Output()
		cancel()
		st := strings.TrimSpace(string(out))
		if st == "" {
			st = "unknown"
		}
		list = append(list, ServiceStatus{Name: u, State: st})
	}
	c.mu.Lock()
	c.svcCache = list
	c.svcExpiry = time.Now().Add(15 * time.Second)
	c.mu.Unlock()
	return list
}

func (c *Collector) readNetworkInfo() NetworkInfo {
	c.mu.RLock()
	if time.Now().Before(c.netInfoExpiry) {
		info := c.netInfoCache
		c.mu.RUnlock()
		return info
	}
	c.mu.RUnlock()

	info := NetworkInfo{IPs: []NetworkIP{}}
	if ifaces, err := net.Interfaces(); err == nil {
		for _, iface := range ifaces {
			if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
				continue
			}
			if strings.HasPrefix(iface.Name, "docker") || strings.HasPrefix(iface.Name, "veth") || strings.HasPrefix(iface.Name, "br-") {
				continue
			}
			addrs, err := iface.Addrs()
			if err != nil {
				continue
			}
			for _, a := range addrs {
				ipNet, ok := a.(*net.IPNet)
				if !ok || ipNet.IP.To4() == nil {
					continue
				}
				ipStr := ipNet.IP.String()
				kind := "lan"
				if strings.HasPrefix(iface.Name, "tailscale") || strings.HasPrefix(ipStr, "100.") {
					kind = "tailscale"
				}
				info.IPs = append(info.IPs, NetworkIP{Iface: iface.Name, IP: ipStr, Kind: kind})
			}
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ping", "-c", "1", "-W", "2", "1.1.1.1").Output()
	if err == nil {
		info.InternetOK = true
		if idx := strings.Index(string(out), "time="); idx >= 0 {
			rest := string(out)[idx+5:]
			fields := strings.Fields(rest)
			if len(fields) > 0 {
				if v, err := strconv.ParseFloat(fields[0], 64); err == nil {
					info.PingMs = round1(v)
				}
			}
		}
	}

	c.mu.Lock()
	c.netInfoCache = info
	c.netInfoExpiry = time.Now().Add(30 * time.Second)
	c.mu.Unlock()
	return info
}

func (c *Collector) readVPSCheck() VPSCheck {
	c.mu.RLock()
	if time.Now().Before(c.vpsExpiry) && !c.vpsCache.CheckedAt.IsZero() {
		v := c.vpsCache
		c.mu.RUnlock()
		return v
	}
	c.mu.RUnlock()

	host, port := readVPSEndpoint(c.cfg.EnvFile)
	vc := VPSCheck{Host: host + ":" + port, CheckedAt: time.Now()}
	if host == "" {
		vc.Error = "VPS_HOST not configured"
	} else {
		start := time.Now()
		conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, port), 3*time.Second)
		if err != nil {
			vc.Error = err.Error()
		} else {
			_ = conn.Close()
			vc.Reachable = true
			vc.LatencyMs = time.Since(start).Milliseconds()
		}
	}

	c.mu.Lock()
	c.vpsCache = vc
	c.vpsExpiry = time.Now().Add(30 * time.Second)
	c.mu.Unlock()
	return vc
}

func readVPSEndpoint(envPath string) (host, port string) {
	port = "22"
	b, err := os.ReadFile(envPath)
	if err != nil {
		return "", port
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "VPS_HOST=") {
			host = strings.Trim(strings.TrimPrefix(line, "VPS_HOST="), `" '`)
		}
		if strings.HasPrefix(line, "VPS_PORT=") {
			p := strings.Trim(strings.TrimPrefix(line, "VPS_PORT="), `" '`)
			if p != "" {
				port = p
			}
		}
	}
	return host, port
}

func readDockerContainers() []ContainerInfo {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "docker", "ps", "-a", "--format", "{{.Names}}\t{{.Image}}\t{{.Status}}\t{{.State}}").Output()
	if err != nil {
		return []ContainerInfo{}
	}
	var list []ContainerInfo
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) >= 4 {
			list = append(list, ContainerInfo{
				Name:   parts[0],
				Image:  parts[1],
				Status: parts[2],
				State:  parts[3],
			})
		}
	}
	return list
}

func (c *Collector) GetDockerLogs(name string, tail int) ([]string, error) {
	if !containerNameRe.MatchString(name) {
		return nil, fmt.Errorf("nama container tidak valid")
	}
	if tail <= 0 || tail > 300 {
		tail = 80
	}
	if runtime.GOOS != "linux" {
		return []string{
			fmt.Sprintf("[DEMO] %s started cleanly", name),
			fmt.Sprintf("[DEMO] listening and reporting metrics for b860h-server"),
			fmt.Sprintf("[DEMO] heartbeat OK at %s", time.Now().Format("15:04:05")),
		}, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "docker", "logs", "--tail", strconv.Itoa(tail), name).CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("%s: %s", err.Error(), strings.TrimSpace(string(out)))
	}
	lines := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	return lines, nil
}

func (c *Collector) RestartDocker(name string) error {
	if !containerNameRe.MatchString(name) {
		return fmt.Errorf("nama container tidak valid")
	}
	if runtime.GOOS != "linux" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "docker", "restart", name).Run()
}

func (c *Collector) GetSmart(force bool) SmartReport {
	c.mu.RLock()
	histCopy := make([]SmartHistoryPoint, len(c.smartHistory))
	copy(histCopy, c.smartHistory)
	c.mu.RUnlock()

	if runtime.GOOS != "linux" {
		rep := demoSmart()
		rep.History = histCopy
		return rep
	}

	c.mu.RLock()
	if !force && time.Now().Before(c.smartExpiry) && c.smartCache.Device != "" {
		res := c.smartCache
		res.History = histCopy
		c.mu.RUnlock()
		return res
	}
	c.mu.RUnlock()

	rep := SmartReport{
		CheckedAt: time.Now(),
		Device:    c.cfg.SmartDevice,
		History:   histCopy,
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "smartctl", "-a", "-j", "-d", "sat", c.cfg.SmartDevice).Output()
	if len(out) == 0 {
		if err != nil {
			rep.Error = err.Error()
		}
		return rep
	}

	var parsed struct {
		ModelName    string `json:"model_name"`
		SerialNumber string `json:"serial_number"`
		RotationRate int    `json:"rotation_rate"`
		UserCapacity struct {
			Bytes uint64 `json:"bytes"`
		} `json:"user_capacity"`
		SmartStatus struct {
			Passed bool `json:"passed"`
		} `json:"smart_status"`
		Temperature struct {
			Current int `json:"current"`
		} `json:"temperature"`
		PowerOnTime struct {
			Hours int64 `json:"hours"`
		} `json:"power_on_time"`
		PowerCycleCount  int64 `json:"power_cycle_count"`
		AtaSmartErrorLog struct {
			Summary struct {
				Count int `json:"count"`
			} `json:"summary"`
		} `json:"ata_smart_error_log"`
		AtaSmartAttributes struct {
			Table []struct {
				ID     int    `json:"id"`
				Name   string `json:"name"`
				Value  int    `json:"value"`
				Worst  int    `json:"worst"`
				Thresh int    `json:"thresh"`
				Raw    struct {
					Value  int64  `json:"value"`
					String string `json:"string"`
				} `json:"raw"`
			} `json:"table"`
		} `json:"ata_smart_attributes"`
		AtaSmartData struct {
			SelfTest struct {
				Status struct {
					Value            int    `json:"value"`
					String           string `json:"string"`
					RemainingPercent int    `json:"remaining_percent"`
				} `json:"status"`
			} `json:"self_test"`
		} `json:"ata_smart_data"`
		AtaSmartSelfTestLog struct {
			Standard struct {
				Table []struct {
					Type struct {
						String string `json:"string"`
					} `json:"type"`
					Status struct {
						String           string `json:"string"`
						RemainingPercent int    `json:"remaining_percent"`
					} `json:"status"`
					LifetimeHours int `json:"lifetime_hours"`
				} `json:"table"`
			} `json:"standard"`
		} `json:"ata_smart_self_test_log"`
	}

	if jsonErr := json.Unmarshal(out, &parsed); jsonErr != nil {
		rep.Error = jsonErr.Error()
		return rep
	}

	rep.Model = parsed.ModelName
	rep.Serial = parsed.SerialNumber
	rep.CapacityB = parsed.UserCapacity.Bytes
	rep.RPM = parsed.RotationRate
	rep.Passed = parsed.SmartStatus.Passed
	rep.TempC = parsed.Temperature.Current
	rep.PowerOnHrs = parsed.PowerOnTime.Hours
	rep.PowerCycles = parsed.PowerCycleCount
	rep.ErrorCount = parsed.AtaSmartErrorLog.Summary.Count

	for _, a := range parsed.AtaSmartAttributes.Table {
		sev, note := classifySmartAttr(a.Name, a.Raw.Value)
		rep.Attributes = append(rep.Attributes, SmartAttribute{
			ID:        a.ID,
			Name:      a.Name,
			Value:     a.Value,
			Worst:     a.Worst,
			Threshold: a.Thresh,
			RawValue:  a.Raw.Value,
			RawString: a.Raw.String,
			Severity:  sev,
			Note:      note,
		})
	}
	for i, t := range parsed.AtaSmartSelfTestLog.Standard.Table {
		rep.SelfTests = append(rep.SelfTests, SelfTestEntry{
			Num:         i + 1,
			Description: t.Type.String,
			Status:      t.Status.String,
			Remaining:   t.Status.RemainingPercent,
			LifetimeHrs: t.LifetimeHours,
		})
	}

	stStatus := parsed.AtaSmartData.SelfTest.Status
	if stStatus.Value >= 240 && stStatus.Value <= 255 || strings.Contains(strings.ToLower(stStatus.String), "in progress") {
		rep.ActiveTest = &SmartActiveTest{
			Running:   true,
			Status:    stStatus.String,
			Remaining: stStatus.RemainingPercent,
		}
	}

	c.mu.Lock()
	c.smartCache = rep
	c.smartExpiry = time.Now().Add(60 * time.Second)
	c.mu.Unlock()
	return rep
}

func (c *Collector) StartSmartTest(kind string) error {
	if kind != "short" && kind != "long" {
		return fmt.Errorf("invalid self-test type (use 'short' or 'long')")
	}
	if runtime.GOOS != "linux" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "smartctl", "-t", kind, "-d", "sat", c.cfg.SmartDevice).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s", strings.TrimSpace(string(out)))
	}
	c.mu.Lock()
	c.smartExpiry = time.Time{}
	c.mu.Unlock()
	return nil
}

func (c *Collector) AbortSmartTest() error {
	if runtime.GOOS != "linux" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "smartctl", "-X", "-d", "sat", c.cfg.SmartDevice).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s", strings.TrimSpace(string(out)))
	}
	c.mu.Lock()
	c.smartExpiry = time.Time{}
	c.mu.Unlock()
	return nil
}

func classifySmartAttr(name string, raw int64) (string, string) {
	switch name {
	case "Reallocated_Sector_Ct", "Current_Pending_Sector", "Offline_Uncorrectable", "Reallocated_Event_Count", "Spin_Retry_Count":
		if raw > 0 {
			return "warn", "Perlu perhatian: indikator sektor bermasalah bertambah"
		}
		return "ok", "Sehat (0 error)"
	case "Load_Cycle_Count":
		if raw > 50000 {
			return "watch", "Parkir head tinggi (khas WD Blue Mobile), pantau trennya"
		}
		return "ok", ""
	case "Start_Stop_Count":
		if raw > 20000 {
			return "watch", "Riwayat siklus spindel cukup tinggi"
		}
		return "ok", ""
	case "Temperature_Celsius":
		if raw >= 48 {
			return "warn", "Suhu HDD cukup tinggi"
		}
		if raw >= 42 {
			return "watch", "Hangat, pastikan ventilasi cukup"
		}
		return "ok", "Suhu aman"
	default:
		return "ok", ""
	}
}

func (c *Collector) GetBackups() BackupReport {
	if runtime.GOOS != "linux" {
		return c.demoBackups()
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
		rep.Logs = readLastLines(c.cfg.BackupLog, 40)
	}

	active, nextRun, lastRun := readTimerStatus(c.cfg.TimerUnit)
	rep.TimerActive = active
	rep.NextRun = nextRun
	rep.LastRun = lastRun
	rep.VPSCheck = c.readVPSCheck()
	return rep
}

func (c *Collector) UpdateBackupConfig(onCalendar string, dailyKeep, weeklyKeep int) error {
	onCalendar = strings.TrimSpace(onCalendar)
	if !onCalendarRe.MatchString(onCalendar) {
		return fmt.Errorf("format OnCalendar tidak valid (contoh: *-*-* 00,12,18:00:00)")
	}
	if dailyKeep < 1 || dailyKeep > 365 || weeklyKeep < 1 || weeklyKeep > 365 {
		return fmt.Errorf("retensi harus antara 1 sampai 365 hari")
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
		return fmt.Errorf("daemon-reload gagal: %s", strings.TrimSpace(string(out)))
	}
	if out, err := exec.CommandContext(ctx, "systemctl", "restart", c.cfg.TimerUnit).CombinedOutput(); err != nil {
		return fmt.Errorf("restart timer gagal: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

func updateKeyValueFile(path string, updates map[string]string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	lines := strings.Split(string(b), "\n")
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
	return os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o600)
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
		return "Harian 02:00 WIB"
	case "*-*-* 00/6:00:00":
		return "Setiap 6 jam"
	default:
		return onCal
	}
}

func (c *Collector) VerifyBackup(tier, name string) (bool, string) {
	if tier != "daily" && tier != "weekly" {
		return false, "tier tidak valid"
	}
	base := filepath.Base(name)
	if !strings.HasSuffix(base, ".sql.zst") || strings.Contains(base, "..") {
		return false, "nama file tidak valid"
	}
	if runtime.GOOS != "linux" {
		return true, "[DEMO] zstd integrity check OK — arsip valid"
	}
	full := filepath.Join(c.cfg.BackupRoot, tier, base)
	if _, err := os.Stat(full); err != nil {
		return false, "file tidak ditemukan"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "zstd", "-t", full).CombinedOutput()
	if err != nil {
		return false, fmt.Sprintf("GAGAL: %s", strings.TrimSpace(string(out)))
	}
	return true, fmt.Sprintf("VALID: %s lolos uji integritas zstd", base)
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

func (c *Collector) GetQuickLinks() []QuickLink {
	b, err := os.ReadFile(c.linksPath())
	if err == nil {
		var links []QuickLink
		if err := json.Unmarshal(b, &links); err == nil && len(links) > 0 {
			return links
		}
	}
	return []QuickLink{
		{Label: "Beszel", URL: "http://b860h-server:8090"},
		{Label: "Uptime Kuma", URL: "http://b860h-server:3001"},
	}
}

func (c *Collector) SaveQuickLinks(links []QuickLink) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.saveJSONFileLocked(c.linksPath(), links)
	return nil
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
	b, err := os.ReadFile(path)
	if err != nil {
		return []string{}
	}
	var lines []string
	sc := bufio.NewScanner(bytes.NewReader(b))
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
		return fmt.Errorf("%s tidak ter-mount", c.cfg.MountPoint)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "systemctl", "start", "--no-block", c.cfg.ServiceUnit).Run()
}

func readTrim(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func round1(v float64) float64 {
	return float64(int(v*10+0.5)) / 10
}

func demoOverview() SystemOverview {
	return SystemOverview{
		DemoMode:     true,
		Timestamp:    time.Now(),
		Hostname:     "b860h-server",
		OS:           "Armbian Debian Trixie",
		Kernel:       "6.12.120-ophub",
		Arch:         "arm64",
		UptimeSec:    19440,
		CPUPercent:   14.2,
		CPUCores:     4,
		CPUFreqMHz:   1200,
		LoadAvg:      [3]float64{0.34, 0.28, 0.21},
		SoCTempC:     48.5,
		MemTotalB:    2048 * 1024 * 1024,
		MemUsedB:     680 * 1024 * 1024,
		SwapTotalB:   1945 * 1024 * 1024,
		SwapUsedB:    42 * 1024 * 1024,
		HDDMounted:   true,
		HDDMountMode: "rw",
		LazyInitRun:  false,
		USBDriver:    "usb-storage",
		NetRxBps:     28400,
		NetTxBps:     11200,
		DiskReadBps:  4200,
		DiskWriteBps: 18500,
		NetworkInfo: NetworkInfo{
			IPs: []NetworkIP{
				{Iface: "eth0", IP: "192.168.1.50", Kind: "lan"},
				{Iface: "tailscale0", IP: "100.95.63.76", Kind: "tailscale"},
			},
			InternetOK: true,
			PingMs:     18.4,
		},
		Services: []ServiceStatus{
			{Name: "docker.service", State: "active"},
			{Name: "ssh.service", State: "active"},
			{Name: "b860h-panel.service", State: "active"},
			{Name: "backup-vps-pg.timer", State: "active"},
			{Name: "backup-vps-catchup.service", State: "inactive"},
		},
		USBWatchdog: USBWatchdog{
			CheckedAt:  time.Now(),
			ResetCount: 0,
			ErrorCount: 0,
			LastEvents: []string{},
		},
		Disks: []DiskInfo{
			{Label: "eMMC Root", MountPoint: "/", Device: "/dev/mmcblk2p2", TotalB: 6442450944, UsedB: 3650722201, FreeB: 2791728743, Percent: 56.7},
			{Label: "HDD Storage", MountPoint: "/mnt/storage", Device: "/dev/sda1", TotalB: 491773788160, UsedB: 31457280, FreeB: 486405046272, Percent: 0.1},
		},
		Containers: []ContainerInfo{
			{Name: "beszel", Image: "henrygd/beszel:latest", Status: "Up 53 minutes", State: "running", CPUPerc: "0.4%", MemUsage: "28.4MiB / 1.9GiB"},
			{Name: "beszel-agent", Image: "henrygd/beszel-agent:latest", Status: "Up 53 minutes", State: "running", CPUPerc: "0.2%", MemUsage: "14.1MiB / 1.9GiB"},
			{Name: "uptime-kuma", Image: "louislam/uptime-kuma:2-slim", Status: "Up 53 minutes (healthy)", State: "running", CPUPerc: "1.3%", MemUsage: "142MiB / 1.9GiB"},
		},
	}
}

func demoSmart() SmartReport {
	return SmartReport{
		DemoMode:    true,
		CheckedAt:   time.Now(),
		Device:      "/dev/sda",
		Model:       "WDC WD5000LPVX-22V0TT0",
		Serial:      "WD-WX11A650L8AT",
		CapacityB:   500107862016,
		RPM:         5400,
		Passed:      true,
		TempC:       29,
		PowerOnHrs:  1906,
		PowerCycles: 1833,
		ErrorCount:  0,
		Attributes: []SmartAttribute{
			{ID: 4, Name: "Start_Stop_Count", Value: 67, Worst: 67, Threshold: 0, RawValue: 33774, RawString: "33774", Severity: "watch", Note: "Riwayat siklus spindel cukup tinggi"},
			{ID: 5, Name: "Reallocated_Sector_Ct", Value: 200, Worst: 200, Threshold: 140, RawValue: 0, RawString: "0", Severity: "ok", Note: "Sehat (0 error)"},
			{ID: 10, Name: "Spin_Retry_Count", Value: 100, Worst: 100, Threshold: 0, RawValue: 0, RawString: "0", Severity: "ok", Note: "Sehat (0 error)"},
			{ID: 193, Name: "Load_Cycle_Count", Value: 166, Worst: 166, Threshold: 0, RawValue: 104784, RawString: "104784", Severity: "watch", Note: "Parkir head tinggi (khas WD Blue Mobile), pantau trennya"},
			{ID: 194, Name: "Temperature_Celsius", Value: 114, Worst: 97, Threshold: 0, RawValue: 29, RawString: "29", Severity: "ok", Note: "Suhu aman"},
			{ID: 196, Name: "Reallocated_Event_Count", Value: 200, Worst: 200, Threshold: 0, RawValue: 0, RawString: "0", Severity: "ok", Note: "Sehat (0 error)"},
			{ID: 197, Name: "Current_Pending_Sector", Value: 200, Worst: 200, Threshold: 0, RawValue: 0, RawString: "0", Severity: "ok", Note: "Sehat (0 error)"},
			{ID: 198, Name: "Offline_Uncorrectable", Value: 100, Worst: 253, Threshold: 0, RawValue: 0, RawString: "0", Severity: "ok", Note: "Sehat (0 error)"},
		},
		SelfTests: []SelfTestEntry{
			{Num: 1, Description: "Extended offline", Status: "Interrupted (host reset)", Remaining: 90, LifetimeHrs: 1906},
			{Num: 2, Description: "Extended offline", Status: "Interrupted (host reset)", Remaining: 90, LifetimeHrs: 1905},
			{Num: 3, Description: "Short offline", Status: "Completed without error", Remaining: 0, LifetimeHrs: 1903},
		},
	}
}

func (c *Collector) demoBackups() BackupReport {
	now := time.Now()
	c.mu.RLock()
	onCal := c.demoOnCalendar
	dk := c.demoDailyKeep
	wk := c.demoWeeklyKeep
	c.mu.RUnlock()

	files := []BackupFile{
		{Name: "adora_dev_2026-12-26_201841.sql.zst", Tier: "daily", SizeB: 3145728, ModTime: now.Add(-12 * time.Minute)},
		{Name: "adora_dev_2026-12-26_120014.sql.zst", Tier: "daily", SizeB: 3040870, ModTime: now.Add(-8 * time.Hour)},
		{Name: "adora_dev_2026-12-26_000105.sql.zst", Tier: "daily", SizeB: 2988441, ModTime: now.Add(-20 * time.Hour)},
		{Name: "adora_dev_2026-12-25_180022.sql.zst", Tier: "daily", SizeB: 2936012, ModTime: now.Add(-26 * time.Hour)},
		{Name: "adora_dev_2026-12-20_000048.sql.zst", Tier: "weekly", SizeB: 2726297, ModTime: now.Add(-6 * 24 * time.Hour)},
	}
	var trend []BackupTrendPoint
	var total int64
	var dCnt, wCnt int
	for i := len(files) - 1; i >= 0; i-- {
		f := files[i]
		total += f.SizeB
		if f.Tier == "daily" {
			dCnt++
		} else {
			wCnt++
		}
		trend = append(trend, BackupTrendPoint{
			Time:   f.ModTime.Format("02/01 15:04"),
			Name:   f.Name,
			SizeMB: round1(float64(f.SizeB) / (1024 * 1024)),
			Tier:   f.Tier,
		})
	}
	return BackupReport{
		DemoMode:      true,
		CheckedAt:     now,
		DBName:        "adora_dev",
		HDDMounted:    true,
		TimerActive:   true,
		OnCalendar:    onCal,
		ScheduleLabel: formatScheduleLabel(onCal),
		NextRun:       "Sun 2026-12-27 00:01:12 WIB",
		LastRun:       "Sat 2026-12-26 20:18:41 WIB",
		DailyKeepDays: dk,
		WeeklyKeepDay: wk,
		TotalSizeB:    total,
		DailyCount:    dCnt,
		WeeklyCount:   wCnt,
		Files:         files,
		Trend:         trend,
		VPSCheck:      VPSCheck{Reachable: true, LatencyMs: 42, Host: "vps:3030", CheckedAt: now},
		Logs: []string{
			"[2026-12-25 18:00:24] OK adora_dev size=2,8M dur=2s free=453G",
			"[2026-12-26 00:01:07] OK adora_dev size=2,9M dur=2s free=453G",
			"[2026-12-26 12:00:16] OK adora_dev size=2,9M dur=2s free=453G",
			"[2026-12-26 20:18:43] OK adora_dev size=3,0M dur=2s free=453G",
		},
	}
}

func demoTelegramLogs() []TelegramLogEntry {
	return []TelegramLogEntry{
		{Time: "2026-12-26 20:18:43", Type: "backup", Status: "ok", Message: "Backup VPS SUKSES · adora_dev (3,0M, 2s, sisa HDD 453G)"},
		{Time: "2026-12-26 12:00:16", Type: "backup", Status: "ok", Message: "Backup VPS SUKSES · adora_dev (2,9M, 2s, sisa HDD 453G)"},
		{Time: "2026-12-26 00:01:07", Type: "backup", Status: "ok", Message: "Backup VPS SUKSES · adora_dev (2,9M, 2s, sisa HDD 453G)"},
	}
}
