package main

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"os"

	"github.com/joho/godotenv"
	"github.com/purro-wallet/purro-core/src/config"
	"github.com/purro-wallet/purro-core/src/infrastructure/database"
)

func main() {
	fmt.Println("======= Trading Wallet Info =======")

	// Load environment variables
	err := godotenv.Load()
	if err != nil {
		log.Fatal("Error loading .env file: ", err)
	}

	// Load config
	cfg, err := config.LoadConfig("")
	if err != nil {
		log.Fatal("Failed to load configuration: ", err)
	}

	// Set up database connection
	err = database.InitDatabase(cfg.Database)
	if err != nil {
		log.Fatal("Failed to connect to database: ", err)
	}

	// Get encryption key
	encryptionKey := os.Getenv("TRADING_BOT_ENCRYPTION_KEY")
	if encryptionKey == "" {
		log.Fatal("TRADING_BOT_ENCRYPTION_KEY not found in environment")
	}

	// Target wallet ID
	walletID := "70cb1742-4038-4578-ad02-8130b98f031e"

	// Get wallet info from database
	var walletData struct {
		ID                   string
		Address              string
		EncryptedPrivateKey  string
		Balance              float64
	}

	if err := database.DB.Table("trading_wallets").
		Where("id = ?", walletID).
		Select("id, address, encrypted_private_key, balance").
		First(&walletData).Error; err != nil {
		log.Fatalf("Failed to get wallet from database: %v", err)
	}

	// Decrypt private key
	encryptedBytes, err := hex.DecodeString(walletData.EncryptedPrivateKey)
	if err != nil {
		log.Fatalf("Failed to decode encrypted private key: %v", err)
	}

	privateKeyBytes, err := decryptAES(encryptedBytes, encryptionKey)
	if err != nil {
		log.Fatalf("Failed to decrypt private key: %v", err)
	}

	privateKeyHex := string(privateKeyBytes)

	// Display wallet information
	fmt.Printf("\n=== Wallet Information ===\n")
	fmt.Printf("Wallet ID: %s\n", walletData.ID)
	fmt.Printf("Address: %s\n", walletData.Address)
	fmt.Printf("Balance: %.8f HYPE\n", walletData.Balance)
	fmt.Printf("Private Key: %s\n", privateKeyHex)
	fmt.Printf("\n⚠️  Keep this private key secure! ⚠️\n")
}

// decryptAES decrypts data using AES-256-GCM
func decryptAES(data []byte, keyStr string) ([]byte, error) {
	key := []byte(keyStr)
	// Ensure key is 32 bytes for AES-256
	if len(key) < 32 {
		// Pad key to 32 bytes
		paddedKey := make([]byte, 32)
		copy(paddedKey, key)
		key = paddedKey
	} else if len(key) > 32 {
		// Truncate key to 32 bytes
		key = key[:32]
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	nonceSize := gcm.NonceSize()
	if len(data) < nonceSize {
		return nil, errors.New("ciphertext too short")
	}

	nonce, ciphertext := data[:nonceSize], data[nonceSize:]
	return gcm.Open(nil, nonce, ciphertext, nil)
}