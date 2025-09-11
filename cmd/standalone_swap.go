package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/joho/godotenv"
	"github.com/purro-wallet/purro-core/src/config"
	"github.com/purro-wallet/purro-core/src/dtos"
	"github.com/purro-wallet/purro-core/src/infrastructure/database"
	services "github.com/purro-wallet/purro-core/src/services"
)

func main() {
	fmt.Println("======= Standalone WHYPE Swap Utility =======")

	// Load environment variables from .env (try different locations)
	envFiles := []string{".env", "cmd/.env", "../.env"}
	envLoaded := false

	for _, envFile := range envFiles {
		if err := godotenv.Load(envFile); err == nil {
			fmt.Printf("Loaded environment from %s\n", envFile)
			envLoaded = true
			break
		}
	}

	if !envLoaded {
		fmt.Println("Warning: No .env file found. Using environment variables directly.")
	}

	// Kiểm tra encryption key
	encryptionKey := os.Getenv("TRADING_BOT_ENCRYPTION_KEY")
	if encryptionKey == "" {
		log.Fatal("TRADING_BOT_ENCRYPTION_KEY not found in environment")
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

	// Create trading bot service
	tradingBotService := services.NewTradingBotService(encryptionKey, nil, cfg)

	// Initialize context with longer timeout for network operations
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	// Define swap parameters
	walletID := "70cb1742-4038-4578-ad02-8130b98f031e"
	fromToken := "0x5555555555555555555555555555555555555555" // WHYPE
	toToken := "0xf2E6a23B1aA09565FDb3a77AF7772709De3f4F95"   // Token you successfully swapped to
	amount := 0.01                                              // Larger amount for better liquidity

	// Display parameters
	fmt.Printf("\n=== Swap Parameters ===\n")
	fmt.Printf("Wallet ID: %s\n", walletID)
	fmt.Printf("From Token: %s (WHYPE)\n", fromToken)
	fmt.Printf("To Token: %s\n", toToken)
	fmt.Printf("Amount: %.8f\n", amount)

	// First, get wallet info to display current balance
	fmt.Println("\n=== Wallet Information ===")
	var walletInfo struct {
		Address string  `json:"address"`
		Balance float64 `json:"balance"`
	}
	
	if err := database.DB.Table("trading_wallets").
		Where("id = ?", walletID).
		Select("address, balance").
		First(&walletInfo).Error; err != nil {
		log.Fatalf("Failed to get wallet info: %v", err)
	}
	
	fmt.Printf("Wallet Address: %s\n", walletInfo.Address)
	fmt.Printf("Database Balance: %.8f HYPE\n", walletInfo.Balance)

	// Try TestSwap with ExecuteSwap = true  
	testSwapRequest := dtos.TestSwapRequest{
		FromToken:   fromToken,
		ToToken:     toToken,
		Amount:      amount,
		WalletID:    walletID,
		ExecuteSwap: true, // Execute the actual swap
	}

	// Execute swap using TestSwap
	fmt.Println("\n=== Executing TestSwap ===")
	fmt.Printf("Request details:\n")
	fmt.Printf("- From Token: %s\n", fromToken)
	fmt.Printf("- To Token: %s\n", toToken)
	fmt.Printf("- Amount: %.8f\n", amount)
	fmt.Printf("- Wallet ID: %s\n", walletID)
	fmt.Printf("- ExecuteSwap: true\n")
	
	estimateResponse, err := tradingBotService.TestSwap(ctx, testSwapRequest)
	if err != nil {
		fmt.Printf("❌ Failed to execute UnifiedSwap: %v\n", err)
		fmt.Printf("Error details: %+v\n", err)
		return
	}

	// Display results from TestSwap
	fmt.Printf("\n=== TestSwap Results ===\n")
	fmt.Printf("Success: %v\n", estimateResponse.Success)
	fmt.Printf("Message: %s\n", estimateResponse.Message)
	
	if estimateResponse.Success {
		fmt.Printf("✅ UnifiedSwap executed successfully!\n")
		
		if estimateResponse.TxHash != "" {
			fmt.Printf("Transaction Hash: %s\n", estimateResponse.TxHash)
			fmt.Printf("Explorer URL: https://hyperevmscan.io/tx/%s\n", estimateResponse.TxHash)
		}
		
		if estimateResponse.FromAmount != "" && estimateResponse.ToAmount != "" {
			fmt.Printf("Swapped: %s WHYPE → %s tokens\n", estimateResponse.FromAmount, estimateResponse.ToAmount)
		}
		
		fmt.Printf("🎉 Swap completed! Check the explorer link above for confirmation.\n")
	} else {
		fmt.Printf("❌ UnifiedSwap failed: %s\n", estimateResponse.Message)
		
		// Provide troubleshooting tips
		fmt.Printf("\n🔧 UnifiedSwap troubleshooting:\n")
		if contains(estimateResponse.Message, "allowance") {
			fmt.Printf("• Token allowance issue\n")
		} else if contains(estimateResponse.Message, "insufficient") {
			fmt.Printf("• Balance issue\n") 
		} else if contains(estimateResponse.Message, "route") {
			fmt.Printf("• Routing issue\n")
		}
	}

	fmt.Println("\nSwap operation completed.")
}

// Helper function for string matching
func contains(s, substr string) bool {
	return strings.Contains(strings.ToLower(s), strings.ToLower(substr))
}
