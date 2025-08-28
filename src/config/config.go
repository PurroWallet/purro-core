package config

import (
	"time"

	"gopkg.in/ini.v1"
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

// LoadConfig loads configuration from the app.ini file
func LoadConfig(filePath string) (*Config, error) {
	cfg, err := ini.Load(filePath)
	if err != nil {
		return nil, err
	}

	appConfig := AppConfig{
		Name:    cfg.Section("app").Key("name").String(),
		Version: cfg.Section("app").Key("version").String(),
		Port:    cfg.Section("app").Key("port").String(),
		Debug:   cfg.Section("app").Key("debug").MustBool(false),
	}

	dbConfig := DatabaseConfig{
		Host:            cfg.Section("database").Key("host").String(),
		Port:            cfg.Section("database").Key("port").String(),
		User:            cfg.Section("database").Key("user").String(),
		Password:        cfg.Section("database").Key("password").String(),
		Database:        cfg.Section("database").Key("database").String(), // Changed from dbname
		SSLMode:         cfg.Section("database").Key("sslmode").String(),
		MaxIdleConns:    cfg.Section("database").Key("max_idle_conns").MustInt(10),
		MaxOpenConns:    cfg.Section("database").Key("max_open_conns").MustInt(100),
		ConnMaxLifetime: cfg.Section("database").Key("conn_max_lifetime").MustDuration(time.Hour),
	}

	externalAPIConfig := ExternalAPIConfig{
		BaseURL: cfg.Section("external_api").Key("base_url").String(),
		Timeout: cfg.Section("external_api").Key("timeout").MustDuration(30 * time.Second),
		APIKey:  cfg.Section("external_api").Key("api_key").String(),
	}

	tokenPriceConfig := TokenPriceConfig{
		CleanupDays:    cfg.Section("token_price").Key("cleanup_days").MustInt(90),
		ImportInterval: cfg.Section("token_price").Key("import_interval").MustDuration(time.Hour),
	}

	return &Config{
		App:         appConfig,
		Database:    dbConfig,
		ExternalAPI: externalAPIConfig,
		TokenPrice:  tokenPriceConfig,
	}, nil
}
