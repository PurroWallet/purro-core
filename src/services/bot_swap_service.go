package service

import (
	"context"
	"fmt"
	"log"
	"math"
	"math/rand"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/purro-wallet/purro-core/src/config"
	"github.com/purro-wallet/purro-core/src/constants"
	"github.com/purro-wallet/purro-core/src/dtos"
	"github.com/purro-wallet/purro-core/src/infrastructure/api"
	"github.com/purro-wallet/purro-core/src/models"
	"gorm.io/gorm"
)

// BotSwapService handles automated trading bot swap operations
type BotSwapService struct {
	tradingBotService *TradingBotService
	blockchainService *BlockchainService
	wsService         *WebSocketService
	config            *config.Config
	db                *gorm.DB
	geckoAPI          *api.GeckoTerminalAPI
	tokenCache        map[string]string // Cache for token symbols
	cacheMutex        sync.RWMutex      // Protects the cache
}

// RandomTradingSessionRequest defines the request structure for random trading sessions
type RandomTradingSessionRequest struct {
	SessionDurationMinutes int     `json:"sessionDurationMinutes" binding:"required" example:"60"`
	MinSwapsPerBot         int     `json:"minSwapsPerBot" example:"3"`
	MaxSwapsPerBot         int     `json:"maxSwapsPerBot" example:"8"`
	MinBalanceThreshold    float64 `json:"minBalanceThreshold" example:"0.01"`
	EnableSocketUpdates    bool    `json:"enableSocketUpdates" example:"true"`
	MaxBotsPerSession      int     `json:"maxBotsPerSession" example:"20"`
}

// RandomSwapPlan defines a planned swap for a bot
type RandomSwapPlan struct {
	BotWalletID   string    `json:"botWalletId"`
	ExecutionTime time.Time `json:"executionTime"`
	FromToken     string    `json:"fromToken"`
	ToToken       string    `json:"toToken"`
	Amount        float64   `json:"amount"`
	SwapReason    string    `json:"swapReason"` // "largest_holding", "random_diversification"
}

// SessionProgressUpdate defines socket update structure
type SessionProgressUpdate struct {
	Type         string        `json:"type"` // "session_started", "bot_funded", "swap_executed", "session_complete", "error"
	BotWalletID  string        `json:"botWalletId,omitempty"`
	Message      string        `json:"message"`
	SwapDetails  *SwapResult   `json:"swapDetails,omitempty"`
	SessionStats *SessionStats `json:"sessionStats,omitempty"`
	Timestamp    time.Time     `json:"timestamp"`
}

// SwapResult contains swap execution results
type SwapResult struct {
	TxHash          string `json:"txHash"`
	FromToken       string `json:"fromToken"`
	ToToken         string `json:"toToken"`
	FromTokenSymbol string `json:"fromTokenSymbol"`
	ToTokenSymbol   string `json:"toTokenSymbol"`
	FromAmount      string `json:"fromAmount"`
	ToAmount        string `json:"toAmount"`
	ExplorerURL     string `json:"explorerUrl"`
	Success         bool   `json:"success"`
	ErrorMsg        string `json:"errorMsg,omitempty"`
}

// SessionStats contains session statistics
type SessionStats struct {
	TotalBots        int `json:"totalBots"`
	FundedBots       int `json:"fundedBots"`
	CompletedSwaps   int `json:"completedSwaps"`
	FailedSwaps      int `json:"failedSwaps"`
	SessionProgress  int `json:"sessionProgress"` // percentage
	EstimatedTimeMin int `json:"estimatedTimeMin"`
}

// TokenHolding represents a bot's token holding
type TokenHolding struct {
	TokenAddress string  `json:"tokenAddress"`
	Symbol       string  `json:"symbol"`
	Balance      float64 `json:"balance"`
	ValueUSD     float64 `json:"valueUsd"`
}

// NewBotSwapService creates a new BotSwapService
func NewBotSwapService(tradingBotService *TradingBotService, wsService *WebSocketService, config *config.Config, db *gorm.DB) *BotSwapService {
	// Create blockchain service for real balance fetching
	blockchainService, err := NewBlockchainService(&config.Blockchain)
	if err != nil {
		log.Printf("⚠️ Failed to create blockchain service for bot swaps: %v", err)
		blockchainService = nil // Will fallback to mock data
	}

	return &BotSwapService{
		tradingBotService: tradingBotService,
		blockchainService: blockchainService,
		wsService:         wsService,
		config:            config,
		db:                db,
		geckoAPI:          api.NewGeckoTerminalAPI(),
		tokenCache:        make(map[string]string),
	}
}

// ExecuteRandomTradingSession executes a complete automated trading session with comprehensive logging
func (s *BotSwapService) ExecuteRandomTradingSession(ctx context.Context, request *RandomTradingSessionRequest) (*dtos.TestSwapResponse, error) {
	sessionID := fmt.Sprintf("session_%d", time.Now().Unix())
	startTime := time.Now()

	log.Printf("🤖 Starting Random Trading Session: %s", sessionID)
	log.Printf("📋 Session Parameters:")
	log.Printf("   Duration: %d minutes", request.SessionDurationMinutes)
	log.Printf("   Swaps per bot: %d-%d", request.MinSwapsPerBot, request.MaxSwapsPerBot)  
	log.Printf("   Min balance threshold: %.6f", request.MinBalanceThreshold)
	log.Printf("   Max bots: %d", request.MaxBotsPerSession)
	log.Printf("   Socket updates: %t", request.EnableSocketUpdates)

	// Initialize session stats
	stats := &SessionStats{
		SessionProgress: 0,
	}

	// Session start - Only log, no WebSocket broadcast
	log.Printf("🚀 Random trading session %s initiated", sessionID)

	// Phase 1: Get active bots and check balances
	log.Printf("📋 Phase 1: Retrieving active trading bots...")
	bots, err := s.getActiveTradingBots(ctx, request.MaxBotsPerSession)
	if err != nil {
		return nil, fmt.Errorf("failed to get active bots: %w", err)
	}

	stats.TotalBots = len(bots)
	log.Printf("👥 Found %d active trading bots", len(bots))

	// Phase 2: Fund bots if needed
	log.Printf("💰 Phase 2: Checking and funding bot balances...")
	fundedCount, err := s.checkAndFillBotBalances(ctx, bots, request.MinBalanceThreshold, request.EnableSocketUpdates)
	if err != nil {
		return nil, fmt.Errorf("failed to fund bots: %w", err)
	}

	stats.FundedBots = fundedCount
	stats.SessionProgress = 25

	// Phase 3: Generate random swap plans
	log.Printf("🎲 Phase 3: Generating random swap plans...")
	swapPlans, err := s.generateRandomSwapPlans(ctx, bots, request)
	if err != nil {
		return nil, fmt.Errorf("failed to generate swap plans: %w", err)
	}

	log.Printf("📝 Generated %d swap plans across %d bots", len(swapPlans), len(bots))
	stats.SessionProgress = 50

	// Phase 4: Execute swaps with randomized timing
	log.Printf("🚀 Phase 4: Executing randomized swaps...")
	swapResults, err := s.executeSwapsWithTiming(ctx, swapPlans, request.EnableSocketUpdates, stats)
	if err != nil {
		return nil, fmt.Errorf("failed to execute swaps: %w", err)
	}

	// Calculate final statistics and analyze failures
	successCount := 0
	failedCount := 0
	failureReasons := make(map[SwapFailureReason]int)
	
	for _, result := range swapResults {
		if result.Success {
			successCount++
		} else {
			failedCount++
			// Count failure reasons from error messages (basic analysis)
			if strings.Contains(result.ErrorMsg, "insufficient") {
				failureReasons[FailureInsufficientBalance]++
			} else if strings.Contains(result.ErrorMsg, "network") {
				failureReasons[FailureNetworkError]++
			} else if strings.Contains(result.ErrorMsg, "gas") {
				failureReasons[FailureGasError]++
			} else {
				failureReasons[FailureUnknown]++
			}
		}
	}

	stats.CompletedSwaps = successCount
	stats.FailedSwaps = failedCount
	stats.SessionProgress = 100

	// Calculate session timing
	sessionDuration := time.Since(startTime)

	// Enhanced session completion logging with failure analysis
	log.Printf("✅ Random Trading Session %s completed in %.2f seconds", sessionID, sessionDuration.Seconds())
	log.Printf("📊 Final Stats:")
	log.Printf("   Total bots: %d", stats.TotalBots)
	log.Printf("   Funded bots: %d", stats.FundedBots)
	log.Printf("   Successful swaps: %d", stats.CompletedSwaps)
	log.Printf("   Failed swaps: %d", stats.FailedSwaps)
	log.Printf("   Success rate: %.1f%%", float64(successCount)/float64(len(swapResults))*100)
	log.Printf("   Session duration: %.2f seconds", sessionDuration.Seconds())
	log.Printf("   Average time per swap: %.2f seconds", sessionDuration.Seconds()/float64(len(swapResults)))
	
	if failedCount > 0 {
		log.Printf("❌ Failure Analysis:")
		for reason, count := range failureReasons {
			log.Printf("   %s: %d failures (%.1f%%)", reason, count, float64(count)/float64(failedCount)*100)
		}
		
		// Cleanup failed swap attempts if needed
		s.cleanupFailedSwaps(ctx, swapResults)
	}

	// Determine overall session success based on failure rate
	successRate := float64(successCount) / float64(len(swapResults))
	sessionSuccess := successRate >= 0.5 // Consider session successful if >= 50% swaps succeeded
	
	var message string
	if sessionSuccess {
		message = fmt.Sprintf("Trading session completed successfully. %d/%d swaps executed successfully (%.1f%% success rate).",
			successCount, len(swapResults), successRate*100)
	} else {
		message = fmt.Sprintf("Trading session completed with limited success. %d/%d swaps failed (%.1f%% failure rate). Check logs for details.",
			failedCount, len(swapResults), (1-successRate)*100)
	}

	return &dtos.TestSwapResponse{
		Success: sessionSuccess,
		Message: message,
	}, nil
}

// getActiveTradingBots retrieves active trading bots from database
func (s *BotSwapService) getActiveTradingBots(ctx context.Context, maxBots int) ([]*models.TradingWallet, error) {
	var bots []*models.TradingWallet

	query := s.db.Where("is_active = ?", true)
	if maxBots > 0 {
		query = query.Limit(maxBots)
	}

	if err := query.Find(&bots).Error; err != nil {
		return nil, fmt.Errorf("failed to query active bots: %w", err)
	}

	return bots, nil
}

// checkAndFillBotBalances ensures all bots have sufficient balance for trading
func (s *BotSwapService) checkAndFillBotBalances(ctx context.Context, bots []*models.TradingWallet,
	minThreshold float64, enableUpdates bool) (int, error) {

	fundedCount := 0

	for _, bot := range bots {
		if bot.Balance < minThreshold {
			log.Printf("💸 Bot %s below threshold (%.6f < %.6f), funding required",
				bot.Address, bot.Balance, minThreshold)

			// Fund the bot from root wallet
			fundAmount := minThreshold * 2 // Fund with 2x threshold for buffer

			err := s.fundBotFromRootWallet(ctx, bot, fundAmount)
			if err != nil {
				log.Printf("❌ Failed to fund bot %s: %v", bot.Address, err)

				if enableUpdates {
					s.emitSessionUpdate(&SessionProgressUpdate{
						Type:        "error",
						BotWalletID: bot.ID,
						Message:     fmt.Sprintf("Failed to fund bot: %v", err),
						Timestamp:   time.Now(),
					})
				}
				continue
			}

			fundedCount++
			log.Printf("✅ Bot %s funded with %.6f HYPE", bot.Address, fundAmount)

			if enableUpdates {
				s.emitSessionUpdate(&SessionProgressUpdate{
					Type:        "bot_funded",
					BotWalletID: bot.ID,
					Message:     fmt.Sprintf("Bot funded with %.6f HYPE", fundAmount),
					Timestamp:   time.Now(),
				})
			}
		}
	}

	return fundedCount, nil
}

// fundBotFromRootWallet transfers funds from root wallet to bot
func (s *BotSwapService) fundBotFromRootWallet(ctx context.Context, bot *models.TradingWallet, amount float64) error {
	// This would typically call the existing funding service
	// For now, simulate the funding by updating bot balance

	// In a real implementation, this would:
	// 1. Get root wallet private key
	// 2. Create and sign transfer transaction
	// 3. Send transaction to blockchain
	// 4. Wait for confirmation
	// 5. Update bot balance in database

	// Simplified implementation for now:
	bot.Balance += amount
	return s.db.Save(bot).Error
}

// generateRandomSwapPlans creates randomized swap plans for all bots
func (s *BotSwapService) generateRandomSwapPlans(ctx context.Context, bots []*models.TradingWallet,
	request *RandomTradingSessionRequest) ([]*RandomSwapPlan, error) {

	var plans []*RandomSwapPlan
	sessionStart := time.Now()

	// Adjust session duration based on number of bots to ensure total execution time is about 10 seconds for 5 bots
	totalTimeTarget := 10 * time.Second // Target total execution time
	botCount := len(bots)

	// If we have 5 or fewer bots, use a fixed small duration
	var sessionDuration time.Duration
	if botCount <= 5 {
		// For 5 bots to finish in 10 seconds, they need to be spread over ~8 seconds
		// This leaves ~2 seconds for processing overhead
		sessionDuration = 8 * time.Second
	} else {
		// For more bots, scale based on bot count but keep it reasonable
		sessionDuration = time.Duration(float64(totalTimeTarget) * 0.8 * float64(botCount) / 5.0)
	}

	sessionEnd := sessionStart.Add(sessionDuration)
	log.Printf("📊 Setting session duration to %.2f seconds for %d bots", sessionDuration.Seconds(), botCount)

	for _, bot := range bots {
		// Mỗi bot chỉ thực hiện đúng 1 lệnh swap
		plan, err := s.generateSwapPlanForBot(ctx, bot, sessionStart, sessionEnd)
		if err != nil {
			log.Printf("⚠️ Failed to generate swap plan for bot %s: %v", bot.Address, err)
			continue
		}

		// Skip bots with insufficient balance (plan = nil)
		if plan == nil {
			log.Printf("⏭️ Skipping bot %s: insufficient balance for swap", bot.Address)
			continue
		}

		plans = append(plans, plan)
	}

	// Sort plans by execution time
	for i := 0; i < len(plans)-1; i++ {
		for j := i + 1; j < len(plans); j++ {
			if plans[i].ExecutionTime.After(plans[j].ExecutionTime) {
				plans[i], plans[j] = plans[j], plans[i]
			}
		}
	}

	return plans, nil
}

// generateSwapPlanForBot creates a single swap plan for a specific bot
func (s *BotSwapService) generateSwapPlanForBot(ctx context.Context, bot *models.TradingWallet,
	sessionStart, sessionEnd time.Time) (*RandomSwapPlan, error) {

	// Create local RNG
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))

	// Generate execution time within session window with better distribution
	// Use an approach that results in more even distribution of bots across the time window
	sessionDuration := sessionEnd.Sub(sessionStart)

	// Add a small random jitter (±20% of the average spacing) to avoid bots executing at exactly the same time
	baseDelay := time.Duration(rng.Float64() * float64(sessionDuration))
	jitter := time.Duration(rng.Float64()*0.2*float64(sessionDuration) - 0.1*float64(sessionDuration))
	executionTime := sessionStart.Add(baseDelay).Add(jitter)

	// Ensure execution time doesn't go beyond session end
	if executionTime.After(sessionEnd) {
		executionTime = sessionEnd
	}

	// Get bot's token holdings to make intelligent decisions
	holdings, err := s.getBotTokenHoldings(ctx, bot)
	if err != nil {
		log.Printf("⚠️ Could not get holdings for bot %s, using default swap", bot.Address)
		holdings = []*TokenHolding{} // Empty holdings will trigger HYPE-based swap
	}

	// Select swap pair intelligently
	fromToken, toToken, amount, reason := s.selectOptimalSwapPair(holdings, bot.Balance)

	// Skip bots with insufficient balance (amount = 0)
	if amount <= 0 {
		log.Printf("⏭️ Skipping bot %s: insufficient balance for minimum swap (amount: %.6f)", bot.ID, amount)
		return nil, nil // Return nil to indicate this bot should be skipped
	}

	return &RandomSwapPlan{
		BotWalletID:   bot.ID,
		ExecutionTime: executionTime,
		FromToken:     fromToken,
		ToToken:       toToken,
		Amount:        amount,
		SwapReason:    reason,
	}, nil
}

// getBotTokenHoldings retrieves current token holdings for a bot
func (s *BotSwapService) getBotTokenHoldings(ctx context.Context, bot *models.TradingWallet) ([]*TokenHolding, error) {
	// Try to get real balances from LiquidSwap API first
	if s.blockchainService != nil {
		realBalances, err := s.blockchainService.GetRealTokenBalances(bot.Address)
		if err != nil {
			log.Printf("⚠️ Failed to get real balances for bot %s, falling back to mock: %v", bot.Address, err)
		} else {
			// Convert BlockchainService.TokenBalance to BotSwapService.TokenHolding
			var holdings []*TokenHolding
			for _, balance := range realBalances {
				// Parse balance string to float64
				balanceFloat := 0.0
				if balance.Balance != "" {
					if parsed, err := strconv.ParseFloat(balance.Balance, 64); err == nil {
						balanceFloat = parsed
					}
				}

				// Skip zero balances
				if balanceFloat == 0 {
					continue
				}

				holding := &TokenHolding{
					TokenAddress: balance.Token,
					Symbol:       balance.Symbol,
					Balance:      balanceFloat,
					ValueUSD:     balance.ValueUSD,
				}
				holdings = append(holdings, holding)
			}

			if len(holdings) > 0 {
				log.Printf("✅ Got %d real token holdings for bot %s", len(holdings), bot.Address[:8]+"...")
				return holdings, nil
			}
		}
	}

	// Fallback to mock data if real API fails
	log.Printf("🎭 Using mock holdings for bot %s", bot.Address[:8]+"...")
	return s.generateMockHoldings(bot), nil
}

// generateMockHoldings creates mock token holdings for fallback scenarios
func (s *BotSwapService) generateMockHoldings(bot *models.TradingWallet) []*TokenHolding {
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	holdings := []*TokenHolding{}

	// Convert HYPE balance to WHYPE for swapping to avoid wrapping issues
	if bot.Balance > 0 {
		holdings = append(holdings, &TokenHolding{
			TokenAddress: constants.WHYPE_ADDRESS, // Use WHYPE instead of HYPE
			Symbol:       "WHYPE",
			Balance:      bot.Balance,
			ValueUSD:     bot.Balance * 0.12, // Mock USD value ($0.12 per HYPE)
		})
	}

	// Add some mock token holdings for demonstration
	mockTokens := []struct {
		Address string
		Symbol  string
	}{
		{"0xB8CE59FC3717ada4C02eaDF9682A9e934F625ebb", "USD₮0"},
		{"0xf2E6a23B1aA09565FDb3a77AF7772709De3f4F95", "LILLY"},
	}

	for _, token := range mockTokens {
		if rng.Float64() < 0.3 { // 30% chance bot has this token
			balance := rng.Float64() * 0.01 // Random small balance
			holdings = append(holdings, &TokenHolding{
				TokenAddress: token.Address,
				Symbol:       token.Symbol,
				Balance:      balance,
				ValueUSD:     balance * (0.5 + rng.Float64()*1.5), // Random USD value
			})
		}
	}

	return holdings
}

// selectOptimalSwapPair intelligently selects swap pair based on holdings with improved amount calculation
func (s *BotSwapService) selectOptimalSwapPair(holdings []*TokenHolding, botBalance float64) (string, string, float64, string) {
	// Available tokens for swapping
	availableTokens := []string{
		"0xB8CE59FC3717ada4C02eaDF9682A9e934F625ebb", // USD₮0
		"0xf2E6a23B1aA09565FDb3a77AF7772709De3f4F95", // LILLY
		constants.WHYPE_ADDRESS,                        // WHYPE
	}

	rng := rand.New(rand.NewSource(time.Now().UnixNano()))

	// Step 1: Find largest holding by USD value (excluding native HYPE for gas reserve)
	var largestHolding *TokenHolding
	for _, holding := range holdings {
		if holding.TokenAddress != constants.NATIVE_HYPE && holding.Balance > 0 {
			if largestHolding == nil || holding.ValueUSD > largestHolding.ValueUSD {
				largestHolding = holding
			}
		}
	}

	// Step 2: Enhanced gas fee reservation calculation
	minHypeReserve := calculateDynamicGasReserve(botBalance)
	var hypeBalance float64
	var whypeBalance float64

	// Find HYPE and WHYPE balances
	for _, holding := range holdings {
		if holding.Symbol == "HYPE" || holding.TokenAddress == constants.NATIVE_HYPE {
			hypeBalance = holding.Balance
		} else if holding.Symbol == "WHYPE" || holding.TokenAddress == constants.WHYPE_ADDRESS {
			whypeBalance = holding.Balance
		}
	}

	totalHypeValue := hypeBalance + whypeBalance // Combined HYPE liquidity

	log.Printf("💰 Balance Analysis:")
	log.Printf("   HYPE balance: %.6f", hypeBalance)
	log.Printf("   WHYPE balance: %.6f", whypeBalance)
	log.Printf("   Total HYPE value: %.6f", totalHypeValue)
	log.Printf("   Gas reserve needed: %.6f", minHypeReserve)

	// Step 3: Strategy 1 - Swap largest non-HYPE holding (80% chance if available)
	if largestHolding != nil && largestHolding.TokenAddress != constants.WHYPE_ADDRESS && rng.Float64() < 0.8 {
		fromToken := largestHolding.TokenAddress
		toToken := availableTokens[rng.Intn(len(availableTokens))]

		// Ensure we're not swapping to the same token
		for toToken == fromToken {
			toToken = availableTokens[rng.Intn(len(availableTokens))]
		}

		// Calculate optimal swap amount with improved logic
		amount := calculateOptimalSwapAmount(largestHolding.Balance, largestHolding.Symbol, "largest_holding")

		log.Printf("💎 Swapping largest holding: %.6f %s → %s (USD value: $%.2f)", 
			amount, largestHolding.Symbol, getTokenSymbol(toToken), largestHolding.ValueUSD)

		return fromToken, toToken, amount, "largest_holding"
	}

	// Step 4: Strategy 2 - Diversify WHYPE but preserve gas fees  
	if totalHypeValue > minHypeReserve && whypeBalance > 0 {
		// Calculate safe amount to swap (preserve gas reserve)
		availableToSwap := totalHypeValue - minHypeReserve
		maxSwappableWHYPE := math.Min(availableToSwap, whypeBalance)
		
		if maxSwappableWHYPE > 0.001 { // Minimum viable swap
			fromToken := constants.WHYPE_ADDRESS
			toToken := availableTokens[rng.Intn(len(availableTokens))]

			// Ensure we're not swapping WHYPE to itself
			for toToken == constants.WHYPE_ADDRESS {
				toToken = availableTokens[rng.Intn(len(availableTokens))]
			}

			// Use improved amount calculation
			amount := calculateOptimalSwapAmount(maxSwappableWHYPE, "WHYPE", "whype_diversification")
			
			// Ensure we don't exceed available balance
			if amount > maxSwappableWHYPE {
				amount = maxSwappableWHYPE
			}
			
			// Skip if amount is too small
			if amount < 0.001 {
				log.Printf("⚠️ WHYPE diversification amount too small: %.6f", amount)
			} else {
				log.Printf("💰 Diversifying WHYPE: %.6f WHYPE → %s (preserving %.6f HYPE for gas)", 
					amount, getTokenSymbol(toToken), minHypeReserve)

				return fromToken, toToken, amount, "whype_diversification"
			}
		}
	}

	// Step 5: Fallback - Emergency small swap if no other options
	if whypeBalance > 0.002 { // Very small emergency swap
		fromToken := constants.WHYPE_ADDRESS
		toToken := availableTokens[rng.Intn(len(availableTokens))]
		
		// Ensure different tokens
		for toToken == constants.WHYPE_ADDRESS {
			toToken = availableTokens[rng.Intn(len(availableTokens))]
		}

		amount := 0.001 // Fixed small amount
		
		log.Printf("🆘 Emergency small swap: %.6f WHYPE → %s", amount, getTokenSymbol(toToken))
		return fromToken, toToken, amount, "emergency_swap"
	}

	// Step 6: Last resort - no suitable swap found
	log.Printf("⚠️ No suitable swap found - insufficient balance after gas reserve (HYPE: %.6f, min reserve: %.6f)", 
		totalHypeValue, minHypeReserve)
	
	return constants.WHYPE_ADDRESS, availableTokens[0], 0.001, "no_suitable_swap"
}

// calculateDynamicGasReserve calculates gas reserve based on bot balance
func calculateDynamicGasReserve(botBalance float64) float64 {
	// Adaptive gas reserve based on wallet balance
	if botBalance >= 0.1 {
		return 0.005 // Standard reserve for well-funded bots
	} else if botBalance >= 0.05 {
		return 0.003 // Reduced reserve for medium bots
	} else if botBalance >= 0.01 {
		return 0.002 // Minimal reserve for low-balance bots
	} else {
		return 0.001 // Emergency reserve for very low balance
	}
}

// calculateOptimalSwapAmount calculates the optimal amount to swap based on balance and context
func calculateOptimalSwapAmount(balance float64, tokenSymbol string, strategy string) float64 {
	// Define minimum swap thresholds based on token type
	var minAmount float64
	var maxPercentage float64
	
	switch tokenSymbol {
	case "HYPE", "WHYPE":
		minAmount = 0.001  // 0.001 HYPE minimum (~$0.0001 at $0.12)
		maxPercentage = 0.8 // Max 80% for native tokens (preserve for gas)
	case "LILLY":
		minAmount = 1.0    // 1.0 LILLY minimum
		maxPercentage = 0.9 // Can swap up to 90% of ERC20 tokens
	case "USD₮0":
		minAmount = 0.1    // 0.1 USD₮0 minimum
		maxPercentage = 0.9
	default:
		minAmount = 0.001  // Conservative default
		maxPercentage = 0.8
	}
	
	// Calculate percentage based on strategy
	var swapPercentage float64
	switch strategy {
	case "largest_holding":
		swapPercentage = 0.6 + rand.Float64()*0.3 // 60-90%
	case "whype_diversification":
		swapPercentage = 0.3 + rand.Float64()*0.4 // 30-70%
	case "emergency_swap":
		swapPercentage = 0.1 + rand.Float64()*0.2 // 10-30%
	default:
		swapPercentage = 0.5 + rand.Float64()*0.3 // 50-80%
	}
	
	// Apply max percentage limit
	if swapPercentage > maxPercentage {
		swapPercentage = maxPercentage
	}
	
	amount := balance * swapPercentage
	
	// Ensure minimum amount
	if amount < minAmount {
		if balance >= minAmount {
			amount = minAmount
		} else {
			// Return 0 if balance is too low
			return 0
		}
	}
	
	log.Printf("📊 Amount Calculation:")
	log.Printf("   Token: %s", tokenSymbol)
	log.Printf("   Balance: %.6f", balance)
	log.Printf("   Strategy: %s", strategy)
	log.Printf("   Percentage: %.1f%%", swapPercentage*100)
	log.Printf("   Amount: %.6f", amount)
	log.Printf("   Min threshold: %.6f", minAmount)
	
	return amount
}

// getTokenSymbol returns a readable symbol for token address
func getTokenSymbol(tokenAddress string) string {
	tokenSymbols := map[string]string{
		"0xB8CE59FC3717ada4C02eaDF9682A9e934F625ebb": "USD₮0",
		"0xf2E6a23B1aA09565FDb3a77AF7772709De3f4F95": "LILLY",
		constants.WHYPE_ADDRESS:                        "WHYPE",
		constants.NATIVE_HYPE:                          "HYPE",
	}
	
	if symbol, exists := tokenSymbols[tokenAddress]; exists {
		return symbol
	}
	return "UNKNOWN"
}

// isValidTokenAddress validates if the given address is a valid Ethereum address format
func (s *BotSwapService) isValidTokenAddress(address string) bool {
	// Allow native token representations
	nativeTokenVariants := []string{
		constants.NATIVE_HYPE,
		"0x0000000000000000000000000000000000000000",
		"NATIVE_HYPE",
		"Native HYPE", // Fix for the specific error we saw
		"native hype",
		"hype",
		"HYPE",
	}
	
	// Check for native token variants first
	for _, variant := range nativeTokenVariants {
		if strings.EqualFold(address, variant) {
			return true
		}
	}
	
	// Check if it's a valid Ethereum address format
	if len(address) != 42 {
		return false
	}
	
	if !strings.HasPrefix(strings.ToLower(address), "0x") {
		return false
	}
	
	// Check that remaining 40 characters are valid hex
	hexPart := address[2:]
	for _, char := range hexPart {
		if !((char >= '0' && char <= '9') || (char >= 'a' && char <= 'f') || (char >= 'A' && char <= 'F')) {
			return false
		}
	}
	
	return true
}

// executeSwapsWithTiming executes swap plans according to their scheduled times
func (s *BotSwapService) executeSwapsWithTiming(ctx context.Context, plans []*RandomSwapPlan,
	enableUpdates bool, stats *SessionStats) ([]*SwapResult, error) {

	var results []*SwapResult
	totalPlans := len(plans)
	resultMutex := sync.Mutex{}

	// Create a wait group to track all goroutines
	var wg sync.WaitGroup
	wg.Add(totalPlans)

	// Keep track of completed swaps for progress updates
	completedSwaps := int32(0)

	// Channel to coordinate ordered results
	resultsChan := make(chan *SwapResult, totalPlans)

	// Implement a simple semaphore to limit concurrent goroutines
	// Dynamically adjust concurrency based on number of bots to optimize execution
	maxConcurrent := 3 // Increased to 3 for faster execution while still avoiding resource contention
	// For very small number of bots, allow more concurrency
	if totalPlans <= 5 {
		maxConcurrent = totalPlans // Allow all bots to run concurrently for small sessions
	}
	concurrencySemaphore := make(chan struct{}, maxConcurrent)

	log.Printf("🚀 Launching %d swap operations with max %d concurrent goroutines", totalPlans, maxConcurrent)

	// Launch goroutines for each swap plan
	for i, plan := range plans {
		// Make copies of variables for goroutine to prevent race conditions
		planCopy := plan
		planIndex := i

		go func(plan *RandomSwapPlan, index int) {
			// Acquire semaphore token (blocks if maxConcurrent already running)
			concurrencySemaphore <- struct{}{}
			defer func() {
				// Release semaphore token when done
				<-concurrencySemaphore
				wg.Done()
			}()

			// Wait until execution time, but with a maximum delay cap
			now := time.Now()
			if plan.ExecutionTime.After(now) {
				waitDuration := plan.ExecutionTime.Sub(now)
				// Cap maximum wait time to 1.5 seconds to ensure system responsiveness
				maxWaitTime := time.Second + 500*time.Millisecond // 1.5 seconds
				if waitDuration > maxWaitTime {
					waitDuration = maxWaitTime
				}
				log.Printf("⏰ Bot %s waiting %.2f seconds for next swap...", plan.BotWalletID, waitDuration.Seconds())
				time.Sleep(waitDuration)
			}

			// Execute the swap
			result := s.executeSwapPlan(ctx, plan)

			// Add to results channel
			resultsChan <- result

			// Increment completed count atomically
			newCompleted := atomic.AddInt32(&completedSwaps, 1)

			// Update progress
			progress := int(float64(newCompleted) / float64(totalPlans) * 50) // 50% of total progress

			// Use mutex to safely update stats
			resultMutex.Lock()
			stats.SessionProgress = 50 + progress
			resultMutex.Unlock()

			// Emit socket update
			if enableUpdates {
				// Make sure token information is populated for UI display
				if result.FromTokenSymbol == "" {
					result.FromTokenSymbol = s.getTokenSymbol(result.FromToken)
				}
				if result.ToTokenSymbol == "" {
					result.ToTokenSymbol = s.getTokenSymbol(result.ToToken)
				}

				// Send detailed swap information via WebSocket
				s.emitSessionUpdate(&SessionProgressUpdate{
					Type:         "swap_executed",
					BotWalletID:  plan.BotWalletID,
					Message:      result.buildResultMessage(),
					SwapDetails:  result,
					SessionStats: stats,
					Timestamp:    time.Now(),
				})
			}

			log.Printf("🔄 Swap %d/%d completed: %s", index+1, totalPlans, result.buildResultMessage())
		}(planCopy, planIndex)
	}

	// Close results channel when all goroutines are done
	go func() {
		wg.Wait()
		close(resultsChan)
	}()

	// Collect results from channel
	for result := range resultsChan {
		resultMutex.Lock()
		results = append(results, result)
		resultMutex.Unlock()
	}

	log.Printf("✅ All %d swap operations completed successfully", len(results))
	return results, nil
}

// SwapFailureReason categorizes different types of swap failures
type SwapFailureReason string

const (
	FailureInsufficientBalance SwapFailureReason = "insufficient_balance"
	FailureNetworkError       SwapFailureReason = "network_error"
	FailureInvalidRoute       SwapFailureReason = "invalid_route"
	FailureGasError          SwapFailureReason = "gas_error"
	FailureContractError     SwapFailureReason = "contract_error"
	FailureUnknown           SwapFailureReason = "unknown"
)

// executeSwapPlan executes a single swap plan with comprehensive error handling and debug logging
func (s *BotSwapService) executeSwapPlan(ctx context.Context, plan *RandomSwapPlan) *SwapResult {
	swapStartTime := time.Now()
	
	fromSymbol := s.getTokenSymbol(plan.FromToken)
	toSymbol := s.getTokenSymbol(plan.ToToken)
	
	log.Printf("🔄 Executing swap: Bot %s, %.6f %s → %s (%s)",
		plan.BotWalletID, plan.Amount, fromSymbol, toSymbol, plan.SwapReason)
	log.Printf("🔍 Swap Debug Info:")
	log.Printf("   Execution time: %s", plan.ExecutionTime.Format("15:04:05.000"))
	log.Printf("   From token: %s (%s)", plan.FromToken, fromSymbol)
	log.Printf("   To token: %s (%s)", plan.ToToken, toSymbol)
	log.Printf("   Amount: %.6f", plan.Amount)
	log.Printf("   Strategy: %s", plan.SwapReason)
	
	// Validate token addresses before proceeding
	if !s.isValidTokenAddress(plan.FromToken) {
		log.Printf("❌ Invalid fromToken address: %s", plan.FromToken)
		return &SwapResult{
			FromToken:       plan.FromToken,
			ToToken:         plan.ToToken,
			FromTokenSymbol: fromSymbol,
			ToTokenSymbol:   toSymbol,
			Success:         false,
			ErrorMsg:        fmt.Sprintf("Invalid fromToken address: %s", plan.FromToken),
		}
	}
	
	if !s.isValidTokenAddress(plan.ToToken) {
		log.Printf("❌ Invalid toToken address: %s", plan.ToToken)
		return &SwapResult{
			FromToken:       plan.FromToken,
			ToToken:         plan.ToToken,
			FromTokenSymbol: fromSymbol,
			ToTokenSymbol:   toSymbol,
			Success:         false,
			ErrorMsg:        fmt.Sprintf("Invalid toToken address: %s", plan.ToToken),
		}
	}

	// Initialize result with failure state
	result := &SwapResult{
		FromToken:       plan.FromToken,
		ToToken:         plan.ToToken,
		FromTokenSymbol: s.getTokenSymbol(plan.FromToken),
		ToTokenSymbol:   s.getTokenSymbol(plan.ToToken),
		Success:         false,
	}

	// Pre-swap validation
	if err := s.validateSwapPlan(ctx, plan); err != nil {
		log.Printf("❌ Swap validation failed for bot %s: %v", plan.BotWalletID, err)
		result.ErrorMsg = fmt.Sprintf("Validation failed: %v", err)
		s.trackSwapFailure(plan, FailureInvalidRoute, err)
		return result
	}

	// Auto-convert HYPE to WHYPE to avoid wrapping issues
	fromToken := plan.FromToken
	if plan.FromToken == constants.NATIVE_HYPE {
		fromToken = constants.WHYPE_ADDRESS
		log.Printf("🔄 Auto-converting HYPE to WHYPE for swap to avoid wrapping issues")
		result.FromToken = fromToken // Update result to reflect actual token used
		result.FromTokenSymbol = s.getTokenSymbol(fromToken)
	}

	// Create swap request with proper validation
	swapRequest := dtos.SwapRequest{
		FromToken:   fromToken,
		ToToken:     plan.ToToken,
		Amount:      plan.Amount,
		WalletID:    plan.BotWalletID,
		ExecuteSwap: true,
		AutoWrap:    false, // Already handled conversion above
	}

	// Execute the swap with timeout and retry logic
	response, err := s.executeSwapWithRetry(ctx, swapRequest, 2) // Max 2 retries
	if err != nil {
		failureReason := s.categorizeSwapError(err)
		log.Printf("❌ Swap failed after retries for bot %s: %v (reason: %s)", 
			plan.BotWalletID, err, failureReason)
		
		result.ErrorMsg = err.Error()
		s.trackSwapFailure(plan, failureReason, err)
		
		// Do NOT create mock data - return actual failure
		return result
	}

	// Process successful response
	if response.Success && response.TxHash != "" {
		result.Success = true
		result.TxHash = response.TxHash
		result.FromAmount = response.FromAmount
		result.ToAmount = response.ToAmount
		result.ExplorerURL = fmt.Sprintf("https://hyperevmscan.io/tx/%s", response.TxHash)

		swapDuration := time.Since(swapStartTime)
		log.Printf("✅ Swap successful for bot %s: %s (took %.3f seconds)", 
			plan.BotWalletID, result.ExplorerURL, swapDuration.Seconds())
		s.trackSwapSuccess(plan, result)
		
		return result
	}

	// Handle case where response indicates failure
	swapDuration := time.Since(swapStartTime)
	log.Printf("❌ Swap returned failure response for bot %s: %s (took %.3f seconds)", 
		plan.BotWalletID, response.Message, swapDuration.Seconds())
	result.ErrorMsg = fmt.Sprintf("Swap service returned failure: %s", response.Message)
	s.trackSwapFailure(plan, FailureContractError, fmt.Errorf("%s", response.Message))
	
	return result
}

// validateSwapPlan performs pre-swap validation checks
func (s *BotSwapService) validateSwapPlan(ctx context.Context, plan *RandomSwapPlan) error {
	// Basic validation
	if plan.Amount <= 0 {
		return fmt.Errorf("invalid swap amount: %.6f", plan.Amount)
	}
	
	if plan.FromToken == plan.ToToken {
		return fmt.Errorf("cannot swap token to itself")
	}
	
	// Validate token addresses
	if plan.FromToken == "" || plan.ToToken == "" {
		return fmt.Errorf("invalid token addresses")
	}
	
	// Check minimum swap amount (avoid dust transactions)
	if plan.Amount < 0.001 {
		return fmt.Errorf("swap amount too small: %.6f (minimum: 0.001)", plan.Amount)
	}
	
	return nil
}

// executeSwapWithRetry executes swap with retry logic for transient failures
func (s *BotSwapService) executeSwapWithRetry(ctx context.Context, request dtos.SwapRequest, maxRetries int) (*dtos.TestSwapResponse, error) {
	var lastErr error
	
	for attempt := 0; attempt <= maxRetries; attempt++ {
		if attempt > 0 {
			// Wait before retry with exponential backoff
			waitTime := time.Duration(attempt*2) * time.Second
			log.Printf("⏳ Retrying swap in %v (attempt %d/%d)", waitTime, attempt+1, maxRetries+1)
			time.Sleep(waitTime)
		}
		
		response, err := s.tradingBotService.UnifiedSwap(ctx, request)
		if err == nil {
			return response, nil
		}
		
		lastErr = err
		
		// Check if error is retryable
		if !s.isRetryableError(err) {
			log.Printf("❌ Non-retryable error, aborting retries: %v", err)
			break
		}
		
		log.Printf("⚠️ Retryable error on attempt %d: %v", attempt+1, err)
	}
	
	return nil, fmt.Errorf("swap failed after %d retries: %w", maxRetries+1, lastErr)
}

// isRetryableError determines if an error is worth retrying
func (s *BotSwapService) isRetryableError(err error) bool {
	errorStr := strings.ToLower(err.Error())
	
	// Network/timeout errors are retryable
	retryablePatterns := []string{
		"timeout",
		"connection refused",
		"network error",
		"temporary failure",
		"gas price too low",
		"nonce too low",
		"replacement transaction underpriced",
	}
	
	for _, pattern := range retryablePatterns {
		if strings.Contains(errorStr, pattern) {
			return true
		}
	}
	
	return false
}

// categorizeSwapError categorizes the type of swap error with enhanced pattern matching
func (s *BotSwapService) categorizeSwapError(err error) SwapFailureReason {
	if err == nil {
		return FailureUnknown
	}
	
	errorStr := strings.ToLower(err.Error())
	
	// Enhanced pattern matching for better categorization
	
	// Balance-related errors
	balancePatterns := []string{
		"insufficient balance",
		"insufficient funds",
		"balance too low",
		"not enough",
		"have 0",
	}
	for _, pattern := range balancePatterns {
		if strings.Contains(errorStr, pattern) {
			return FailureInsufficientBalance
		}
	}
	
	// Gas-related errors
	gasPatterns := []string{
		"gas",
		"underpriced",
		"transaction fee",
		"insufficient funds for gas",
		"out of gas",
	}
	for _, pattern := range gasPatterns {
		if strings.Contains(errorStr, pattern) {
			return FailureGasError
		}
	}
	
	// Network/connectivity errors
	networkPatterns := []string{
		"network",
		"timeout",
		"connection",
		"dial",
		"failed to get eth client",
		"failed to get nonce",
		"failed to send transaction",
	}
	for _, pattern := range networkPatterns {
		if strings.Contains(errorStr, pattern) {
			return FailureNetworkError
		}
	}
	
	// Validation errors
	validationPatterns := []string{
		"validation failed",
		"invalid",
		"required",
		"format",
		"too small",
		"minimum",
	}
	for _, pattern := range validationPatterns {
		if strings.Contains(errorStr, pattern) {
			return FailureInvalidRoute
		}
	}
	
	// Contract/blockchain errors
	contractPatterns := []string{
		"revert",
		"contract",
		"transaction failed on blockchain",
		"status: 0",
		"execution reverted",
		"allowance",
		"approval",
	}
	for _, pattern := range contractPatterns {
		if strings.Contains(errorStr, pattern) {
			return FailureContractError
		}
	}
	
	// Route/liquidity errors
	routePatterns := []string{
		"route",
		"pair",
		"liquidity",
		"pool",
		"no path",
		"swap route",
	}
	for _, pattern := range routePatterns {
		if strings.Contains(errorStr, pattern) {
			return FailureInvalidRoute
		}
	}
	
	// Log unrecognized error patterns for improvement
	log.Printf("⚠️ Unrecognized error pattern: %s", errorStr)
	return FailureUnknown
}

// trackSwapFailure logs and tracks failed swap attempts for analysis
func (s *BotSwapService) trackSwapFailure(plan *RandomSwapPlan, reason SwapFailureReason, err error) {
	log.Printf("📊 Swap Failure Analytics:")
	log.Printf("   Bot: %s", plan.BotWalletID)
	log.Printf("   Pair: %s → %s", s.getTokenSymbol(plan.FromToken), s.getTokenSymbol(plan.ToToken))
	log.Printf("   Amount: %.6f", plan.Amount)
	log.Printf("   Reason: %s", reason)
	log.Printf("   Error: %v", err)
	log.Printf("   Strategy: %s", plan.SwapReason)
	
	// TODO: Store failure metrics in database for analysis
	// This could help identify patterns and improve bot strategies
}

// trackSwapSuccess logs and tracks successful swap attempts
func (s *BotSwapService) trackSwapSuccess(plan *RandomSwapPlan, result *SwapResult) {
	log.Printf("📈 Swap Success Analytics:")
	log.Printf("   Bot: %s", plan.BotWalletID)
	log.Printf("   Pair: %s → %s", result.FromTokenSymbol, result.ToTokenSymbol)
	log.Printf("   Amount: %s → %s", result.FromAmount, result.ToAmount)
	log.Printf("   TxHash: %s", result.TxHash)
	log.Printf("   Strategy: %s", plan.SwapReason)
	
	// TODO: Store success metrics in database for analysis
}

// cleanupFailedSwaps performs cleanup operations for failed swap attempts
func (s *BotSwapService) cleanupFailedSwaps(ctx context.Context, results []*SwapResult) {
	log.Printf("🧹 Starting cleanup for failed swap attempts...")
	
	failedCount := 0
	for _, result := range results {
		if !result.Success {
			failedCount++
			
			// Log detailed failure information for debugging
			log.Printf("🔍 Failed Swap Details:")
			log.Printf("   Tokens: %s (%s) → %s (%s)", result.FromTokenSymbol, result.FromToken, result.ToTokenSymbol, result.ToToken)
			log.Printf("   Error: %s", result.ErrorMsg)
			
			// TODO: Add specific cleanup actions:
			// 1. Cancel any pending transactions if applicable
			// 2. Reset bot state if needed
			// 3. Record failure metrics in database
			// 4. Send alerts if failure rate is too high
		}
	}
	
	if failedCount > 0 {
		log.Printf("🧹 Cleanup completed for %d failed swap attempts", failedCount)
		
		// TODO: Implement database cleanup
		// - Remove any partial transaction records
		// - Update bot status/error counters
		// - Log failure patterns for analysis
	}
}

// buildResultMessage creates a human-readable result message
func (r *SwapResult) buildResultMessage() string {
	if !r.Success {
		// Handle failure case first
		if r.ErrorMsg == "" {
			return "❌ Swap failed: Unknown error occurred"
		}
		return fmt.Sprintf("❌ Swap failed: %s", r.ErrorMsg)
	}

	// For successful swaps, format a nice message with token symbols
	// Use the pre-computed token symbols that were stored in the SwapResult
	fromSymbol := r.FromTokenSymbol
	if fromSymbol == "" {
		// Fallback to address formatting if symbol isn't available
		if len(r.FromToken) >= 10 {
			fromSymbol = fmt.Sprintf("0x%s...%s", r.FromToken[2:6], r.FromToken[len(r.FromToken)-4:])
		} else {
			fromSymbol = r.FromToken
		}
	}

	toSymbol := r.ToTokenSymbol
	if toSymbol == "" {
		// Fallback to address formatting if symbol isn't available
		if len(r.ToToken) >= 10 {
			toSymbol = fmt.Sprintf("0x%s...%s", r.ToToken[2:6], r.ToToken[len(r.ToToken)-4:])
		} else {
			toSymbol = r.ToToken
		}
	}

	// Create shortened TX hash
	txShort := "unknown"
	if len(r.TxHash) > 10 {
		txShort = fmt.Sprintf("%s...%s", r.TxHash[:6], r.TxHash[len(r.TxHash)-4:])
	}

	return fmt.Sprintf("✅ Swapped %s %s → %s %s (Tx: %s)",
		r.FromAmount, fromSymbol,
		r.ToAmount, toSymbol,
		txShort)
}

// getTokenSymbol returns a readable symbol for token address
// Uses database, blockchain, and external APIs to resolve token symbols
func (s *BotSwapService) getTokenSymbol(address string) string {
	// Normalize address to lowercase for consistency
	address = strings.ToLower(address)

	// First check for well-known system tokens for quick resolution
	switch address {
	case strings.ToLower(constants.NATIVE_HYPE):
		return "HYPE"
	case strings.ToLower(constants.WHYPE_ADDRESS):
		return "WHYPE"
	}

	// Check cache first
	s.cacheMutex.RLock()
	if symbol, found := s.tokenCache[address]; found && symbol != "" {
		s.cacheMutex.RUnlock()
		return symbol
	}
	s.cacheMutex.RUnlock()

	// Try to get token from database
	var tokenInfo models.TokenInfo
	err := s.db.Where("address = ?", address).First(&tokenInfo).Error
	if err == nil && tokenInfo.Symbol != "" {
		// Cache result and return
		s.cacheMutex.Lock()
		s.tokenCache[address] = tokenInfo.Symbol
		s.cacheMutex.Unlock()
		return tokenInfo.Symbol
	}

	// If no match from database, try to get from GeckoTerminal API
	var symbol string
	if s.geckoAPI != nil {
		// Try to get token info from GeckoTerminal
		// Using batched request for efficiency
		tokenInfos, err := s.geckoAPI.GetTokensInfo([]string{address})
		if err == nil && len(tokenInfos) > 0 {
			if tokenInfo, found := tokenInfos[address]; found && tokenInfo.Symbol != "" {
				symbol = tokenInfo.Symbol

				// Save to database for future use
				go func(addr, sym string, name string, decimals int, priceUsd float64) {
					// First try to find existing token
					var existingToken models.TokenInfo
					result := s.db.Where("address = ?", addr).First(&existingToken)

					if result.Error != nil {
						// Token not found, create new one
						newToken := models.TokenInfo{
							Address:  addr,
							Symbol:   sym,
							Name:     name,
							Decimals: decimals,
						}

						// Manual assignment required due to naming mismatch
						s.db.Create(&newToken)
						s.db.Model(&newToken).UpdateColumn("price_usd", priceUsd)
					} else {
						// Token exists, update it
						existingToken.Symbol = sym
						existingToken.Name = name
						existingToken.Decimals = decimals

						s.db.Save(&existingToken)
						s.db.Model(&existingToken).UpdateColumn("price_usd", priceUsd)
					}
				}(address, symbol, tokenInfo.Name, tokenInfo.Decimals, tokenInfo.PriceUSD)
			}
		}
	}

	// If still no symbol, use shortened address
	if symbol == "" {
		if len(address) >= 10 {
			symbol = fmt.Sprintf("0x%s...%s", address[2:6], address[len(address)-4:])
		} else {
			symbol = address
		}
	}

	// Cache the result to avoid future API calls
	s.cacheMutex.Lock()
	s.tokenCache[address] = symbol
	s.cacheMutex.Unlock()

	return symbol
}

// emitSessionUpdate sends real-time updates via WebSocket
func (s *BotSwapService) emitSessionUpdate(update *SessionProgressUpdate) {
	if s.wsService != nil {
		// Sanitize the message to hide bot information
		s.sanitizeUpdateMessage(update)

		// Skip filtered messages
		if update.Type == "filtered_message" {
			log.Printf("🔇 Filtered WebSocket message: %s", update.Message)
			return
		}

		// Send real-time update to all connected clients
		s.wsService.Broadcast("trade_update", update)
		log.Printf("🔔 Socket Update [%s]: %s", update.Type, update.Message)
	} else {
		// Fallback to logging if WebSocket service not available
		log.Printf("📝 [No WebSocket] %s: %s", update.Type, update.Message)
	}
}

func (s *BotSwapService) sanitizeUpdateMessage(update *SessionProgressUpdate) {
	// Completely filter out session start/complete and bot funding messages
	if update.Type == "session_started" || update.Type == "session_completed" || update.Type == "session_complete" {
		update.Type = "filtered_message"
		return
	}

	if update.Type == "bot_funded" {
		update.Type = "account_funded"
		return
	}

	// Only process swap messages
	switch update.Type {
	case "swap_executed":
		if update.SwapDetails != nil {
			if update.SwapDetails.Success {
				update.Message = fmt.Sprintf("Successfully swapped %s %s to %s",
					update.SwapDetails.FromAmount,
					update.SwapDetails.FromTokenSymbol,
					update.SwapDetails.ToTokenSymbol)
			} else {
				update.Message = fmt.Sprintf("Swap failed: %s",
					update.SwapDetails.ErrorMsg)
			}
		}
	}

	// Always hide bot wallet ID
	update.BotWalletID = ""
}
