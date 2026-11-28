package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Port             string
	BindAddr         string
	DBPath           string
	UploadDir        string
	APIToken         string
	CORSAllowOrigin  string
	NotifyWebhookURL string
	SeedDemo         bool
	Timezone         string
	TrustedProxies   string

	AuthUsername  string
	AdminPassword string
	SessionTTL    time.Duration
	CookieSecure  bool
	SessionCookie string
}

func Load() Config {
	return Config{
		Port:             env("PORT", "8080"),
		BindAddr:         env("BIND_ADDR", "0.0.0.0"),
		DBPath:           env("DB_PATH", "./storage/data.db"),
		UploadDir:        env("UPLOAD_DIR", "./storage/attachments"),
		APIToken:         env("API_TOKEN", ""),
		CORSAllowOrigin:  env("CORS_ALLOW_ORIGIN", "*"),
		NotifyWebhookURL: env("NOTIFY_WEBHOOK_URL", ""),
		SeedDemo:         envBool("SEED_DEMO", true),
		Timezone:         env("TZ", "Asia/Shanghai"),
		TrustedProxies:   env("TRUSTED_PROXIES", "127.0.0.1,::1"),
		AuthUsername:     env("AUTH_USERNAME", "admin"),
		AdminPassword:    env("ADMIN_PASSWORD", ""),
		SessionTTL:       time.Duration(envInt("SESSION_TTL_HOURS", 168)) * time.Hour,
		CookieSecure:     envBool("COOKIE_SECURE", false),
		SessionCookie:    env("SESSION_COOKIE", "nest_session"),
	}
}

func env(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	v, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(v) == "" {
		return fallback
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}
	return b
}

func envInt(key string, fallback int) int {
	v, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(v) == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}
