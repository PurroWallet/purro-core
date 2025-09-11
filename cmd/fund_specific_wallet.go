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
	fmt.Println("======= Fund Specific Wallet Utility =======")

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
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// Target wallet ID
	walletID := "70cb1742-4038-4578-ad02-8130b98f031e"

	fmt.Printf("Funding wallet: %s\n", walletID)

	// Get wallet from DB first
	wallet, err := getWalletByID(walletID)
	if err != nil {
		log.Fatalf("Failed to get wallet: %v", err)
	}

	fmt.Printf("Current balance: %.8f HYPE\n", wallet.Balance)
	fmt.Printf("Wallet address: %s\n", wallet.Address)

	// Get root wallet info directly from the database
	var rootWallet models.RootWallet
	if err := database.DB.First(&rootWallet).Error; err != nil {
		log.Fatalf("Failed to get root wallet from database: %v", err)
	}

	fmt.Printf("Root wallet address: %s\n", rootWallet.Address)
	fmt.Printf("Root wallet database balance: %.8f HYPE\n", rootWallet.Balance)

	// Connect to blockchain to get actual balance
	client, err := ethclient.Dial(cfg.Blockchain.RPCURL)
	if err != nil {
		log.Fatalf("Failed to connect to blockchain: %v", err)
	}

	// Get blockchain balance
	rootBalanceWei, err := client.BalanceAt(ctx, common.HexToAddress(rootWallet.Address), nil)
	if err != nil {
		log.Fatalf("Failed to get root wallet blockchain balance: %v", err)
	}

	// Convert wei to ETH
	rootBalance := new(big.Float).Quo(
		new(big.Float).SetInt(rootBalanceWei),
		new(big.Float).SetInt(big.NewInt(1e18)),
	)
	rootBalanceFloat, _ := rootBalance.Float64()

	fmt.Printf("Root wallet blockchain balance: %.8f HYPE\n", rootBalanceFloat)

	// Try to fund with amount of 0.005 HYPE (just enough for gas)
	fundAmount := 0.005

	if rootBalanceFloat < fundAmount+0.001 { // Need extra for gas
		log.Fatalf("Root wallet insufficient balance (%.6f). Need at least %.6f", rootBalanceFloat, fundAmount+0.001)
	}

	fmt.Println("✅ Root wallet has sufficient balance for funding")
	fmt.Printf("Sending %.6f HYPE from root wallet to %s\n", fundAmount, wallet.Address)

	// Send funds directly using the blockchain
	encryptionKey := os.Getenv("TRADING_BOT_ENCRYPTION_KEY")
	if encryptionKey == "" {
		log.Fatal("TRADING_BOT_ENCRYPTION_KEY not found in environment")
	}

	// Decrypt root wallet private key
	encryptedPrivKeyBytes, err := hex.DecodeString(rootWallet.EncryptedPrivateKey)
	if err != nil {
		log.Fatalf("Failed to decode encrypted private key: %v", err)
	}

	privateKeyBytes, err := decryptAES(encryptedPrivKeyBytes, encryptionKey)
	if err != nil {
		log.Fatalf("Failed to decrypt root wallet private key: %v", err)
	}

	// Convert the private key bytes to a private key
	privateKeyHex := string(privateKeyBytes)
	privateKey, err := crypto.HexToECDSA(privateKeyHex)
	if err != nil {
		log.Fatalf("Failed to parse private key: %v", err)
	}

	// Create transaction
	nonce, err := client.PendingNonceAt(ctx, common.HexToAddress(rootWallet.Address))
	if err != nil {
		log.Fatalf("Failed to get nonce: %v", err)
	}

	// Convert ETH to wei
	amountWei := new(big.Int)
	amountWei.SetString(fmt.Sprintf("%.0f", fundAmount*1e18), 10)

	// Get gas price - use 70% of the suggested gas price to save on fees
	gasPrice, err := client.SuggestGasPrice(ctx)
	if err != nil {
		log.Fatalf("Failed to get gas price: %v", err)
	}

	// Use 100% of suggested gas price to avoid "transaction underpriced" error
	// reducedGasPrice := new(big.Int).Mul(gasPrice, big.NewInt(70))
	// reducedGasPrice = reducedGasPrice.Div(reducedGasPrice, big.NewInt(100))

	// Get chain ID
	chainID, err := client.NetworkID(ctx)
	if err != nil {
		log.Fatalf("Failed to get chain ID: %v", err)
	}

	// Create transaction
	tx := types.NewTransaction(
		nonce,
		common.HexToAddress(wallet.Address),
		amountWei,
		40000, // Gas limit for simple transfer
		gasPrice, // Use full gas price to avoid "transaction underpriced"
		nil, // no data
	)

	// Sign transaction
	signedTx, err := types.SignTx(tx, types.NewEIP155Signer(chainID), privateKey)
	if err != nil {
		log.Fatalf("Failed to sign transaction: %v", err)
	}

	// Send transaction
	err = client.SendTransaction(ctx, signedTx)
	if err != nil {
		log.Fatalf("Failed to send transaction: %v", err)
	}

	txHash := signedTx.Hash().Hex()
	fmt.Printf("✅ Funding transaction sent\n")
	fmt.Printf("Transaction hash: %s\n", txHash)

	// Record the transfer in the database
	transfer := models.FundTransfer{
		FromWalletID: "", // Root wallet doesn't have an ID in trading_wallets
		ToWalletID:   walletID,
		FromAddress:  rootWallet.Address,
		ToAddress:    wallet.Address,
		Amount:       fundAmount,
		Status:       "PENDING",
		TxHash:       txHash,
	}

	if err := database.DB.Create(&transfer).Error; err != nil {
		fmt.Printf("Warning: Failed to record transfer in database: %v\n", err)
	}

	fmt.Println("\nWaiting 15 seconds for transaction to be processed...")
	time.Sleep(15 * time.Second)

	// Check the new balance
	updatedWallet, err := getWalletByID(walletID)
	if err != nil {
		fmt.Printf("Failed to get updated wallet info: %v\n", err)
	} else {
		fmt.Printf("Updated wallet balance in database: %.8f HYPE\n", updatedWallet.Balance)

		// Check blockchain balance
		walletBalanceWei, err := client.BalanceAt(ctx, common.HexToAddress(updatedWallet.Address), nil)
		if err != nil {
			fmt.Printf("Failed to get blockchain balance: %v\n", err)
		} else {
			walletBalance := new(big.Float).Quo(
				new(big.Float).SetInt(walletBalanceWei),
				new(big.Float).SetInt(big.NewInt(1e18)),
			)
			walletBalanceFloat, _ := walletBalance.Float64()

			fmt.Printf("Updated wallet balance on blockchain: %.8f HYPE\n", walletBalanceFloat)

			// Update wallet balance in database to match blockchain
			if err := database.DB.Model(&models.TradingWallet{}).
				Where("id = ?", walletID).
				UpdateColumn("balance", walletBalanceFloat).Error; err != nil {
				fmt.Printf("Warning: Failed to update wallet balance in database: %v\n", err)
			} else {
				fmt.Printf("Updated wallet balance in database to match blockchain\n")
			}
		}
	}

	fmt.Println("\n📋 Next steps:")
	fmt.Println("1. Verify transaction confirmation on blockchain explorer")
	fmt.Println("2. Try running the standalone swap with this wallet")
	fmt.Println("3. If needed, add more funds with this utility")
}

// Helper function to get wallet by ID from database
func getWalletByID(walletID string) (*models.TradingWallet, error) {
	// Query the database directly to get current wallet info
	var wallet models.TradingWallet
	result := database.DB.Where("id = ?", walletID).First(&wallet)
	if result.Error != nil {
		return nil, fmt.Errorf("failed to find wallet in database: %v", result.Error)
	}
	return &wallet, nil
}

// decryptAES decrypts data using AES-256-GCM with provided key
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
