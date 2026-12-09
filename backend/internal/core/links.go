package core

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"rionexgate/internal/config"
	"rionexgate/internal/models"
)

// SupportedProtocols lists client link protocols available in the UI and API.
var SupportedProtocols = []string{"vless", "vmess", "trojan"}

// LinkProfile describes one stealth transport profile for a user.
type LinkProfile struct {
	Profile   string `json:"profile"`
	Transport string `json:"transport"`
	Priority  int    `json:"priority"`
	Port      int    `json:"port"`
	Tags      string `json:"tags,omitempty"`
	Link      string `json:"link"`
	Config    string `json:"config,omitempty"`
}

func buildVLESSLink(host string, port int, user models.User) string {
	params := url.Values{}
	params.Set("encryption", "none")
	params.Set("type", "tcp")
	params.Set("security", "none")
	fragment := url.PathEscape(user.TelegramUsername)
	return fmt.Sprintf("vless://%s@%s:%d?%s#%s",
		user.UUID, host, port, params.Encode(), fragment)
}

func profileRemark(base, suffix string) string {
	base = strings.TrimSpace(base)
	if base == "" {
		base = "profile"
	}
	if suffix == "" {
		return url.PathEscape(base)
	}
	return url.PathEscape(base + "-" + suffix)
}

func buildVLESSRealityXHTTPLink(host string, port int, user models.User, stealth *config.StealthConfig, remarkBase string) string {
	params := url.Values{}
	params.Set("encryption", "none")
	params.Set("type", "xhttp")
	params.Set("security", "reality")
	params.Set("sni", stealth.PrimarySNI())
	params.Set("fp", stealth.FingerprintOrDefault())
	params.Set("pbk", stealth.Reality.PublicKey)
	params.Set("sid", stealth.PrimaryShortID())
	params.Set("path", stealth.XHTTP.Path)
	params.Set("mode", stealth.XHTTP.Mode)
	if remarkBase == "" {
		remarkBase = user.TelegramUsername
	}
	return fmt.Sprintf("vless://%s@%s:%d?%s#%s",
		user.UUID, host, port, params.Encode(), profileRemark(remarkBase, "xhttp"))
}

func buildVLESSRealityVisionLink(host string, port int, user models.User, stealth *config.StealthConfig, remarkBase string) string {
	params := url.Values{}
	params.Set("encryption", "none")
	params.Set("type", "tcp")
	params.Set("flow", "xtls-rprx-vision")
	params.Set("security", "reality")
	params.Set("sni", stealth.PrimarySNI())
	params.Set("fp", stealth.FingerprintOrDefault())
	params.Set("pbk", stealth.Reality.PublicKey)
	params.Set("sid", stealth.PrimaryShortID())
	if remarkBase == "" {
		remarkBase = user.TelegramUsername
	}
	return fmt.Sprintf("vless://%s@%s:%d?%s#%s",
		user.UUID, host, port, params.Encode(), profileRemark(remarkBase, "vision"))
}

func buildVLESSTLSLink(host string, port int, user models.User, stealth *config.StealthConfig, remarkBase string) string {
	params := url.Values{}
	params.Set("encryption", "none")
	params.Set("type", "tcp")
	params.Set("security", "tls")
	sni := stealth.TLS.SNI
	if sni == "" {
		sni = host
	}
	params.Set("sni", sni)
	params.Set("fp", stealth.FingerprintOrDefault())
	if len(stealth.TLS.ALPN) > 0 {
		params.Set("alpn", strings.Join(stealth.TLS.ALPN, ","))
	}
	if remarkBase == "" {
		remarkBase = user.TelegramUsername
	}
	return fmt.Sprintf("vless://%s@%s:%d?%s#%s",
		user.UUID, host, port, params.Encode(), profileRemark(remarkBase, "tls"))
}

func buildVMessLink(host string, port int, user models.User) string {
	payload := map[string]string{
		"v":    "2",
		"ps":   user.TelegramUsername,
		"add":  host,
		"port": strconv.Itoa(port),
		"id":   user.UUID,
		"aid":  "0",
		"net":  "tcp",
		"type": "none",
		"host": "",
		"path": "",
		"tls":  "",
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Sprintf("vmess://%s@%s:%d", user.UUID, host, port)
	}
	return "vmess://" + base64.StdEncoding.EncodeToString(raw)
}

// buildHysteria2Link builds a hysteria2:// URI for the UDP reserve inbound.
// auth=userpass: username and password are both the user UUID (the telegram
// username cannot be used as a username — Hysteria2's koanf config parser treats
// "." in map keys as a nesting delimiter). Salamander obfs uses the configured
// shared password; insecure=1 because the reserve uses a self-signed certificate
// by default.
func buildHysteria2Link(host string, user models.User, h2 *config.StealthHysteria2Config) string {
	if h2 == nil || !h2.Enabled {
		return ""
	}
	params := url.Values{}
	params.Set("obfs", "salamander")
	params.Set("obfs-password", h2.ObfsPassword)
	params.Set("insecure", "1")
	fragment := url.PathEscape(user.TelegramUsername)
	return fmt.Sprintf("hysteria2://%s:%s@%s%s?%s#%s",
		user.UUID, user.UUID, host, h2.ListenAddr(), params.Encode(), fragment)
}

// buildHysteria2ReserveLink builds a hysteria2:// URI for a multihop exit-side
// reserve: clients connect directly to the exit host (bypassing the entry) so
// the reserve survives an entry-side block/outage. Auth uses the exit node's
// configured reserve UUID (shared per exit, like the relay UUID).
func buildHysteria2ReserveLink(exit models.Node, creds models.NodeCredentials, remark string) string {
	if !creds.Hysteria2ReserveConfigured() {
		return ""
	}
	params := url.Values{}
	params.Set("obfs", "salamander")
	params.Set("obfs-password", creds.Hysteria2ObfsPassword)
	params.Set("insecure", "1")
	return fmt.Sprintf("hysteria2://%s:%s@%s%s?%s#%s",
		creds.Hysteria2UUID, creds.Hysteria2UUID, exit.Address, creds.Hysteria2Addr(), params.Encode(), url.PathEscape(remark))
}

func buildTrojanLink(host string, port int, user models.User) string {
	params := url.Values{}
	params.Set("allowInsecure", "1")
	params.Set("type", "tcp")
	if host != "" {
		params.Set("sni", host)
	}
	fragment := url.PathEscape(user.TelegramUsername)
	return fmt.Sprintf("trojan://%s@%s:%d?%s#%s",
		user.UUID, host, port, params.Encode(), fragment)
}

// primaryVLESSStealthLink returns the lowest-latency VLESS profile when stealth is active.
// Vision/TCP is preferred over XHTTP for multihop and mobile clients; XHTTP remains available
// as a separate subscription profile for DPI-heavy networks.
func primaryVLESSStealthLink(host string, port int, user models.User, stealth *config.StealthConfig) string {
	if stealth == nil || !stealth.IsActive() {
		return buildVLESSLink(host, port, user)
	}
	if stealth.Vision.Enabled {
		return buildVLESSRealityVisionLink(host, stealth.Vision.Port, user, stealth, user.TelegramUsername)
	}
	if stealth.XHTTP.Enabled {
		return buildVLESSRealityXHTTPLink(host, stealth.XHTTP.Port, user, stealth, user.TelegramUsername)
	}
	if stealth.TLS.Enabled {
		return buildVLESSTLSLink(host, stealth.TLS.Port, user, stealth, user.TelegramUsername)
	}
	return buildVLESSLink(host, port, user)
}

// LegacyProtocolsInSubscription reports whether plain VMess/Trojan links belong in a subscription.
// With stealth inbounds (Reality/XHTTP/Vision), legacy TCP links use the wrong port and security.
func LegacyProtocolsInSubscription(stealth *config.StealthConfig) bool {
	return stealth == nil || !stealth.IsActive()
}

// ClientConfigProtocols returns protocols for RioNexTunnel servers[].
func ClientConfigProtocols(stealth *config.StealthConfig) []string {
	if LegacyProtocolsInSubscription(stealth) {
		return SupportedProtocols
	}
	return []string{"vless"}
}

// GetClientLink returns a single client link for the given protocol.
// For vless with stealth enabled, the primary Vision/TCP profile is returned when available.
func GetClientLink(host string, port int, user models.User, protocol string, stealth *config.StealthConfig) string {
	switch protocol {
	case "vmess":
		return buildVMessLink(host, port, user)
	case "trojan":
		return buildTrojanLink(host, port, user)
	case "hysteria2":
		if stealth != nil && stealth.Hysteria2Active() {
			return buildHysteria2Link(host, user, &stealth.Hysteria2)
		}
		return ""
	default:
		return primaryVLESSStealthLink(host, port, user, stealth)
	}
}

// vlessProfiles emits the VLESS stealth profiles (Vision/XHTTP/TLS) only,
// without UDP reserves. Used by multihop so reserves can be attached once
// (hysteria2 per exit, awg once on entry) instead of duplicated per exit.
func vlessProfiles(host string, port int, user models.User, stealth *config.StealthConfig, multihop *config.MultihopConfig, exit *models.Node, remarkBase string) []LinkProfile {
	if remarkBase == "" {
		remarkBase = user.TelegramUsername
	}
	if stealth == nil || !stealth.IsActive() {
		return nil
	}
	var profiles []LinkProfile
	priority := 1
	// Vision/TCP first: lowest latency for multihop and mobile; matches RU→EU relay transport.
	if stealth.Vision.Enabled {
		profiles = append(profiles, LinkProfile{
			Profile: "vision-tcp-primary", Transport: "tcp", Priority: priority,
			Port: stealth.Vision.Port, Tags: "vision-tcp-primary,low-latency",
			Link: buildVLESSRealityVisionLink(host, stealth.Vision.Port, user, stealth, remarkBase),
		})
		priority++
	}
	if stealth.XHTTP.Enabled {
		profiles = append(profiles, LinkProfile{
			Profile: "xhttp-anti-dpi", Transport: "xhttp", Priority: priority,
			Port: stealth.XHTTP.Port, Tags: "xhttp-anti-dpi",
			Link: buildVLESSRealityXHTTPLink(host, stealth.XHTTP.Port, user, stealth, remarkBase),
		})
		priority++
	}
	if stealth.TLS.Enabled {
		profiles = append(profiles, LinkProfile{
			Profile: "tls-mobile", Transport: "tcp", Priority: priority,
			Port: stealth.TLS.Port, Tags: "tls-mobile,mux-hint",
			Link: buildVLESSTLSLink(host, stealth.TLS.Port, user, stealth, remarkBase),
		})
		priority++
	}
	return omitXHTTPProfilesForMultihop(profiles, multihop, exit)
}

// entryReserveProfiles appends the UDP reserves that live on the entry server
// (AWG + Hysteria2) for non-multihop output. Returns the profiles and the next
// priority value.
func entryReserveProfiles(host string, user models.User, stealth *config.StealthConfig, peer *models.WireGuardPeer, priority int) ([]LinkProfile, int) {
	if stealth == nil {
		return nil, priority
	}
	var profiles []LinkProfile
	if stealth.AWGActive() && peer != nil {
		ini := BuildAWGClientConfig(host, &stealth.AWG, peer)
		profiles = append(profiles, LinkProfile{Profile: "awg-udp-reserve", Transport: "awg", Priority: priority, Port: stealth.AWG.PortOrDefault(), Tags: "awg-reserve,udp", Link: BuildAWGURILink(ini), Config: ini})
		priority++
	}
	if stealth.Hysteria2Active() {
		profiles = append(profiles, LinkProfile{
			Profile: "hysteria2-udp", Transport: "hysteria2", Priority: priority,
			Port: stealth.Hysteria2.PortOrDefault(), Tags: "hysteria2-reserve,udp",
			Link: buildHysteria2Link(host, user, &stealth.Hysteria2),
		})
		priority++
	}
	return profiles, priority
}

// GetClientLinkProfiles returns all available stealth profiles for a user.
// remarkBase overrides the URI fragment prefix (e.g. country label "NL"); empty uses telegram username.
func GetClientLinkProfiles(host string, port int, user models.User, stealth *config.StealthConfig, peer *models.WireGuardPeer, multihop *config.MultihopConfig, exit *models.Node, remarkBase string) []LinkProfile {
	if remarkBase == "" {
		remarkBase = user.TelegramUsername
	}
	if stealth == nil || (!stealth.IsActive() && !stealth.AWGActive() && !stealth.Hysteria2Active()) {
		return []LinkProfile{{Profile: "legacy-tcp", Transport: "tcp", Priority: 1, Port: port, Link: buildVLESSLink(host, port, user)}}
	}
	profiles := vlessProfiles(host, port, user, stealth, multihop, exit, remarkBase)
	reserves, _ := entryReserveProfiles(host, user, stealth, peer, len(profiles)+1)
	profiles = append(profiles, reserves...)
	if len(profiles) == 0 {
		return []LinkProfile{{Profile: "legacy-tcp", Transport: "tcp", Priority: 1, Port: port, Link: buildVLESSLink(host, port, user)}}
	}
	return profiles
}

// GetClientLinkProfilesForExits emits transport profiles for each exit assignment so a
// single subscription can list countries (NL, DE, …) as selectable servers.
// For multihop, Hysteria2 reserves point at each exit host (direct EU, bypassing
// the entry) and the AWG reserve is attached once on the entry host.
func GetClientLinkProfilesForExits(host string, port int, user models.User, stealth *config.StealthConfig, peer *models.WireGuardPeer, multihop *config.MultihopConfig, assignments []models.UserExitAssignment) []LinkProfile {
	if len(assignments) == 0 {
		return GetClientLinkProfiles(host, port, user, stealth, peer, multihop, nil, user.TelegramUsername)
	}
	var all []LinkProfile
	priority := 1
	multi := len(assignments) > 1
	for _, a := range assignments {
		client := user
		client.UUID = a.UserExit.UUID
		label := models.ExitDisplayLabel(a.Node)
		remark := user.TelegramUsername
		if multi {
			remark = label
		}
		exit := a.Node
		slug := models.ExitSlug(a.Node)
		profiles := vlessProfiles(host, port, client, stealth, multihop, &exit, remark)
		for _, p := range profiles {
			p.Priority = priority
			if multi {
				if p.Tags != "" {
					p.Tags = p.Tags + "," + slug
				} else {
					p.Tags = slug
				}
				p.Profile = slug + "-" + p.Profile
			}
			all = append(all, p)
			priority++
		}
		creds := exit.ParsedCredentials()
		if creds.Hysteria2ReserveConfigured() {
			if link := buildHysteria2ReserveLink(exit, creds, remark); link != "" {
				profile := "hysteria2-reserve"
				tags := "hysteria2-reserve,udp"
				if multi {
					profile = slug + "-" + profile
					tags = tags + "," + slug
				}
				all = append(all, LinkProfile{
					Profile: profile, Transport: "hysteria2", Priority: priority,
					Port: creds.Hysteria2Port, Tags: tags, Link: link,
				})
				priority++
			}
		}
		for _, r := range creds.AWGReserveList() {
			if awg := AWGConfigFromReserve(r); awg != nil && peer != nil {
				ini := BuildAWGClientConfig(exit.Address, awg, peer)
				profile := "awg-udp-reserve"
				if r.Tag != "" {
					profile = r.Tag
				}
				tags := "awg-reserve,udp"
				if multi {
					profile = slug + "-" + profile
					tags = tags + "," + slug
				}
				all = append(all, LinkProfile{
					Profile: profile, Transport: "awg", Priority: priority,
					Port: awg.PortOrDefault(), Tags: tags, Link: BuildAWGURILink(ini), Config: ini,
				})
				priority++
			}
		}
	}
	return all
}

// omitXHTTPProfilesForMultihop removes XHTTP from client output when an entry→exit chain is active.
// RioNexTunnel subscription mode remembers the last selected server; without this, users can stay
// stuck on XHTTP which often fails to connect on mobile even though Vision/TCP works.
func omitXHTTPProfilesForMultihop(profiles []LinkProfile, multihop *config.MultihopConfig, exit *models.Node) []LinkProfile {
	if !MultihopChainActive(multihop, exit) {
		return profiles
	}
	filtered := make([]LinkProfile, 0, len(profiles))
	priority := 1
	for _, p := range profiles {
		if p.Transport == "xhttp" {
			continue
		}
		p.Priority = priority
		priority++
		filtered = append(filtered, p)
	}
	return filtered
}

// FormatSubscriptionLinks joins profile links with newlines for base64 subscription encoding.
func FormatSubscriptionLinks(profiles []LinkProfile) string {
	lines := make([]string, 0, len(profiles))
	for _, p := range profiles {
		if p.Link != "" {
			lines = append(lines, p.Link)
		}
	}
	return strings.Join(lines, "\n")
}

// EncodeSubscription returns base64-encoded subscription content.
func EncodeSubscription(profiles []LinkProfile) string {
	return base64.StdEncoding.EncodeToString([]byte(FormatSubscriptionLinks(profiles)))
}
