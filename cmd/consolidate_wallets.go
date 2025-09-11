package main

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"math/big"
	"os"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/joho/godotenv"
	"github.com/purro-wallet/purro-core/src/config"
	"github.com/purro-wallet/purro-core/src/infrastructure/database"
	"github.com/purro-wallet/purro-core/src/models"
)

func main() {
	fmt.Println("======= Child Wallet Consolidation Utility =======")

	// Load environment variables from cmd directory
	err := godotenv.Load("./cmd/.env")
	if err != nil {
		fmt.Println("Error loading .env from cmd directory, trying root directory...")
		err = godotenv.Load()
		if err != nil {
			log.Fatal("Error loading .env file: ", err)
		}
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

	// Initialize context
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Second) // 5 minutes for multiple transfers
	defer cancel()

	// Target wallet ID
	targetWalletID := "70cb1742-4038-4578-ad02-8130b98f031e"

	fmt.Printf("Consolidating all child wallet funds to target wallet: %s\n", targetWalletID)

	// Get target wallet
	targetWallet, err := getWalletByIDFromDB(targetWalletID)
	if err != nil {
		log.Fatalf("Failed to get target wallet: %v", err)
	}

	fmt.Printf("Target wallet address: %s\n", targetWallet.Address)
	fmt.Printf("Target wallet current balance: %.8f HYPE\n", targetWallet.Balance)

	// Connect to blockchain
	client, err := ethclient.Dial(cfg.Blockchain.RPCURL)
	if err != nil {
		log.Fatalf("Failed to connect to blockchain: %v", err)
	}

	// Get all child wallets (excluding the target wallet)
	var childWallets []models.TradingWallet
	if err := database.DB.Where("id != ? AND is_active = true", targetWalletID).Find(&childWallets).Error; err != nil {
		log.Fatalf("Failed to get child wallets: %v", err)
	}

	fmt.Printf("\nFound %d child wallets to consolidate:\n", len(childWallets))

	// Get encryption key
	encryptionKey := os.Getenv("TRADING_BOT_ENCRYPTION_KEY")
	if encryptionKey == "" {
		log.Fatal("TRADING_BOT_ENCRYPTION_KEY not found in environment")
	}

	// Reserved amount for gas fees (0.001 HYPE minimum to keep for gas)
	const gasReserve = 0.001

	var totalConsolidated float64
	successfulTransfers := 0
	failedTransfers := 0

	for i, wallet := range childWallets {
		fmt.Printf("\n[%d/%d] Processing wallet: %s\n", i+1, len(childWallets), wallet.Address)
		fmt.Printf("Database balance: %.8f HYPE\n", wallet.Balance)

		// Get actual blockchain balance
		balanceWei, err := client.BalanceAt(ctx, common.HexToAddress(wallet.Address), nil)
		if err != nil {
			fmt.Printf("❌ Failed to get blockchain balance: %v\n", err)
			failedTransfers++
			continue
		}

		// Convert wei to ETH
		balance := new(big.Float).Quo(
			new(big.Float).SetInt(balanceWei),
			new(big.Float).SetInt(big.NewInt(1e18)),
		)
		balanceFloat, _ := balance.Float64()

		fmt.Printf("Blockchain balance: %.8f HYPE\n", balanceFloat)

		// Check if wallet has enough balance to transfer (must have more than gas reserve)
		if balanceFloat <= gasReserve {
			fmt.Printf("⚠️  Wallet balance too low (%.8f HYPE). Minimum required: %.8f HYPE. Skipping.\n", balanceFloat, gasReserve)
			continue
		}

		// Calculate transfer amount (leave gas reserve)
		transferAmount := balanceFloat - gasReserve
		fmt.Printf("Transfer amount: %.8f HYPE (reserving %.8f for gas)\n", transferAmount, gasReserve)

		// Transfer funds
		txHash, err := transferFunds(ctx, client, wallet, targetWallet.Address, transferAmount, encryptionKey)
		if err != nil {
			fmt.Printf("❌ Failed to transfer funds: %v\n", err)
			failedTransfers++
			continue
		}

		fmt.Printf("✅ Transfer successful! TxHash: %s\n", txHash)
		
		// Record the transfer in database
		transfer := models.FundTransfer{
			FromWalletID: wallet.ID,
			ToWalletID:   targetWalletID,
			FromAddress:  wallet.Address,
			ToAddress:    targetWallet.Address,
			Amount:       transferAmount,
			Status:       "PENDING",
			TxHash:       txHash,
		}

		if err := database.DB.Create(&transfer).Error; err != nil {
			fmt.Printf("Warning: Failed to record transfer in database: %v\n", err)
		}

		totalConsolidated += transferAmount
		successfulTransfers++

		// Wait a bit between transfers to avoid nonce conflicts
		time.Sleep(2 * time.Second)
	}

	// Summary
	fmt.Printf("\n======= Consolidation Summary =======\n")
	fmt.Printf("Total wallets processed: %d\n", len(childWallets))
	fmt.Printf("Successful transfers: %d\n", successfulTransfers)
	fmt.Printf("Failed transfers: %d\n", failedTransfers)
	fmt.Printf("Total amount consolidated: %.8f HYPE\n", totalConsolidated)
	
	if successfulTransfers > 0 {
		fmt.Printf("\n📋 Next steps:\n")
		fmt.Printf("1. Wait for transaction confirmations\n")
		fmt.Printf("2. Run: go run cmd/fund_specific_wallet.go (if needed)\n")
		fmt.Printf("3. Run: go run cmd/wrap_with_fee_reservation.go\n")
		fmt.Printf("4. Test swap: go run cmd/standalone_swap.go\n")
	}
}

func transferFunds(ctx context.Context, client *ethclient.Client, fromWallet models.TradingWallet, toAddress string, amount float64, encryptionKey string) (string, error) {
	// Decrypt private key
	encryptedPrivKeyBytes, err := hex.DecodeString(fromWallet.EncryptedPrivateKey)
	if err != nil {
		return "", fmt.Errorf("failed to decode encrypted private key: %w", err)
	}

	privateKeyBytes, err := decryptAESWithKey(encryptedPrivKeyBytes, encryptionKey)
	if err != nil {
		return "", fmt.Errorf("failed to decrypt private key: %w", err)
	}

	// Convert to ECDSA private key
	privateKeyHex := string(privateKeyBytes)
	privateKey, err := crypto.HexToECDSA(privateKeyHex)
	if err != nil {
		return "", fmt.Errorf("failed to parse private key: %w", err)
	}

	// Get nonce
	nonce, err := client.PendingNonceAt(ctx, common.HexToAddress(fromWallet.Address))
	if err != nil {
		return "", fmt.Errorf("failed to get nonce: %w", err)
	}

	// Convert amount to wei
	amountWei := new(big.Int)
	amountWei.SetString(fmt.Sprintf("%.0f", amount*1e18), 10)

	// Get gas price with 70% reduction for savings
	gasPrice, err := client.SuggestGasPrice(ctx)
	if err != nil {
		return "", fmt.Errorf("failed to get gas price: %w", err)
	}

	// Reduce gas price by 30%
	reducedGasPrice := new(big.Int).Mul(gasPrice, big.NewInt(70))
	reducedGasPrice = reducedGasPrice.Div(reducedGasPrice, big.NewInt(100))

	// Get chain ID
	chainID, err := client.NetworkID(ctx)
	if err != nil {
		return "", fmt.Errorf("failed to get chain ID: %w", err)
	}

	// Create transaction
	tx := types.NewTransaction(
		nonce,
		common.HexToAddress(toAddress),
		amountWei,
		40000, // Gas limit for simple transfer
		reducedGasPrice,
		nil, // no data
	)

	// Sign transaction
	signedTx, err := types.SignTx(tx, types.NewEIP155Signer(chainID), privateKey)
	if err != nil {
		return "", fmt.Errorf("failed to sign transaction: %w", err)
	}

	// Send transaction
	err = client.SendTransaction(ctx, signedTx)
	if err != nil {
		return "", fmt.Errorf("failed to send transaction: %w", err)
	}

	return signedTx.Hash().Hex(), nil
}

// Helper function to get wallet by ID from database
func getWalletByIDFromDB(walletID string) (*models.TradingWallet, error) {
	var wallet models.TradingWallet
	result := database.DB.Where("id = ?", walletID).First(&wallet)
	if result.Error != nil {
		return nil, fmt.Errorf("failed to find wallet in database: %v", result.Error)
	}
	return &wallet, nil
}

// decryptAESWithKey decrypts data using AES-256-GCM with provided key
func decryptAESWithKey(data []byte, keyStr string) ([]byte, error) {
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