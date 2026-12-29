package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

var nodeIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

type NodeRecord struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Role      string    `json:"role,omitempty"` // stb, vps
	SaltHex   string    `json:"salt_hex"`
	HashHex   string    `json:"hash_hex"`
	CreatedAt time.Time `json:"created_at"`
}

type NodeSummary struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Role         string    `json:"role"` // stb, vps
	IsLocal      bool      `json:"is_local"`
	Status       string    `json:"status"` // online, stale, offline
	LastSeen     time.Time `json:"last_seen"`
	OS           string    `json:"os,omitempty"`
	Arch         string    `json:"arch,omitempty"`
	AgentVersion string    `json:"agent_version,omitempty"`
	UptimeSec    uint64    `json:"uptime_sec,omitempty"`
	CPUPct       float64   `json:"cpu_percent,omitempty"`
	MemPct       float64   `json:"mem_percent,omitempty"`
	DiskPct      float64   `json:"disk_percent,omitempty"`
	TempC        float64   `json:"temp_c,omitempty"`
}

type FleetNode struct {
	Summary  NodeSummary     `json:"summary"`
	Overview *SystemOverview `json:"overview,omitempty"`
}

type AgentReportPayload struct {
	NodeID       string         `json:"node_id"`
	AgentVersion string         `json:"agent_version,omitempty"`
	Overview     SystemOverview `json:"overview"`
}

type NodeStore struct {
	dataDir   string
	nodesPath string
	localPath string

	mu          sync.RWMutex
	localName   string
	localRole   string
	nodes       map[string]*NodeRecord
	snapshots   map[string]SystemOverview
	lastSeen    map[string]time.Time
	histories            map[string][]HistoryPoint
	histories7d          map[string][]HistoryPoint
	historyDirty         map[string]bool
	lastHistoryFlush     map[string]time.Time
	historyFlushInterval time.Duration
}

func NewNodeStore(dataDir string) *NodeStore {
	s := &NodeStore{
		dataDir:              dataDir,
		nodesPath:            filepath.Join(dataDir, "nodes.json"),
		localPath:            filepath.Join(dataDir, "local-node.json"),
		nodes:                make(map[string]*NodeRecord),
		snapshots:            make(map[string]SystemOverview),
		lastSeen:             make(map[string]time.Time),
		histories:            make(map[string][]HistoryPoint),
		histories7d:          make(map[string][]HistoryPoint),
		historyDirty:         make(map[string]bool),
		lastHistoryFlush:     make(map[string]time.Time),
		historyFlushInterval: defaultHistoryFlushInterval,
	}
	s.loadNodes()
	return s
}

func (s *NodeStore) loadNodes() {
	if lb, err := os.ReadFile(s.localPath); err == nil {
		var meta struct {
			Name string `json:"name"`
			Role string `json:"role"`
		}
		if json.Unmarshal(lb, &meta) == nil {
			s.localName = strings.TrimSpace(meta.Name)
			if r, err := validateNodeRole(meta.Role); err == nil && r != "" {
				s.localRole = r
			}
		}
	}
	b, err := os.ReadFile(s.nodesPath)
	if err != nil {
		return
	}
	var list []*NodeRecord
	if err := json.Unmarshal(b, &list); err != nil {
		return
	}
	for _, n := range list {
		if nodeIDRe.MatchString(n.ID) {
			s.nodes[n.ID] = n
			s.loadNodeHistoryLocked(n.ID)
		}
	}
}

func (s *NodeStore) saveNodesLocked() error {
	if err := os.MkdirAll(s.dataDir, 0o755); err != nil {
		return err
	}
	list := make([]*NodeRecord, 0, len(s.nodes))
	for _, n := range s.nodes {
		list = append(list, n)
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].CreatedAt.Before(list[j].CreatedAt)
	})
	b, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.nodesPath + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.nodesPath)
}

func (s *NodeStore) nodeHistoryPath(id string) string {
	return filepath.Join(s.dataDir, "node-"+id+"-history.json")
}

func (s *NodeStore) nodeHistory7dPath(id string) string {
	return filepath.Join(s.dataDir, "node-"+id+"-history-7d.json")
}

func (s *NodeStore) loadNodeHistoryLocked(id string) {
	if b, err := os.ReadFile(s.nodeHistoryPath(id)); err == nil {
		var pts []HistoryPoint
		if err := json.Unmarshal(b, &pts); err == nil {
			s.histories[id] = pts
		}
	}
	if b, err := os.ReadFile(s.nodeHistory7dPath(id)); err == nil {
		var pts7d []HistoryPoint
		if err := json.Unmarshal(b, &pts7d); err == nil {
			s.histories7d[id] = pts7d
		}
	}
}

func (s *NodeStore) saveNodeHistoryLocked(id string) {
	if err := os.MkdirAll(s.dataDir, 0o755); err != nil {
		return
	}
	b, err := json.Marshal(s.histories[id])
	if err != nil {
		return
	}
	p := s.nodeHistoryPath(id)
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err == nil {
		_ = os.Rename(tmp, p)
	}
}

func (s *NodeStore) saveNodeHistory7dLocked(id string) {
	if err := os.MkdirAll(s.dataDir, 0o755); err != nil {
		return
	}
	b, err := json.Marshal(s.histories7d[id])
	if err != nil {
		return
	}
	p := s.nodeHistory7dPath(id)
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err == nil {
		_ = os.Rename(tmp, p)
	}
}

func hashNodeToken(salt []byte, token string) []byte {
	h := sha256.New()
	h.Write(salt)
	h.Write([]byte(token))
	return h.Sum(nil)
}

func highestDiskPct(disks []DiskInfo) float64 {
	var maxPct float64
	for _, d := range disks {
		if d.Percent > maxPct {
			maxPct = d.Percent
		}
	}
	return round1(maxPct)
}

func validateNodeRole(role string) (string, error) {
	r := strings.ToLower(strings.TrimSpace(role))
	if r == "" {
		return "", nil
	}
	if r != "stb" && r != "vps" {
		return "", fmt.Errorf("role must be 'stb' or 'vps'")
	}
	return r, nil
}

func resolveNodeRole(stored, arch string, isLocal bool) string {
	r := strings.ToLower(strings.TrimSpace(stored))
	if r == "stb" || r == "vps" {
		return r
	}
	a := strings.ToLower(strings.TrimSpace(arch))
	if a == "arm64" || a == "aarch64" || isLocal {
		return "stb"
	}
	return "vps"
}

func (s *NodeStore) CreateNode(id, name string) (NodeRecord, string, error) {
	return s.CreateNodeWithRole(id, name, "vps")
}

func (s *NodeStore) CreateNodeWithRole(id, name, role string) (NodeRecord, string, error) {
	id = strings.ToLower(strings.TrimSpace(id))
	name = strings.TrimSpace(name)
	cleanRole, err := validateNodeRole(role)
	if err != nil {
		return NodeRecord{}, "", err
	}
	if cleanRole == "" {
		cleanRole = "vps"
	}
	if id == "local" {
		return NodeRecord{}, "", fmt.Errorf("node ID 'local' is reserved")
	}
	if !nodeIDRe.MatchString(id) {
		return NodeRecord{}, "", fmt.Errorf("node ID must match ^[a-z0-9][a-z0-9-]{0,31}$")
	}
	if name == "" {
		name = id
	}

	rawToken := make([]byte, 32)
	if _, err := rand.Read(rawToken); err != nil {
		return NodeRecord{}, "", err
	}
	token := hex.EncodeToString(rawToken)

	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return NodeRecord{}, "", err
	}
	hash := hashNodeToken(salt, token)

	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.nodes[id]; exists {
		return NodeRecord{}, "", fmt.Errorf("node '%s' already exists", id)
	}
	rec := &NodeRecord{
		ID:        id,
		Name:      name,
		Role:      cleanRole,
		SaltHex:   hex.EncodeToString(salt),
		HashHex:   hex.EncodeToString(hash),
		CreatedAt: time.Now(),
	}
	s.nodes[id] = rec
	if err := s.saveNodesLocked(); err != nil {
		delete(s.nodes, id)
		return NodeRecord{}, "", err
	}
	return *rec, token, nil
}

func (s *NodeStore) RenameNode(id, newName string) (NodeRecord, error) {
	return s.UpdateNode(id, newName, "")
}

func (s *NodeStore) UpdateNode(id, newName, newRole string) (NodeRecord, error) {
	id = strings.ToLower(strings.TrimSpace(id))
	newName = strings.TrimSpace(newName)
	cleanRole, err := validateNodeRole(newRole)
	if err != nil {
		return NodeRecord{}, err
	}
	if newName == "" && cleanRole == "" {
		return NodeRecord{}, fmt.Errorf("name or role must be provided")
	}
	if len(newName) > 64 {
		return NodeRecord{}, fmt.Errorf("name is too long (max 64 characters)")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if id == "local" {
		if err := os.MkdirAll(s.dataDir, 0o755); err != nil {
			return NodeRecord{}, err
		}
		nextName := s.localName
		if newName != "" {
			nextName = newName
		}
		nextRole := s.localRole
		if cleanRole != "" {
			nextRole = cleanRole
		}
		b, _ := json.Marshal(map[string]string{"name": nextName, "role": nextRole})
		if err := os.WriteFile(s.localPath, b, 0o600); err != nil {
			return NodeRecord{}, err
		}
		s.localName = nextName
		s.localRole = nextRole
		return NodeRecord{ID: "local", Name: nextName, Role: nextRole}, nil
	}
	rec, ok := s.nodes[id]
	if !ok {
		return NodeRecord{}, fmt.Errorf("node '%s' not found", id)
	}
	oldName, oldRole := rec.Name, rec.Role
	if newName != "" {
		rec.Name = newName
	}
	if cleanRole != "" {
		rec.Role = cleanRole
	}
	if err := s.saveNodesLocked(); err != nil {
		rec.Name, rec.Role = oldName, oldRole
		return NodeRecord{}, err
	}
	return *rec, nil
}

func (s *NodeStore) RotateToken(id string) (NodeRecord, string, error) {
	id = strings.ToLower(strings.TrimSpace(id))
	if id == "local" {
		return NodeRecord{}, "", fmt.Errorf("local node does not use an agent token")
	}
	rawToken := make([]byte, 32)
	if _, err := rand.Read(rawToken); err != nil {
		return NodeRecord{}, "", err
	}
	token := hex.EncodeToString(rawToken)
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return NodeRecord{}, "", err
	}
	hash := hashNodeToken(salt, token)

	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.nodes[id]
	if !ok {
		return NodeRecord{}, "", fmt.Errorf("node '%s' not found", id)
	}
	oldSalt, oldHash := rec.SaltHex, rec.HashHex
	rec.SaltHex = hex.EncodeToString(salt)
	rec.HashHex = hex.EncodeToString(hash)
	if err := s.saveNodesLocked(); err != nil {
		rec.SaltHex, rec.HashHex = oldSalt, oldHash
		return NodeRecord{}, "", err
	}
	return *rec, token, nil
}

func (s *NodeStore) DeleteNode(id string) error {
	id = strings.ToLower(strings.TrimSpace(id))
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.nodes[id]; !ok {
		return fmt.Errorf("node '%s' not found", id)
	}
	delete(s.nodes, id)
	delete(s.snapshots, id)
	delete(s.lastSeen, id)
	delete(s.histories, id)
	delete(s.histories7d, id)
	delete(s.historyDirty, id)
	delete(s.lastHistoryFlush, id)
	_ = os.Remove(s.nodeHistoryPath(id))
	_ = os.Remove(s.nodeHistory7dPath(id))
	return s.saveNodesLocked()
}

func (s *NodeStore) VerifyAndIngest(nodeID, bearerToken string, ov SystemOverview) error {
	nodeID = strings.ToLower(strings.TrimSpace(nodeID))
	if !nodeIDRe.MatchString(nodeID) {
		return fmt.Errorf("invalid node_id")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.nodes[nodeID]
	if !ok {
		return fmt.Errorf("unknown node")
	}
	salt, err1 := hex.DecodeString(rec.SaltHex)
	expected, err2 := hex.DecodeString(rec.HashHex)
	if err1 != nil || err2 != nil {
		return fmt.Errorf("corrupted node token")
	}
	got := hashNodeToken(salt, strings.TrimSpace(bearerToken))
	if subtle.ConstantTimeCompare(got, expected) != 1 {
		return fmt.Errorf("invalid token")
	}

	now := time.Now()
	ov.DemoMode = false
	ov.Timestamp = now
	s.snapshots[nodeID] = ov
	s.lastSeen[nodeID] = now

	memPct := 0.0
	if ov.MemTotalB > 0 {
		memPct = float64(ov.MemUsedB) / float64(ov.MemTotalB) * 100
	}
	pts := s.histories[nodeID]
	// Append at most 1 history point per 45s to keep files small
	if len(pts) == 0 || now.Unix()-pts[len(pts)-1].TS >= 45 {
		pt := HistoryPoint{
			Time:          now.Format("15:04"),
			TS:            now.Unix(),
			CPUPercent:    round1(ov.CPUPercent),
			MemPercent:    round1(memPct),
			SoCTempC:      round1(ov.SoCTempC),
			HDDTempC:      0,
			NetRxKBps:     round1(ov.NetRxBps / 1024),
			NetTxKBps:     round1(ov.NetTxBps / 1024),
			DiskReadKBps:  round1(ov.DiskReadBps / 1024),
			DiskWriteKBps: round1(ov.DiskWriteBps / 1024),
		}
		pts = append(pts, pt)
		if len(pts) > 1440 {
			pts = pts[len(pts)-1440:]
		}
		s.histories[nodeID] = pts
		s.historyDirty[nodeID] = true
		if s.lastHistoryFlush[nodeID].IsZero() {
			s.lastHistoryFlush[nodeID] = now
		}
		interval := s.historyFlushInterval
		if interval <= 0 {
			interval = defaultHistoryFlushInterval
		}
		if now.Sub(s.lastHistoryFlush[nodeID]) >= interval {
			s.saveNodeHistoryLocked(nodeID)
			s.historyDirty[nodeID] = false
			s.lastHistoryFlush[nodeID] = now
		}

		pts7d := s.histories7d[nodeID]
		if len(pts7d) == 0 || now.Unix()-pts7d[len(pts7d)-1].TS >= history7dIntervalSec {
			pt7d := pt
			pt7d.Time = now.Format("02/01 15:04")
			pts7d = append(pts7d, pt7d)
			if len(pts7d) > history7dMaxPoints {
				pts7d = pts7d[len(pts7d)-history7dMaxPoints:]
			}
			s.histories7d[nodeID] = pts7d
			s.saveNodeHistory7dLocked(nodeID)
		}
	}
	return nil
}

func (s *NodeStore) FlushHistories() {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for id, dirty := range s.historyDirty {
		if !dirty {
			continue
		}
		s.saveNodeHistoryLocked(id)
		s.historyDirty[id] = false
		s.lastHistoryFlush[id] = now
	}
}

func (s *NodeStore) ListNodes(localOV SystemOverview) []NodeSummary {
	memPct := 0.0
	if localOV.MemTotalB > 0 {
		memPct = round1(float64(localOV.MemUsedB) / float64(localOV.MemTotalB) * 100)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	localDisplay := localOV.Hostname
	if s.localName != "" {
		localDisplay = s.localName
	}
	out := []NodeSummary{
		{
			ID:           "local",
			Name:         localDisplay,
			Role:         resolveNodeRole(s.localRole, localOV.Arch, true),
			IsLocal:      true,
			Status:       "online",
			LastSeen:     time.Now(),
			OS:           localOV.OS,
			Arch:         localOV.Arch,
			AgentVersion: localOV.AgentVersion,
			UptimeSec:    localOV.UptimeSec,
			CPUPct:       localOV.CPUPercent,
			MemPct:       memPct,
			DiskPct:      highestDiskPct(localOV.Disks),
			TempC:        localOV.SoCTempC,
		},
	}

	remotes := make([]*NodeRecord, 0, len(s.nodes))
	for _, n := range s.nodes {
		remotes = append(remotes, n)
	}
	sort.Slice(remotes, func(i, j int) bool {
		return remotes[i].CreatedAt.Before(remotes[j].CreatedAt)
	})

	now := time.Now()
	for _, n := range remotes {
		ls := s.lastSeen[n.ID]
		status := "offline"
		if !ls.IsZero() {
			age := now.Sub(ls)
			if age < 2*time.Minute {
				status = "online"
			} else if age < 5*time.Minute {
				status = "stale"
			}
		}
		snap := s.snapshots[n.ID]
		mp := 0.0
		if snap.MemTotalB > 0 {
			mp = round1(float64(snap.MemUsedB) / float64(snap.MemTotalB) * 100)
		}
		out = append(out, NodeSummary{
			ID:           n.ID,
			Name:         n.Name,
			Role:         resolveNodeRole(n.Role, snap.Arch, false),
			IsLocal:      false,
			Status:       status,
			LastSeen:     ls,
			OS:           snap.OS,
			Arch:         snap.Arch,
			AgentVersion: snap.AgentVersion,
			UptimeSec:    snap.UptimeSec,
			CPUPct:       snap.CPUPercent,
			MemPct:       mp,
			DiskPct:      highestDiskPct(snap.Disks),
			TempC:        snap.SoCTempC,
		})
	}
	return out
}

func (s *NodeStore) GetOverview(id string) (SystemOverview, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ov, ok := s.snapshots[id]
	return ov, ok
}

func (s *NodeStore) ListFleet(localOV SystemOverview) []FleetNode {
	summaries := s.ListNodes(localOV)
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]FleetNode, 0, len(summaries))
	for _, sum := range summaries {
		item := FleetNode{Summary: sum}
		if sum.IsLocal {
			cp := localOV
			item.Overview = &cp
		} else if snap, ok := s.snapshots[sum.ID]; ok {
			cp := snap
			item.Overview = &cp
		}
		out = append(out, item)
	}
	return out
}

func (s *NodeStore) KnownNodeIPs(localOV SystemOverview) []string {
	seen := make(map[string]struct{})
	var ips []string
	add := func(ip string) {
		ip = strings.TrimSpace(ip)
		if ip == "" {
			return
		}
		if _, exists := seen[ip]; !exists {
			seen[ip] = struct{}{}
			ips = append(ips, ip)
		}
	}
	for _, item := range localOV.NetworkInfo.IPs {
		add(item.IP)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, snap := range s.snapshots {
		for _, item := range snap.NetworkInfo.IPs {
			add(item.IP)
		}
	}
	sort.Strings(ips)
	return ips
}

func (s *NodeStore) GetHistory(id, rangeStr string) []HistoryPoint {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if rangeStr == "7d" {
		if pts7d := s.histories7d[id]; len(pts7d) >= 2 {
			cutoff := time.Now().Add(-7 * 24 * time.Hour).Unix()
			var out []HistoryPoint
			for _, pt := range pts7d {
				if pt.TS >= cutoff {
					out = append(out, pt)
				}
			}
			if len(out) > 0 {
				return out
			}
			out = make([]HistoryPoint, len(pts7d))
			copy(out, pts7d)
			return out
		}
		pts := s.histories[id]
		if len(pts) == 0 {
			return []HistoryPoint{}
		}
		out := make([]HistoryPoint, len(pts))
		copy(out, pts)
		return out
	}
	pts := s.histories[id]
	if len(pts) == 0 {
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
	for _, pt := range pts {
		if pt.TS >= cutoff {
			out = append(out, pt)
		}
	}
	if len(out) == 0 {
		out = make([]HistoryPoint, len(pts))
		copy(out, pts)
	}
	return out
}
