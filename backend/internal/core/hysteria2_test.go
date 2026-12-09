package core

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"rionexgate/internal/config"
	"rionexgate/internal/models"
)

func testHysteria2Config() config.StealthHysteria2Config {
	return config.StealthHysteria2Config{Enabled: true, Port: 443, ObfsPassword: "obfs-pass"}
}

func TestBuildHysteria2ServerConfig(t *testing.T) {
	h2 := testHysteria2Config()
	out, err := BuildHysteria2ServerConfig(&h2, []models.User{{TelegramUsername: "a@b.c", UUID: "uuid-1"}})
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	for _, want := range []string{`listen: ":443"`, "type: userpass", "type: salamander", "obfs-pass", `"uuid-1": "uuid-1"`, `cert: "cert.pem"`, `key: "key.pem"`, "sniGuard: disable"} {
		if !strings.Contains(s, want) {
			t.Fatalf("config missing %q:\n%s", want, s)
		}
	}
}

func TestBuildHysteria2ServerConfigRequiresObfs(t *testing.T) {
	h2 := testHysteria2Config()
	h2.ObfsPassword = ""
	if _, err := BuildHysteria2ServerConfig(&h2, nil); err == nil {
		t.Fatal("expected error for empty obfs_password")
	}
}

func TestBuildHysteria2ServerConfigPortRange(t *testing.T) {
	h2 := testHysteria2Config()
	h2.PortRange = "20000-50000"
	out, err := BuildHysteria2ServerConfig(&h2, []models.User{{TelegramUsername: "a@b.c", UUID: "uuid-1"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `listen: ":20000-50000"`) {
		t.Fatalf("config missing port range listen:\n%s", out)
	}
}

func TestBuildHysteria2LinkPortRange(t *testing.T) {
	h2 := testHysteria2Config()
	h2.PortRange = "20000-50000"
	link := buildHysteria2Link("h.example", models.User{TelegramUsername: "a@b.c", UUID: "uuid-1"}, &h2)
	if !strings.Contains(link, "uuid-1:uuid-1@h.example:20000-50000") {
		t.Fatalf("link missing port range: %q", link)
	}
}

func TestListenAddr(t *testing.T) {
	if got := (&config.StealthHysteria2Config{Port: 443}).ListenAddr(); got != ":443" {
		t.Fatalf("got %q", got)
	}
	if got := (&config.StealthHysteria2Config{Port: 443, PortRange: "20000-50000"}).ListenAddr(); got != ":20000-50000" {
		t.Fatalf("got %q", got)
	}
}

func TestBuildHysteria2Link(t *testing.T) {
	h2 := testHysteria2Config()
	link := buildHysteria2Link("h.example", models.User{TelegramUsername: "a@b.c", UUID: "uuid-1"}, &h2)
	for _, want := range []string{"hysteria2://", "uuid-1:uuid-1@h.example:443", "obfs=salamander", "obfs-password=obfs-pass", "insecure=1"} {
		if !strings.Contains(link, want) {
			t.Fatalf("link %q missing %q", link, want)
		}
	}
}

func TestGetClientLinkProfilesWithHysteria2(t *testing.T) {
	s := testStealthConfig()
	s.Hysteria2 = testHysteria2Config()
	p := GetClientLinkProfiles("h", 443, models.User{TelegramUsername: "u", UUID: "uuid-1"}, s, nil, nil, nil, "")
	found := false
	for _, pr := range p {
		if pr.Transport == "hysteria2" {
			found = true
			if !strings.HasPrefix(pr.Link, "hysteria2://") {
				t.Fatalf("bad link: %s", pr.Link)
			}
		}
	}
	if !found {
		t.Fatalf("no hysteria2 profile: %+v", p)
	}
}

func TestBuildSubscriptionWithHysteria2(t *testing.T) {
	s := testStealthConfig()
	s.Hysteria2 = testHysteria2Config()
	for _, l := range BuildSubscriptionLinks("h", 443, models.User{TelegramUsername: "u", UUID: "uuid-1"}, s, nil, nil, nil, nil, "xray") {
		if strings.HasPrefix(l, "hysteria2://") {
			return
		}
	}
	t.Fatal("no hysteria2 line in subscription")
}

func TestGetClientLinkHysteria2Proto(t *testing.T) {
	s := testStealthConfig()
	s.Hysteria2 = testHysteria2Config()
	link := GetClientLink("h", 443, models.User{TelegramUsername: "u", UUID: "uuid-1"}, "hysteria2", s)
	if !strings.HasPrefix(link, "hysteria2://") {
		t.Fatalf("expected hysteria2 link, got %q", link)
	}
}

func TestEnsureHysteria2TLS(t *testing.T) {
	dir := t.TempDir()
	cert := filepath.Join(dir, "cert.pem")
	key := filepath.Join(dir, "key.pem")
	if err := EnsureHysteria2TLS(cert, key); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{cert, key} {
		if _, err := os.Stat(f); err != nil {
			t.Fatalf("missing %s: %v", f, err)
		}
	}
	// Second call must be a no-op (files already exist).
	if err := EnsureHysteria2TLS(cert, key); err != nil {
		t.Fatal(err)
	}
}

func TestYAMLStringEscapes(t *testing.T) {
	got := yamlString(`a"b\c` + "\n")
	if got != `"a\"b\\c\n"` {
		t.Fatalf("unexpected escape: %q", got)
	}
}

func hysteriaBinary() string {
	if p := strings.TrimSpace(os.Getenv("HYSTERIA_BIN")); p != "" {
		return p
	}
	p, err := exec.LookPath("hysteria")
	if err != nil {
		return ""
	}
	return p
}

// TestHysteria2ConfigValidate runs the real hysteria binary against a generated
// config. Hysteria2 has no `check` subcommand, so we start `hysteria server` and
// assert it stays alive until a short timeout (an invalid config makes it exit
// immediately with a non-zero code and an error on stderr).
func TestHysteria2ConfigValidate(t *testing.T) {
	if os.Getenv("CI") == "" && os.Getenv("RUN_HYSTERIA_TEST") == "" {
		t.Skip("set RUN_HYSTERIA_TEST=1 or run in CI to validate with hysteria binary")
	}
	bin := hysteriaBinary()
	if bin == "" {
		t.Skip("hysteria binary not in PATH (set HYSTERIA_BIN)")
	}

	h2 := testHysteria2Config()
	h2.Port = 18443 // unprivileged port — the test validates config parsing, not privileged bind
	users := []models.User{{UUID: "b831381d-6324-4d53-ad4f-8cda48b30811", TelegramUsername: "test@example.com"}}
	data, err := BuildHysteria2ServerConfig(&h2, users)
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	// cert/key basenames in the config resolve against the process CWD.
	if err := EnsureHysteria2TLS(filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, data, 0o644); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "server", "-c", cfgPath, "--disable-update-check")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if ctx.Err() == nil {
		t.Fatalf("hysteria server exited before timeout (config invalid?): %v\n%s", err, out)
	}
}
