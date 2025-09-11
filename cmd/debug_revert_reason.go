package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/joho/godotenv"
	"github.com/purro-wallet/purro-core/src/config"
	"github.com/purro-wallet/purro-core/src/dtos"
	"github.com/purro-wallet/purro-core/src/infrastructure/database"
	services "github.com/purro-wallet/purro-core/src/services"
)

func main() {
	fmt.Println("======= Debug Revert Reason ======= ")

	// Load environment
	err := godotenv.Load()
	if err != nil {
		log.Fatal("Error loading .env file: ", err)
	}

	encryptionKey := os.Getenv("TRADING_BOT_ENCRYPTION_KEY")
	if encryptionKey == "" {
		log.Fatal("TRADING_BOT_ENCRYPTION_KEY not found")
	}

	cfg, err := config.LoadConfig("")
	if err != nil {
		log.Fatal("Failed to load configuration: ", err)
	}

	err = database.InitDatabase(cfg.Database)
	if err != nil {
		log.Fatal("Failed to connect to database: ", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second) 
	defer cancel()

	// Create service
	tradingBotService := services.NewTradingBotService(encryptionKey, nil, cfg)

	// Parameters - using very small amount
	walletID := "70cb1742-4038-4578-ad02-8130b98f031e"
	fromToken := "0x5555555555555555555555555555555555555555" // WHYPE
	toToken := "0xB8CE59FC3717ada4C02eaDF9682A9e934F625ebb"   // New target token
	amount := 0.00001 // Extremely small amount

	fmt.Printf("🔍 Testing swap: %.6f WHYPE\n", amount)
	fmt.Printf("📍 From: %s → To: %s\n", fromToken, toToken)

	// Execute swap to get transaction hash
	execRequest := dtos.TestSwapRequest{
		FromToken:   fromToken,
		ToToken:     toToken,
		Amount:      amount,
		WalletID:    walletID,
		ExecuteSwap: true, // Execute to get tx hash
	}

	fmt.Printf("\n⏳ Executing swap to get transaction hash...\n")
	startTime := time.Now()
	
	execResponse, err := tradingBotService.TestSwap(ctx, execRequest)
	duration := time.Since(startTime)

	if err != nil {
		fmt.Printf("❌ Service error: %v\n", err)
		return
	}

	fmt.Printf("\n📋 EXECUTION RESULTS (took %v):\n", duration)
	fmt.Printf("   Success: %v\n", execResponse.Success)
	fmt.Printf("   Message: %s\n", execResponse.Message)
	fmt.Printf("   TxHash: %s\n", execResponse.TxHash)

	// If we got a transaction hash, analyze it
	if execResponse.TxHash != "" {
		fmt.Printf("\n🔗 TRANSACTION ANALYSIS:\n")
		fmt.Printf("   Hash: %s\n", execResponse.TxHash)
		fmt.Printf("   Explorer: https://hyperevmscan.io/tx/%s\n", execResponse.TxHash)
		
		if !execResponse.Success {
			fmt.Printf("\n🔍 REVERT ANALYSIS:\n")
			fmt.Printf("   Status: Transaction reverted (status: 0)\n")
			fmt.Printf("   📝 Please check the explorer link above for detailed revert reason\n")
			fmt.Printf("   🔗 Look for 'Revert Reason' or 'Error' in the transaction details\n")
			
			// Try to provide some common revert reasons based on message
			if containsAny(execResponse.Message, []string{"insufficient", "balance"}) {
				fmt.Printf("   💡 Likely cause: Insufficient token balance\n")
			} else if containsAny(execResponse.Message, []string{"allowance", "approve"}) {
				fmt.Printf("   💡 Likely cause: Token allowance issue\n")
			} else if containsAny(execResponse.Message, []string{"slippage", "price"}) {
				fmt.Printf("   💡 Likely cause: Price slippage too high\n")
			} else if containsAny(execResponse.Message, []string{"liquidity", "route"}) {
				fmt.Printf("   💡 Likely cause: No liquidity or invalid route\n")
			} else {
				fmt.Printf("   💡 Check explorer for specific contract revert reason\n")
			}
		}
	} else {
		fmt.Printf("\n⚠️  No transaction hash returned - swap may not have been submitted\n")
		fmt.Printf("   This could indicate:\n")
		fmt.Printf("   • Route estimation failed\n")
		fmt.Printf("   • Insufficient balance for gas\n")
		fmt.Printf("   • Network connectivity issue\n")
		fmt.Printf("   • Contract interaction problem\n")
	}

	// Additional debugging: Check recent failed transactions for this wallet
	fmt.Printf("\n🔍 WALLET STATUS CHECK:\n")
	var walletInfo struct {
		Address string  `json:"address"`
		Balance float64 `json:"balance"`
	}
	
	if err := database.DB.Table("trading_wallets").
		Where("id = ?", walletID).
		Select("address, balance").
		First(&walletInfo).Error; err == nil {
		fmt.Printf("   Wallet: %s\n", walletInfo.Address)
		fmt.Printf("   Balance: %.8f HYPE\n", walletInfo.Balance)
		
		// Suggest checking recent transactions for this address
		fmt.Printf("   📋 Check recent transactions: https://hyperevmscan.io/address/%s\n", walletInfo.Address)
	}

	fmt.Printf("\n✅ Revert analysis complete. Check the explorer links for detailed information.\n")
}

// Helper function to check if string contains any of the substrings
func containsAny(s string, substrings []string) bool {
	for _, substr := range substrings {
		if len(s) >= len(substr) {
			for i := 0; i <= len(s)-len(substr); i++ {
				match := true
				for j := 0; j < len(substr); j++ {
					if s[i+j] != substr[j] {
						match = false
						break
					}
				}
				if match {
					return true
				}
			}
		}
	}
	return false
}