package service

import (
	"log"
	"sync"
	"time"

	"github.com/purro-wallet/purro-core/src/models"
	"gorm.io/gorm"
)

// ConfigService manages trading configuration with caching
type ConfigService struct {
	db     *gorm.DB
	config *models.TradingConfig
	mutex  sync.RWMutex
}

// NewConfigService creates a new config service
func NewConfigService(db *gorm.DB) *ConfigService {
	service := &ConfigService{
		db: db,
	}
	
	// Load initial config
	if err := service.loadConfig(); err != nil {
		log.Printf("⚠️ Failed to load trading config, creating default: %v", err)
		service.createDefaultConfig()
	}
	
	return service
}

// GetConfig returns the current trading configuration (thread-safe)
func (s *ConfigService) GetConfig() *models.TradingConfig {
	s.mutex.RLock()
	defer s.mutex.RUnlock()
	
	if s.config == nil {
		log.Printf("⚠️ Config is nil, loading default")
		s.loadConfig()
	}
	
	return s.config
}

// RefreshConfig reloads config from database
func (s *ConfigService) RefreshConfig() error {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	
	return s.loadConfig()
}

// UpdateConfig updates a specific config field and saves to database
func (s *ConfigService) UpdateConfig(updates map[string]interface{}) error {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	
	if s.config == nil {
		if err := s.loadConfig(); err != nil {
			return err
		}
	}
	
	// Update database
	if err := s.db.Model(s.config).Updates(updates).Error; err != nil {
		return err
	}
	
	// Reload config to get fresh values
	return s.loadConfig()
}

// loadConfig loads config from database (not thread-safe, caller must lock)
func (s *ConfigService) loadConfig() error {
	var config models.TradingConfig
	
	// Try to get existing config
	err := s.db.First(&config).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			// Create default config
			return s.createDefaultConfig()
		}
		return err
	}
	
	s.config = &config
	return nil
}

// createDefaultConfig creates default configuration
func (s *ConfigService) createDefaultConfig() error {
	defaultConfig := models.TradingConfig{
		BotEnabled:                 true,
		TradingIntervalMinSeconds:  30,
		TradingIntervalMaxSeconds:  300,
		SwapExecutionDelayMs:       500,
		SwapConfirmationWaitMs:     2000,
		MinBalanceThreshold:        0.01,
		RootWalletMinBalance:       0.01,
		FundingMultiplier:          1.5,
		GasReserve:                 0.002,
		EnableAutoFunding:          true,
		ApiRetryAttempts:           3,
		ApiRetryDelaySeconds:       1,
		DefaultMinBalanceThreshold: 0.01,
		MaxBotsPerSession:          20,
		CreatedAt:                  time.Now().UnixMilli(),
		UpdatedAt:                  time.Now().UnixMilli(),
	}
	
	if err := s.db.Create(&defaultConfig).Error; err != nil {
		return err
	}
	
	s.config = &defaultConfig
	return nil
}

// Helper methods for common config values
func (s *ConfigService) IsBotEnabled() bool {
	config := s.GetConfig()
	return config.BotEnabled
}

func (s *ConfigService) GetFundingMultiplier() float64 {
	config := s.GetConfig()
	return config.FundingMultiplier
}

func (s *ConfigService) GetGasReserve() float64 {
	config := s.GetConfig()
	return config.GasReserve
}

func (s *ConfigService) GetRootWalletMinBalance() float64 {
	config := s.GetConfig()
	return config.RootWalletMinBalance
}

func (s *ConfigService) GetApiRetryAttempts() int {
	config := s.GetConfig()
	return config.ApiRetryAttempts
}

func (s *ConfigService) GetSwapExecutionDelay() time.Duration {
	config := s.GetConfig()
	return time.Duration(config.SwapExecutionDelayMs) * time.Millisecond
}

func (s *ConfigService) GetSwapConfirmationWait() time.Duration {
	config := s.GetConfig()
	return time.Duration(config.SwapConfirmationWaitMs) * time.Millisecond
}