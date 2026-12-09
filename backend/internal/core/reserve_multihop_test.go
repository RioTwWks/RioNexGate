package core

import (
	"strings"
	"testing"

	"rionexgate/internal/config"
	"rionexgate/internal/models"
)

func testExitNodeWithHysteria2(name, addr, region, uuid string) models.Node {
	return models.Node{
		Name: name, Address: addr, Port: 8443, Region: region,
		Role: models.NodeRoleExit, Active: true,
		Credentials: `{"uuid":"relay","hysteria2_port":443,"hysteria2_obfs_password":"obfs-secret","hysteria2_uuid":"` + uuid + `"}`,
	}
}

func TestBuildHysteria2ReserveLink(t *testing.T) {
	exit := testExitNodeWithHysteria2("nl", "nl.example.com", "NL", "reserve-uuid")
	link := buildHysteria2ReserveLink(exit, exit.ParsedCredentials(), "NL")
	for _, want := range []string{
		"hysteria2://", "reserve-uuid:reserve-uuid@nl.example.com:443",
		"obfs=salamander", "obfs-password=obfs-secret", "insecure=1",
	} {
		if !strings.Contains(link, want) {
			t.Fatalf("link %q missing %q", link, want)
		}
	}
}

func TestBuildHysteria2ReserveLinkRequiresConfig(t *testing.T) {
	exit := models.Node{Address: "nl.example.com", Role: models.NodeRoleExit}
	if link := buildHysteria2ReserveLink(exit, exit.ParsedCredentials(), "NL"); link != "" {
		t.Fatalf("expected empty link without hysteria2 credentials, got %q", link)
	}
}

func TestBuildHysteria2ReserveLinkPortRange(t *testing.T) {
	exit := models.Node{Address: "nl.example.com", Role: models.NodeRoleExit,
		Credentials: `{"hysteria2_port_range":"20000-50000","hysteria2_obfs_password":"obfs-secret","hysteria2_uuid":"reserve-uuid"}`}
	link := buildHysteria2ReserveLink(exit, exit.ParsedCredentials(), "NL")
	if !strings.Contains(link, "reserve-uuid:reserve-uuid@nl.example.com:20000-50000") {
		t.Fatalf("link missing port range: %q", link)
	}
}

func TestGetClientLinkProfilesForExitsHysteria2Reserve(t *testing.T) {
	user := models.User{ID: 1, UUID: "uuid-primary", TelegramUsername: "user@example.com"}
	stealth := testStealthConfig()
	multihop := &config.MultihopConfig{Enabled: true, LocalRole: "entry"}
	nl := testExitNodeWithHysteria2("nl", "nl.example.com", "NL", "reserve-nl")
	de := testExitNodeWithHysteria2("de", "de.example.com", "DE", "reserve-de")
	assignments := []models.UserExitAssignment{
		{UserExit: models.UserExit{UserID: 1, NodeID: 10, UUID: "uuid-primary"}, Node: nl},
		{UserExit: models.UserExit{UserID: 1, NodeID: 11, UUID: "uuid-de"}, Node: de},
	}

	profiles := GetClientLinkProfilesForExits("entry.ru.example", 443, user, stealth, nil, multihop, assignments)

	var h2Links []string
	for _, p := range profiles {
		if p.Transport == "hysteria2" {
			h2Links = append(h2Links, p.Link)
		}
	}
	if len(h2Links) != 2 {
		t.Fatalf("expected 2 hysteria2 reserve links (one per exit), got %d: %+v", len(h2Links), profiles)
	}
	if !strings.Contains(h2Links[0], "nl.example.com") || !strings.Contains(h2Links[1], "de.example.com") {
		t.Fatalf("hysteria2 reserve must point at exit hosts, got %v", h2Links)
	}
	for _, l := range h2Links {
		if strings.Contains(l, "entry.ru.example") {
			t.Fatalf("reserve must bypass entry, got %s", l)
		}
	}
}

func TestGetClientLinkProfilesForExitsAWGReservePerExit(t *testing.T) {
	user := models.User{ID: 1, UUID: "uuid-primary", TelegramUsername: "user@example.com"}
	stealth := testStealthConfig() // no AWG on the entry for this test
	peer := testAWGPeer()
	multihop := &config.MultihopConfig{Enabled: true, LocalRole: "entry"}
	nl := models.Node{ID: 10, Name: "NL-AMS", Region: "NL", Address: "nl.example.com", Role: models.NodeRoleExit, Active: true,
		Credentials: `{"awg_port":51820,"awg_server_private_key":"spk","awg_server_public_key":"spub","awg_subnet":"10.8.0.0/24","awg_server_address":"10.8.0.1/24"}`}
	de := models.Node{ID: 11, Name: "DE-FRA", Region: "DE", Address: "de.example.com", Role: models.NodeRoleExit, Active: true,
		Credentials: `{"awg_port":51820,"awg_server_private_key":"spk2","awg_server_public_key":"spub2","awg_subnet":"10.9.0.0/24","awg_server_address":"10.9.0.1/24"}`}
	assignments := []models.UserExitAssignment{
		{UserExit: models.UserExit{UserID: 1, NodeID: 10, UUID: "uuid-primary"}, Node: nl},
		{UserExit: models.UserExit{UserID: 1, NodeID: 11, UUID: "uuid-de"}, Node: de},
	}

	profiles := GetClientLinkProfilesForExits("entry.ru.example", 443, user, stealth, peer, multihop, assignments)

	var awgLinks []string
	for _, p := range profiles {
		if p.Transport == "awg" {
			awgLinks = append(awgLinks, p.Link)
			if !strings.HasPrefix(p.Link, "awg://") {
				t.Fatalf("bad awg link: %s", p.Link)
			}
		}
	}
	if len(awgLinks) != 2 {
		t.Fatalf("expected 2 awg reserve links (one per exit), got %d: %+v", len(awgLinks), profiles)
	}
}

func TestAWGConfigFromNodeCredentials(t *testing.T) {
	creds := models.NodeCredentials{
		AWGPort: 51820, AWGServerPrivateKey: "spk", AWGServerPublicKey: "spub",
		AWGSubnet: "10.8.0.0/24", AWGServerAddress: "10.8.0.1/24",
		AWGJc: 4, AWGJmin: 40, AWGJmax: 70, AWGS1: 84,
	}
	awg := AWGConfigFromNodeCredentials(creds)
	if awg == nil {
		t.Fatal("expected awg config")
	}
	if awg.Port != 51820 || awg.PrivateKey != "spk" || awg.PublicKey != "spub" || awg.Jc != 4 {
		t.Fatalf("unexpected awg config: %+v", awg)
	}
	if AWGConfigFromNodeCredentials(models.NodeCredentials{}) != nil {
		t.Fatal("expected nil for empty credentials")
	}
}

func TestResolveAWGSubnet(t *testing.T) {
	// No reserves anywhere → no subnet.
	if _, ok := ResolveAWGSubnet(nil, nil); ok {
		t.Fatal("expected no subnet")
	}
	// Entry AWG enabled → entry subnet wins.
	entry := testStealthConfig()
	entry.AWG = *testAWGConfig()
	if s, ok := ResolveAWGSubnet(entry, nil); !ok || s != "10.8.0.0/24" {
		t.Fatalf("expected entry subnet, got %q ok=%v", s, ok)
	}
	// Entry AWG off, exit has AWG reserve → exit subnet.
	exit := models.Node{Role: models.NodeRoleExit, Active: true,
		Credentials: `{"awg_port":51820,"awg_server_private_key":"spk","awg_server_public_key":"spub","awg_subnet":"10.9.0.0/24"}`}
	exits := []models.UserExitAssignment{{Node: exit}}
	s, ok := ResolveAWGSubnet(testStealthConfig(), exits)
	if !ok || s != "10.9.0.0/24" {
		t.Fatalf("expected exit subnet, got %q ok=%v", s, ok)
	}
	// Exit without AWG reserve → no subnet.
	plain := models.Node{Role: models.NodeRoleExit, Active: true}
	if _, ok := ResolveAWGSubnet(testStealthConfig(), []models.UserExitAssignment{{Node: plain}}); ok {
		t.Fatal("expected no subnet for exit without AWG reserve")
	}
}

func TestAWGReserveList(t *testing.T) {
	// Legacy single awg_* set → one preset.
	c := models.NodeCredentials{AWGPort: 51820, AWGServerPrivateKey: "spk"}
	list := c.AWGReserveList()
	if len(list) != 1 || list[0].Port != 51820 || list[0].ServerPrivateKey != "spk" {
		t.Fatalf("expected single legacy preset, got %+v", list)
	}
	// Explicit awg_reserves list → all presets.
	c2 := models.NodeCredentials{AWGReserves: []models.AWGReserveCredentials{
		{Port: 51820, ServerPrivateKey: "spk", Tag: "default"},
		{Port: 443, ServerPrivateKey: "spk2", Tag: "mobile"},
	}}
	list2 := c2.AWGReserveList()
	if len(list2) != 2 || list2[1].Tag != "mobile" || list2[1].Port != 443 {
		t.Fatalf("expected 2 presets, got %+v", list2)
	}
	// Empty → none.
	if got := (models.NodeCredentials{}).AWGReserveList(); len(got) != 0 {
		t.Fatalf("expected empty, got %+v", got)
	}
}

func TestGetClientLinkProfilesForExitsAWGMultiPreset(t *testing.T) {
	user := models.User{ID: 1, UUID: "uuid-primary", TelegramUsername: "user@example.com"}
	stealth := testStealthConfig()
	peer := testAWGPeer()
	multihop := &config.MultihopConfig{Enabled: true, LocalRole: "entry"}
	nl := models.Node{ID: 10, Name: "NL-AMS", Region: "NL", Address: "nl.example.com", Role: models.NodeRoleExit, Active: true,
		Credentials: `{"awg_reserves":[{"port":51820,"server_private_key":"spk","server_public_key":"spub","subnet":"10.8.0.0/24","server_address":"10.8.0.1/24","tag":"default"},{"port":443,"server_private_key":"spk2","server_public_key":"spub2","subnet":"10.8.0.0/24","server_address":"10.8.0.1/24","tag":"mobile"}]}`}
	assignments := []models.UserExitAssignment{
		{UserExit: models.UserExit{UserID: 1, NodeID: 10, UUID: "uuid-primary"}, Node: nl},
	}

	profiles := GetClientLinkProfilesForExits("entry.ru.example", 443, user, stealth, peer, multihop, assignments)

	awgCount := 0
	for _, p := range profiles {
		if p.Transport == "awg" {
			awgCount++
			if !strings.HasPrefix(p.Link, "awg://") {
				t.Fatalf("bad awg link: %s", p.Link)
			}
		}
	}
	if awgCount != 2 {
		t.Fatalf("expected 2 awg presets, got %d: %+v", awgCount, profiles)
	}
}
