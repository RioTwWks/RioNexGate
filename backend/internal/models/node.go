package models

import "encoding/json"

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
	Hysteria2ObfsPassword string `json:"hysteria2_obfs_password,omitempty"`
	Hysteria2UUID         string `json:"hysteria2_uuid,omitempty"`
}

// Hysteria2ReserveConfigured reports whether this exit has a usable Hysteria2
// reserve (auth identity + port present).
func (c NodeCredentials) Hysteria2ReserveConfigured() bool {
	return c.Hysteria2UUID != "" && c.Hysteria2Port > 0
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
