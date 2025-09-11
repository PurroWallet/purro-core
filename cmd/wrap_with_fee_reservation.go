package main

import (
	"context"
	"fmt"
	"log"
	"math/big"
	"os"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/joho/godotenv"
	"github.com/purro-wallet/purro-core/src/config"
	"github.com/purro-wallet/purro-core/src/dtos"
	"github.com/purro-wallet/purro-core/src/infrastructure/database"
	services "github.com/purro-wallet/purro-core/src/services"
)

func main() {
	fmt.Println("======= Enhanced WHYPE Wrapping with Fee Reservation =======")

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

	// Get encryption key
	encryptionKey := os.Getenv("TRADING_BOT_ENCRYPTION_KEY")
	if encryptionKey == "" {
		log.Fatal("TRADING_BOT_ENCRYPTION_KEY not found in environment")
	}

	// Create trading bot service
	tradingBotService := services.NewTradingBotService(encryptionKey, nil, cfg)

	// Initialize context
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	// Target wallet ID
	walletID := "70cb1742-4038-4578-ad02-8130b98f031e"

	fmt.Printf("Target Wallet ID: %s\n", walletID)

	// Get wallet current balance from blockchain
	client, err := ethclient.Dial(cfg.Blockchain.RPCURL)
	if err != nil {
		log.Fatalf("Failed to connect to blockchain: %v", err)
	}

	// Get wallet from database to get address
	var targetWallet struct {
		Address string
		Balance float64
	}
	
	if err := database.DB.Table("trading_wallets").
		Where("id = ?", walletID).
		Select("address, balance").
		First(&targetWallet).Error; err != nil {
		log.Fatalf("Failed to get wallet from database: %v", err)
	}

	fmt.Printf("Wallet Address: %s\n", targetWallet.Address)
	fmt.Printf("Database Balance: %.8f HYPE\n", targetWallet.Balance)

	// Get actual blockchain balance
	balanceWei, err := client.BalanceAt(ctx, common.HexToAddress(targetWallet.Address), nil)
	if err != nil {
		log.Fatalf("Failed to get blockchain balance: %v", err)
	}

	// Convert wei to ETH
	balance := new(big.Float).Quo(
		new(big.Float).SetInt(balanceWei),
		new(big.Float).SetInt(big.NewInt(1e18)),
	)
	actualBalance, _ := balance.Float64()

	fmt.Printf("Blockchain Balance: %.8f HYPE\n", actualBalance)

	// Calculate wrapping strategy
	const (
		// Fee reservations for different operations
		basicTxFee    = 0.0005 // Basic transfer fee
		swapFee       = 0.002  // Swap operation fee
		emergencyFee  = 0.001  // Emergency buffer
		totalReserved = basicTxFee + swapFee + emergencyFee // Total: ~0.0035 HYPE
	)

	if actualBalance <= totalReserved {
		log.Fatalf("Insufficient balance for wrapping. Current: %.8f HYPE, Reserved for fees: %.8f HYPE", 
			actualBalance, totalReserved)
	}

	// Calculate wrap amount (leave fees for future operations)
	wrapAmount := actualBalance - totalReserved

	fmt.Printf("\n=== Wrapping Strategy ===\n")
	fmt.Printf("Total Balance: %.8f HYPE\n", actualBalance)
	fmt.Printf("Basic TX Fee Reserve: %.8f HYPE\n", basicTxFee)
	fmt.Printf("Swap Fee Reserve: %.8f HYPE\n", swapFee)
	fmt.Printf("Emergency Buffer: %.8f HYPE\n", emergencyFee)
	fmt.Printf("Total Reserved: %.8f HYPE\n", totalReserved)
	fmt.Printf("Amount to Wrap: %.8f HYPE → WHYPE\n", wrapAmount)

	// Confirm with user
	fmt.Print("\nProceed with wrapping? (y/n): ")
	var confirm string
	fmt.Scanln(&confirm)

	if confirm != "y" && confirm != "Y" {
		fmt.Println("Wrapping cancelled by user")
		return
	}

	// Define wrap parameters
	fromToken := "0x0000000000000000000000000000000000000000" // Native HYPE
	toToken := "0x5555555555555555555555555555555555555555"   // WHYPE

	fmt.Printf("\n🔄 Executing HYPE → WHYPE wrap...\n")
	fmt.Printf("From Token: Native HYPE\n")
	fmt.Printf("To Token: WHYPE\n")
	fmt.Printf("Amount: %.8f HYPE\n", wrapAmount)

	// Create wrap request using TestSwap (which handles wrapping)
	wrapRequest := dtos.TestSwapRequest{
		FromToken:   fromToken,
		ToToken:     toToken,
		Amount:      wrapAmount,
		WalletID:    walletID,
		ExecuteSwap: true, // Execute the wrap
	}

	// Execute the wrap
	response, err := tradingBotService.TestSwap(ctx, wrapRequest)
	if err != nil {
		log.Fatalf("Failed to execute wrap: %v", err)
	}

	// Display results
	fmt.Printf("\n=== Wrap Results ===\n")
	fmt.Printf("Success: %v\n", response.Success)
	fmt.Printf("Message: %s\n", response.Message)

	if response.Success {
		if response.TxHash != "" {
			fmt.Printf("Transaction Hash: %s\n", response.TxHash)
			fmt.Printf("Explorer URL: https://hyperevmscan.io/tx/%s\n", response.TxHash)
		}
		
		if response.FromAmount != "" && response.ToAmount != "" {
			fmt.Printf("Wrapped: %s HYPE → %s WHYPE\n", response.FromAmount, response.ToAmount)
		}

		fmt.Printf("\n✅ HYPE successfully wrapped to WHYPE!\n")
		fmt.Printf("💰 Fee reserved: %.8f HYPE (for future swaps and transfers)\n", totalReserved)
		fmt.Printf("🎯 Ready for swaps! Run: go run cmd/standalone_swap.go\n")
		
		// Wait for confirmation and then check final balance
		fmt.Println("\nWaiting 15 seconds for transaction confirmation...")
		time.Sleep(15 * time.Second)
		
		// Check final HYPE balance
		finalBalanceWei, err := client.BalanceAt(ctx, common.HexToAddress(targetWallet.Address), nil)
		if err != nil {
			fmt.Printf("Warning: Failed to get final balance: %v\n", err)
		} else {
			finalBalance := new(big.Float).Quo(
				new(big.Float).SetInt(finalBalanceWei),
				new(big.Float).SetInt(big.NewInt(1e18)),
			)
			finalBalanceFloat, _ := finalBalance.Float64()
			fmt.Printf("Final HYPE balance: %.8f (reserved for fees)\n", finalBalanceFloat)
		}

	} else {
		fmt.Printf("\n❌ Wrap failed: %s\n", response.Message)
		fmt.Printf("💡 Try increasing the amount or check wallet balance\n")
	}
}