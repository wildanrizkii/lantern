package main

import "time"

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

func (c *Collector) seedDemoHistory7d() {
	now := time.Now()
	c.history7d = make([]HistoryPoint, 0, history7dMaxPoints)
	for i := history7dMaxPoints - 1; i >= 0; i-- {
		t := now.Add(-time.Duration(i*30) * time.Minute)
		wave := float64((i * 5) % 13)
		c.history7d = append(c.history7d, HistoryPoint{
			Time:          t.Format("02/01 15:04"),
			TS:            t.Unix(),
			CPUPercent:    round1(10.0 + wave*1.8),
			MemPercent:    round1(33.0 + wave*0.7),
			SoCTempC:      round1(46.5 + wave*0.45),
			HDDTempC:      28 + (i % 4),
			NetRxKBps:     round1(16.0 + wave*4.2),
			NetTxKBps:     round1(7.0 + wave*2.1),
			DiskReadKBps:  round1(4.0 + wave*5.5),
			DiskWriteKBps: round1(20.0 + wave*12.0),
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

func demoProcesses() []ProcessInfo {
	return []ProcessInfo{
		{PID: 1042, User: "root", CPUPct: 4.2, MemPct: 7.4, MemRSSB: 152 * 1024 * 1024, Command: "uptime-kuma"},
		{PID: 814, User: "root", CPUPct: 2.1, MemPct: 4.8, MemRSSB: 98 * 1024 * 1024, Command: "dockerd"},
		{PID: 1188, User: "root", CPUPct: 1.4, MemPct: 1.5, MemRSSB: 31 * 1024 * 1024, Command: "beszel"},
		{PID: 622, User: "root", CPUPct: 0.9, MemPct: 2.3, MemRSSB: 47 * 1024 * 1024, Command: "containerd"},
		{PID: 2015, User: "root", CPUPct: 0.6, MemPct: 0.9, MemRSSB: 18 * 1024 * 1024, Command: "b860h-panel"},
		{PID: 405, User: "root", CPUPct: 0.3, MemPct: 0.6, MemRSSB: 12 * 1024 * 1024, Command: "systemd-journald"},
		{PID: 950, User: "root", CPUPct: 0.2, MemPct: 1.1, MemRSSB: 22 * 1024 * 1024, Command: "tailscaled"},
	}
}

func (c *Collector) demoOverview() SystemOverview {
	c.mu.RLock()
	units := append([]string(nil), c.serviceUnits...)
	containerStates := make(map[string]string, len(c.demoContainers))
	for k, v := range c.demoContainers {
		containerStates[k] = v
	}
	c.mu.RUnlock()

	if len(units) == 0 {
		units = DefaultCoreServices
	}
	svcs := make([]ServiceStatus, 0, len(units))
	for _, u := range units {
		st := "active"
		if u == "backup-vps-catchup.service" {
			st = "inactive"
		}
		svcs = append(svcs, ServiceStatus{Name: u, State: st})
	}

	containers := []ContainerInfo{
		{Name: "beszel", Image: "henrygd/beszel:latest", Status: "Up 53 minutes", State: "running", CPUPerc: "0.4%", MemUsage: "28.4MiB / 1.9GiB"},
		{Name: "beszel-agent", Image: "henrygd/beszel-agent:latest", Status: "Up 53 minutes", State: "running", CPUPerc: "0.2%", MemUsage: "14.1MiB / 1.9GiB"},
		{Name: "uptime-kuma", Image: "louislam/uptime-kuma:2-slim", Status: "Up 53 minutes (healthy)", State: "running", CPUPerc: "1.3%", MemUsage: "142MiB / 1.9GiB"},
	}
	for i := range containers {
		if ovState, ok := containerStates[containers[i].Name]; ok {
			containers[i].State = ovState
			if ovState == "exited" {
				containers[i].Status = "Exited (0) just now"
				containers[i].CPUPerc = "0.0%"
				containers[i].MemUsage = "0B / 1.9GiB"
			}
		}
	}

	return SystemOverview{
		DemoMode:     true,
		Timestamp:    time.Now(),
		Hostname:     "b860h-server",
		OS:           "Armbian Debian Trixie",
		Kernel:       "6.12.120-ophub",
		Arch:         "arm64",
		AgentVersion: AppVersion,
		UptimeSec:    19440,
		CPUPercent:    14.2,
		CPUCores:      4,
		CPUFreqMHz:    1200,
		CPUPerCore:    []float64{16.4, 12.1, 15.8, 12.5},
		CPUModel:      "Amlogic S905X (4x ARM Cortex-A53)",
		LoadAvg:       [3]float64{0.34, 0.28, 0.21},
		SoCTempC:      48.5,
		MemTotalB:     2048 * 1024 * 1024,
		MemUsedB:      680 * 1024 * 1024,
		MemAvailB:     1368 * 1024 * 1024,
		MemCachedB:    412 * 1024 * 1024,
		SwapTotalB:    1945 * 1024 * 1024,
		SwapUsedB:     42 * 1024 * 1024,
		HDDMounted:    true,
		HDDMountMode:  "rw",
		LazyInitRun:   false,
		USBDriver:     "usb-storage",
		NetRxBps:      28400,
		NetTxBps:      11200,
		ActiveSockets: 64,
		DiskReadBps:   4200,
		DiskWriteBps:  18500,
		NetworkInfo: NetworkInfo{
			IPs: []NetworkIP{
				{Iface: "eth0", IP: "192.168.1.50", Kind: "lan"},
				{Iface: "tailscale0", IP: "100.95.63.76", Kind: "tailscale"},
			},
			InternetOK: true,
			PingMs:     18.4,
		},
		Services:     svcs,
		TopProcesses: demoProcesses(),
		USBWatchdog: USBWatchdog{
			CheckedAt:  time.Now(),
			ResetCount: 0,
			ErrorCount: 0,
			LastEvents: []string{},
		},
		Disks: []DiskInfo{
			{Label: "eMMC Root", MountPoint: "/", Device: "/dev/mmcblk2p2", FSType: "ext4", TotalB: 6442450944, UsedB: 3650722201, FreeB: 2791728743, Percent: 56.7},
			{Label: "HDD Storage", MountPoint: "/mnt/storage", Device: "/dev/sda1", FSType: "ext4", TotalB: 491773788160, UsedB: 31457280, FreeB: 486405046272, Percent: 0.1},
		},
		Containers: containers,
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
			{ID: 4, Name: "Start_Stop_Count", Value: 67, Worst: 67, Threshold: 0, RawValue: 33774, RawString: "33774", Severity: "watch", Note: "Elevated spindle start/stop cycle count"},
			{ID: 5, Name: "Reallocated_Sector_Ct", Value: 200, Worst: 200, Threshold: 140, RawValue: 0, RawString: "0", Severity: "ok", Note: "Healthy (0 errors)"},
			{ID: 10, Name: "Spin_Retry_Count", Value: 100, Worst: 100, Threshold: 0, RawValue: 0, RawString: "0", Severity: "ok", Note: "Healthy (0 errors)"},
			{ID: 193, Name: "Load_Cycle_Count", Value: 166, Worst: 166, Threshold: 0, RawValue: 104784, RawString: "104784", Severity: "watch", Note: "High head park count (common on WD Blue Mobile); monitor trend"},
			{ID: 194, Name: "Temperature_Celsius", Value: 114, Worst: 97, Threshold: 0, RawValue: 29, RawString: "29", Severity: "ok", Note: "Safe temperature"},
			{ID: 196, Name: "Reallocated_Event_Count", Value: 200, Worst: 200, Threshold: 0, RawValue: 0, RawString: "0", Severity: "ok", Note: "Healthy (0 errors)"},
			{ID: 197, Name: "Current_Pending_Sector", Value: 200, Worst: 200, Threshold: 0, RawValue: 0, RawString: "0", Severity: "ok", Note: "Healthy (0 errors)"},
			{ID: 198, Name: "Offline_Uncorrectable", Value: 100, Worst: 253, Threshold: 0, RawValue: 0, RawString: "0", Severity: "ok", Note: "Healthy (0 errors)"},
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
	deleted := make(map[string]bool, len(c.demoDeleted))
	for k, v := range c.demoDeleted {
		deleted[k] = v
	}
	c.mu.RUnlock()

	seed := []BackupFile{
		{Name: "adora_dev_2026-12-26_201841.sql.zst", Tier: "daily", SizeB: 3145728, ModTime: now.Add(-12 * time.Minute)},
		{Name: "adora_dev_2026-12-26_120014.sql.zst", Tier: "daily", SizeB: 3040870, ModTime: now.Add(-8 * time.Hour)},
		{Name: "adora_dev_2026-12-26_000105.sql.zst", Tier: "daily", SizeB: 2988441, ModTime: now.Add(-20 * time.Hour)},
		{Name: "adora_dev_2026-12-25_180022.sql.zst", Tier: "daily", SizeB: 2936012, ModTime: now.Add(-26 * time.Hour)},
		{Name: "adora_dev_2026-12-20_000048.sql.zst", Tier: "weekly", SizeB: 2726297, ModTime: now.Add(-6 * 24 * time.Hour)},
	}
	files := make([]BackupFile, 0, len(seed))
	for _, f := range seed {
		if !deleted[f.Tier+"/"+f.Name] {
			files = append(files, f)
		}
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
	age, stale := computeBackupAge(files, now)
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
		LastBackupAge: age,
		BackupStale:   stale,
		Files:         files,
		Trend:         trend,
		VPSCheck:      VPSCheck{Reachable: true, LatencyMs: 42, Host: "vps:3030", CheckedAt: now},
		Logs: []string{
			"[2026-12-25 18:00:24] OK adora_dev size=2.8M dur=2s free=453G",
			"[2026-12-26 00:01:07] OK adora_dev size=2.9M dur=2s free=453G",
			"[2026-12-26 12:00:16] OK adora_dev size=2.9M dur=2s free=453G",
			"[2026-12-26 20:18:43] OK adora_dev size=3.0M dur=2s free=453G",
		},
	}
}

func demoTelegramLogs() []TelegramLogEntry {
	return []TelegramLogEntry{
		{Time: "2026-12-26 20:18:43", Type: "backup", Status: "ok", Message: "Backup VPS succeeded · adora_dev (3.0M, 2s, HDD free 453G)"},
		{Time: "2026-12-26 12:00:16", Type: "backup", Status: "ok", Message: "Backup VPS succeeded · adora_dev (2.9M, 2s, HDD free 453G)"},
		{Time: "2026-12-26 00:01:07", Type: "backup", Status: "ok", Message: "Backup VPS succeeded · adora_dev (2.9M, 2s, HDD free 453G)"},
	}
}
