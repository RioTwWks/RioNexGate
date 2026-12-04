package core

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"text/template"
	"time"

	"rionexgate/internal/config"
	"rionexgate/internal/models"
)

// hysteria2TemplateData is passed to hysteria2.yaml.tmpl (native Hysteria2 server
// config, https://v2.hysteria.network/docs/getting-started/Server).
type hysteria2TemplateData struct {
	Port         int
	CertPath     string
	KeyPath      string
	ObfsPassword string
	Users        []models.User
}

// BuildHysteria2ServerConfig renders the native Hysteria2 server YAML for the
// reserve inbound. Auth is userpass keyed per-user: username = password = UUID
// (the email cannot be a map key — Hysteria2's koanf parser treats "." as a
// nesting delimiter). Salamander obfs uses the configured shared password.
func BuildHysteria2ServerConfig(h2 *config.StealthHysteria2Config, users []models.User) ([]byte, error) {
	if h2 == nil || !h2.Enabled {
		return nil, fmt.Errorf("hysteria2 not enabled")
	}
	if h2.ObfsPassword == "" {
		return nil, fmt.Errorf("hysteria2 obfs_password is required")
	}
	data := hysteria2TemplateData{
		Port:         h2.PortOrDefault(),
		CertPath:     filepath.Base(h2.CertPathOrDefault()),
		KeyPath:      filepath.Base(h2.KeyPathOrDefault()),
		ObfsPassword: h2.ObfsPassword,
		Users:        users,
	}
	return renderHysteria2Template(data)
}

func renderHysteria2Template(data hysteria2TemplateData) ([]byte, error) {
	content, err := templateFS.ReadFile("templates/hysteria2.yaml.tmpl")
	if err != nil {
		return nil, err
	}
	funcMap := template.FuncMap{"yamlString": yamlString}
	tmpl, err := template.New("hysteria2.yaml.tmpl").Funcs(funcMap).Parse(string(content))
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// yamlString quotes a value as a YAML double-quoted scalar, escaping backslash,
// quote and control characters. Used for user-controlled secrets and identifiers
// so template output can never break out of the scalar.
func yamlString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '\\':
			b.WriteString("\\\\")
		case '"':
			b.WriteString("\\\"")
		case '\n':
			b.WriteString("\\n")
		case '\r':
			b.WriteString("\\r")
		case '\t':
			b.WriteString("\\t")
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// EnsureHysteria2TLS guarantees a certificate/key pair exists at certPath /
// keyPath, generating a self-signed ECDSA P-256 certificate when either file is
// missing. Clients connect with insecure=1 so the certificate is only used to
// complete the TLS handshake, not for trust.
func EnsureHysteria2TLS(certPath, keyPath string) error {
	if fileExists(certPath) && fileExists(keyPath) {
		return nil
	}

	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return fmt.Errorf("hysteria2 tls: generate key: %w", err)
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return fmt.Errorf("hysteria2 tls: serial: %w", err)
	}
	now := time.Now()
	tmpl := x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "hysteria2"},
		NotBefore:    now.Add(-time.Hour),
		NotAfter:     now.AddDate(10, 0, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{"localhost"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &priv.PublicKey, priv)
	if err != nil {
		return fmt.Errorf("hysteria2 tls: create certificate: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(certPath), 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(keyPath), 0o755); err != nil {
		return err
	}

	certOut := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	if err := os.WriteFile(certPath, certOut, 0o600); err != nil {
		return fmt.Errorf("hysteria2 tls: write cert: %w", err)
	}
	keyDER, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		return fmt.Errorf("hysteria2 tls: marshal key: %w", err)
	}
	keyOut := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	if err := os.WriteFile(keyPath, keyOut, 0o600); err != nil {
		return fmt.Errorf("hysteria2 tls: write key: %w", err)
	}
	return nil
}

func fileExists(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
