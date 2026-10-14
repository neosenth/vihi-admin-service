package config

import (
	"encoding/base64"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Service  ServiceConfig
	Server   ServerConfig
	Database DatabaseConfig
	Admin    AdminConfig
	Internal InternalConfig
	Media    MediaConfig
}

type ServiceConfig struct {
	Name             string
	Environment      string
	EnableReflection bool
}

type ServerConfig struct {
	Host              string
	Port              string
	ReadHeaderTimeout time.Duration
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
	IdleTimeout       time.Duration
	ShutdownTimeout   time.Duration
}

type DatabaseConfig struct {
	Host            string
	Port            string
	User            string
	Password        string
	Name            string
	SSLMode         string
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
}

type AdminConfig struct {
	SessionTTL          time.Duration
	LoginChallengeTTL   time.Duration
	SecretEncryptionKey []byte
	TOTPIssuer          string
	// SupportRefundCapMinor is the per-refund ceiling (minor units, e.g. paise)
	// a SUPPORT-role actor may force-refund without escalation. Refunds above
	// this cap require an Admin-or-higher role.
	SupportRefundCapMinor int64
}

type InternalConfig struct {
	VideoServiceBaseURL       string
	ServiceName               string
	UserServiceBaseURL        string
	ContentServiceBaseURL     string
	BookingServiceBaseURL     string
	PaymentServiceBaseURL     string
	VerificationServiceURL    string
	InteractionServiceBaseURL string
}

// MediaConfig configures the same-origin /cdn media proxy: admin-service mints a
// short-lived CDN token and reverse-proxies media from the auth-gated CDN so the
// console can display thumbnails and play HLS without cross-origin/cookie issues.
type MediaConfig struct {
	CDNDomain  string // e.g. media.vihi.now (no scheme)
	AuthSecret string // HS256 secret shared with the CDN auth worker
}

func Load() (*Config, error) {
	key, err := loadEncryptionKey()
	if err != nil {
		return nil, err
	}
	cfg := &Config{
		Service: ServiceConfig{
			Name:             getenv("SERVICE_NAME", "vihi-admin-service"),
			Environment:      getenv("ENVIRONMENT", "development"),
			EnableReflection: getenvBool("SERVICE_ENABLE_REFLECTION", true),
		},
		Server: ServerConfig{
			Host:              getenv("SERVICE_HOST", "0.0.0.0"),
			Port:              getenv("SERVICE_PORT", "8019"),
			ReadHeaderTimeout: getenvDuration("SERVER_READ_HEADER_TIMEOUT", 5*time.Second),
			ReadTimeout:       getenvDuration("SERVER_READ_TIMEOUT", 30*time.Second),
			WriteTimeout:      getenvDuration("SERVER_WRITE_TIMEOUT", 30*time.Second),
			IdleTimeout:       getenvDuration("SERVER_IDLE_TIMEOUT", 120*time.Second),
			ShutdownTimeout:   getenvDuration("SERVER_SHUTDOWN_TIMEOUT", 15*time.Second),
		},
		Database: DatabaseConfig{
			Host:            getenv("DB_HOST", "localhost"),
			Port:            getenv("DB_PORT", "5432"),
			User:            getenv("DB_USER", "vihi_admin"),
			Password:        getenv("DB_PASSWORD", ""),
			Name:            getenv("DB_NAME", "vihi_admin"),
			SSLMode:         getenv("DB_SSLMODE", "disable"),
			MaxOpenConns:    getenvInt("DB_MAX_OPEN_CONNS", 25),
			MaxIdleConns:    getenvInt("DB_MAX_IDLE_CONNS", 5),
			ConnMaxLifetime: getenvDuration("DB_CONN_MAX_LIFETIME", 30*time.Minute),
		},
		Admin: AdminConfig{
			SessionTTL:            getenvDuration("ADMIN_SESSION_TTL", 8*time.Hour),
			LoginChallengeTTL:     getenvDuration("ADMIN_LOGIN_CHALLENGE_TTL", 10*time.Minute),
			SecretEncryptionKey:   key,
			TOTPIssuer:            getenv("ADMIN_TOTP_ISSUER", "ViHi Console"),
			SupportRefundCapMinor: getenvInt64("ADMIN_SUPPORT_REFUND_CAP_MINOR", 5000000),
		},
		Internal: InternalConfig{
			VideoServiceBaseURL:       strings.TrimRight(getenv("VIDEO_SERVICE_BASE_URL", "http://localhost:8002"), "/"),
			ServiceName:               getenv("INTERNAL_SERVICE_NAME", "vihi-admin-service"),
			UserServiceBaseURL:        strings.TrimRight(getenv("USER_SERVICE_BASE_URL", "http://localhost:8001"), "/"),
			ContentServiceBaseURL:     strings.TrimRight(getenv("CONTENT_SERVICE_BASE_URL", "http://localhost:8016"), "/"),
			BookingServiceBaseURL:     strings.TrimRight(getenv("BOOKING_SERVICE_BASE_URL", "http://localhost:8011"), "/"),
			PaymentServiceBaseURL:     strings.TrimRight(getenv("PAYMENT_SERVICE_BASE_URL", "http://payment-service:8025"), "/"),
			VerificationServiceURL:    strings.TrimRight(getenv("VERIFICATION_SERVICE_BASE_URL", "http://localhost:8022"), "/"),
			InteractionServiceBaseURL: strings.TrimRight(getenv("INTERACTION_SERVICE_BASE_URL", "http://localhost:8003"), "/"),
		},
		Media: MediaConfig{
			CDNDomain:  strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(getenv("MEDIA_CDN_DOMAIN", ""), "https://"), "http://")),
			AuthSecret: getenv("MEDIA_CDN_AUTH_SECRET", ""),
		},
	}
	return cfg, nil
}

func (c DatabaseConfig) URL() string {
	u := &url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(c.User, c.Password),
		Host:   c.Host + ":" + c.Port,
		Path:   c.Name,
	}
	q := u.Query()
	q.Set("sslmode", c.SSLMode)
	u.RawQuery = q.Encode()
	return u.String()
}

func loadEncryptionKey() ([]byte, error) {
	raw := strings.TrimSpace(os.Getenv("ADMIN_SECRET_ENCRYPTION_KEY_BASE64"))
	if raw == "" {
		return nil, fmt.Errorf("ADMIN_SECRET_ENCRYPTION_KEY_BASE64 is required")
	}
	key, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return nil, fmt.Errorf("decode ADMIN_SECRET_ENCRYPTION_KEY_BASE64: %w", err)
	}
	if len(key) != 32 {
		return nil, fmt.Errorf("ADMIN_SECRET_ENCRYPTION_KEY_BASE64 must decode to 32 bytes")
	}
	return key, nil
}

func getenv(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func getenvBool(key string, fallback bool) bool {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		parsed, err := strconv.ParseBool(value)
		if err == nil {
			return parsed
		}
	}
	return fallback
}

func getenvInt(key string, fallback int) int {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		parsed, err := strconv.Atoi(value)
		if err == nil {
			return parsed
		}
	}
	return fallback
}

func getenvInt64(key string, fallback int64) int64 {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		parsed, err := strconv.ParseInt(value, 10, 64)
		if err == nil {
			return parsed
		}
	}
	return fallback
}

func getenvDuration(key string, fallback time.Duration) time.Duration {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		parsed, err := time.ParseDuration(value)
		if err == nil {
			return parsed
		}
	}
	return fallback
}
