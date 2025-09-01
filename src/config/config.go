package config

import (
	"os"
	"strconv"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	App         AppConfig
	Database    DatabaseConfig
	ExternalAPI ExternalAPIConfig
	TokenPrice  TokenPriceConfig
}

type AppConfig struct {
	Name    string
	Version string
	Port    string
	Debug   bool
}

type DatabaseConfig struct {
	Host            string
	Port            string
	User            string
	Password        string
	Database        string // Changed from DBName to match gorm_database.go
	SSLMode         string
	MaxIdleConns    int
	MaxOpenConns    int
	ConnMaxLifetime time.Duration
}

type ExternalAPIConfig struct {
	BaseURL string
	Timeout time.Duration
	APIKey  string
}

type TokenPriceConfig struct {
	CleanupDays    int
	ImportInterval time.Duration
}

// LoadConfig loads configuration from the .env file
func LoadConfig(filePath string) (*Config, error) {
	err := godotenv.Load()
	if err != nil {
		return nil, err
	}

	appConfig := AppConfig{
		Name:    getEnv("APP_NAME", ""),
		Version: getEnv("APP_VERSION", ""),
		Port:    getEnv("APP_PORT", "8080"),
		Debug:   getEnvAsBool("APP_DEBUG", false),
	}

	dbConfig := DatabaseConfig{
		Host:            getEnv("DB_HOST", "localhost"),
		Port:            getEnv("DB_PORT", "5432"),
		User:            getEnv("DB_USER", ""),
		Password:        getEnv("DB_PASSWORD", ""),
		Database:        getEnv("DB_DATABASE", ""),
		SSLMode:         getEnv("DB_SSLMODE", "disable"),
		MaxIdleConns:    getEnvAsInt("DB_MAX_IDLE_CONNS", 10),
		MaxOpenConns:    getEnvAsInt("DB_MAX_OPEN_CONNS", 100),
		ConnMaxLifetime: getEnvAsDuration("DB_CONN_MAX_LIFETIME", time.Hour),
	}

	externalAPIConfig := ExternalAPIConfig{
		BaseURL: getEnv("EXTERNAL_API_BASE_URL", ""),
		Timeout: getEnvAsDuration("EXTERNAL_API_TIMEOUT", 30*time.Second),
		APIKey:  getEnv("EXTERNAL_API_KEY", ""),
	}

	tokenPriceConfig := TokenPriceConfig{
		CleanupDays:    getEnvAsInt("TOKEN_PRICE_CLEANUP_DAYS", 90),
		ImportInterval: getEnvAsDuration("TOKEN_PRICE_IMPORT_INTERVAL", time.Hour),
	}

	return &Config{
		App:         appConfig,
		Database:    dbConfig,
		ExternalAPI: externalAPIConfig,
		TokenPrice:  tokenPriceConfig,
	}, nil
}

// Helper functions for environment variables
func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func getEnvAsInt(key string, fallback int) int {
	if value := os.Getenv(key); value != "" {
		if intValue, err := strconv.Atoi(value); err == nil {
			return intValue
		}
	}
	return fallback
}

func getEnvAsBool(key string, fallback bool) bool {
	if value := os.Getenv(key); value != "" {
		if boolValue, err := strconv.ParseBool(value); err == nil {
			return boolValue
		}
	}
	return fallback
}

func getEnvAsDuration(key string, fallback time.Duration) time.Duration {
	if value := os.Getenv(key); value != "" {
		if duration, err := time.ParseDuration(value); err == nil {
			return duration
		}
	}
	return fallback
}
