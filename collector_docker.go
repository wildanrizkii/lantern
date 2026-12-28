package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

var DefaultCoreServices = []string{
	"docker.service",
	"ssh.service",
	"b860h-panel.service",
	"backup-vps-pg.timer",
	"backup-vps-catchup.service",
}

func (c *Collector) loadServiceUnits() {
	if b, err := os.ReadFile(c.servicesPath()); err == nil {
		var list []string
		if err := json.Unmarshal(b, &list); err == nil && len(list) > 0 {
			if valid := sanitizeServiceUnits(list); len(valid) > 0 {
				c.serviceUnits = valid
				return
			}
		}
	}
	if len(c.cfg.Services) > 0 {
		if valid := sanitizeServiceUnits(c.cfg.Services); len(valid) > 0 {
			c.serviceUnits = valid
			return
		}
	}
	c.serviceUnits = append([]string(nil), DefaultCoreServices...)
}

func sanitizeServiceUnits(units []string) []string {
	seen := make(map[string]bool)
	var out []string
	for _, u := range units {
		u = strings.TrimSpace(u)
		if u == "" || seen[u] || !serviceUnitRe.MatchString(u) {
			continue
		}
		seen[u] = true
		out = append(out, u)
	}
	return out
}

func (c *Collector) GetServiceUnits() []string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]string, len(c.serviceUnits))
	copy(out, c.serviceUnits)
	return out
}

func (c *Collector) SaveServiceUnits(units []string) ([]string, error) {
	if len(units) == 0 {
		return nil, fmt.Errorf("provide at least one systemd unit")
	}
	if len(units) > 25 {
		return nil, fmt.Errorf("maximum 25 systemd units supported")
	}
	cleaned := sanitizeServiceUnits(units)
	if len(cleaned) == 0 {
		return nil, fmt.Errorf("no valid systemd units (expected *.service or *.timer)")
	}
	c.mu.Lock()
	c.serviceUnits = cleaned
	c.svcExpiry = time.Time{}
	c.saveJSONFileLocked(c.servicesPath(), cleaned)
	c.mu.Unlock()
	return cleaned, nil
}

func (c *Collector) readCoreServices() []ServiceStatus {
	c.mu.RLock()
	if time.Now().Before(c.svcExpiry) && c.svcCache != nil {
		out := make([]ServiceStatus, len(c.svcCache))
		copy(out, c.svcCache)
		c.mu.RUnlock()
		return out
	}
	units := append([]string(nil), c.serviceUnits...)
	c.mu.RUnlock()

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

func (c *Collector) GetServiceLogs(unit string, tail int) ([]string, error) {
	unit = strings.TrimSpace(unit)
	if !serviceUnitRe.MatchString(unit) {
		return nil, fmt.Errorf("invalid systemd unit name")
	}
	if tail <= 0 || tail > 300 {
		tail = 80
	}
	if runtime.GOOS != "linux" {
		return []string{
			fmt.Sprintf("[DEMO] %s journal output", unit),
			fmt.Sprintf("[DEMO] systemd[1]: Started %s.", unit),
			fmt.Sprintf("[DEMO] heartbeat OK at %s", time.Now().Format("15:04:05")),
		}, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "journalctl", "-u", unit, "-n", strconv.Itoa(tail), "--no-pager").CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("%s: %s", err.Error(), strings.TrimSpace(string(out)))
	}
	return strings.Split(strings.TrimRight(string(out), "\n"), "\n"), nil
}

func (c *Collector) RestartService(unit string) error {
	unit = strings.TrimSpace(unit)
	if !serviceUnitRe.MatchString(unit) {
		return fmt.Errorf("invalid systemd unit name")
	}
	if runtime.GOOS != "linux" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(ctx, "systemctl", "restart", "--", unit).CombinedOutput(); err != nil {
		return fmt.Errorf("%s", strings.TrimSpace(string(out)))
	}
	c.mu.Lock()
	c.svcExpiry = time.Time{}
	c.mu.Unlock()
	return nil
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
		return nil, fmt.Errorf("invalid container name")
	}
	if tail <= 0 || tail > 300 {
		tail = 80
	}
	if runtime.GOOS != "linux" {
		return []string{
			fmt.Sprintf("[DEMO] %s started cleanly", name),
			"[DEMO] listening and reporting metrics for b860h-server",
			fmt.Sprintf("[DEMO] heartbeat OK at %s", time.Now().Format("15:04:05")),
		}, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "docker", "logs", "--tail", strconv.Itoa(tail), "--", name).CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("%s: %s", err.Error(), strings.TrimSpace(string(out)))
	}
	return strings.Split(strings.TrimRight(string(out), "\n"), "\n"), nil
}

func (c *Collector) DockerAction(name, action string) error {
	if !containerNameRe.MatchString(name) {
		return fmt.Errorf("invalid container name")
	}
	if action != "start" && action != "stop" && action != "restart" {
		return fmt.Errorf("invalid docker action (use start, stop, or restart)")
	}
	if runtime.GOOS != "linux" {
		c.mu.Lock()
		if action == "stop" {
			c.demoContainers[name] = "exited"
		} else {
			c.demoContainers[name] = "running"
		}
		c.mu.Unlock()
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(ctx, "docker", action, "--", name).CombinedOutput(); err != nil {
		return fmt.Errorf("%s", strings.TrimSpace(string(out)))
	}
	c.mu.Lock()
	c.dockerExpiry = time.Time{}
	c.mu.Unlock()
	return nil
}

func (c *Collector) RestartDocker(name string) error {
	return c.DockerAction(name, "restart")
}

func (c *Collector) readTopProcessesCached() []ProcessInfo {
	c.mu.RLock()
	if time.Now().Before(c.procExpiry) && c.procCache != nil {
		out := make([]ProcessInfo, len(c.procCache))
		copy(out, c.procCache)
		c.mu.RUnlock()
		return out
	}
	c.mu.RUnlock()

	procs := readTopProcesses(15)
	c.mu.Lock()
	c.procCache = procs
	c.procExpiry = time.Now().Add(10 * time.Second)
	c.mu.Unlock()
	return procs
}

func readTopProcesses(limit int) []ProcessInfo {
	if runtime.GOOS != "linux" {
		return demoProcesses()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ps", "-eo", "pid=,user=,pcpu=,pmem=,rss=,comm=", "--sort=-pcpu")
	var buf bytes.Buffer
	cmd.Stdout = &buf
	if err := cmd.Start(); err != nil {
		return []ProcessInfo{}
	}
	selfPID := cmd.Process.Pid
	if err := cmd.Wait(); err != nil {
		return []ProcessInfo{}
	}
	return parsePSOutputExcluding(buf.String(), limit, selfPID)
}

func parsePSOutput(raw string, limit int) []ProcessInfo {
	return parsePSOutputExcluding(raw, limit, 0)
}

func parsePSOutputExcluding(raw string, limit, excludePID int) []ProcessInfo {
	if limit <= 0 {
		limit = 15
	}
	var list []ProcessInfo
	for _, line := range strings.Split(raw, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 6 {
			continue
		}
		pid, err := strconv.Atoi(fields[0])
		if err != nil || (excludePID > 0 && pid == excludePID) {
			continue
		}
		cpuPct, _ := strconv.ParseFloat(fields[2], 64)
		memPct, _ := strconv.ParseFloat(fields[3], 64)
		rssKB, _ := strconv.ParseUint(fields[4], 10, 64)
		cmd := strings.Join(fields[5:], " ")
		list = append(list, ProcessInfo{
			PID:     pid,
			User:    fields[1],
			CPUPct:  round1(cpuPct),
			MemPct:  round1(memPct),
			MemRSSB: rssKB * 1024,
			Command: cmd,
		})
		if len(list) >= limit {
			break
		}
	}
	return list
}

func sortProcesses(list []ProcessInfo, sortBy string) []ProcessInfo {
	out := make([]ProcessInfo, len(list))
	copy(out, list)
	if sortBy == "mem" {
		sort.SliceStable(out, func(i, j int) bool {
			return out[i].MemRSSB > out[j].MemRSSB
		})
		return out
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].CPUPct > out[j].CPUPct
	})
	return out
}
