// Package config loads and validates runtime configuration from environment variables.
// See .env.example for every variable and its default.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	EnvDevelopment = "development"
	EnvProduction  = "production"

	devJWTSecret    = "dev-only-insecure-jwt-secret-change-me!!"
	minSecretLength = 32
)

// Config is the complete runtime configuration.
type Config struct {
	Env      string
	HTTP     HTTP
	Log      Log
	Database Database
	Auth     Auth
	Redis    Redis
	Kafka    Kafka
	OpenWiFi OpenWiFi
}

// HTTP configures the API server.
type HTTP struct {
	Addr            string
	ShutdownTimeout time.Duration
	AllowedOrigins  []string
}

// Log configures structured logging.
type Log struct {
	Level  string // debug | info | warn | error
	Format string // json | text
}

// Database configures PostgreSQL. URL is required.
type Database struct {
	URL         string
	MaxConns    int32
	AutoMigrate bool
}

// Auth configures access tokens.
type Auth struct {
	JWTSecret string
	JWTIssuer string
	TokenTTL  time.Duration
}

// Redis configures the runtime-state cache. An empty Addr disables it.
type Redis struct {
	Addr       string
	Password   string
	RuntimeTTL time.Duration
}

// Kafka configures event streaming. No brokers disables Kafka.
type Kafka struct {
	Brokers []string
	GroupID string
}

// OpenWiFi configures the TIP OpenWiFi core. An empty GatewayURL disables device commands.
type OpenWiFi struct {
	SecURL          string
	GatewayURL      string
	FirmwareURL     string
	ServiceUser     string
	ServicePassword string
	RequestTimeout  time.Duration
}

// IsProduction reports whether production safety checks apply.
func (c Config) IsProduction() bool { return c.Env == EnvProduction }

// Load reads the environment and validates the result.
func Load() (Config, error) {
	var errs []error
	env := str("APP_ENV", EnvDevelopment)
	dev := env != EnvProduction

	cfg := Config{
		Env: env,
		HTTP: HTTP{
			Addr:            str("HTTP_ADDR", ":8080"),
			ShutdownTimeout: duration("HTTP_SHUTDOWN_TIMEOUT", 15*time.Second, &errs),
			AllowedOrigins:  list("CORS_ALLOWED_ORIGINS"),
		},
		Log: Log{
			Level:  str("LOG_LEVEL", "info"),
			Format: str("LOG_FORMAT", ifElse(dev, "text", "json")),
		},
		Database: Database{
			URL:         str("DATABASE_URL", ""),
			MaxConns:    int32(integer("DB_MAX_CONNS", 20, &errs)),
			AutoMigrate: boolean("AUTO_MIGRATE", true, &errs),
		},
		Auth: Auth{
			JWTSecret: str("JWT_SECRET", ifElse(dev, devJWTSecret, "")),
			JWTIssuer: str("JWT_ISSUER", "ape-control-plane"),
			TokenTTL:  duration("JWT_TTL", 12*time.Hour, &errs),
		},
		Redis: Redis{
			Addr:       str("REDIS_ADDR", ""),
			Password:   str("REDIS_PASSWORD", ""),
			RuntimeTTL: duration("REDIS_RUNTIME_TTL", 24*time.Hour, &errs),
		},
		Kafka: Kafka{
			Brokers: list("KAFKA_BROKERS"),
			GroupID: str("KAFKA_GROUP_ID", "ape-control-plane"),
		},
		OpenWiFi: OpenWiFi{
			SecURL:          str("OWSEC_URL", ""),
			GatewayURL:      str("OWGW_URL", ""),
			FirmwareURL:     str("OWFMS_URL", ""),
			ServiceUser:     str("OWSEC_SERVICE_USER", ""),
			ServicePassword: str("OWSEC_SERVICE_PASSWORD", ""),
			RequestTimeout:  duration("OPENWIFI_TIMEOUT", 15*time.Second, &errs),
		},
	}
	errs = append(errs, cfg.validate()...)
	if len(errs) > 0 {
		return Config{}, fmt.Errorf("invalid configuration: %w", errors.Join(errs...))
	}
	return cfg, nil
}

func (c Config) validate() []error {
	var errs []error
	if c.Env != EnvDevelopment && c.Env != EnvProduction {
		errs = append(errs, fmt.Errorf("APP_ENV must be %q or %q", EnvDevelopment, EnvProduction))
	}
	if len(c.Auth.JWTSecret) < minSecretLength {
		errs = append(errs, fmt.Errorf("JWT_SECRET must be at least %d characters", minSecretLength))
	}
	if c.Auth.TokenTTL <= 0 {
		errs = append(errs, errors.New("JWT_TTL must be positive"))
	}
	if c.Database.MaxConns <= 0 {
		errs = append(errs, errors.New("DB_MAX_CONNS must be positive"))
	}
	if c.Database.URL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}
	if !c.IsProduction() {
		return errs
	}
	if c.Auth.JWTSecret == devJWTSecret {
		errs = append(errs, errors.New("JWT_SECRET must not use the development default in production"))
	}
	return errs
}

func str(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}

func list(key string) []string {
	var out []string
	for _, part := range strings.Split(os.Getenv(key), ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func integer(key string, fallback int, errs *[]error) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		*errs = append(*errs, fmt.Errorf("%s: %w", key, err))
		return fallback
	}
	return n
}

func boolean(key string, fallback bool, errs *[]error) bool {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		*errs = append(*errs, fmt.Errorf("%s: %w", key, err))
		return fallback
	}
	return b
}

func duration(key string, fallback time.Duration, errs *[]error) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		*errs = append(*errs, fmt.Errorf("%s: %w", key, err))
		return fallback
	}
	return d
}

func ifElse(cond bool, a, b string) string {
	if cond {
		return a
	}
	return b
}
