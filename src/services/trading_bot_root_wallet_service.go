package service

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"log"

	"github.com/ethereum/go-ethereum/crypto"
	"github.com/purro-wallet/purro-core/src/models"
	"gorm.io/gorm"
)

// initRootWallet initializes the root wallet for funding other wallets
func (s *TradingBotService) initRootWallet(ctx context.Context) error {
	// Check if root wallet already exists
	var rootWallet models.RootWallet
	result := s.db.First(&rootWallet)

	if result.Error == nil {
		// Root wallet exists, load it
		s.rootWallet = &rootWallet
		log.Printf("🏦 Root wallet loaded: %s", rootWallet.Address)

		// Update balance from blockchain
		balance, err := s.getEthBalance(rootWallet.Address)
		if err != nil {
			return fmt.Errorf("failed to get root wallet balance: %w", err)
		}

		rootWallet.Balance = balance
		if err := s.db.Model(&rootWallet).UpdateColumn("balance", balance).Error; err != nil {
			log.Printf("⚠️ Failed to update root wallet balance: %v", err)
		}

		log.Printf("💰 Root wallet balance: %.4f ETH", balance)
		return nil
	} else if !errors.Is(result.Error, gorm.ErrRecordNotFound) {
		// Some other error
		return fmt.Errorf("error checking for root wallet: %w", result.Error)
	}

	// No root wallet exists, create one
	privateKey := s.config.Blockchain.RootPrivateKey

	// If no private key provided in config, generate a new one
	var address string

	if privateKey == "" {
		// Generate new private key
		ecdsaKey, err := crypto.GenerateKey()
		if err != nil {
			return fmt.Errorf("failed to generate root wallet key: %w", err)
		}

		address = crypto.PubkeyToAddress(ecdsaKey.PublicKey).Hex()

		// Get private key as hex string
		privateKey = hex.EncodeToString(crypto.FromECDSA(ecdsaKey))

		log.Printf("⚠️ Generated new root wallet - SAVE THIS PRIVATE KEY: %s", privateKey)
	} else {
		// Use provided private key
		ecdsaKey, err := crypto.HexToECDSA(privateKey)
		if err != nil {
			return fmt.Errorf("failed to parse root wallet key: %w", err)
		}

		address = crypto.PubkeyToAddress(ecdsaKey.PublicKey).Hex()
	}

	// Encrypt private key for storage
	encryptedKey, err := s.encryptAES([]byte(privateKey))
	if err != nil {
		return fmt.Errorf("failed to encrypt root wallet key: %w", err)
	}

	// Get initial balance
	balance, err := s.getEthBalance(address)
	if err != nil {
		return fmt.Errorf("failed to get root wallet balance: %w", err)
	}

	// Create root wallet record
	rootWallet = models.RootWallet{
		Address:             address,
		EncryptedPrivateKey: hex.EncodeToString(encryptedKey),
		Balance:             balance,
		IsActive:            true,
	}

	if err := s.db.Create(&rootWallet).Error; err != nil {
		return fmt.Errorf("failed to save root wallet to database: %w", err)
	}

	s.rootWallet = &rootWallet
	log.Printf("🏦 Created new root wallet: %s with balance %.4f ETH", address, balance)

	return nil
}
