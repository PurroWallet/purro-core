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
	service "github.com/purro-wallet/purro-core/src/services"
)

func main() {
	fmt.Println("======= Bot Swap System Test =======")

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

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Second) // 5 minutes timeout
	defer cancel()

	// Create services
	tradingBotService := service.NewTradingBotService(encryptionKey, nil, cfg)
	
	// Create WebSocket service (mock for now)
	var wsService *service.WebSocketService = nil
	
	// Create bot swap service
	botSwapService := service.NewBotSwapService(tradingBotService, wsService, cfg, database.DB)

	// Test 1: Quick test session (2 minutes)
	fmt.Printf("\n🧪 TEST 1: Quick Bot Trading Session\n")
	quickSessionRequest := &service.RandomTradingSessionRequest{
		SessionDurationMinutes: 2, // Very short for testing
		MinSwapsPerBot:         1,
		MaxSwapsPerBot:         2,
		MinBalanceThreshold:    0.005, // Lower threshold for testing
		EnableSocketUpdates:    true,
		MaxBotsPerSession:      5, // Limit bots for testing
	}

	fmt.Printf("📋 Session Parameters:\n")
	fmt.Printf("   Duration: %d minutes\n", quickSessionRequest.SessionDurationMinutes)
	fmt.Printf("   Swaps per bot: %d-%d\n", quickSessionRequest.MinSwapsPerBot, quickSessionRequest.MaxSwapsPerBot)
	fmt.Printf("   Balance threshold: %.6f HYPE\n", quickSessionRequest.MinBalanceThreshold)
	fmt.Printf("   Max bots: %d\n", quickSessionRequest.MaxBotsPerSession)

	startTime := time.Now()
	result, err := botSwapService.ExecuteRandomTradingSession(ctx, quickSessionRequest)
	duration := time.Since(startTime)

	if err != nil {
		fmt.Printf("❌ Test failed: %v\n", err)
		return
	}

	fmt.Printf("\n✅ TEST 1 RESULTS:\n")
	fmt.Printf("   Success: %v\n", result.Success)
	fmt.Printf("   Message: %s\n", result.Message)
	fmt.Printf("   Duration: %.2f seconds\n", duration.Seconds())

	// Test 2: Individual swap test using existing service
	fmt.Printf("\n🧪 TEST 2: Individual Swap Test\n")
	
	// Find an active wallet for testing
	var testWalletID string
	if err := database.DB.Table("trading_wallets").
		Where("is_active = ?", true).
		Select("id").
		Limit(1).
		Scan(&testWalletID).Error; err != nil {
		fmt.Printf("⚠️ No active wallets found for individual swap test\n")
	} else {
		fmt.Printf("📍 Testing individual swap with wallet: %s\n", testWalletID)
		
		// Test HYPE → WHYPE swap (should work with auto-wrap)
		swapRequest := dtos.SwapRequest{
			FromToken:   "0x0000000000000000000000000000000000000000", // Native HYPE
			ToToken:     "0x5555555555555555555555555555555555555555", // WHYPE
			Amount:      0.001, // Small amount
			WalletID:    testWalletID,
			ExecuteSwap: false, // Just get quote first
			AutoWrap:    true,
		}

		swapResult, err := tradingBotService.UnifiedSwap(ctx, swapRequest)
		if err != nil {
			fmt.Printf("❌ Individual swap test failed: %v\n", err)
		} else {
			fmt.Printf("✅ Individual swap quote successful:\n")
			fmt.Printf("   Success: %v\n", swapResult.Success)
			fmt.Printf("   Message: %s\n", swapResult.Message)
			fmt.Printf("   From: %s → To: %s\n", swapResult.FromToken, swapResult.ToToken)
			if swapResult.FromAmount != "" && swapResult.ToAmount != "" {
				fmt.Printf("   Expected: %s → %s\n", swapResult.FromAmount, swapResult.ToAmount)
			}
		}
	}

	// Test 3: System statistics
	fmt.Printf("\n📊 TEST 3: System Statistics\n")
	
	var totalBots int64
	var activeBots int64
	
	database.DB.Table("trading_wallets").Count(&totalBots)
	database.DB.Table("trading_wallets").Where("is_active = ?", true).Count(&activeBots)
	
	fmt.Printf("   Total wallets: %d\n", totalBots)
	fmt.Printf("   Active bots: %d\n", activeBots)
	
	var rootWalletBalance float64
	if err := database.DB.Table("root_wallet").Select("balance").Scan(&rootWalletBalance).Error; err == nil {
		fmt.Printf("   Root wallet balance: %.6f HYPE\n", rootWalletBalance)
	}

	// Test 4: Service integration test
	fmt.Printf("\n🔧 TEST 4: Service Integration\n")
	if tradingBotService != nil {
		fmt.Printf("   ✅ TradingBotService initialized\n")
	} else {
		fmt.Printf("   ❌ TradingBotService not initialized\n")
	}
	
	if botSwapService != nil {
		fmt.Printf("   ✅ BotSwapService initialized\n")
	} else {
		fmt.Printf("   ❌ BotSwapService not initialized\n")
	}
	
	if wsService != nil {
		fmt.Printf("   ✅ WebSocketService initialized\n")
	} else {
		fmt.Printf("   ⚠️ WebSocketService not initialized (expected for testing)\n")
	}

	fmt.Printf("\n🎉 Bot Swap System Test Completed!\n")
	fmt.Printf("⏱️ Total test duration: %.2f seconds\n", time.Since(startTime).Seconds())
	
	// Show next steps
	fmt.Printf("\n📝 NEXT STEPS:\n")
	fmt.Printf("1. 🌐 Test the HTTP API endpoint: POST /execute-random-session\n")
	fmt.Printf("2. 🔌 Implement WebSocket broadcasting for real-time updates\n") 
	fmt.Printf("3. 💰 Test with actual HYPE funding from root wallet\n")
	fmt.Printf("4. 🔄 Run longer sessions with more bots\n")
	fmt.Printf("5. 🐛 Debug any HOTFIX issues with LiquidSwap contract\n")
}