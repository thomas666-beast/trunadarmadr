package config

import (
	"os"
	"path/filepath"

	"github.com/joho/godotenv"
)

type Config struct {
	DatabaseURL        string
	NodeHostname       string
	PeerAddr           string
	UserAddr           string
	AdminAddr          string
	DataDir            string
	KeyPassphrase      string
	SessionSecret      string
	TLSCertFile        string
	TLSKeyFile         string
	PeerCAFile         string
	CookieSecure       bool
	TrustedProxies     string // comma-separated IPs/CIDRs whose X-Forwarded-For is trusted
	AuditRetentionDays int    // 0 keeps audit entries forever
	SendLimitPerHour   int    // per-user sends per hour; 0 disables
}

func loadDotenv() {
	if f := os.Getenv("TRUNA_ENV_FILE"); f != "" {
		_ = godotenv.Load(f)
		return
	}
	dir, err := os.Getwd()
	if err != nil {
		return
	}
	for {
		p := filepath.Join(dir, ".env")
		if _, err := os.Stat(p); err == nil {
			_ = godotenv.Load(p)
			return
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return
		}
		dir = parent
	}
}

func Load() Config {
	loadDotenv()
	return Config{
		DatabaseURL:        must("TRUNA_DATABASE_URL"),
		NodeHostname:       must("TRUNA_NODE_HOSTNAME"),
		PeerAddr:           env("TRUNA_PEER_ADDR", ":8443"),
		UserAddr:           env("TRUNA_USER_ADDR", ":8080"),
		AdminAddr:          env("TRUNA_ADMIN_ADDR", ":8081"),
		DataDir:            env("TRUNA_DATA_DIR", "./data"),
		KeyPassphrase:      must("TRUNA_KEY_PASSPHRASE"),
		SessionSecret:      must("TRUNA_SESSION_SECRET"),
		TLSCertFile:        env("TRUNA_TLS_CERT", ""),
		TLSKeyFile:         env("TRUNA_TLS_KEY", ""),
		PeerCAFile:         env("TRUNA_PEER_CA_FILE", ""),
		CookieSecure:       os.Getenv("TRUNA_COOKIE_SECURE") != "false",
		TrustedProxies:     env("TRUNA_TRUSTED_PROXIES", ""),
		AuditRetentionDays: envInt("TRUNA_AUDIT_RETENTION_DAYS", 0),
		SendLimitPerHour:   envInt("TRUNA_SEND_LIMIT_PER_HOUR", 200),
	}
}

func TestDatabaseURL() string {
	loadDotenv()
	return must("TRUNA_TEST_DATABASE_URL")
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func must(k string) string {
	v := os.Getenv(k)
	if v == "" {
		panic("missing required env var: " + k)
	}
	return v
}

func TestDatabaseURLB() string {
	loadDotenv()
	return must("TRUNA_TEST_DATABASE_URL_B")
}
