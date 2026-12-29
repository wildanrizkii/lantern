package main

import (
	"context"
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sync"
	"time"
)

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
	history              []HistoryPoint
	history7d            []HistoryPoint
	smartHistory         []SmartHistoryPoint
	historyDirty         bool
	lastHistoryFlush     time.Time
	historyFlushInterval time.Duration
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
	vpsCache        VPSCheck
	vpsExpiry       time.Time
	usbDriverCache  string
	usbDriverExpiry time.Time
	backupsCache    BackupReport
	backupsExpiry   time.Time
	serviceUnits    []string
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
		cfg:                  cfg,
		cpuModel:             readCPUModel(),
		historyFlushInterval: defaultHistoryFlushInterval,
		demoOnCalendar:       "*-*-* 00,12,18:00:00",
		demoDailyKeep:        cfg.DailyKeep,
		demoWeeklyKeep:       cfg.WeeklyKeep,
		demoDeleted:          make(map[string]bool),
		demoContainers:       make(map[string]string),
	}
	c.loadHistory()
	c.loadSmartHistory()
	c.loadServiceUnits()
	return c
}

const defaultHistoryFlushInterval = 15 * time.Minute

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
			c.FlushHistory()
			return
		case <-ticker.C:
			c.recordPoint()
		}
	}
}

func (c *Collector) FlushHistory() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.historyDirty {
		return
	}
	c.saveJSONFileLocked(c.historyPath(), c.history)
	c.historyDirty = false
	c.lastHistoryFlush = time.Now()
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
	c.historyDirty = true
	if c.lastHistoryFlush.IsZero() {
		c.lastHistoryFlush = now
	}
	interval := c.historyFlushInterval
	if interval <= 0 {
		interval = defaultHistoryFlushInterval
	}
	if now.Sub(c.lastHistoryFlush) >= interval {
		c.saveJSONFileLocked(c.historyPath(), c.history)
		c.historyDirty = false
		c.lastHistoryFlush = now
	}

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
		var changed bool
		c.smartHistory, changed = upsertSmartHistory(c.smartHistory, entry, 180)
		if changed {
			c.saveJSONFileLocked(c.smartHistoryPath(), c.smartHistory)
		}
	}
	c.mu.Unlock()
}

func upsertSmartHistory(hist []SmartHistoryPoint, entry SmartHistoryPoint, maxEntries int) ([]SmartHistoryPoint, bool) {
	if n := len(hist); n > 0 && hist[n-1].Date == entry.Date {
		if hist[n-1] == entry {
			return hist, false
		}
		hist[n-1] = entry
		return hist, true
	}
	hist = append(hist, entry)
	if maxEntries > 0 && len(hist) > maxEntries {
		hist = hist[len(hist)-maxEntries:]
	}
	return hist, true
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
	mounts := readProcMounts()
	cleanMount := path.Clean(c.cfg.MountPoint)
	hddMounted := hasMountpoint(mounts, cleanMount)

	rootDisk := readDiskStat("eMMC Root", "/", "/dev/mmcblk2p2")
	rootDisk.FSType = mounts["/"].FSType
	disks := []DiskInfo{rootDisk}
	if hddMounted {
		hddDisk := readDiskStat("HDD Storage", c.cfg.MountPoint, "/dev/sda1")
		hddDisk.FSType = mounts[cleanMount].FSType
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
		HDDMountMode:  mounts[cleanMount].Mode,
		USBDriver:     c.readUSBDriverCached(),
		USBWatchdog:   c.readUSBWatchdog(),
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
