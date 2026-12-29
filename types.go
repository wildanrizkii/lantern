package main

import "time"

const AppVersion = "2.1.0"

type SystemOverview struct {
	DemoMode      bool            `json:"demo_mode"`
	Timestamp     time.Time       `json:"timestamp"`
	Hostname      string          `json:"hostname"`
	OS            string          `json:"os"`
	Kernel        string          `json:"kernel"`
	Arch          string          `json:"arch"`
	AgentVersion  string          `json:"agent_version,omitempty"`
	UptimeSec     uint64          `json:"uptime_sec"`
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
	DiskReadBps   float64         `json:"disk_read_bps"`
	DiskWriteBps  float64         `json:"disk_write_bps"`
	Containers    []ContainerInfo `json:"containers"`
	Services      []ServiceStatus `json:"services"`
	TopProcesses  []ProcessInfo   `json:"top_processes,omitempty"`
	NetworkInfo   NetworkInfo     `json:"network_info"`
	LazyInitRun   bool            `json:"lazy_init_running"`
	HDDMounted    bool            `json:"hdd_mounted"`
	HDDMountMode  string          `json:"hdd_mount_mode"`
	USBDriver     string          `json:"usb_driver"`
	USBWatchdog   USBWatchdog     `json:"usb_watchdog"`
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
