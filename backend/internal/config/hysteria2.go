package config

import "strconv"

// StealthHysteria2Config holds the settings for the Hysteria2 UDP reserve
// inbound. Unlike Reality presets it does not require a Reality keypair — it
// runs as a separate core alongside Xray/sing-box on a UDP port (default 443).
type StealthHysteria2Config struct {
	Enabled bool `mapstructure:"enabled"`
	Port    int  `mapstructure:"port"`
	// PortRange, when set (e.g. "20000-50000"), enables Hysteria2 port hopping:
	// the server listens on a UDP port range and clients hop across it.
	PortRange string `mapstructure:"port_range"`
	// ObfsPassword is the Salamander obfuscation password. Empty disables the
	// inbound (obfs is mandatory to look like HTTPS traffic).
	ObfsPassword string `mapstructure:"obfs_password"`
	// CertPath / KeyPath are the TLS certificate and key. When empty or missing,
	// a self-signed certificate is generated on reload.
	CertPath   string `mapstructure:"cert_path"`
	KeyPath    string `mapstructure:"key_path"`
	ConfigPath string `mapstructure:"config_path"`
	Tag        string `mapstructure:"tag"`
}

// Hysteria2Active reports whether the Hysteria2 reserve inbound is enabled and
// minimally configured (Salamander obfs password present).
func (s *StealthConfig) Hysteria2Active() bool {
	if s == nil || !s.Hysteria2.Enabled {
		return false
	}
	return s.Hysteria2.ObfsPassword != ""
}

func (h *StealthHysteria2Config) PortOrDefault() int {
	if h == nil || h.Port == 0 {
		return 443
	}
	return h.Port
}

// ListenAddr returns the listen spec for the server config: ":<port>" or
// ":<port-range>" when port hopping is enabled.
func (h *StealthHysteria2Config) ListenAddr() string {
	if h != nil && h.PortRange != "" {
		return ":" + h.PortRange
	}
	return ":" + strconv.Itoa(h.PortOrDefault())
}

func (h *StealthHysteria2Config) CertPathOrDefault() string {
	if h == nil || h.CertPath == "" {
		return "./data/hysteria2/cert.pem"
	}
	return h.CertPath
}

func (h *StealthHysteria2Config) KeyPathOrDefault() string {
	if h == nil || h.KeyPath == "" {
		return "./data/hysteria2/key.pem"
	}
	return h.KeyPath
}

func (h *StealthHysteria2Config) ConfigPathOrDefault() string {
	if h == nil || h.ConfigPath == "" {
		return "./data/hysteria2/config.yaml"
	}
	return h.ConfigPath
}
