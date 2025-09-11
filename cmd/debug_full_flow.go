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
	fmt.Println("======= FULL DEBUG: Approval → Swap Transaction Flow =======")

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

	// Create trading bot service
	tradingBotService := services.NewTradingBotService(encryptionKey, nil, cfg)

	// Define parameters
	walletID := "70cb1742-4038-4578-ad02-8130b98f031e"
	fromToken := "0x5555555555555555555555555555555555555555" // WHYPE
	toToken := "0xf2E6a23B1aA09565FDb3a77AF7772709De3f4F95"   // Target token
	amount := 0.0001 // Smaller test amount

	fmt.Printf("\n📋 CONFIGURATION:\n")
	fmt.Printf("   RPC URL: %s\n", cfg.Blockchain.RPCURL)
	fmt.Printf("   Chain ID: %d\n", cfg.Blockchain.ChainID)
	fmt.Printf("   Wallet ID: %s\n", walletID)
	fmt.Printf("   From Token: %s (WHYPE)\n", fromToken)
	fmt.Printf("   To Token: %s\n", toToken)
	fmt.Printf("   Amount: %.8f WHYPE\n", amount)

	// STEP 1: Get wallet info
	fmt.Printf("\n🔍 STEP 1: WALLET VERIFICATION\n")
	var walletInfo struct {
		ID       string  `json:"id"`
		Address  string  `json:"address"`
		Balance  float64 `json:"balance"`
	}
	
	if err := database.DB.Table("trading_wallets").
		Where("id = ?", walletID).
		Select("id, address, balance").
		First(&walletInfo).Error; err != nil {
		fmt.Printf("❌ Failed to find wallet: %v\n", err)
		return
	}
	
	fmt.Printf("✅ Wallet found:\n")
	fmt.Printf("   Address: %s\n", walletInfo.Address)
	fmt.Printf("   Database Balance: %.8f HYPE\n", walletInfo.Balance)

	// STEP 2: Test dry run swap (no execution)
	fmt.Printf("\n🧪 STEP 2: DRY RUN TEST (ExecuteSwap = false)\n")
	
	dryRunRequest := dtos.TestSwapRequest{
		FromToken:   fromToken,
		ToToken:     toToken,
		Amount:      amount,
		WalletID:    walletID,
		ExecuteSwap: false, // Just testing
	}

	fmt.Printf("📤 Sending TestSwap request (dry run):\n")
	fmt.Printf("   FromToken: %s\n", dryRunRequest.FromToken)
	fmt.Printf("   ToToken: %s\n", dryRunRequest.ToToken)
	fmt.Printf("   Amount: %.8f\n", dryRunRequest.Amount)
	fmt.Printf("   WalletID: %s\n", dryRunRequest.WalletID)
	fmt.Printf("   ExecuteSwap: %v\n", dryRunRequest.ExecuteSwap)

	startTime := time.Now()
	dryResponse, err := tradingBotService.TestSwap(ctx, dryRunRequest)
	duration := time.Since(startTime)

	if err != nil {
		fmt.Printf("❌ Dry run failed: %v\n", err)
		fmt.Printf("   Duration: %v\n", duration)
		return
	}

	fmt.Printf("📥 DRY RUN RESPONSE (took %v):\n", duration)
	fmt.Printf("   Success: %v\n", dryResponse.Success)
	fmt.Printf("   Message: %s\n", dryResponse.Message)
	fmt.Printf("   FromAmount: %s\n", dryResponse.FromAmount)
	fmt.Printf("   ToAmount: %s\n", dryResponse.ToAmount)
	fmt.Printf("   TxHash: %s\n", dryResponse.TxHash)

	if !dryResponse.Success {
		fmt.Printf("❌ Dry run failed, cannot proceed to execution\n")
		fmt.Printf("   Failure reason: %s\n", dryResponse.Message)
		return
	}

	fmt.Printf("✅ Dry run successful, proceeding to execution...\n")

	// Wait a moment before execution
	fmt.Printf("\n⏱️  Waiting 5 seconds before execution...\n")
	time.Sleep(5 * time.Second)

	// STEP 3: Execute actual swap
	fmt.Printf("\n🚀 STEP 3: ACTUAL SWAP EXECUTION (ExecuteSwap = true)\n")
	
	execRequest := dtos.TestSwapRequest{
		FromToken:   fromToken,
		ToToken:     toToken,
		Amount:      amount,
		WalletID:    walletID,
		ExecuteSwap: true, // Execute actual swap
	}

	fmt.Printf("📤 Sending TestSwap request (execution):\n")
	fmt.Printf("   FromToken: %s\n", execRequest.FromToken)
	fmt.Printf("   ToToken: %s\n", execRequest.ToToken)
	fmt.Printf("   Amount: %.8f\n", execRequest.Amount)
	fmt.Printf("   WalletID: %s\n", execRequest.WalletID)
	fmt.Printf("   ExecuteSwap: %v\n", execRequest.ExecuteSwap)

	startTime = time.Now()
	fmt.Printf("⏳ Executing swap... (this may take up to 2 minutes)\n")
	
	execResponse, err := tradingBotService.TestSwap(ctx, execRequest)
	duration = time.Since(startTime)

	if err != nil {
		fmt.Printf("❌ Execution failed: %v\n", err)
		fmt.Printf("   Duration: %v\n", duration)
		fmt.Printf("   Error type: %T\n", err)
		return
	}

	fmt.Printf("📥 EXECUTION RESPONSE (took %v):\n", duration)
	fmt.Printf("   Success: %v\n", execResponse.Success)
	fmt.Printf("   Message: %s\n", execResponse.Message)
	fmt.Printf("   FromAmount: %s\n", execResponse.FromAmount)
	fmt.Printf("   ToAmount: %s\n", execResponse.ToAmount)
	fmt.Printf("   TxHash: %s\n", execResponse.TxHash)

	// STEP 4: Analyze results
	fmt.Printf("\n📊 STEP 4: RESULT ANALYSIS\n")
	
	if execResponse.Success {
		fmt.Printf("🎉 SUCCESS! Swap executed successfully!\n")
		if execResponse.TxHash != "" {
			fmt.Printf("   Transaction Hash: %s\n", execResponse.TxHash)
			fmt.Printf("   Explorer URL: https://hyperevmscan.io/tx/%s\n", execResponse.TxHash)
		}
		if execResponse.FromAmount != "" && execResponse.ToAmount != "" {
			fmt.Printf("   Swapped: %s WHYPE → %s tokens\n", execResponse.FromAmount, execResponse.ToAmount)
		}
	} else {
		fmt.Printf("❌ EXECUTION FAILED!\n")
		fmt.Printf("   Failure reason: %s\n", execResponse.Message)
		
		if execResponse.TxHash != "" {
			fmt.Printf("   Failed transaction hash: %s\n", execResponse.TxHash)
			fmt.Printf("   Explorer URL: https://hyperevmscan.io/tx/%s\n", execResponse.TxHash)
			fmt.Printf("   📝 Check the explorer to see the exact revert reason\n")
		}

		// Provide diagnostic suggestions
		fmt.Printf("\n🔧 DIAGNOSTIC SUGGESTIONS:\n")
		msg := execResponse.Message
		if contains(msg, "allowance") {
			fmt.Printf("   • Token allowance issue - may need approval\n")
		}
		if contains(msg, "insufficient") {
			fmt.Printf("   • Insufficient balance issue\n")
		}
		if contains(msg, "route") || contains(msg, "liquidity") {
			fmt.Printf("   • Routing/liquidity issue - pair may not have enough liquidity\n")
		}
		if contains(msg, "slippage") {
			fmt.Printf("   • Slippage too high - market moved too much\n")
		}
		if contains(msg, "status: 0") {
			fmt.Printf("   • Transaction reverted on blockchain - check explorer for details\n")
		}
		if contains(msg, "gas") {
			fmt.Printf("   • Gas related issue - insufficient gas or gas price too low\n")
		}
	}

	fmt.Printf("\n✅ Debug completed. Duration: %v\n", time.Since(startTime))
}

// Helper function for string matching
func contains(s, substr string) bool {
	return len(s) > 0 && len(substr) > 0 && 
		   (len(s) >= len(substr)) &&
		   fmt.Sprintf("%s", s)[0:len(s)] != fmt.Sprintf("%s", s)[0:0] &&
		   fmt.Sprintf("%s", substr)[0:len(substr)] != fmt.Sprintf("%s", substr)[0:0]
}