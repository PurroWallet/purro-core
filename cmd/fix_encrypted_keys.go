package fix_encrypted_keys

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"os"

	"github.com/joho/godotenv"
	"github.com/purro-wallet/purro-core/src/config"
	"github.com/purro-wallet/purro-core/src/infrastructure/database"
	"github.com/purro-wallet/purro-core/src/models"
	"gorm.io/gorm"
)

// Maximum number of decryption attempts
const maxDecryptionAttempts = 10

// EncryptionHelper handles encryption/decryption
type EncryptionHelper struct {
	encryptionKey string
}

// NewEncryptionHelper creates a new encryption helper
func NewEncryptionHelper(encryptionKey string) *EncryptionHelper {
	return &EncryptionHelper{
		encryptionKey: encryptionKey,
	}
}

// EncryptAES encrypts data using AES-256-GCM
func (h *EncryptionHelper) EncryptAES(data []byte) ([]byte, error) {
	key := []byte(h.encryptionKey)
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

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}

	ciphertext := gcm.Seal(nonce, nonce, data, nil)
	return ciphertext, nil
}

// DecryptAES decrypts data using AES-256-GCM
func (h *EncryptionHelper) DecryptAES(data []byte) ([]byte, error) {
	key := []byte(h.encryptionKey)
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

func main() {
	fmt.Println("======= Fix Encrypted Private Keys Script =======")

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

	db := database.GetDB()

	// Get encryption key
	encryptionKey := os.Getenv("TRADING_BOT_ENCRYPTION_KEY")
	if encryptionKey == "" {
		log.Fatal("TRADING_BOT_ENCRYPTION_KEY not found in environment")
	}

	// Create encryption helper
	encHelper := NewEncryptionHelper(encryptionKey)

	// Ask for confirmation to proceed
	fmt.Println("This script will attempt to fix all encrypted private keys by decrypting and re-encrypting them.")
	fmt.Println("Make sure you have a backup of your database before proceeding.")
	fmt.Print("Do you want to continue? (y/n): ")
	var response string
	fmt.Scanln(&response)
	if response != "y" && response != "Y" {
		fmt.Println("Operation cancelled")
		return
	}

	// First fix the root wallet
	fixRootWallet(db, encHelper)

	// Then fix all trading wallets
	fixTradingWallets(db, encHelper)

	fmt.Println("======= Private Key Fixing Complete =======")
}

func fixRootWallet(db *gorm.DB, encHelper *EncryptionHelper) {
	fmt.Println("\nFIXING ROOT WALLET...")

	// Fetch the root wallet
	var rootWallet models.RootWallet
	result := db.First(&rootWallet)
	if result.Error != nil {
		fmt.Printf("Failed to fetch root wallet: %v\n", result.Error)
		return
	}

	fmt.Printf("Root wallet found: %s\n", rootWallet.Address)

	// Try to decrypt the private key with multiple attempts
	encryptedBytes, err := hex.DecodeString(rootWallet.EncryptedPrivateKey)
	if err != nil {
		fmt.Printf("Failed to decode encrypted key: %v\n", err)
		return
	}

	var privateKeyBytes []byte
	success := false
	var decryptedKey string
	var originalEncryptedKey string = rootWallet.EncryptedPrivateKey

	// Attempt to decrypt the key, potentially multiple times if it was encrypted multiple times
	for attempt := 0; attempt < maxDecryptionAttempts; attempt++ {
		fmt.Printf("Decryption attempt %d...\n", attempt+1)

		privateKeyBytes, err = encHelper.DecryptAES(encryptedBytes)
		if err != nil {
			fmt.Printf("  Decryption attempt %d failed: %v\n", attempt+1, err)

			// If failed and this is not the last attempt, try to treat the result as if it's still encrypted
			if attempt < maxDecryptionAttempts-1 {
				// Check if we got a valid hex string that might be an encrypted key
				if len(privateKeyBytes) > 0 {
					// Try to treat the output as hex encoded and decode it
					tempBytes, tempErr := hex.DecodeString(string(privateKeyBytes))
					if tempErr == nil && len(tempBytes) > 0 {
						encryptedBytes = tempBytes
						continue
					}

					// If not a valid hex string, just use the bytes directly
					encryptedBytes = privateKeyBytes
				}
				continue
			} else {
				fmt.Println("  Maximum decryption attempts reached, giving up on this key")
				return
			}
		}

		// We successfully decrypted the key
		decryptedKey = string(privateKeyBytes)
		success = true
		fmt.Printf("  Successfully decrypted private key after %d attempts\n", attempt+1)
		break
	}

	if !success {
		fmt.Println("Failed to decrypt root wallet private key after all attempts")
		return
	}

	// Re-encrypt the private key properly
	newEncryptedKey, err := encHelper.EncryptAES([]byte(decryptedKey))
	if err != nil {
		fmt.Printf("Failed to re-encrypt private key: %v\n", err)
		return
	}

	// Update the database with the new encrypted key
	newEncryptedKeyHex := hex.EncodeToString(newEncryptedKey)
	if newEncryptedKeyHex == originalEncryptedKey {
		fmt.Println("Root wallet key is already correctly encrypted, no changes needed")
		return
	}

	// Update only the encrypted private key
	result = db.Model(&rootWallet).UpdateColumn("encrypted_private_key", newEncryptedKeyHex)
	if result.Error != nil {
		fmt.Printf("Failed to update root wallet: %v\n", result.Error)
		return
	}

	fmt.Println("✅ Root wallet private key fixed successfully")

	// Verify the fix
	verifyKey(newEncryptedKeyHex, decryptedKey, encHelper)
}

func fixTradingWallets(db *gorm.DB, encHelper *EncryptionHelper) {
	fmt.Println("\nFIXING TRADING WALLETS...")

	// Fetch all trading wallets
	var wallets []models.TradingWallet
	result := db.Find(&wallets)
	if result.Error != nil {
		fmt.Printf("Failed to fetch trading wallets: %v\n", result.Error)
		return
	}

	fmt.Printf("Found %d trading wallets to process\n", len(wallets))

	fixedCount := 0
	alreadyCorrectCount := 0
	failedCount := 0

	// Process each wallet
	for i, wallet := range wallets {
		fmt.Printf("\n[%d/%d] Processing wallet: %s\n", i+1, len(wallets), wallet.Address)

		// Try to decrypt the private key with multiple attempts
		encryptedBytes, err := hex.DecodeString(wallet.EncryptedPrivateKey)
		if err != nil {
			fmt.Printf("  Failed to decode encrypted key: %v\n", err)
			failedCount++
			continue
		}

		var privateKeyBytes []byte
		success := false
		var decryptedKey string
		var originalEncryptedKey string = wallet.EncryptedPrivateKey

		// Attempt to decrypt the key, potentially multiple times if it was encrypted multiple times
		for attempt := 0; attempt < maxDecryptionAttempts; attempt++ {
			fmt.Printf("  Decryption attempt %d...\n", attempt+1)

			privateKeyBytes, err = encHelper.DecryptAES(encryptedBytes)
			if err != nil {
				fmt.Printf("    Decryption attempt %d failed: %v\n", attempt+1, err)

				// If failed and this is not the last attempt, try to treat the result as if it's still encrypted
				if attempt < maxDecryptionAttempts-1 {
					// Check if we got a valid hex string that might be an encrypted key
					if len(privateKeyBytes) > 0 {
						// Try to treat the output as hex encoded and decode it
						tempBytes, tempErr := hex.DecodeString(string(privateKeyBytes))
						if tempErr == nil && len(tempBytes) > 0 {
							encryptedBytes = tempBytes
							continue
						}

						// If not a valid hex string, just use the bytes directly
						encryptedBytes = privateKeyBytes
					}
					continue
				} else {
					fmt.Println("    Maximum decryption attempts reached, skipping this wallet")
					failedCount++
					success = false
					break
				}
			}

			// We successfully decrypted the key
			decryptedKey = string(privateKeyBytes)
			success = true
			fmt.Printf("    Successfully decrypted private key after %d attempts\n", attempt+1)
			break
		}

		if !success {
			continue
		}

		// Re-encrypt the private key properly
		newEncryptedKey, err := encHelper.EncryptAES([]byte(decryptedKey))
		if err != nil {
			fmt.Printf("  Failed to re-encrypt private key: %v\n", err)
			failedCount++
			continue
		}

		// Update the database with the new encrypted key
		newEncryptedKeyHex := hex.EncodeToString(newEncryptedKey)
		if newEncryptedKeyHex == originalEncryptedKey {
			fmt.Println("  Wallet key is already correctly encrypted, no changes needed")
			alreadyCorrectCount++
			continue
		}

		// Update only the encrypted private key
		result = db.Model(&wallet).UpdateColumn("encrypted_private_key", newEncryptedKeyHex)
		if result.Error != nil {
			fmt.Printf("  Failed to update wallet: %v\n", result.Error)
			failedCount++
			continue
		}

		fixedCount++
		fmt.Println("  ✅ Wallet private key fixed successfully")

		// Verify the fix
		verifyKey(newEncryptedKeyHex, decryptedKey, encHelper)
	}

	fmt.Printf("\nTrading wallets processing complete:\n")
	fmt.Printf("  - Total wallets: %d\n", len(wallets))
	fmt.Printf("  - Fixed: %d\n", fixedCount)
	fmt.Printf("  - Already correct: %d\n", alreadyCorrectCount)
	fmt.Printf("  - Failed: %d\n", failedCount)
}

func verifyKey(encryptedKeyHex string, expectedDecryptedKey string, encHelper *EncryptionHelper) {
	encryptedBytes, _ := hex.DecodeString(encryptedKeyHex)
	decryptedBytes, err := encHelper.DecryptAES(encryptedBytes)
	if err != nil {
		fmt.Printf("  ❌ Verification failed: %v\n", err)
		return
	}

	decryptedKey := string(decryptedBytes)
	if decryptedKey == expectedDecryptedKey {
		fmt.Println("  ✓ Verification successful - key decrypts correctly")
	} else {
		fmt.Println("  ❌ Verification failed - decrypted key doesn't match original")
	}
}
