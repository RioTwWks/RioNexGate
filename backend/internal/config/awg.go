package config

import "fmt"

type StealthAWGConfig struct {
	Enabled       bool   `mapstructure:"enabled"`
	Port          int    `mapstructure:"port"`
	Subnet        string `mapstructure:"subnet"`
	ServerAddress string `mapstructure:"server_address"`
	PrivateKey    string `mapstructure:"private_key"`
	PublicKey     string `mapstructure:"public_key"`
	ConfigPath    string `mapstructure:"config_path"`
	Jc            int    `mapstructure:"jc"`
	Jmin          int    `mapstructure:"jmin"`
	Jmax          int    `mapstructure:"jmax"`
	S1            int    `mapstructure:"s1"`
	S2            int    `mapstructure:"s2"`
	H1            int64  `mapstructure:"h1"`
	H2            int64  `mapstructure:"h2"`
	H3            int64  `mapstructure:"h3"`
	H4            int64  `mapstructure:"h4"`
	Tag           string `mapstructure:"tag"`
}

func (s *StealthConfig) AWGActive() bool {
	if s == nil || !s.AWG.Enabled {
		return false
	}
	return s.AWG.PrivateKey != "" && s.AWG.PublicKey != ""
}

func (a *StealthAWGConfig) PortOrDefault() int {
	if a == nil || a.Port == 0 { return 51820 }
	return a.Port
}
func (a *StealthAWGConfig) SubnetOrDefault() string {
	if a == nil || a.Subnet == "" { return "10.8.0.0/24" }
	return a.Subnet
}
func (a *StealthAWGConfig) ServerAddressOrDefault() string {
	if a == nil || a.ServerAddress == "" { return "10.8.0.1/24" }
	return a.ServerAddress
}
func (a *StealthAWGConfig) ConfigPathOrDefault() string {
	if a == nil || a.ConfigPath == "" { return "./data/awg/awg0.conf" }
	return a.ConfigPath
}

// Validate checks AmneziaWG obfuscation parameters. Only enforced when the
// inbound is enabled. Jc == 0 disables obfuscation entirely (and the template
// omits the Jc/S1/S2/H* block); otherwise:
//   - Jc ∈ [1,128] (jitter count)
//   - Jmin <= Jmax, both non-negative
//   - S1+56 != S2 — when S2 is set, it must not equal S1+56, otherwise the
//     initiation and response handshake packets end up the same padded size
//     and reproduce the exact fingerprint obfuscation is meant to hide.
func (a *StealthAWGConfig) Validate() error {
	if a == nil || !a.Enabled {
		return nil
	}
	if a.Jc < 0 || a.Jc > 128 {
		return fmt.Errorf("awg.jc must be in [0,128] (0 disables obfuscation), got %d", a.Jc)
	}
	if a.Jc == 0 {
		return nil
	}
	if a.Jmin < 0 || a.Jmax < 0 {
		return fmt.Errorf("awg.jmin and awg.jmax must be non-negative, got %d/%d", a.Jmin, a.Jmax)
	}
	if a.Jmin > a.Jmax {
		return fmt.Errorf("awg.jmin (%d) must be <= awg.jmax (%d)", a.Jmin, a.Jmax)
	}
	if a.S2 != 0 && a.S1+56 == a.S2 {
		return fmt.Errorf("awg.s1+56 (%d) must not equal awg.s2 (%d): init/response packets would share the same padded size", a.S1+56, a.S2)
	}
	return nil
}
