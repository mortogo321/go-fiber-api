package config

import (
	"fmt"
	"os"
)

// minSecretLength matches the 32-byte output of HS256; a shorter key is easier to guess than the hash.
const minSecretLength = 32

// ErrWeakSecret is returned when production would sign tokens with a short or default key.
var ErrWeakSecret = fmt.Errorf("JWT_SECRET must be at least %d characters in production", minSecretLength)

// Config holds all application configuration loaded from environment variables.
type Config struct {
	AppEnv     string
	Port       string
	DBHost     string
	DBPort     string
	DBUser     string
	DBPassword string
	DBName     string
	DBSSLMode  string
	RedisURL   string
	JWTSecret  string
}

// Load reads configuration from environment variables with defaults for local development.
// In production set APP_ENV=production, DB_SSLMODE=require and a strong JWT_SECRET.
func Load() (*Config, error) {
	cfg := &Config{
		AppEnv:     getEnv("APP_ENV", "development"),
		Port:       getEnv("PORT", "3000"),
		DBHost:     getEnv("DB_HOST", "localhost"),
		DBPort:     getEnv("DB_PORT", "5432"),
		DBUser:     getEnv("DB_USER", "postgres"),
		DBPassword: getEnv("DB_PASSWORD", "postgres"),
		DBName:     getEnv("DB_NAME", "gofiber"),
		DBSSLMode:  getEnv("DB_SSLMODE", "disable"),
		RedisURL:   getEnv("REDIS_URL", "redis://localhost:6379/0"),
		JWTSecret:  getEnv("JWT_SECRET", "changeme"),
	}

	if cfg.IsProduction() && len(cfg.JWTSecret) < minSecretLength {
		return nil, ErrWeakSecret
	}
	return cfg, nil
}

// IsProduction reports whether the app runs in production mode.
func (c *Config) IsProduction() bool {
	return c.AppEnv == "production"
}

func getEnv(key, fallback string) string {
	if val, ok := os.LookupEnv(key); ok {
		return val
	}
	return fallback
}
