package models

import (
	"context"
	"time"
)

// Wallet represents a cryptocurrency wallet
type Wallet struct {
	ID         uint      `json:"id" gorm:"primaryKey"`
	Address    string    `json:"address" gorm:"unique"`
	Balance    string    `json:"balance"`
	PrivateKey string    `json:"-"` // Private key is never exposed in JSON
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

// WalletRepository defines the interface for wallet data operations
type WalletRepository interface {
	GetAllWallets(ctx context.Context) ([]Wallet, error)
	UpdateWallet(ctx context.Context, wallet Wallet) error
}

// BlockchainClient defines the interface for blockchain operations
type BlockchainClient interface {
	GetBalance(ctx context.Context, address string) (string, error)
}

// ConfigRepository defines the interface for configuration data operations
type ConfigRepository interface {
	GetConfig(ctx context.Context) (*Config, error)
}

// Config represents system configuration
type Config struct {
	ID          uint      `json:"id" gorm:"primaryKey"`
	NetworkName string    `json:"networkName"`
	NetworkURL  string    `json:"networkUrl"`
	UpdatedAt   time.Time `json:"updatedAt"`
}
