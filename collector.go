package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const AppVersion = "2.1.0"

type SystemOverview struct {
	DemoMode     bool            `json:"demo_mode"`
	Timestamp    time.Time       `json:"timestamp"`
	Hostname     string          `json:"hostname"`
	OS           string          `json:"os"`
	Kernel       string          `json:"kernel"`
	Arch         string          `json:"arch"`
	AgentVersion string          `json:"agent_version,omitempty"`
	UptimeSec    uint64          `json:"uptime_sec"`
	CPUPercent    float64         `json:"cpu_percent"`
	CPUCores      int             `json:"cpu_cores"`
	CPUFreqMHz    int             `json:"cpu_freq_mhz"`
	CPUPerCore    []float64       `json:"cpu_per_core,omitempty"`
	CPUModel      string          `json:"cpu_model,omitempty"`
	LoadAvg       [3]float64      `json:"load_avg"`
	SoCTempC      float64         `json:"soc_temp_c"`
	MemTotalB     uint64          `json:"mem_total_b"`
	MemUsedB      uint64          `json:"mem_used_b"`
	MemAvailB     uint64          `json:"mem_avail_b,omitempty"`
	MemCachedB    uint64          `json:"mem_cached_b,omitempty"`
	SwapTotalB    uint64          `json:"swap_total_b"`
	SwapUsedB     uint64          `json:"swap_used_b"`
	Disks         []DiskInfo      `json:"disks"`
	NetRxBps      float64         `json:"net_rx_bps"`
	NetTxBps      float64         `json:"net_tx_bps"`
	ActiveSockets int             `json:"active_sockets,omitempty"`
	DiskReadBps  float64         `json:"disk_read_bps"`
	DiskWriteBps float64         `json:"disk_write_bps"`
	Containers   []ContainerInfo `json:"containers"`
	Services     []ServiceStatus `json:"services"`
	TopProcesses []ProcessInfo   `json:"top_processes,omitempty"`
	NetworkInfo  NetworkInfo     `json:"network_info"`
	LazyInitRun  bool            `json:"lazy_init_running"`
	HDDMounted   bool            `json:"hdd_mounted"`
	HDDMountMode string          `json:"hdd_mount_mode"`
	USBDriver    string          `json:"usb_driver"`
	USBWatchdog  USBWatchdog     `json:"usb_watchdog"`
}

type ProcessInfo struct {
	PID     int     `json:"pid"`
	User    string  `json:"user"`
	CPUPct  float64 `json:"cpu_percent"`
	MemPct  float64 `json:"mem_percent"`
	MemRSSB uint64  `json:"mem_rss_b"`
	Command string  `json:"command"`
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
	FSType     string  `json:"fs_type,omitempty"`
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
	Time          string  `json:"time"`
	TS            int64   `json:"ts"`
	CPUPercent    float64 `json:"cpu_percent"`
	MemPercent    float64 `json:"mem_percent"`
	SoCTempC      float64 `json:"soc_temp_c"`
	HDDTempC      int     `json:"hdd_temp_c"`
	NetRxKBps     float64 `json:"net_rx_kbps"`
	NetTxKBps     float64 `json:"net_tx_kbps"`
	DiskReadKBps  float64 `json:"disk_read_kbps"`
	DiskWriteKBps float64 `json:"disk_write_kbps"`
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
	LastBackupAge int                `json:"last_backup_age_hours"`
	BackupStale   bool               `json:"backup_stale"`
	Files         []BackupFile       `json:"files"`
	Trend         []BackupTrendPoint `json:"trend"`
	Logs          []string           `json:"logs"`
	VPSCheck      VPSCheck           `json:"vps_check"`
}

type TelegramLogEntry struct {
	Time    string `json:"time"`
	Type    string `json:"type"`   // backup, alert, test, digest, recovery
	Status  string `json:"status"` // ok, fail, warn
	Message string `json:"message"`
}

type QuickLink struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

type ProbeResult struct {
	Target    string    `json:"target"`
	Kind      string    `json:"kind"`
	OK        bool      `json:"ok"`
	State     string    `json:"state"`
	LatencyMs int64     `json:"latency_ms"`
	CheckedAt time.Time `json:"checked_at"`
	Error     string    `json:"error,omitempty"`
}

type Config struct {
	ListenAddr  string
	DataDir     string
	MountPoint  string
	BackupRoot  string
	BackupLog   string
	TelegramLog string
	EnvFile     string
	TimerPath   string
	SmartDevice string
	TimerUnit   string
	ServiceUnit string
	DBName      string
	DailyKeep   int
	WeeklyKeep  int
	PanelToken  string
	Services    []string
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
	lastCoreCPU    []cpuSample
	hasCPU         bool
	lastCPUPct     float64
	lastCorePct    []float64
	lastCPUTS      time.Time
	cpuModel       string
	lastNet        netSample
	hasNet         bool
	lastNetRx      float64
	lastNetTx      float64
	lastDiskIO     diskIOSample
	hasDiskIO      bool
	lastDiskRead   float64
	lastDiskWrite  float64
	history        []HistoryPoint
	history7d      []HistoryPoint
	smartHistory   []SmartHistoryPoint
	smartCache     SmartReport
	smartExpiry    time.Time
	watchdogCache  USBWatchdog
	watchdogExpiry time.Time
	dockerCache    []ContainerInfo
	dockerExpiry   time.Time
	svcCache       []ServiceStatus
	svcExpiry      time.Time
	procCache      []ProcessInfo
	procExpiry     time.Time
	netInfoCache   NetworkInfo
	netInfoExpiry  time.Time
	vpsCache       VPSCheck
	vpsExpiry      time.Time
	serviceUnits   []string
	demoOnCalendar string
	demoDailyKeep  int
	demoWeeklyKeep int
	demoDeleted    map[string]bool
	demoContainers map[string]string
}

var (
	containerNameRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)
	serviceUnitRe   = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.@-]*\.(service|timer)$`)
	onCalendarRe    = regexp.MustCompile(`^([A-Za-z]{3} +)?[\d*,/-]+ +[\d*,/-]+:[\d*,/-]+:[\d*,/-]+$`)
)

func NewCollector(cfg Config) *Collector {
	c := &Collector{
		cfg:            cfg,
		cpuModel:       readCPUModel(),
		demoOnCalendar: "*-*-* 00,12,18:00:00",
		demoDailyKeep:  cfg.DailyKeep,
		demoWeeklyKeep: cfg.WeeklyKeep,
		demoDeleted:    make(map[string]bool),
		demoContainers: make(map[string]string),
	}
	c.loadHistory()
	c.loadSmartHistory()
	c.loadServiceUnits()
	return c
}

func (c *Collector) historyPath() string {
	return filepath.Join(c.cfg.DataDir, "metrics-history.json")
}

func (c *Collector) history7dPath() string {
	return filepath.Join(c.cfg.DataDir, "metrics-history-7d.json")
}

func (c *Collector) smartHistoryPath() string {
	return filepath.Join(c.cfg.DataDir, "smart-history.json")
}

func (c *Collector) linksPath() string {
	return filepath.Join(c.cfg.DataDir, "links.json")
}

func (c *Collector) servicesPath() string {
	return filepath.Join(c.cfg.DataDir, "services.json")
}

func (c *Collector) loadHistory() {
	if b, err := os.ReadFile(c.historyPath()); err == nil {
		var pts []HistoryPoint
		if err := json.Unmarshal(b, &pts); err == nil && len(pts) > 0 {
			c.history = pts
		}
	}
	if len(c.history) == 0 && runtime.GOOS != "linux" {
		c.seedDemoHistory()
	}
	if b, err := os.ReadFile(c.history7dPath()); err == nil {
		var pts7d []HistoryPoint
		if err := json.Unmarshal(b, &pts7d); err == nil && len(pts7d) > 0 {
			c.history7d = pts7d
		}
	}
	if len(c.history7d) == 0 && runtime.GOOS != "linux" {
		c.seedDemoHistory7d()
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

	pt7d := pt
	pt7d.Time = now.Format("02/01 15:04")
	if c.appendHistory7dLocked(pt7d) {
		c.saveJSONFileLocked(c.history7dPath(), c.history7d)
	}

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

const (
	history7dMaxPoints   = 336
	history7dIntervalSec = 1800
)

func (c *Collector) appendHistory7dLocked(pt HistoryPoint) bool {
	if n := len(c.history7d); n > 0 && pt.TS-c.history7d[n-1].TS < history7dIntervalSec {
		return false
	}
	c.history7d = append(c.history7d, pt)
	if len(c.history7d) > history7dMaxPoints {
		c.history7d = c.history7d[len(c.history7d)-history7dMaxPoints:]
	}
	return true
}

func (c *Collector) GetHistory(rangeStr string) []HistoryPoint {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if rangeStr == "7d" {
		if len(c.history7d) >= 2 {
			cutoff := time.Now().Add(-7 * 24 * time.Hour).Unix()
			var out []HistoryPoint
			for _, pt := range c.history7d {
				if pt.TS >= cutoff {
					out = append(out, pt)
				}
			}
			if len(out) > 0 {
				return out
			}
			out = make([]HistoryPoint, len(c.history7d))
			copy(out, c.history7d)
			return out
		}
		if len(c.history) == 0 {
			return []HistoryPoint{}
		}
		out := make([]HistoryPoint, len(c.history))
		copy(out, c.history)
		return out
	}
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
		return c.demoOverview()
	}
	host, _ := os.Hostname()
	memT, memU, memAvail, memCached, swapT, swapU := readMeminfo()
	cpuPct, corePcts := c.readCPUStats()
	rx, tx := c.readNetRates()
	dRead, dWrite := c.readDiskIORates("sda")
	hddMounted := isMountpoint(c.cfg.MountPoint)
	mountFS := readMountFSTypes()

	rootDisk := readDiskStat("eMMC Root", "/", "/dev/mmcblk2p2")
	rootDisk.FSType = mountFS["/"]
	disks := []DiskInfo{rootDisk}
	if hddMounted {
		hddDisk := readDiskStat("HDD Storage", c.cfg.MountPoint, "/dev/sda1")
		hddDisk.FSType = mountFS[c.cfg.MountPoint]
		disks = append(disks, hddDisk)
	}

	return SystemOverview{
		DemoMode:      false,
		Timestamp:     time.Now(),
		Hostname:      host,
		OS:            readOSPrettyName(),
		Kernel:        readTrim("/proc/sys/kernel/osrelease"),
		Arch:          runtime.GOARCH,
		AgentVersion:  AppVersion,
		UptimeSec:     readUptime(),
		CPUPercent:    round1(cpuPct),
		CPUCores:      runtime.NumCPU(),
		CPUFreqMHz:    readCPUFreqMHz(),
		CPUPerCore:    corePcts,
		CPUModel:      c.cpuModel,
		LoadAvg:       readLoadAvg(),
		SoCTempC:      round1(readSoCTemp()),
		MemTotalB:     memT,
		MemUsedB:      memU,
		MemAvailB:     memAvail,
		MemCachedB:    memCached,
		SwapTotalB:    swapT,
		SwapUsedB:     swapU,
		Disks:         disks,
		NetRxBps:      rx,
		NetTxBps:      tx,
		ActiveSockets: readSockstat(),
		DiskReadBps:   dRead,
		DiskWriteBps:  dWrite,
		Containers:    c.readDockerContainersCached(),
		Services:      c.readCoreServices(),
		TopProcesses:  c.readTopProcessesCached(),
		NetworkInfo:   c.readNetworkInfo(),
		LazyInitRun:   isProcRunning("ext4lazyinit"),
		HDDMounted:    hddMounted,
		HDDMountMode:  readMountMode(c.cfg.MountPoint),
		USBDriver:     readUSBDriver(),
		USBWatchdog:   c.readUSBWatchdog(),
	}
}

func parseCPULine(fields []string) (cpuSample, bool) {
	if len(fields) < 5 {
		return cpuSample{}, false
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
	return cpuSample{idle: idle, total: total}, true
}

func parseProcStatCores(content string) (cpuSample, []cpuSample) {
	var agg cpuSample
	var cores []cpuSample
	for _, line := range strings.Split(content, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 || !strings.HasPrefix(fields[0], "cpu") {
			continue
		}
		sample, ok := parseCPULine(fields)
		if !ok {
			continue
		}
		if fields[0] == "cpu" {
			agg = sample
		} else if len(fields[0]) > 3 && fields[0][3] >= '0' && fields[0][3] <= '9' {
			cores = append(cores, sample)
		}
	}
	return agg, cores
}

func calcCPUDiff(prev, cur cpuSample) float64 {
	if cur.total <= prev.total || cur.idle < prev.idle {
		return 0
	}
	dt := cur.total - prev.total
	di := cur.idle - prev.idle
	if dt == 0 {
		return 0
	}
	pct := float64(dt-di) / float64(dt) * 100
	if pct < 0 {
		return 0
	}
	if pct > 100 {
		return 100
	}
	return round1(pct)
}

func (c *Collector) readCPUStats() (float64, []float64) {
	b, err := os.ReadFile("/proc/stat")
	if err != nil {
		return 0, nil
	}
	cur, curCores := parseProcStatCores(string(b))

	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	if !c.hasCPU {
		c.lastCPU = cur
		c.lastCoreCPU = curCores
		c.lastCPUTS = now
		c.hasCPU = true
		return 0, nil
	}
	if now.Sub(c.lastCPUTS) < 2*time.Second {
		cp := make([]float64, len(c.lastCorePct))
		copy(cp, c.lastCorePct)
		return c.lastCPUPct, cp
	}
	if cur.total > c.lastCPU.total && cur.idle >= c.lastCPU.idle {
		c.lastCPUPct = calcCPUDiff(c.lastCPU, cur)
	}
	if len(curCores) > 0 && len(curCores) == len(c.lastCoreCPU) {
		corePcts := make([]float64, len(curCores))
		for i := range curCores {
			corePcts[i] = calcCPUDiff(c.lastCoreCPU[i], curCores[i])
		}
		c.lastCorePct = corePcts
	}
	c.lastCPU = cur
	c.lastCoreCPU = curCores
	c.lastCPUTS = now

	cp := make([]float64, len(c.lastCorePct))
	copy(cp, c.lastCorePct)
	return c.lastCPUPct, cp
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

func readMeminfo() (memTotal, memUsed, memAvail, memCached, swapTotal, swapUsed uint64) {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return
	}
	defer f.Close()
	var swapFree, buffers, cached uint64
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
		case "Buffers:":
			buffers = v
		case "Cached:":
			cached = v
		case "SwapTotal:":
			swapTotal = v
		case "SwapFree:":
			swapFree = v
		}
	}
	memCached = buffers + cached
	if memTotal > memAvail {
		memUsed = memTotal - memAvail
	}
	if swapTotal > swapFree {
		swapUsed = swapTotal - swapFree
	}
	return
}

func parseSockstat(content string) int {
	total := 0
	for _, line := range strings.Split(content, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		if fields[0] == "TCP:" || fields[0] == "UDP:" {
			for i := 1; i+1 < len(fields); i += 2 {
				if fields[i] == "inuse" {
					if v, err := strconv.Atoi(fields[i+1]); err == nil {
						total += v
					}
					break
				}
			}
		}
	}
	return total
}

func readSockstat() int {
	b, err := os.ReadFile("/proc/net/sockstat")
	if err != nil {
		return 0
	}
	return parseSockstat(string(b))
}

func parseMountFSTypes(content string) map[string]string {
	out := make(map[string]string)
	for _, line := range strings.Split(content, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 3 {
			out[fields[1]] = fields[2]
		}
	}
	return out
}

func readMountFSTypes() map[string]string {
	b, err := os.ReadFile("/proc/mounts")
	if err != nil {
		return map[string]string{}
	}
	return parseMountFSTypes(string(b))
}

func readCPUModel() string {
	if m := strings.TrimRight(readTrim("/proc/device-tree/model"), "\x00"); m != "" {
		return m
	}
	f, err := os.Open("/proc/cpuinfo")
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "model name") || strings.HasPrefix(line, "Hardware") {
			if parts := strings.SplitN(line, ":", 2); len(parts) == 2 {
				if val := strings.TrimSpace(parts[1]); val != "" {
					return val
				}
			}
		}
	}
	return ""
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

func (c *Collector) GetVPSCheck() VPSCheck {
	if runtime.GOOS != "linux" {
		return VPSCheck{Reachable: true, LatencyMs: 42, Host: "vps:3030", CheckedAt: time.Now()}
	}
	return c.readVPSCheck()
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

func (c *Collector) ProbeService(kind, target string, allowedIPs []string) (ProbeResult, error) {
	kind = strings.ToLower(strings.TrimSpace(kind))
	target = strings.TrimSpace(target)
	now := time.Now()
	res := ProbeResult{
		Target:    target,
		Kind:      kind,
		CheckedAt: now,
	}

	switch kind {
	case "systemd":
		if !serviceUnitRe.MatchString(target) {
			return res, fmt.Errorf("invalid systemd unit name")
		}
		allowed := false
		for _, u := range c.GetServiceUnits() {
			if u == target {
				allowed = true
				break
			}
		}
		switch target {
		case "docker.service", "ssh.service", "tailscaled.service":
			allowed = true
		}
		if !allowed {
			return res, fmt.Errorf("unit '%s' is not in the monitored allowlist", target)
		}
		if runtime.GOOS != "linux" {
			res.OK = true
			res.State = "active"
			res.LatencyMs = 4
			return res, nil
		}
		start := time.Now()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "systemctl", "is-active", target).Output()
		res.LatencyMs = time.Since(start).Milliseconds()
		state := strings.TrimSpace(string(out))
		if state == "" {
			state = "unknown"
		}
		res.State = state
		res.OK = err == nil && state == "active"
		if err != nil && !res.OK {
			res.Error = state
		}
		return res, nil

	case "tcp":
		if target != "vps" {
			return res, fmt.Errorf("tcp probe target must be 'vps'")
		}
		if runtime.GOOS != "linux" {
			res.OK = true
			res.State = "reachable"
			res.LatencyMs = 38
			return res, nil
		}
		host, port := readVPSEndpoint(c.cfg.EnvFile)
		if host == "" {
			res.State = "unconfigured"
			res.Error = "VPS_HOST not configured"
			return res, nil
		}
		start := time.Now()
		conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, port), 3*time.Second)
		res.LatencyMs = time.Since(start).Milliseconds()
		if err != nil {
			res.State = "unreachable"
			res.Error = err.Error()
			return res, nil
		}
		_ = conn.Close()
		res.OK = true
		res.State = "reachable"
		return res, nil

	case "ping":
		allowed := target == "1.1.1.1"
		if !allowed {
			for _, ip := range allowedIPs {
				if ip == target {
					allowed = true
					break
				}
			}
		}
		if !allowed || net.ParseIP(target) == nil {
			return res, fmt.Errorf("ping target '%s' is not in the allowlist", target)
		}
		if runtime.GOOS != "linux" {
			res.OK = true
			res.State = "reachable"
			res.LatencyMs = 12
			return res, nil
		}
		start := time.Now()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "ping", "-c", "1", "-W", "2", target).Output()
		res.LatencyMs = time.Since(start).Milliseconds()
		if err != nil {
			res.State = "unreachable"
			res.Error = "no ping reply"
			return res, nil
		}
		res.OK = true
		res.State = "reachable"
		if idx := strings.Index(string(out), "time="); idx >= 0 {
			fields := strings.Fields(string(out)[idx+5:])
			if len(fields) > 0 {
				if ms, err := strconv.ParseFloat(fields[0], 64); err == nil {
					res.LatencyMs = int64(ms + 0.5)
				}
			}
		}
		return res, nil

	default:
		return res, fmt.Errorf("unsupported probe kind '%s'", kind)
	}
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
