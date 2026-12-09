package core

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"rionexgate/internal/config"
	"rionexgate/internal/db"
	"rionexgate/internal/models"
)

type Manager interface {
	Reload() error
	GetStats(userID string) (float64, error)
	GetClientLink(userID string, protocol string) (string, error)
	GetClientLinkProfiles(userID string) ([]LinkProfile, error)
	GetNodeAWGConfig(nodeID uint, preset string) ([]byte, error)
	Type() string
	SetType(t string) error
	StartStatsCollector(ctx context.Context)
}

type manager struct {
	cfg *config.Config
	db  *db.DB
	mu  sync.RWMutex
}

func NewManager(cfg *config.Config, database *db.DB) Manager {
	return &manager{cfg: cfg, db: database}
}

func (m *manager) Type() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.cfg.Core.Type
}

func (m *manager) SetType(t string) error {
	normalized, err := NormalizeCoreType(t)
	if err != nil {
		return err
	}
	m.mu.Lock()
	m.cfg.SetCoreType(normalized)
	m.mu.Unlock()
	return m.Reload()
}

func (m *manager) configPath() string {
	switch m.Type() {
	case "sing-box":
		return m.cfg.Core.Singbox.ConfigPath
	case "skadi":
		return m.cfg.Core.Skadi.ConfigPath
	default:
		return m.cfg.Core.Xray.ConfigPath
	}
}

func (m *manager) Reload() error {
	users, err := m.db.ListActiveUsers()
	if err != nil {
		return err
	}

	assignments, err := m.db.ListAllExitAssignmentsForActiveUsers(users)
	if err != nil {
		return err
	}
	multihop := BuildMultihopDataFromAssignments(&m.cfg.Core.Multihop, assignments)
	inboundUsers := ExpandInboundUsers(users, assignments)

	var data []byte
	listenPort := m.cfg.Core.ListenPort
	stealth := &m.cfg.Core.Stealth
	switch m.Type() {
	case "sing-box":
		data, err = generateSingboxConfig(listenPort, m.cfg.Core.Singbox.APIAddress, inboundUsers, stealth, multihop)
	case "skadi":
		data, err = generateSkadiConfig(listenPort, m.cfg.Core.Skadi, inboundUsers, stealth)
	default:
		data, err = generateXrayConfig(listenPort, m.cfg.Core.Xray.APIAddress, m.cfg.Core.Xray.APIListen, inboundUsers, stealth, multihop)
	}
	if err != nil {
		return err
	}

	path := m.configPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := writeConfigAtomic(path, data); err != nil {
		return err
	}
	log.Printf("core config written to %s (%d panel users, %d inbound clients)", path, len(users), len(inboundUsers))
	_ = m.reloadAWGConfig(users, assignments)
	_ = m.reloadHysteria2Config(users)
	return nil
}

// writeConfigAtomic writes core config via a temp file + rename so watchers
// never observe a partially written JSON file.
func writeConfigAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	return os.Chmod(path, 0o600)
}

func (m *manager) reloadAWGConfig(users []models.User, assignments []models.UserExitAssignment) error {
	awg := &m.cfg.Core.Stealth.AWG
	if awg.Enabled && awg.PrivateKey != "" && awg.PublicKey != "" {
		ids := make([]uint, len(users))
		for i, u := range users {
			ids[i] = u.ID
			if _, err := m.db.EnsureWireGuardPeer(u.ID, awg.SubnetOrDefault()); err != nil {
				return err
			}
		}
		peers, err := m.db.ListWireGuardPeersForUsers(ids)
		if err != nil {
			return err
		}
		data, err := BuildAWGServerConfig(awg, users, peers)
		if err != nil {
			return err
		}
		p := awg.ConfigPathOrDefault()
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, data, 0o600); err != nil {
			return err
		}
	}
	return m.reloadExitAWGConfigs(users, assignments)
}

// reloadExitAWGConfigs writes one awg0.conf per exit node AWG preset. The
// admin copies these to the corresponding exit server (manual export). Peers
// reuse the per-user WireGuard identity, so clients can connect with the same
// keys across presets.
func (m *manager) reloadExitAWGConfigs(users []models.User, assignments []models.UserExitAssignment) error {
	userByID := map[uint]models.User{}
	for _, u := range users {
		userByID[u.ID] = u
	}
	byExit := map[uint][]models.UserExitAssignment{}
	for _, a := range assignments {
		byExit[a.Node.ID] = append(byExit[a.Node.ID], a)
	}
	for _, as := range byExit {
		node := as[0].Node
		creds := node.ParsedCredentials()
		reserves := creds.AWGReserveList()
		if len(reserves) == 0 {
			continue
		}
		var exitUsers []models.User
		var ids []uint
		for _, a := range as {
			u, ok := userByID[a.UserExit.UserID]
			if !ok {
				continue
			}
			exitUsers = append(exitUsers, u)
			ids = append(ids, u.ID)
		}
		if len(exitUsers) == 0 {
			continue
		}
		// Ensure a peer exists for each user (subnet from the first preset).
		if first := AWGConfigFromReserve(reserves[0]); first != nil {
			for _, u := range exitUsers {
				if _, err := m.db.EnsureWireGuardPeer(u.ID, first.SubnetOrDefault()); err != nil {
					return err
				}
			}
		}
		peers, err := m.db.ListWireGuardPeersForUsers(ids)
		if err != nil {
			return err
		}
		for i, r := range reserves {
			awg := AWGConfigFromReserve(r)
			if awg == nil {
				continue
			}
			data, err := BuildAWGServerConfig(awg, exitUsers, peers)
			if err != nil {
				return err
			}
			name := "exit-" + node.Name
			if i > 0 {
				tag := r.Tag
				if tag == "" {
					tag = fmt.Sprintf("preset%d", i+1)
				}
				name = "exit-" + node.Name + "-" + tag
			}
			p := filepath.Join("./data/awg", name+".conf")
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(p, data, 0o600); err != nil {
				return err
			}
		}
	}
	return nil
}

func (m *manager) reloadHysteria2Config(users []models.User) error {
	stealth := &m.cfg.Core.Stealth
	if !stealth.Hysteria2Active() {
		return nil
	}
	h2 := &stealth.Hysteria2
	if err := EnsureHysteria2TLS(h2.CertPathOrDefault(), h2.KeyPathOrDefault()); err != nil {
		return err
	}
	data, err := BuildHysteria2ServerConfig(h2, users)
	if err != nil {
		return err
	}
	p := h2.ConfigPathOrDefault()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return writeConfigAtomic(p, data)
}

// GetNodeAWGConfig builds the awg0.conf for an exit node's AWG reserve preset so
// the admin can copy it to the exit server (manual export). preset selects which
// preset to emit: empty or a tag (e.g. "mobile") or a 0-based index. Reuses the
// per-user WireGuard identity so clients keep the same keys across presets.
func (m *manager) GetNodeAWGConfig(nodeID uint, preset string) ([]byte, error) {
	node, err := m.db.GetNode(nodeID)
	if err != nil {
		return nil, err
	}
	if node.Role != models.NodeRoleExit {
		return nil, fmt.Errorf("node %d is not an exit node", nodeID)
	}
	reserves := node.ParsedCredentials().AWGReserveList()
	if len(reserves) == 0 {
		return nil, fmt.Errorf("node %d has no AWG reserve configured", nodeID)
	}
	awg := pickAWGReserve(reserves, preset)
	if awg == nil {
		return nil, fmt.Errorf("node %d has no AWG preset %q", nodeID, preset)
	}
	assignments, err := m.db.ListExitAssignmentsForNode(nodeID)
	if err != nil {
		return nil, err
	}
	var users []models.User
	var ids []uint
	for _, a := range assignments {
		u, err := m.db.GetUser(a.UserExit.UserID)
		if err != nil {
			continue
		}
		if _, err := m.db.EnsureWireGuardPeer(u.ID, awg.SubnetOrDefault()); err != nil {
			return nil, err
		}
		users = append(users, *u)
		ids = append(ids, u.ID)
	}
	peers, err := m.db.ListWireGuardPeersForUsers(ids)
	if err != nil {
		return nil, err
	}
	return BuildAWGServerConfig(awg, users, peers)
}

// pickAWGReserve selects a preset by tag or 0-based index; empty selects the
// first preset. Returns nil when nothing matches.
func pickAWGReserve(reserves []models.AWGReserveCredentials, preset string) *config.StealthAWGConfig {
	if preset == "" {
		return AWGConfigFromReserve(reserves[0])
	}
	if idx, err := strconv.Atoi(preset); err == nil && idx >= 0 && idx < len(reserves) {
		return AWGConfigFromReserve(reserves[idx])
	}
	for _, r := range reserves {
		if r.Tag == preset {
			return AWGConfigFromReserve(r)
		}
	}
	return nil
}

func (m *manager) GetStats(userID string) (float64, error) {
	user, err := m.db.GetUserByUUID(userID)
	if err != nil {
		// try numeric id
		var id uint
		if _, scanErr := fmt.Sscanf(userID, "%d", &id); scanErr == nil {
			user, err = m.db.GetUser(id)
		}
	}
	if err != nil {
		return 0, err
	}
	return float64(user.UsedBytes) / (1024 * 1024 * 1024), nil
}

func (m *manager) GetClientLink(userID string, protocol string) (string, error) {
	user, err := m.getUserByID(userID)
	if err != nil {
		return "", err
	}
	ep := m.clientEndpoint(*user)
	if IsSkadiCore(m.Type()) && (protocol == "" || protocol == "vless") {
		profiles := adaptProfilesForSkadi(ep.Host, ep.Port, *user, &m.cfg.Core.Stealth, nil)
		if len(profiles) > 0 {
			return profiles[0].Link, nil
		}
	}
	if strings.EqualFold(protocol, "awg") {
		if !m.cfg.Core.Stealth.AWGActive() {
			return "", fmt.Errorf("awg not enabled")
		}
		peer, err := m.db.EnsureWireGuardPeer(user.ID, m.cfg.Core.Stealth.AWG.SubnetOrDefault())
		if err != nil {
			return "", err
		}
		ini := BuildAWGClientConfig(ep.Host, &m.cfg.Core.Stealth.AWG, peer)
		if ini == "" {
			return "", fmt.Errorf("awg not configured")
		}
		return BuildAWGURILink(ini), nil
	}
	link := GetClientLink(ep.Host, ep.Port, *user, protocol, &m.cfg.Core.Stealth)
	return link, nil
}

func (m *manager) GetClientLinkProfiles(userID string) ([]LinkProfile, error) {
	user, err := m.getUserByID(userID)
	if err != nil {
		return nil, err
	}
	ep := m.clientEndpoint(*user)
	exits, _ := m.db.ListUserExitAssignments(user.ID)
	var peer *models.WireGuardPeer
	if subnet, ok := ResolveAWGSubnet(&m.cfg.Core.Stealth, exits); ok {
		peer, _ = m.db.EnsureWireGuardPeer(user.ID, subnet)
	}
	profiles := GetClientLinkProfilesForExits(ep.Host, ep.Port, *user, &m.cfg.Core.Stealth, peer, &m.cfg.Core.Multihop, exits)
	if IsSkadiCore(m.Type()) {
		return adaptProfilesForSkadi(ep.Host, ep.Port, *user, &m.cfg.Core.Stealth, profiles), nil
	}
	return profiles, nil
}

func (m *manager) getUserByID(userID string) (*models.User, error) {
	var user *models.User
	var err error
	var id uint
	if _, scanErr := fmt.Sscanf(userID, "%d", &id); scanErr == nil {
		user, err = m.db.GetUser(id)
	} else {
		user, err = m.db.GetUserByUUID(userID)
	}
	return user, err
}

func (m *manager) clientEndpoint(user models.User) ClientEndpoint {
	entry, err := m.db.ResolveUserEntryNode(&user)
	if err != nil {
		return ResolveClientEndpoint(m.cfg.Core.PublicHost, m.cfg.Core.ListenPort, user, nil)
	}
	return ResolveClientEndpoint(m.cfg.Core.PublicHost, m.cfg.Core.ListenPort, user, entry)
}

func (m *manager) StartStatsCollector(ctx context.Context) {
	interval := time.Duration(m.cfg.Core.StatsPoll) * time.Second
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.collectStats()
		}
	}
}

func (m *manager) collectStats() {
	users, err := m.db.ListUsers()
	if err != nil {
		log.Printf("stats: list users: %v", err)
		return
	}
	reload := false
	var xrayDialErr error
	xrayOK := false
	for _, user := range users {
		keys, err := m.db.ListUserExitUUIDs(user.ID)
		if err != nil || len(keys) == 0 {
			keys = []string{user.UUID}
		}
		var up, down int64
		gotXray := false
		for _, key := range keys {
			u, d, err := m.fetchUserStats(key)
			if err != nil {
				if xrayDialErr == nil {
					xrayDialErr = err
				}
				continue
			}
			gotXray = true
			xrayOK = true
			up += u
			down += d
		}
		serverTotal := up + down
		clientTotal, _ := m.db.ClientReportedBytesForUser(user.ID)
		total := serverTotal
		if clientTotal > total {
			total = clientTotal
		}
		if total == 0 && !gotXray && clientTotal == 0 {
			continue
		}
		prevUsed := user.UsedBytes
		if total > 0 && total != user.UsedBytes {
			if err := m.db.UpdateUserUsedBytes(user.ID, total); err != nil {
				log.Printf("stats: update user %d: %v", user.ID, err)
				continue
			}
		}
		// Any client type: traffic increase means the user was active recently.
		if total > prevUsed {
			_ = m.db.TouchUserLastActive(user.ID)
		}
		if gotXray && (up > 0 || down > 0) {
			_ = m.db.RecordTraffic(user.ID, up, down)
		}
		user.UsedBytes = total
		if m.cfg.AutoDeactivateOnQuotaEnabled() && user.Active && user.IsQuotaExceeded() {
			if err := m.db.SetUserActive(user.ID, false); err != nil {
				log.Printf("stats: deactivate user %d: %v", user.ID, err)
				continue
			}
			log.Printf("user %d deactivated: traffic quota exceeded", user.ID)
			reload = true
		}
	}
	if !xrayOK && xrayDialErr != nil && m.Type() == "xray" {
		log.Printf("stats: xray gRPC unreachable at %s: %v — set core.xray.api_listen to 172.17.0.1:10085 (not 127.0.0.1) when backend runs in Docker, then reload core",
			m.cfg.Core.Xray.APIAddress, xrayDialErr)
	}
	if reload {
		if err := m.Reload(); err != nil {
			log.Printf("stats: reload after quota deactivation: %v", err)
		}
	}
}

func (m *manager) fetchUserStats(key string) (int64, int64, error) {
	if m.Type() != "xray" {
		return 0, 0, fmt.Errorf("stats not implemented for %s", m.Type())
	}
	apiAddr := m.cfg.Core.Xray.APIAddress
	if apiAddr == "" {
		return 0, 0, fmt.Errorf("xray api address not configured")
	}

	up, err := queryXrayStatGRPC(apiAddr, "user>>>"+key+">>>traffic>>>uplink")
	if err != nil {
		return 0, 0, err
	}
	down, err := queryXrayStatGRPC(apiAddr, "user>>>"+key+">>>traffic>>>downlink")
	if err != nil {
		return 0, 0, err
	}
	return up, down, nil
}
