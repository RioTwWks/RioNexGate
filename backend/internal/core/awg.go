package core

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"rionexgate/internal/config"
	"rionexgate/internal/models"
	"strings"
	"text/template"
)

type AWGPeerEntry struct {
	UserID                            uint
	PublicKey, PresharedKey, ClientIP string
}
type awgTemplateData struct {
	ServerPrivateKey, ServerAddress string
	Port, Jc, Jmin, Jmax, S1, S2    int
	H1, H2, H3, H4                  int64
	Peers                           []AWGPeerEntry
}

func BuildAWGServerConfig(awg *config.StealthAWGConfig, users []models.User, peers []models.WireGuardPeer) ([]byte, error) {
	if awg == nil || !awg.Enabled {
		return nil, fmt.Errorf("awg not enabled")
	}
	m := map[uint]models.WireGuardPeer{}
	for _, p := range peers {
		m[p.UserID] = p
	}
	entries := []AWGPeerEntry{}
	for _, u := range users {
		p, ok := m[u.ID]
		if !ok {
			continue
		}
		entries = append(entries, AWGPeerEntry{u.ID, p.PublicKey, p.PresharedKey, strings.TrimSuffix(p.ClientIP, "/32")})
	}
	data := awgTemplateData{awg.PrivateKey, awg.ServerAddressOrDefault(), awg.PortOrDefault(), awg.Jc, awg.Jmin, awg.Jmax, awg.S1, awg.S2, awg.H1, awg.H2, awg.H3, awg.H4, entries}
	content, err := templateFS.ReadFile("templates/awg0.conf.tmpl")
	if err != nil {
		return nil, err
	}
	tmpl, err := template.New("awg0.conf.tmpl").Parse(string(content))
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func BuildAWGClientConfig(host string, awg *config.StealthAWGConfig, peer *models.WireGuardPeer) string {
	if awg == nil || !awg.Enabled || peer == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString("[Interface]\nPrivateKey = " + peer.PrivateKey + "\nAddress = " + peer.ClientIP + "\nDNS = 1.1.1.1, 8.8.8.8\n")
	if awg.Jc > 0 {
		fmt.Fprintf(&b, "Jc = %d\nJmin = %d\nJmax = %d\nS1 = %d\nS2 = %d\nH1 = %d\nH2 = %d\nH3 = %d\nH4 = %d\n", awg.Jc, awg.Jmin, awg.Jmax, awg.S1, awg.S2, awg.H1, awg.H2, awg.H3, awg.H4)
	}
	b.WriteString("\n[Peer]\nPublicKey = " + awg.PublicKey + "\n")
	if peer.PresharedKey != "" {
		b.WriteString("PresharedKey = " + peer.PresharedKey + "\n")
	}
	b.WriteString("AllowedIPs = 0.0.0.0/0, ::/0\n")
	fmt.Fprintf(&b, "Endpoint = %s:%d\nPersistentKeepalive = 25\n", host, awg.PortOrDefault())
	return b.String()
}

func BuildAWGURILink(ini string) string {
	if ini == "" {
		return ""
	}
	return "awg://" + base64.URLEncoding.EncodeToString([]byte(ini))
}

// ResolveAWGSubnet returns the subnet to allocate a WireGuard peer from: the
// entry AWG subnet when the entry reserve is enabled, otherwise the first exit
// node's AWG reserve subnet. ok is false when no AWG reserve is configured
// anywhere for this user (so no peer should be allocated).
func ResolveAWGSubnet(stealth *config.StealthConfig, exits []models.UserExitAssignment) (string, bool) {
	if stealth != nil && stealth.AWGActive() {
		return stealth.AWG.SubnetOrDefault(), true
	}
	for _, a := range exits {
		if creds := a.Node.ParsedCredentials(); creds.AWGReserveConfigured() {
			return creds.AWGSubnet, true
		}
	}
	return "", false
}

// AWGConfigFromReserve converts one AWG reserve preset into a StealthAWGConfig
// so the existing BuildAWGServerConfig / BuildAWGClientConfig can be reused for
// the exit-side reserve (manual export workflow).
func AWGConfigFromReserve(r models.AWGReserveCredentials) *config.StealthAWGConfig {
	if !r.Configured() {
		return nil
	}
	return &config.StealthAWGConfig{
		Enabled:       true,
		Port:          r.Port,
		Subnet:        r.Subnet,
		ServerAddress: r.ServerAddress,
		PrivateKey:    r.ServerPrivateKey,
		PublicKey:     r.ServerPublicKey,
		Jc:            r.Jc,
		Jmin:          r.Jmin,
		Jmax:          r.Jmax,
		S1:            r.S1,
		S2:            r.S2,
		// Zero H values are rejected by amneziawg-go ("Invalid argument"),
		// so fall back to the same defaults the entry AWG uses.
		H1: awgHOrDefault(r.H1, 1286472620),
		H2: awgHOrDefault(r.H2, 2995958389),
		H3: awgHOrDefault(r.H3, 641212874),
		H4: awgHOrDefault(r.H4, 3523276991),
	}
}

// AWGConfigFromNodeCredentials returns the first AWG preset for an exit node
// (backwards-compatible with the single awg_* credential set).
func AWGConfigFromNodeCredentials(creds models.NodeCredentials) *config.StealthAWGConfig {
	list := creds.AWGReserveList()
	if len(list) == 0 {
		return nil
	}
	return AWGConfigFromReserve(list[0])
}

func awgHOrDefault(v, def int64) int64 {
	if v == 0 {
		return def
	}
	return v
}
