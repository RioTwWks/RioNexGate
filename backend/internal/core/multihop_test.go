package core

import (
	"encoding/json"
	"strings"
	"testing"

	"rionexgate/internal/config"
	"rionexgate/internal/models"
)

func TestResolveClientEndpointUsesEntryNode(t *testing.T) {
	entry := &models.Node{Address: "entry.ru.example", Port: 443}
	ep := ResolveClientEndpoint("panel.local", 8080, models.User{}, entry)
	if ep.Host != "entry.ru.example" || ep.Port != 443 {
		t.Fatalf("unexpected endpoint: %+v", ep)
	}
}

func TestBuildMultihopDataGeneratesOutbounds(t *testing.T) {
	exit := models.Node{
		ID:       2,
		Name:     "exit-eu",
		Address:  "exit.eu.example",
		Port:     8443,
		Role:     models.NodeRoleExit,
		Active:   true,
		Protocol: "vless",
		Credentials: `{"uuid":"relay-uuid","flow":"xtls-rprx-vision","security":"reality","public_key":"pk","short_id":"ab12"}`,
	}
	users := []models.User{{UUID: "user-uuid", TelegramUsername: "user@example.com", ExitNodeID: &exit.ID}}
	multihop := &config.MultihopConfig{Enabled: true, LocalRole: "entry"}

	data := BuildMultihopData(multihop, users, []models.Node{exit}, func(u models.User) *models.Node {
		return &exit
	})
	if !data.Enabled || len(data.Outbounds) != 1 {
		t.Fatalf("expected one outbound, got %+v", data)
	}
	if data.Outbounds[0].Tag != "exit-exit-eu" {
		t.Fatalf("unexpected tag: %s", data.Outbounds[0].Tag)
	}
	if len(data.Routings) != 1 || data.Routings[0].OutboundTag != "exit-exit-eu" {
		t.Fatalf("unexpected routing: %+v", data.Routings)
	}
}

func TestGenerateMultihopXrayConfigWithUICredentials(t *testing.T) {
	exit := models.Node{
		ID:          2,
		Name:        "RelayEU",
		Address:     "exit.eu.example",
		Port:        8443,
		Role:        models.NodeRoleExit,
		Active:      true,
		Protocol:    "vless",
		Credentials: `{"uuid":"relay-uuid","public_key":"pk","short_id":"ab12","sni":"www.cloudflare.com"}`,
	}
	users := []models.User{{UUID: "u1", TelegramUsername: "user@example.com", ExitNodeID: &exit.ID}}
	multihop := BuildMultihopData(
		&config.MultihopConfig{Enabled: true, LocalRole: "entry"},
		users,
		[]models.Node{exit},
		func(models.User) *models.Node { return &exit },
	)

	raw, err := generateXrayConfig(443, "127.0.0.1:10085", "", users, nil, multihop)
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	checks := []string{
		`"security": "reality"`,
		`"flow": "xtls-rprx-vision"`,
		`"serverName": "www.cloudflare.com"`,
		`"publicKey": "pk"`,
		`"shortId": "ab12"`,
	}
	for _, c := range checks {
		if !strings.Contains(body, c) {
			t.Fatalf("missing %q in config:\n%s", c, body)
		}
	}
}

func TestGenerateMultihopXrayConfig(t *testing.T) {
	exit := models.Node{
		ID:       2,
		Name:     "exit-eu",
		Address:  "exit.eu.example",
		Port:     8443,
		Role:     models.NodeRoleExit,
		Active:   true,
		Protocol: "vless",
		Credentials: `{"uuid":"relay-uuid","flow":"xtls-rprx-vision","security":"reality","public_key":"pk","short_id":"ab12"}`,
	}
	users := []models.User{{UUID: "u1", TelegramUsername: "user@example.com"}}
	multihop := BuildMultihopData(
		&config.MultihopConfig{Enabled: true, LocalRole: "entry"},
		users,
		[]models.Node{exit},
		func(models.User) *models.Node { return &exit },
	)

	raw, err := generateXrayConfig(443, "127.0.0.1:10085", "", users, nil, multihop)
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	checks := []string{
		`"tag": "exit-exit-eu"`,
		`"address": "exit.eu.example"`,
		`"protocol": "vless"`,
		`"tag": "exit-exit-eu-chain"`,
		`"proxySettings"`,
		`"routing"`,
		`"outboundTag": "exit-exit-eu-chain"`,
	}
	for _, c := range checks {
		if !strings.Contains(body, c) {
			t.Fatalf("missing %q in config:\n%s", c, body)
		}
	}

	var parsed map[string]interface{}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
}

func TestMultihopStealthIncludesUsersInAllInbounds(t *testing.T) {
	exit := models.Node{
		ID:          2,
		Name:        "RelayEU",
		Address:     "exit.eu.example",
		Port:        8443,
		Role:        models.NodeRoleExit,
		Active:      true,
		Protocol:    "vless",
		Credentials: `{"uuid":"relay-uuid","flow":"xtls-rprx-vision","security":"reality","public_key":"pk","short_id":"ab12"}`,
	}
	userUUID := "e8e5b480-f5c8-4b76-b308-410a338d2c2c"
	users := []models.User{{UUID: userUUID, TelegramUsername: "test@test.test", ExitNodeID: &exit.ID}}
	stealth := &config.StealthConfig{
		Enabled: true,
		Reality: config.StealthRealityConfig{
			Dest:        "www.microsoft.com:443",
			ServerNames: []string{"www.microsoft.com"},
			PrivateKey:  "SNX6hIY7eBmqDCdiR9HhycMkyuKtRty3PqJnhgAsn3w",
			PublicKey:   "Izo7I-b-XfLZP0jTBHhC3zzHZ02-oX57Z1JwB6fgABM",
			ShortIDs:    []string{"a1b2c3d4"},
		},
		XHTTP: config.StealthXHTTPConfig{Enabled: true, Port: 443, Path: "/api/v1/data", Mode: "stream-one", Tag: "vless-xhttp-reality"},
		Vision: config.StealthVisionConfig{Enabled: true, Port: 8443, Tag: "vless-vision-reality"},
	}
	multihop := BuildMultihopData(
		&config.MultihopConfig{Enabled: true, LocalRole: "entry"},
		users,
		[]models.Node{exit},
		func(models.User) *models.Node { return &exit },
	)

	raw, err := generateXrayConfig(443, "127.0.0.1:10085", "", users, stealth, multihop)
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	if !strings.Contains(body, `"id": "`+userUUID+`"`) {
		t.Fatalf("user UUID missing from generated config:\n%s", body)
	}

	var parsed map[string]interface{}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	inbounds, ok := parsed["inbounds"].([]interface{})
	if !ok || len(inbounds) != 2 {
		t.Fatalf("expected 2 stealth inbounds, got %d", len(inbounds))
	}
	for i, inbound := range inbounds {
		ib, ok := inbound.(map[string]interface{})
		if !ok {
			t.Fatalf("inbound %d: unexpected type", i)
		}
		settings, ok := ib["settings"].(map[string]interface{})
		if !ok {
			t.Fatalf("inbound %d: missing settings", i)
		}
		clients, ok := settings["clients"].([]interface{})
		if !ok || len(clients) != 1 {
			t.Fatalf("inbound %d: expected 1 client, got %+v", i, settings["clients"])
		}
		client, ok := clients[0].(map[string]interface{})
		if !ok || client["id"] != userUUID {
			t.Fatalf("inbound %d: unexpected client %+v", i, clients[0])
		}
	}
}

func TestBuildSubscriptionUsesEntryNode(t *testing.T) {
	user := models.User{
		UUID:  "550e8400-e29b-41d4-a716-446655440000",
		TelegramUsername: "test@example.com",
	}
	entry := &models.Node{Address: "entry.ru.example", Port: 443}
	links := BuildSubscriptionLinks("panel.local", 8080, user, nil, entry, nil, nil, nil, "xray")
	if len(links) == 0 {
		t.Fatal("expected links")
	}
	if !strings.Contains(links[0], "entry.ru.example") {
		t.Fatalf("expected entry host in link, got %s", links[0])
	}
	if strings.Contains(links[0], "exit.eu") {
		t.Fatal("exit node must not appear in client links")
	}
}

func TestBuildClientConfigUsesEntryNode(t *testing.T) {
	user := models.User{
		UUID:  "550e8400-e29b-41d4-a716-446655440000",
		TelegramUsername: "test@example.com",
	}
	entry := &models.Node{Address: "entry.ru.example", Port: 443}
	cfg, err := BuildClientConfig("panel.local", 8080, user, 10808, nil, entry, nil, nil, nil, "xray")
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Servers) == 0 || cfg.Servers[0].Host != "entry.ru.example" {
		t.Fatalf("expected entry host in config, got %+v", cfg.Servers)
	}
}

func TestMultihopChainActive(t *testing.T) {
	exit := &models.Node{Role: models.NodeRoleExit, Active: true}
	multihop := &config.MultihopConfig{Enabled: true, LocalRole: "entry"}
	if !MultihopChainActive(multihop, exit) {
		t.Fatal("expected active multihop chain")
	}
	if MultihopChainActive(nil, exit) || MultihopChainActive(multihop, nil) {
		t.Fatal("expected inactive without multihop config or exit node")
	}
	inactiveExit := &models.Node{Role: models.NodeRoleExit, Active: false}
	if MultihopChainActive(multihop, inactiveExit) {
		t.Fatal("inactive exit must not activate multihop chain filtering")
	}
}

func TestGetClientLinkProfilesOmitsXHTTPForMultihop(t *testing.T) {
	user := models.User{UUID: "uuid-1", TelegramUsername: "test@test.test"}
	stealth := testStealthConfig()
	exit := &models.Node{Role: models.NodeRoleExit, Active: true}
	multihop := &config.MultihopConfig{Enabled: true, LocalRole: "entry"}

	profiles := GetClientLinkProfiles("host.example", 443, user, stealth, nil, multihop, exit, "")
	if len(profiles) != 1 {
		t.Fatalf("expected vision-only profile for multihop, got %d: %+v", len(profiles), profiles)
	}
	if profiles[0].Profile != "vision-tcp-primary" || profiles[0].Transport != "tcp" || profiles[0].Priority != 1 {
		t.Fatalf("unexpected multihop profile: %+v", profiles[0])
	}

	withoutMultihop := GetClientLinkProfiles("host.example", 443, user, stealth, nil, nil, nil, "")
	if len(withoutMultihop) != 2 {
		t.Fatalf("expected vision+xhttp without multihop, got %d", len(withoutMultihop))
	}
}

func TestBuildSubscriptionOmitsXHTTPForMultihop(t *testing.T) {
	user := models.User{UUID: "uuid-1", TelegramUsername: "test@test.test"}
	stealth := testStealthConfig()
	exit := models.Node{Role: models.NodeRoleExit, Active: true}
	multihop := &config.MultihopConfig{Enabled: true, LocalRole: "entry"}
	exits := []models.UserExitAssignment{{
		UserExit: models.UserExit{UUID: user.UUID},
		Node:     exit,
	}}

	links := BuildSubscriptionLinks("host.example", 443, user, stealth, nil, exits, multihop, nil, "xray")
	if len(links) != 1 {
		t.Fatalf("expected 1 subscription link for multihop, got %d: %v", len(links), links)
	}
	if !strings.Contains(links[0], "xtls-rprx-vision") || strings.Contains(links[0], "type=xhttp") {
		t.Fatalf("expected vision-only subscription link, got %s", links[0])
	}
}

func TestBuildClientConfigOmitsXHTTPProfilesForMultihop(t *testing.T) {
	user := models.User{UUID: "uuid-1", TelegramUsername: "test@test.test"}
	stealth := testStealthConfig()
	exit := models.Node{Role: models.NodeRoleExit, Active: true}
	multihop := &config.MultihopConfig{Enabled: true, LocalRole: "entry"}
	exits := []models.UserExitAssignment{{
		UserExit: models.UserExit{UUID: user.UUID},
		Node:     exit,
	}}

	cfg, err := BuildClientConfig("host.example", 443, user, 10808, stealth, nil, exits, multihop, nil, "xray")
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Profiles) != 1 || cfg.Profiles[0].Profile != "vision-tcp-primary" {
		t.Fatalf("expected vision-only client config profiles, got %+v", cfg.Profiles)
	}
	if cfg.Servers[0].Params["type"] != "tcp" || cfg.Servers[0].Port != 8443 {
		t.Fatalf("expected vision server params, got port=%d params=%+v", cfg.Servers[0].Port, cfg.Servers[0].Params)
	}
}

func TestGetClientLinkProfilesForExitsMultiCountry(t *testing.T) {
	user := models.User{ID: 1, UUID: "uuid-primary", TelegramUsername: "user@example.com"}
	stealth := testStealthConfig()
	multihop := &config.MultihopConfig{Enabled: true, LocalRole: "entry"}
	nl := models.Node{ID: 10, Name: "NL-AMS", Region: "NL", Role: models.NodeRoleExit, Active: true}
	de := models.Node{ID: 11, Name: "DE-FRA", Region: "DE", Role: models.NodeRoleExit, Active: true}
	assignments := []models.UserExitAssignment{
		{UserExit: models.UserExit{UserID: 1, NodeID: 10, UUID: "uuid-primary", Priority: 100}, Node: nl},
		{UserExit: models.UserExit{UserID: 1, NodeID: 11, UUID: "uuid-de", Priority: 200}, Node: de},
	}

	profiles := GetClientLinkProfilesForExits("entry.ru.example", 443, user, stealth, nil, multihop, assignments)
	if len(profiles) != 2 {
		t.Fatalf("expected 2 vision profiles (one per country), got %d: %+v", len(profiles), profiles)
	}
	for _, p := range profiles {
		if p.Transport != "tcp" || strings.Contains(p.Link, "type=xhttp") {
			t.Fatalf("multihop must be vision-only: %+v", p)
		}
	}
	if !strings.Contains(profiles[0].Link, "#NL") && !strings.HasSuffix(profiles[0].Link, "NL") {
		// fragment is URL-encoded country label
		if !strings.Contains(profiles[0].Link, "NL") {
			t.Fatalf("expected NL remark in first link: %s", profiles[0].Link)
		}
	}
	if !strings.Contains(profiles[1].Link, "DE") {
		t.Fatalf("expected DE remark in second link: %s", profiles[1].Link)
	}
	if profiles[0].Link == profiles[1].Link {
		t.Fatal("profiles for different exits must differ (uuid/remark)")
	}
	if !strings.Contains(profiles[1].Link, "uuid-de") {
		t.Fatalf("secondary exit must use its own UUID: %s", profiles[1].Link)
	}
}

func TestExpandInboundUsersMultiExit(t *testing.T) {
	users := []models.User{{ID: 1, UUID: "u1", TelegramUsername: "a@b.c"}}
	assignments := []models.UserExitAssignment{
		{UserExit: models.UserExit{UserID: 1, UUID: "u1"}},
		{UserExit: models.UserExit{UserID: 1, UUID: "u2"}},
	}
	expanded := ExpandInboundUsers(users, assignments)
	if len(expanded) != 2 {
		t.Fatalf("expected 2 inbound clients, got %d", len(expanded))
	}
	if expanded[0].UUID != "u1" || expanded[1].UUID != "u2" {
		t.Fatalf("unexpected uuids: %+v", expanded)
	}
}

func TestBuildMultihopDataFromAssignmentsRoutesPerExit(t *testing.T) {
	nl := models.Node{
		ID: 10, Name: "nl", Address: "nl.example", Port: 8443, Role: models.NodeRoleExit, Active: true,
		Credentials: `{"uuid":"relay-nl","public_key":"pk","short_id":"ab"}`,
	}
	de := models.Node{
		ID: 11, Name: "de", Address: "de.example", Port: 8443, Role: models.NodeRoleExit, Active: true,
		Credentials: `{"uuid":"relay-de","public_key":"pk","short_id":"cd"}`,
	}
	data := BuildMultihopDataFromAssignments(
		&config.MultihopConfig{Enabled: true, LocalRole: "entry"},
		[]models.UserExitAssignment{
			{UserExit: models.UserExit{UUID: "uuid-nl", NodeID: 10}, Node: nl},
			{UserExit: models.UserExit{UUID: "uuid-de", NodeID: 11}, Node: de},
			{UserExit: models.UserExit{UUID: "uuid-nl2", NodeID: 10}, Node: nl},
		},
	)
	if !data.Enabled || len(data.Outbounds) != 2 {
		t.Fatalf("expected 2 outbounds, got %+v", data)
	}
	if len(data.Routings) != 2 {
		t.Fatalf("expected 2 routing rules, got %+v", data.Routings)
	}
}
