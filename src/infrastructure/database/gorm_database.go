package database

import (
	"fmt"
	"log"
	"time"

	"github.com/purro-wallet/purro-core/src/config"
	"github.com/purro-wallet/purro-core/src/models"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var DB *gorm.DB

// InitDatabase initializes GORM connection and runs migrations
func InitDatabase(config config.DatabaseConfig) error {
	dsn := fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		config.Host, config.Port, config.User, config.Password, config.Database, config.SSLMode,
	)

	var err error
	DB, err = gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Info), // Only show warnings and errors (including SLOW SQL)
		NowFunc: func() time.Time {
			return time.Now().UTC()
		},
		// GORM will use these callback functions to handle CreatedAt/UpdatedAt fields
		// When fields are configured with autoCreateTime or autoUpdateTime tags,
		// The application will use Unix timestamps instead of time.Time objects
	})

	if err != nil {
		return fmt.Errorf("failed to connect to database: %w", err)
	}

	// Configure connection pool
	sqlDB, err := DB.DB()
	if err != nil {
		return fmt.Errorf("failed to get underlying sql.DB: %w", err)
	}

	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetMaxOpenConns(100)
	sqlDB.SetConnMaxLifetime(time.Hour)

	log.Println("✅ Database connected successfully")

	// Run auto-migrations
	if err := runMigrations(); err != nil {
		return fmt.Errorf("failed to run migrations: %w", err)
	}

	return nil
}

// runMigrations creates/updates tables based on GORM models
func runMigrations() error {
	log.Println("🔄 Running database migrations...")

	// Auto-migrate all models
	err := DB.AutoMigrate(
		&models.SyncStatus{},
		&models.UserTradingActivity{},
		&models.SwapTransaction{},
		&models.TokenInfo{},
		&models.PriceHistory{},
		// Trading bot models
		&models.TradingWallet{},
		&models.BotTrade{},
		&models.FundTransfer{},
		&models.TradingConfig{},
	)

	if err != nil {
		return fmt.Errorf("auto-migration failed: %w", err)
	}

	// Create custom indexes for performance
	if err := createCustomIndexes(); err != nil {
		return fmt.Errorf("failed to create custom indexes: %w", err)
	}

	log.Println("✅ Database migrations completed successfully")
	return nil
}

// createCustomIndexes creates additional indexes for optimal performance
func createCustomIndexes() error {
	// Composite index for user trading activities (one record per user per hour)
	if err := DB.Exec(`
		CREATE UNIQUE INDEX IF NOT EXISTS idx_user_trading_unique 
		ON user_trading_activities(address, hour)
	`).Error; err != nil {
		return fmt.Errorf("failed to create unique user trading index: %w", err)
	}

	// Performance index for leaderboard queries
	if err := DB.Exec(`
		CREATE INDEX IF NOT EXISTS idx_user_trading_leaderboard 
		ON user_trading_activities(hour, points DESC, total_volume_usd DESC)
	`).Error; err != nil {
		return fmt.Errorf("failed to create leaderboard index: %w", err)
	}

	// Performance index for user activity lookups
	if err := DB.Exec(`
		CREATE INDEX IF NOT EXISTS idx_swap_transactions_user_time 
		ON swap_transactions(user_address, timestamp DESC)
	`).Error; err != nil {
		return fmt.Errorf("failed to create user activity index: %w", err)
	}

	// Trading bot specific indexes
	if err := DB.Exec(`
		CREATE INDEX IF NOT EXISTS idx_trading_wallets_active_last_trade 
		ON trading_wallets(is_active, last_trade_time ASC)
	`).Error; err != nil {
		return fmt.Errorf("failed to create trading wallets scheduling index: %w", err)
	}

	if err := DB.Exec(`
		CREATE INDEX IF NOT EXISTS idx_bot_trades_wallet_time 
		ON bot_trades(wallet_addr, timestamp DESC)
	`).Error; err != nil {
		return fmt.Errorf("failed to create bot trades time index: %w", err)
	}

	if err := DB.Exec(`
		CREATE INDEX IF NOT EXISTS idx_fund_transfers_wallet_time 
		ON fund_transfers(from_address, to_address, timestamp DESC)
	`).Error; err != nil {
		return fmt.Errorf("failed to create fund transfers index: %w", err)
	}

	log.Println("✅ Custom database indexes created")
	return nil
}

// GetDB returns the database instance
func GetDB() *gorm.DB {
	return DB
}

// CloseDatabase closes the database connection
func CloseDatabase() error {
	if DB != nil {
		sqlDB, err := DB.DB()
		if err != nil {
			return err
		}
		return sqlDB.Close()
	}
	return nil
}

// TestConnection tests the database connection
func TestConnection() error {
	if DB == nil {
		return fmt.Errorf("database not initialized")
	}

	sqlDB, err := DB.DB()
	if err != nil {
		return fmt.Errorf("failed to get underlying sql.DB: %w", err)
	}

	if err := sqlDB.Ping(); err != nil {
		return fmt.Errorf("database ping failed: %w", err)
	}

	log.Println("✅ Database connection test successful")
	return nil
}

// DatabaseStats returns connection statistics
func DatabaseStats() map[string]interface{} {
	if DB == nil {
		return map[string]interface{}{"status": "not_connected"}
	}

	sqlDB, err := DB.DB()
	if err != nil {
		return map[string]interface{}{"status": "error", "error": err.Error()}
	}

	stats := sqlDB.Stats()
	return map[string]interface{}{
		"status":              "connected",
		"open_connections":    stats.OpenConnections,
		"in_use":              stats.InUse,
		"idle":                stats.Idle,
		"wait_count":          stats.WaitCount,
		"wait_duration":       stats.WaitDuration.String(),
		"max_idle_closed":     stats.MaxIdleClosed,
		"max_lifetime_closed": stats.MaxLifetimeClosed,
	}
}
