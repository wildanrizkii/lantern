package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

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
