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

func TestGetClientLinkProfilesForExitsHysteria2Reserve(t *testing.T) {
	user := models.User{ID: 1, UUID: "uuid-primary", Email: "user@example.com"}
	stealth := testStealthConfig()
	multihop := &config.MultihopConfig{Enabled: true, LocalRole: "entry"}
	nl := testExitNodeWithHysteria2("nl", "nl.example.com", "NL", "reserve-nl")
	de := testExitNodeWithHysteria2("de", "de.example.com", "DE", "reserve-de")
	assignments := []models.UserExitAssignment{
		{UserExit: models.UserExit{UserID: 1, NodeID: 10, UUID: "uuid-primary", Email: "user@example.com"}, Node: nl},
		{UserExit: models.UserExit{UserID: 1, NodeID: 11, UUID: "uuid-de", Email: "user@example.com/de"}, Node: de},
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

func TestGetClientLinkProfilesForExitsAWGOnce(t *testing.T) {
	user := models.User{ID: 1, UUID: "uuid-primary", Email: "user@example.com"}
	stealth := testStealthConfig()
	stealth.AWG = *testAWGConfig()
	peer := testAWGPeer()
	multihop := &config.MultihopConfig{Enabled: true, LocalRole: "entry"}
	nl := models.Node{ID: 10, Name: "NL-AMS", Region: "NL", Role: models.NodeRoleExit, Active: true}
	de := models.Node{ID: 11, Name: "DE-FRA", Region: "DE", Role: models.NodeRoleExit, Active: true}
	assignments := []models.UserExitAssignment{
		{UserExit: models.UserExit{UserID: 1, NodeID: 10, UUID: "uuid-primary", Email: "user@example.com"}, Node: nl},
		{UserExit: models.UserExit{UserID: 1, NodeID: 11, UUID: "uuid-de", Email: "user@example.com/de"}, Node: de},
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
	if awgCount != 1 {
		t.Fatalf("expected exactly 1 awg reserve (not duplicated per exit), got %d: %+v", awgCount, profiles)
	}
}
