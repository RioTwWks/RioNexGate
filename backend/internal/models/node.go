package models

import (
	"encoding/json"
	"strconv"
)

const (
	NodeRoleEntry = "entry"
	NodeRoleExit  = "exit"
)

// NodeCredentials holds relay connection parameters stored as JSON in Node.Credentials.
type NodeCredentials struct {
	UUID        string `json:"uuid,omitempty"`
	Encryption  string `json:"encryption,omitempty"`
	Flow        string `json:"flow,omitempty"`
	PublicKey   string `json:"public_key,omitempty"`
	ShortID     string `json:"short_id,omitempty"`
	SNI         string `json:"sni,omitempty"`
	Fingerprint string `json:"fingerprint,omitempty"`
	Network     string `json:"network,omitempty"`
	Security    string `json:"security,omitempty"`
	Path        string `json:"path,omitempty"`
	Mode        string `json:"mode,omitempty"`

	// Hysteria2 reserve parameters for the exit side. When set, the panel
	// emits a direct hysteria2:// link to this exit (bypassing the entry) so
	// the reserve survives an entry-side block/outage.
	Hysteria2Port         int    `json:"hysteria2_port,omitempty"`
	Hysteria2PortRange    string `json:"hysteria2_port_range,omitempty"`
	Hysteria2ObfsPassword string `json:"hysteria2_obfs_password,omitempty"`
	Hysteria2UUID         string `json:"hysteria2_uuid,omitempty"`

	// AmneziaWG reserve parameters for the exit side (manual export workflow):
	// the RU panel generates per-user peers and an awg0.conf the admin copies
	// to the exit; client links point at the exit host with the same per-user
	// keys (WireGuard allows one client identity across multiple servers).
	AWGPort             int    `json:"awg_port,omitempty"`
	AWGServerPrivateKey string `json:"awg_server_private_key,omitempty"`
	AWGServerPublicKey  string `json:"awg_server_public_key,omitempty"`
	AWGSubnet           string `json:"awg_subnet,omitempty"`
	AWGServerAddress    string `json:"awg_server_address,omitempty"`
	AWGJc               int    `json:"awg_jc,omitempty"`
	AWGJmin             int    `json:"awg_jmin,omitempty"`
	AWGJmax             int    `json:"awg_jmax,omitempty"`
	AWGS1               int    `json:"awg_s1,omitempty"`
	AWGS2               int    `json:"awg_s2,omitempty"`
	AWGH1               int64  `json:"awg_h1,omitempty"`
	AWGH2               int64  `json:"awg_h2,omitempty"`
	AWGH3               int64  `json:"awg_h3,omitempty"`
	AWGH4               int64  `json:"awg_h4,omitempty"`

	// AWGReserves lists additional AmneziaWG presets (e.g. a mobile preset on
	// another port with different obfuscation). The legacy awg_* fields above
	// act as the first preset for backwards compatibility.
	AWGReserves []AWGReserveCredentials `json:"awg_reserves,omitempty"`
}

// AWGReserveCredentials describes a single AmneziaWG preset for an exit node.
type AWGReserveCredentials struct {
	Port             int    `json:"port,omitempty"`
	ServerPrivateKey string `json:"server_private_key,omitempty"`
	ServerPublicKey  string `json:"server_public_key,omitempty"`
	Subnet           string `json:"subnet,omitempty"`
	ServerAddress    string `json:"server_address,omitempty"`
	Jc               int    `json:"jc,omitempty"`
	Jmin             int    `json:"jmin,omitempty"`
	Jmax             int    `json:"jmax,omitempty"`
	S1               int    `json:"s1,omitempty"`
	S2               int    `json:"s2,omitempty"`
	H1               int64  `json:"h1,omitempty"`
	H2               int64  `json:"h2,omitempty"`
	H3               int64  `json:"h3,omitempty"`
	H4               int64  `json:"h4,omitempty"`
	Tag              string `json:"tag,omitempty"`
}

func (r AWGReserveCredentials) Configured() bool {
	return r.ServerPrivateKey != "" && r.Port > 0
}

// Hysteria2ReserveConfigured reports whether this exit has a usable Hysteria2
// reserve (auth identity + port present).
func (c NodeCredentials) Hysteria2ReserveConfigured() bool {
	return c.Hysteria2UUID != "" && (c.Hysteria2Port > 0 || c.Hysteria2PortRange != "")
}

// Hysteria2Addr returns the port spec for client links: ":<port>" or
// ":<port-range>" when port hopping is enabled.
func (c NodeCredentials) Hysteria2Addr() string {
	if c.Hysteria2PortRange != "" {
		return ":" + c.Hysteria2PortRange
	}
	return ":" + strconv.Itoa(c.Hysteria2Port)
}

// AWGReserveConfigured reports whether this exit has a usable AmneziaWG reserve
// (server key + port present).
func (c NodeCredentials) AWGReserveConfigured() bool {
	return c.AWGServerPrivateKey != "" && c.AWGPort > 0
}

// AWGReserveList returns the AWG presets for this exit: the explicit
// awg_reserves list if present, otherwise the legacy single awg_* set.
func (c NodeCredentials) AWGReserveList() []AWGReserveCredentials {
	if len(c.AWGReserves) > 0 {
		return c.AWGReserves
	}
	if c.AWGReserveConfigured() {
		return []AWGReserveCredentials{{
			Port:             c.AWGPort,
			ServerPrivateKey: c.AWGServerPrivateKey,
			ServerPublicKey:  c.AWGServerPublicKey,
			Subnet:           c.AWGSubnet,
			ServerAddress:    c.AWGServerAddress,
			Jc:               c.AWGJc,
			Jmin:             c.AWGJmin,
			Jmax:             c.AWGJmax,
			S1:               c.AWGS1,
			S2:               c.AWGS2,
			H1:               c.AWGH1,
			H2:               c.AWGH2,
			H3:               c.AWGH3,
			H4:               c.AWGH4,
		}}
	}
	return nil
}

func (c NodeCredentials) EncryptionOrDefault() string {
	if c.Encryption != "" {
		return c.Encryption
	}
	return "none"
}

func (c NodeCredentials) NetworkOrDefault() string {
	if c.Network != "" {
		return c.Network
	}
	return "tcp"
}

func (c NodeCredentials) SecurityOrDefault() string {
	if c.Security != "" {
		return c.Security
	}
	return "none"
}

func (c NodeCredentials) FingerprintOrDefault() string {
	if c.Fingerprint != "" {
		return c.Fingerprint
	}
	return "firefox"
}

// NormalizeForOutbound fills in relay hop defaults when exit credentials were saved
// via the panel UI (uuid/public_key/short_id only). Reality hop requires security,
// flow (Vision), and a serverName that matches the exit inbound serverNames — not
// the exit node DNS address.
func (c NodeCredentials) NormalizeForOutbound(exitAddress string) NodeCredentials {
	out := c
	if out.PublicKey != "" && out.ShortID != "" && out.SecurityOrDefault() == "none" {
		out.Security = "reality"
	}
	if out.Security == "reality" && out.NetworkOrDefault() == "tcp" && out.Flow == "" {
		out.Flow = "xtls-rprx-vision"
	}
	return out
}

// OutboundSNI returns the Reality/TLS serverName for the relay outbound.
func (c NodeCredentials) OutboundSNI(exitAddress string) string {
	if c.SNI != "" {
		return c.SNI
	}
	return exitAddress
}

func ParseNodeCredentials(raw string) NodeCredentials {
	if raw == "" {
		return NodeCredentials{}
	}
	var creds NodeCredentials
	_ = json.Unmarshal([]byte(raw), &creds)
	return creds
}

type Node struct {
	ID          uint   `gorm:"primaryKey" json:"id"`
	Name        string `gorm:"uniqueIndex" json:"name"`
	Address     string `json:"address"`
	Port        int    `json:"port"`
	Active      bool   `gorm:"default:true" json:"active"`
	Role        string `gorm:"default:entry" json:"role"`
	Protocol    string `gorm:"default:vless" json:"protocol"`
	Credentials string `json:"credentials,omitempty"`
	Region      string `json:"region,omitempty"`
	Priority    int    `gorm:"default:100" json:"priority"`
}

func (n Node) ParsedCredentials() NodeCredentials {
	return ParseNodeCredentials(n.Credentials)
}

func (n Node) OutboundTag() string {
	return "exit-" + n.Name
}
