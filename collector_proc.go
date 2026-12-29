package main

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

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

type procMountInfo struct {
	FSType string
	Mode   string
}

func parseProcMounts(content string) map[string]procMountInfo {
	out := make(map[string]procMountInfo)
	for _, line := range strings.Split(content, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		info := procMountInfo{FSType: fields[2]}
		if len(fields) >= 4 {
			for _, opt := range strings.Split(fields[3], ",") {
				if opt == "ro" || opt == "rw" {
					info.Mode = opt
					break
				}
			}
		}
		out[fields[1]] = info
	}
	return out
}

func readProcMounts() map[string]procMountInfo {
	b, err := os.ReadFile("/proc/mounts")
	if err != nil {
		return map[string]procMountInfo{}
	}
	return parseProcMounts(string(b))
}

func hasMountpoint(mounts map[string]procMountInfo, mountPath string) bool {
	if mountPath == "" {
		return false
	}
	_, ok := mounts[path.Clean(mountPath)]
	return ok
}

func parseMountFSTypes(content string) map[string]string {
	mounts := parseProcMounts(content)
	out := make(map[string]string, len(mounts))
	for mp, info := range mounts {
		out[mp] = info.FSType
	}
	return out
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
	return hasMountpoint(readProcMounts(), path)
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

const usbDriverCacheTTL = 5 * time.Minute

func (c *Collector) readUSBDriverCached() string {
	c.mu.RLock()
	if time.Now().Before(c.usbDriverExpiry) && c.usbDriverCache != "" {
		drv := c.usbDriverCache
		c.mu.RUnlock()
		return drv
	}
	c.mu.RUnlock()

	drv := readUSBDriver()
	c.mu.Lock()
	c.usbDriverCache = drv
	c.usbDriverExpiry = time.Now().Add(usbDriverCacheTTL)
	c.mu.Unlock()
	return drv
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
	return readProcMounts()[path.Clean(mountPoint)].Mode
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
