package fxmodule

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	"go.uber.org/fx"
)

// Config holds all application configuration.
type Config struct {
	Environment struct {
		Development   bool
		SkipMigration bool
	}
	Server struct {
		Port         string
		ReadTimeout  time.Duration
		WriteTimeout time.Duration
		IdleTimeout  time.Duration
	}
	Database struct {
		URL string
	}
	Kafka struct {
		Brokers []string
		Topic   string
	}
	Outbox struct {
		Interval  time.Duration
		BatchSize int
	}
	Payment struct {
		BaseURL string
		Secret  string
	}
	Notification struct {
		BaseURL string
		APIKey  string
	}
	Logging struct {
		LogLevel string
	}
	Redis struct {
		Addr     string
		Password string
		DB       int
	}
}

func (c *Config) Validate() error {
	if c.Database.URL == "" {
		return errors.New("DATABASE_URL is required")
	}
	if !c.Environment.Development {
		if c.Payment.BaseURL == "" {
			return errors.New("PAYMENT_BASE_URL is required in production")
		}
		if c.Payment.Secret == "" {
			return errors.New("PAYMENT_SECRET is required in production")
		}
	}
	return nil
}

// LoadConfig loads configuration from environment variables.
func LoadConfig() (*Config, error) {
	cfg := &Config{}

	// Environment
	cfg.Environment.Development = getEnvBool("ENVIRONMENT_DEVELOPMENT", true)
	cfg.Environment.SkipMigration = getEnvBool("SKIP_MIGRATIONS", true)
	// Server
	cfg.Server.Port = getEnv("SERVER_PORT", "8080")
	cfg.Server.ReadTimeout = getEnvDuration("SERVER_READ_TIMEOUT", 5*time.Second)
	cfg.Server.WriteTimeout = getEnvDuration("SERVER_WRITE_TIMEOUT", 10*time.Second)
	cfg.Server.IdleTimeout = getEnvDuration("SERVER_IDLE_TIMEOUT", 120*time.Second)

	// Database
	cfg.Database.URL = getEnv("DATABASE_URL", "")
	if cfg.Database.URL == "" {
		return nil, errors.New("DATABASE_URL is required")
	}

	// Kafka
	cfg.Kafka.Brokers = []string{getEnv("KAFKA_BROKERS", "localhost:9092")}
	cfg.Kafka.Topic = getEnv("KAFKA_TOPIC", "events")

	// Outbox
	cfg.Outbox.Interval = getEnvDuration("OUTBOX_INTERVAL", 5*time.Second)
	cfg.Outbox.BatchSize = getEnvInt("OUTBOX_BATCH_SIZE", 50)

	// Payment
	cfg.Payment.BaseURL = getEnv("PAYMENT_BASE_URL", "")
	cfg.Payment.Secret = getEnv("PAYMENT_SECRET", "")

	// Notification
	cfg.Notification.BaseURL = getEnv("NOTIFICATION_BASE_URL", "")
	cfg.Notification.APIKey = getEnv("NOTIFICATION_API_KEY", "")

	// Logging
	cfg.Logging.LogLevel = getEnv("LOG_LEVEL", "info")

	// Redis
	cfg.Redis.Addr = getEnv("REDIS_ADDR", "localhost:6379")
	cfg.Redis.Password = getEnv("REDIS_PASSWORD", "")
	cfg.Redis.DB = getEnvInt("REDIS_DB", 0)

	err := cfg.Validate()
	if err != nil {
		return nil, err
	}

	return cfg, nil
}

func getEnv(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}

func getEnvDuration(key string, fallback time.Duration) time.Duration {
	if val := os.Getenv(key); val != "" {
		if d, err := time.ParseDuration(val); err == nil {
			return d
		}
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if val := os.Getenv(key); val != "" {
		if i, err := parseInt(val); err == nil {
			return i
		}
	}
	return fallback
}

func parseInt(s string) (int, error) {
	var i int
	_, err := fmt.Sscan(s, &i)
	return i, err
}

// getEnvBool parses boolean environment variables.
func getEnvBool(key string, fallback bool) bool {
	if val := os.Getenv(key); val != "" {
		if b, err := strconv.ParseBool(val); err == nil {
			return b
		}
	}
	return fallback
}

// ConfigModule provides the configuration to Fx.
var ConfigModule = fx.Module("config",
	fx.Provide(LoadConfig),
)
