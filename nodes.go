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
	SaltHex   string    `json:"salt_hex"`
	HashHex   string    `json:"hash_hex"`
	CreatedAt time.Time `json:"created_at"`
}

type NodeSummary struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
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

type AgentReportPayload struct {
	NodeID       string         `json:"node_id"`
	AgentVersion string         `json:"agent_version,omitempty"`
	Overview     SystemOverview `json:"overview"`
}

type NodeStore struct {
	dataDir   string
	nodesPath string
	localPath string

	mu        sync.RWMutex
	localName string
	nodes     map[string]*NodeRecord
	snapshots map[string]SystemOverview
	lastSeen  map[string]time.Time
	histories map[string][]HistoryPoint
}

func NewNodeStore(dataDir string) *NodeStore {
	s := &NodeStore{
		dataDir:   dataDir,
		nodesPath: filepath.Join(dataDir, "nodes.json"),
		localPath: filepath.Join(dataDir, "local-node.json"),
		nodes:     make(map[string]*NodeRecord),
		snapshots: make(map[string]SystemOverview),
		lastSeen:  make(map[string]time.Time),
		histories: make(map[string][]HistoryPoint),
	}
	s.loadNodes()
	return s
}

func (s *NodeStore) loadNodes() {
	if lb, err := os.ReadFile(s.localPath); err == nil {
		var meta struct {
			Name string `json:"name"`
		}
		if json.Unmarshal(lb, &meta) == nil {
			s.localName = strings.TrimSpace(meta.Name)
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

func (s *NodeStore) loadNodeHistoryLocked(id string) {
	b, err := os.ReadFile(s.nodeHistoryPath(id))
	if err != nil {
		return
	}
	var pts []HistoryPoint
	if err := json.Unmarshal(b, &pts); err == nil {
		s.histories[id] = pts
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

func (s *NodeStore) CreateNode(id, name string) (NodeRecord, string, error) {
	id = strings.ToLower(strings.TrimSpace(id))
	name = strings.TrimSpace(name)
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
	id = strings.ToLower(strings.TrimSpace(id))
	newName = strings.TrimSpace(newName)
	if newName == "" {
		return NodeRecord{}, fmt.Errorf("name cannot be empty")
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
		b, _ := json.Marshal(map[string]string{"name": newName})
		if err := os.WriteFile(s.localPath, b, 0o600); err != nil {
			return NodeRecord{}, err
		}
		s.localName = newName
		return NodeRecord{ID: "local", Name: newName}, nil
	}
	rec, ok := s.nodes[id]
	if !ok {
		return NodeRecord{}, fmt.Errorf("node '%s' not found", id)
	}
	oldName := rec.Name
	rec.Name = newName
	if err := s.saveNodesLocked(); err != nil {
		rec.Name = oldName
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
	_ = os.Remove(s.nodeHistoryPath(id))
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
		s.saveNodeHistoryLocked(nodeID)
	}
	return nil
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

func (s *NodeStore) GetHistory(id, rangeStr string) []HistoryPoint {
	s.mu.RLock()
	defer s.mu.RUnlock()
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
