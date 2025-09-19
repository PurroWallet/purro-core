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
	configService     *ConfigService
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
	// Create blockchain service for real balance fetching - fail early if can't connect
	blockchainService, err := NewBlockchainService(&config.Blockchain)
	if err != nil {
		log.Fatalf("❌ Failed to create blockchain service for bot swaps: %v", err)
	}

	// Create config service
	configService := NewConfigService(db)

	return &BotSwapService{
		tradingBotService: tradingBotService,
		blockchainService: blockchainService,
		wsService:         wsService,
		config:            config,
		configService:     configService,
		db:                db,
		geckoAPI:          api.NewGeckoTerminalAPI(),
		tokenCache:        make(map[string]string),
	}
}

// ExecuteRandomTradingSession executes a complete automated trading session with comprehensive logging
func (s *BotSwapService) ExecuteRandomTradingSession(ctx context.Context, request *RandomTradingSessionRequest) (*dtos.TestSwapResponse, error) {
	sessionID := fmt.Sprintf("session_%d", time.Now().Unix())
	startTime := time.Now()

	// Initialize session stats
	stats := &SessionStats{
		SessionProgress: 0,
	}

	// Phase 1: Get active bots and check balances
	bots, err := s.getActiveTradingBots(ctx, request.MaxBotsPerSession)
	if err != nil {
		return nil, fmt.Errorf("failed to get active bots: %w", err)
	}

	stats.TotalBots = len(bots)

	// Phase 2: Fund bots if needed
	fundedCount, err := s.checkAndFillBotBalances(ctx, bots, request.MinBalanceThreshold, request.EnableSocketUpdates)
	if err != nil {
		return nil, fmt.Errorf("failed to fund bots: %w", err)
	}

	stats.FundedBots = fundedCount
	stats.SessionProgress = 25

	// Phase 3: Generate random swap plans
	swapPlans, err := s.generateRandomSwapPlans(ctx, bots, request)
	if err != nil {
		return nil, fmt.Errorf("failed to generate swap plans: %w", err)
	}

	stats.SessionProgress = 50

	// Phase 4: Execute swaps with randomized timing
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

// checkAndFillBotBalances ensures all bots have sufficient balance for trading using real blockchain balance
func (s *BotSwapService) checkAndFillBotBalances(ctx context.Context, bots []*models.TradingWallet,
	minThreshold float64, enableUpdates bool) (int, error) {

	// First, check if root wallet has sufficient balance for potential funding
	rootBalance, err := s.tradingBotService.GetRootWalletBalance(ctx)
	if err != nil {
		log.Printf("⚠️ Failed to get root wallet balance for funding validation: %v", err)
		return 0, fmt.Errorf("failed to validate root wallet balance: %w", err)
	}

	// Calculate total potential funding needed (worst case: all bots need funding)
	fundingMultiplier := s.configService.GetFundingMultiplier()
	gasReserve := s.configService.GetGasReserve()
	totalPotentialFunding := float64(len(bots)) * (minThreshold*fundingMultiplier + gasReserve)

	minRootBalance := s.configService.GetRootWalletMinBalance()
	canFund := rootBalance >= minRootBalance
	if !canFund {
		log.Printf("⚠️ Root wallet balance too low (%.6f HYPE, min: %.6f) - SKIPPING funding, will check existing bot balances", rootBalance, minRootBalance)
	}

	if rootBalance < totalPotentialFunding {
		log.Printf("⚠️ Root wallet balance (%.6f HYPE) may be insufficient for all bots (need ~%.6f HYPE)", rootBalance, totalPotentialFunding)
	}

	fundedCount := 0
	botsWithSufficientBalance := 0

	for _, bot := range bots {
		// Get real HYPE balance from blockchain instead of database
		realHypeBalance, err := s.getRealHypeBalanceForBot(ctx, bot.Address)
		if err != nil {
			log.Printf("❌ Failed to get real balance for bot %s: %v", bot.Address, err)
			continue
		}

		// Count bots with sufficient balance
		if realHypeBalance >= minThreshold {
			botsWithSufficientBalance++
		}

		if realHypeBalance < minThreshold {
			// Check if we can fund this bot
			if !canFund {
				log.Printf("⏭️ Skipping funding for bot %s - root wallet balance too low (%.6f HYPE)",
					bot.Address[:8]+"...", rootBalance)
				continue
			}

			// Fund the bot from root wallet
			fundingMultiplier := s.configService.GetFundingMultiplier()
			fundAmount := minThreshold * fundingMultiplier

			err := s.fundBotFromRootWallet(ctx, bot, fundAmount)
			if err != nil {
				// Enhanced error categorization and logging
				// var userMessage string

				// if strings.Contains(err.Error(), "insufficient root wallet balance") {
				// 	userMessage = "Root wallet has insufficient balance for funding"
				// 	log.Printf("🏦 ❌ Root wallet funding failed for bot %s: %v", bot.Address[:8]+"...", err)
				// } else if strings.Contains(err.Error(), "blockchain transfer failed") {
				// 	userMessage = "Blockchain transfer transaction failed"
				// 	log.Printf("⛓️ ❌ Blockchain transfer failed for bot %s: %v", bot.Address[:8]+"...", err)
				// } else if strings.Contains(err.Error(), "failed to get current real balance") {
				// 	userMessage = "Failed to verify bot balance"
				// 	log.Printf("💰 ❌ Balance verification failed for bot %s: %v", bot.Address[:8]+"...", err)
				// } else {
				// 	userMessage = fmt.Sprintf("Funding failed: %v", err)
				// 	log.Printf("❌ General funding error for bot %s: %v", bot.Address[:8]+"...", err)
				// }

				if enableUpdates {
					// TODO: Temporarily commented out socket emission
					// s.emitSessionUpdate(&SessionProgressUpdate{
					// 	Type:        "swap_executed",
					// 	BotWalletID: bot.ID,
					// 	Message:     fmt.Sprintf("Swap failed: %s", userMessage),
					// 	SwapDetails: &SwapResult{
					// 		Success:  false,
					// 		ErrorMsg: userMessage,
					// 	},
					// 	Timestamp: time.Now(),
					// })
				}

				// Continue with other bots even if one fails
				continue
			}

			fundedCount++
			log.Printf("✅ Successfully funded bot %s with %.6f HYPE", bot.Address[:8]+"...", fundAmount)

			if enableUpdates {
				// TODO: Temporarily commented out socket emission
				// s.emitSessionUpdate(&SessionProgressUpdate{
				// 	Type:        "swap_executed",
				// 	BotWalletID: bot.ID,
				// 	Message:     fmt.Sprintf("Successfully funded with %.6f HYPE", fundAmount),
				// 	SwapDetails: &SwapResult{
				// 		Success:         true,
				// 		FromToken:       constants.NATIVE_HYPE,
				// 		ToToken:         constants.NATIVE_HYPE,
				// 		FromTokenSymbol: "HYPE",
				// 		ToTokenSymbol:   "HYPE",
				// 		FromAmount:      fmt.Sprintf("%.6f", fundAmount),
				// 		ToAmount:        fmt.Sprintf("%.6f", fundAmount),
				// 	},
				// 	Timestamp: time.Now(),
				// })
			}
		}
	}

	// Check if we have any bots that can proceed with swaps
	if botsWithSufficientBalance == 0 && !canFund {
		log.Printf("❌ No bots have sufficient balance and root wallet too low for funding")
		return 0, fmt.Errorf("no bots have sufficient balance (%.6f HYPE threshold) and root wallet balance too low (%.6f HYPE) for funding",
			minThreshold, rootBalance)
	}

	return fundedCount, nil
}

// getRealHypeBalanceForBot gets real HYPE balance from blockchain for a bot
func (s *BotSwapService) getRealHypeBalanceForBot(ctx context.Context, walletAddress string) (float64, error) {
	// Use the blockchain service to get real token balances
	realBalances, err := s.blockchainService.GetRealTokenBalances(walletAddress)
	if err != nil {
		return 0, fmt.Errorf("failed to get real token balances: %w", err)
	}

	for _, balance := range realBalances {
		if balance.Symbol == "HYPE" || balance.Token == constants.NATIVE_HYPE {
			if parsed, err := strconv.ParseFloat(balance.Balance, 64); err == nil {
				return parsed, nil
			}
		}
	}

	return 0, nil // Return 0 if no HYPE balance found
}

// fundBotFromRootWallet transfers funds from root wallet to bot using real blockchain transfer
func (s *BotSwapService) fundBotFromRootWallet(ctx context.Context, bot *models.TradingWallet, amount float64) error {

	// Get current real balance first
	_, err := s.getRealHypeBalanceForBot(ctx, bot.Address)
	if err != nil {
		return fmt.Errorf("failed to get current real balance: %w", err)
	}

	// Check if root wallet has enough balance to fund
	rootBalance, err := s.tradingBotService.GetRootWalletBalance(ctx)
	if err != nil {
		return fmt.Errorf("failed to get root wallet balance: %w", err)
	}

	gasReserve := s.configService.GetGasReserve()
	totalNeeded := amount + gasReserve
	if rootBalance < totalNeeded {
		return fmt.Errorf("insufficient root wallet balance: have %.6f HYPE, need %.6f HYPE (%.6f fund + %.6f gas)",
			rootBalance, totalNeeded, amount, gasReserve)
	}

	log.Printf("💸 Executing real blockchain transfer: %.6f HYPE from Root (%.6f) → Bot %s", amount, rootBalance, bot.Address[:8]+"...")

	// Execute real blockchain transfer using sendEthFromRoot
	txHash, err := s.tradingBotService.sendEthFromRoot(ctx, bot.Address, amount)
	if err != nil {
		log.Printf("❌ Failed to fund bot %s: %v", bot.Address[:8]+"...", err)
		return fmt.Errorf("blockchain transfer failed: %w", err)
	}

	log.Printf("📤 Funding transaction submitted: %s", txHash)

	log.Printf("✅ Bot %s funded successfully! TX: %s, Amount: %.6f HYPE", bot.Address[:8]+"...", txHash, amount)

	return nil
}

// generateRandomSwapPlans creates randomized swap plans for all bots
func (s *BotSwapService) generateRandomSwapPlans(ctx context.Context, bots []*models.TradingWallet,
	request *RandomTradingSessionRequest) ([]*RandomSwapPlan, error) {

	var plans []*RandomSwapPlan
	sessionStart := time.Now()

	// Get session timing from config
	config := s.configService.GetConfig()

	// Adjust session duration based on number of bots using configurable target time
	totalTimeTarget := time.Duration(config.SessionTargetSeconds) * time.Second
	botCount := len(bots)

	// If we have configured max bots or fewer, use a fixed small duration
	var sessionDuration time.Duration
	if botCount <= config.MaxBotsPerSession {
		// For max bots to finish in target time, they need to be spread over ~80% of target
		// This leaves ~20% for processing overhead
		sessionDuration = time.Duration(float64(totalTimeTarget) * 0.8)
	} else {
		// For more bots, scale based on bot count but keep it reasonable
		sessionDuration = time.Duration(float64(totalTimeTarget) * 0.8 * float64(botCount) / float64(config.MaxBotsPerSession))
	}

	sessionEnd := sessionStart.Add(sessionDuration)

	for _, bot := range bots {
		// Mỗi bot chỉ thực hiện đúng 1 lệnh swap
		plan, err := s.generateSwapPlanForBot(ctx, bot, sessionStart, sessionEnd)
		if err != nil {
			log.Printf("⚠️ Failed to generate swap plan for bot %s: %v", bot.Address, err)
			continue
		}

		// Skip bots with insufficient balance (plan = nil)
		if plan == nil {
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
		log.Printf("⚠️ Failed to get token holdings for bot %s: %v", bot.Address, err)
		return nil, nil // Skip bots without available token data
	}

	// Ensure we have holdings to swap
	if len(holdings) == 0 {
		log.Printf("⚠️ No valid token holdings for bot %s", bot.Address)
		return nil, nil
	}

	// Get real balance for swap calculations
	realBalance, err := s.getRealHypeBalanceForBot(context.Background(), bot.Address)
	if err != nil {
		realBalance = 0
	}

	// Select swap pair intelligently
	fromToken, toToken, amount, reason := s.selectOptimalSwapPair(holdings, realBalance)

	// Skip bots with insufficient balance (amount = 0)
	if amount <= 0 {
		return nil, nil // Return nil to indicate this bot should be skipped
	}

	// Final safety check to prevent self-swaps
	if strings.EqualFold(fromToken, toToken) {
		log.Printf("⚠️ Self-swap detected in final validation: %s → %s. Skipping this bot.",
			s.getTokenSymbol(fromToken), s.getTokenSymbol(toToken))
		return nil, nil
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
	// Get real balances from blockchain service - no fallback
	realBalances, err := s.blockchainService.GetRealTokenBalances(bot.Address)
	if err != nil {
		return nil, fmt.Errorf("failed to get real token balances: %w", err)
	}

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

	if len(holdings) == 0 {
		return nil, fmt.Errorf("no token balances found for bot %s", bot.Address)
	}

	return holdings, nil
}

// selectOptimalSwapPair intelligently selects swap pair based on holdings with improved amount calculation
func (s *BotSwapService) selectOptimalSwapPair(holdings []*TokenHolding, botBalance float64) (string, string, float64, string) {
	// Initial validation - ensure we have holdings to swap
	if len(holdings) == 0 {
		log.Println("⚠️ No token holdings found for bot")
		return "", "", 0, "no_holdings"
	}

	// All possible target tokens for swapping (excluding WHYPE as it's now intermediary only)
	allTokens := []string{
		"0xB8CE59FC3717ada4C02eaDF9682A9e934F625ebb", // USD₮0
		"0xf2E6a23B1aA09565FDb3a77AF7772709De3f4F95", // LILLY
		constants.NATIVE_HYPE,                        // HYPE (as target)
	}

	rng := rand.New(rand.NewSource(time.Now().UnixNano()))

	// Helper function to get available target tokens (excluding fromToken)
	getAvailableTargets := func(fromToken string) []string {
		var targets []string

		// Normalize fromToken for consistent comparison
		normalizedFromToken := strings.ToLower(fromToken)

		for _, token := range allTokens {
			normalizedToken := strings.ToLower(token)

			// Skip the same token (case insensitive comparison)
			if normalizedToken != normalizedFromToken {
				targets = append(targets, token)
			}
		}

		// Extra safety check - log if we have no targets
		if len(targets) == 0 {
			log.Printf("⚠️ No available swap targets for token: %s", fromToken)
		}

		return targets
	}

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
	minHypeReserve := s.calculateDynamicGasReserve(botBalance)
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

	log.Printf("   HYPE balance: %.6f", hypeBalance)
	log.Printf("   WHYPE balance: %.6f", whypeBalance)
	log.Printf("   Total HYPE value: %.6f", totalHypeValue)
	log.Printf("   Gas reserve needed: %.6f", minHypeReserve)

	// Step 3: Strategy 1 - Swap largest non-HYPE holding (configurable chance if available)
	config := s.configService.GetConfig()
	if largestHolding != nil && largestHolding.TokenAddress != constants.WHYPE_ADDRESS && rng.Float64() < config.MaxSwapPercentHype {
		fromToken := largestHolding.TokenAddress
		availableTargets := getAvailableTargets(fromToken)

		// Skip if no valid targets
		if len(availableTargets) == 0 {
			// No valid targets available, continue to next strategy
		} else {
			toToken := availableTargets[rng.Intn(len(availableTargets))]

			// Calculate optimal swap amount with improved logic
			amount := s.calculateOptimalSwapAmount(largestHolding.Balance, largestHolding.Symbol, "largest_holding")

			// Double check for self-swap
			if strings.EqualFold(fromToken, toToken) {
				log.Printf("⚠️ Prevented self-swap in largest_holding strategy: %s → %s", fromToken, toToken)
				// Skip to next strategy
			} else {
				return fromToken, toToken, amount, "largest_holding"
			}
		}
	}

	// Step 4: Strategy 2 - Swap HYPE to other tokens (HYPE will be auto-wrapped to WHYPE)
	if totalHypeValue > minHypeReserve && hypeBalance > 0 {
		// Calculate safe amount to swap (preserve gas reserve)
		availableToSwap := totalHypeValue - minHypeReserve
		maxSwappableHYPE := math.Min(availableToSwap, hypeBalance)

		if maxSwappableHYPE > 0.001 { // Minimum viable swap
			fromToken := constants.NATIVE_HYPE
			availableTargets := getAvailableTargets(fromToken)

			// Skip if no valid targets
			if len(availableTargets) == 0 {
				// No valid targets available, continue to next strategy
			} else {
				toToken := availableTargets[rng.Intn(len(availableTargets))]

				// Use improved amount calculation
				amount := s.calculateOptimalSwapAmount(maxSwappableHYPE, "HYPE", "hype_diversification")

				// Ensure we don't exceed available balance
				if amount > maxSwappableHYPE {
					amount = maxSwappableHYPE
				}

				// Double check for self-swap
				if strings.EqualFold(fromToken, toToken) {
					log.Printf("⚠️ Prevented self-swap in hype_diversification strategy: %s → %s", fromToken, toToken)
					// Skip to next strategy
				} else if amount < 0.001 {
					// Skip if amount is too small
					// Amount too small, continue to next strategy
				} else {
					return fromToken, toToken, amount, "hype_diversification"
				}
			}
		}
	}

	// Step 5: Strategy 3 - Other tokens to HYPE (will auto-unwrap WHYPE to HYPE)
	for _, holding := range holdings {
		// Skip HYPE and WHYPE tokens
		if holding.TokenAddress == constants.NATIVE_HYPE || holding.TokenAddress == constants.WHYPE_ADDRESS {
			continue
		}

		// Only consider tokens with sufficient balance
		if holding.Balance > 0.001 {
			fromToken := holding.TokenAddress
			toToken := constants.NATIVE_HYPE // Target HYPE

			// Calculate amount to swap (smaller percentage for diversification)
			amount := s.calculateOptimalSwapAmount(holding.Balance, holding.Symbol, "token_to_hype")

			// Ensure we have a viable swap amount
			if amount > 0.0001 {
				return fromToken, toToken, amount, "token_to_hype"
			}
		}
	}

	// Final fallback - If we still can't find a swap, return no swap
	log.Printf("⚠️ No valid swap pair found after all strategies")

	// If we still can't find different tokens, return no swap (should not happen)
	return "", "", 0, "no_valid_pair"
}

// calculateDynamicGasReserve calculates gas reserve based on bot balance using TradingConfig
func (s *BotSwapService) calculateDynamicGasReserve(botBalance float64) float64 {
	config := s.configService.GetConfig()

	// Use configurable gas reserve based on wallet balance and network conditions
	if botBalance >= config.WellFundedThreshold {
		return config.GasReserveWellFunded
	} else if botBalance >= config.MediumThreshold {
		return config.GasReserveMedium
	} else if botBalance >= config.LowThreshold {
		return config.GasReserveLow
	} else {
		return config.GasReserveEmergency
	}
}

// calculateOptimalSwapAmount calculates the optimal amount to swap based on balance and context
func (s *BotSwapService) calculateOptimalSwapAmount(balance float64, tokenSymbol string, strategy string) float64 {
	// Get config for limits
	config := s.configService.GetConfig()

	// Define minimum swap thresholds based on token type
	var minAmount float64
	var maxPercentage float64

	switch tokenSymbol {
	case "HYPE", "WHYPE":
		minAmount = 0.001   // 0.001 HYPE minimum (~$0.0001 at $0.12)
		maxPercentage = config.MaxSwapPercentHype // Configurable max for native tokens
	case "LILLY":
		minAmount = 1.0     // 1.0 LILLY minimum
		maxPercentage = config.MaxSwapPercentTokens // Configurable max for ERC20 tokens
	case "USD₮0":
		minAmount = 0.1 // 0.1 USD₮0 minimum
		maxPercentage = config.MaxSwapPercentTokens
	default:
		minAmount = 0.001 // Conservative default
		maxPercentage = config.MaxSwapPercentTokens
	}

	// Calculate percentage based on strategy using configurable values
	var swapPercentage float64
	switch strategy {
	case "largest_holding":
		// Use configurable largest holding percentage with some randomness
		swapPercentage = config.LargestHoldingSwapPercent + (rand.Float64()-0.5)*0.1 // ±5% variation
	case "hype_diversification":
		swapPercentage = 0.3 + rand.Float64()*0.4 // 30-70% (keep existing logic)
	case "token_to_hype":
		swapPercentage = 0.4 + rand.Float64()*0.3 // 40-70% (keep existing logic)
	case "emergency_swap":
		swapPercentage = 0.1 + rand.Float64()*0.2 // 10-30% (keep existing logic)
	default:
		swapPercentage = 0.5 + rand.Float64()*0.3 // 50-80% (keep existing logic)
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

	return amount
}

// isNativeHypeToken checks if the token is any variant of native HYPE
func (s *BotSwapService) isNativeHypeToken(token string) bool {
	nativeTokenVariants := []string{
		constants.NATIVE_HYPE,
		"0x0000000000000000000000000000000000000000",
		"NATIVE_HYPE",
		"Native HYPE",
		"native hype",
		"hype",
		"HYPE",
	}

	for _, variant := range nativeTokenVariants {
		if strings.EqualFold(token, variant) {
			return true
		}
	}
	return false
}

// isValidTokenAddress validates if the given address is a valid Ethereum address format
func (s *BotSwapService) isValidTokenAddress(address string) bool {
	// Check for native token variants first
	if s.isNativeHypeToken(address) {
		return true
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

			// TODO: Temporarily commented out socket update emission
			if enableUpdates {
				// Make sure token information is populated for UI display
				if result.FromTokenSymbol == "" {
					result.FromTokenSymbol = s.getTokenSymbol(result.FromToken)
				}
				if result.ToTokenSymbol == "" {
					result.ToTokenSymbol = s.getTokenSymbol(result.ToToken)
				}

				// Send detailed swap information via WebSocket
				// s.emitSessionUpdate(&SessionProgressUpdate{
				// 	Type:        "swap_executed",
				// 	BotWalletID: plan.BotWalletID,
				// 	Message:     result.buildResultMessage(),
				// 	SwapDetails: result,
				// 	Timestamp:   time.Now(),
				// })
			}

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
	FailureInsufficientWhype   SwapFailureReason = "insufficient_whype" // Specific error for WHYPE
	FailureWrapFailed          SwapFailureReason = "wrap_failed"        // Error when wrap fails
	FailureNetworkError        SwapFailureReason = "network_error"
	FailureInvalidRoute        SwapFailureReason = "invalid_route"
	FailureGasError            SwapFailureReason = "gas_error"
	FailureContractError       SwapFailureReason = "contract_error"
	FailureUnknown             SwapFailureReason = "unknown"
)

// executeSwapPlan executes a single swap plan with comprehensive error handling and debug logging
func (s *BotSwapService) executeSwapPlan(ctx context.Context, plan *RandomSwapPlan) *SwapResult {
	fromSymbol := s.getTokenSymbol(plan.FromToken)
	toSymbol := s.getTokenSymbol(plan.ToToken)

	// Validate token addresses before proceeding
	if !s.isValidTokenAddress(plan.FromToken) {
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
		result.ErrorMsg = fmt.Sprintf("Validation failed: %v", err)
		s.trackSwapFailure(plan, FailureInvalidRoute, err)
		return result
	}

	// Check if source token is native HYPE
	isFromNativeHype := s.isNativeHypeToken(plan.FromToken)

	// Check if we need to swap from WHYPE and if so, check if there's enough WHYPE
	needsAutoWrap := isFromNativeHype

	// If source token is WHYPE, check if there's enough WHYPE and if there's HYPE available
	if plan.FromToken == constants.WHYPE_ADDRESS {
		// Find wallet by ID
		var wallet models.TradingWallet
		err := s.db.Where("id = ?", plan.BotWalletID).First(&wallet).Error
		if err == nil {
			// Get WHYPE and HYPE balances
			whypeBalance := float64(0)
			hypeBalance := float64(0)

			// Get real balances from blockchain
			realBalances, err := s.blockchainService.GetRealTokenBalances(wallet.Address)
			if err == nil {
				for _, balance := range realBalances {
					// Check WHYPE
					if strings.EqualFold(balance.Token, constants.WHYPE_ADDRESS) {
						if parsed, err := strconv.ParseFloat(balance.Balance, 64); err == nil {
							whypeBalance = parsed
						}
					}

					// Check HYPE
					if balance.Symbol == "HYPE" || balance.Token == constants.NATIVE_HYPE {
						if parsed, err := strconv.ParseFloat(balance.Balance, 64); err == nil {
							hypeBalance = parsed
						}
					}
				}

				// If WHYPE balance is insufficient but there's enough HYPE, enable auto wrap
				if whypeBalance < plan.Amount && hypeBalance >= plan.Amount {
					needsAutoWrap = true
					log.Printf("🔄 Insufficient WHYPE (%.6f) but sufficient HYPE (%.6f) - enabling auto wrap",
						whypeBalance, hypeBalance)
				}
			}
		}
	}

	// Prepare swap request with proper validation
	swapRequest := dtos.SwapRequest{
		FromToken:   plan.FromToken, // Keep original fromToken
		ToToken:     plan.ToToken,
		Amount:      plan.Amount,
		WalletID:    plan.BotWalletID,
		ExecuteSwap: true,
		AutoWrap:    needsAutoWrap, // Enable AutoWrap when needed
	}

	// Update result to reflect actual token used if native HYPE or need wrap
	if isFromNativeHype {
		// Only update display in result, don't change request
		result.FromToken = constants.WHYPE_ADDRESS
		result.FromTokenSymbol = s.getTokenSymbol(constants.WHYPE_ADDRESS)
		log.Printf("🔄 Auto wrapping native HYPE to WHYPE for swap")
	} else if needsAutoWrap && !isFromNativeHype {
		log.Printf("🔄 Auto wrapping HYPE to WHYPE because of insufficient WHYPE balance")
	}

	// Execute the swap with timeout and retry logic
	response, err := s.executeSwapWithRetry(ctx, swapRequest, 2) // Max 2 retries
	if err != nil {
		failureReason := s.categorizeSwapError(err)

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

		s.trackSwapSuccess(plan, result)

		return result
	}

	// Handle case where response indicates failure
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

	// Enhanced same-token validation with multiple comparison methods
	if strings.EqualFold(plan.FromToken, plan.ToToken) ||
		s.getTokenSymbol(plan.FromToken) == s.getTokenSymbol(plan.ToToken) {
		return fmt.Errorf("cannot swap token to itself: %s → %s",
			s.getTokenSymbol(plan.FromToken), s.getTokenSymbol(plan.ToToken))
	}

	// Validate token addresses
	if plan.FromToken == "" || plan.ToToken == "" {
		return fmt.Errorf("invalid token addresses: from='%s' to='%s'", plan.FromToken, plan.ToToken)
	}

	// Check for empty swap scenario (should not happen with new logic)
	if plan.SwapReason == "no_valid_pair" {
		return fmt.Errorf("no valid token pair found for swap")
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
			time.Sleep(waitTime)
		}

		response, err := s.tradingBotService.UnifiedSwap(ctx, request)
		if err == nil {
			return response, nil
		}

		lastErr = err

		// Check if error is insufficient WHYPE balance and AutoWrap is not enabled
		if attempt < maxRetries && !request.AutoWrap && s.isWhypeInsufficientBalanceError(err) {
			// Get wallet information
			var wallet models.TradingWallet
			if dbErr := s.db.Where("id = ?", request.WalletID).First(&wallet).Error; dbErr == nil {
				// Check HYPE balance
				hypeBalance, hypeErr := s.getRealHypeBalanceForBot(ctx, wallet.Address)
				if hypeErr == nil && hypeBalance >= request.Amount {
					log.Printf("⚠️ Insufficient WHYPE but detected enough HYPE, enabling AutoWrap and retrying")
					// Enable AutoWrap and retry
					request.AutoWrap = true
					continue
				}
			}
		}

		// Check if error is retryable
		if !s.isRetryableError(err) {
			break
		}
	}
	return nil, fmt.Errorf("swap failed after %d retries: %w", maxRetries+1, lastErr)
}

// isWhypeInsufficientBalanceError checks if the error is due to insufficient WHYPE
func (s *BotSwapService) isWhypeInsufficientBalanceError(err error) bool {
	if err == nil {
		return false
	}

	errorStr := strings.ToLower(err.Error())

	// Check error patterns related to insufficient WHYPE
	whypePatterns := []string{
		"insufficient whype",
		"insufficient balance",
		"insufficient funds",
		"balance too low",
		"not enough whype",
	}

	for _, pattern := range whypePatterns {
		if strings.Contains(errorStr, pattern) {
			// Check if error mentions WHYPE
			if strings.Contains(errorStr, "whype") ||
				strings.Contains(errorStr, constants.WHYPE_ADDRESS) {
				return true
			}
		}
	}

	return false
} // isRetryableError determines if an error is worth retrying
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

	// WHYPE-specific errors - check first to prioritize
	whypePatterns := []string{
		"insufficient whype",
		"not enough whype",
		"whype balance too low",
	}

	for _, pattern := range whypePatterns {
		if strings.Contains(errorStr, pattern) {
			return FailureInsufficientWhype
		}
	}

	// Wrap failure errors
	wrapPatterns := []string{
		"wrap failed",
		"cannot wrap",
		"failed to wrap",
		"wrapping error",
	}

	for _, pattern := range wrapPatterns {
		if strings.Contains(errorStr, pattern) {
			return FailureWrapFailed
		}
	}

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
	log.Printf("   Bot: %s", plan.BotWalletID)
	log.Printf("   Pair: %s → %s", s.getTokenSymbol(plan.FromToken), s.getTokenSymbol(plan.ToToken))
	log.Printf("   Amount: %.6f", plan.Amount)
	log.Printf("   Reason: %s", reason)
	log.Printf("   Error: %v", err)
	log.Printf("   Strategy: %s", plan.SwapReason)

	// Add special handling for insufficient WHYPE errors
	if reason == FailureInsufficientWhype {
		// Check if HYPE balance is sufficient to display suggestion
		var wallet models.TradingWallet
		if dbErr := s.db.Where("id = ?", plan.BotWalletID).First(&wallet).Error; dbErr == nil {
			hypeBalance, hypeErr := s.getRealHypeBalanceForBot(context.Background(), wallet.Address)
			if hypeErr == nil {
				if hypeBalance >= plan.Amount {
					log.Printf("💡 Suggestion: Bot has sufficient HYPE (%.6f) to wrap into WHYPE. Consider enabling AutoWrap in request.", hypeBalance)
				} else {
					log.Printf("⚠️ Bot doesn't have sufficient HYPE (%.6f) to wrap into WHYPE. Additional HYPE needed.", hypeBalance)
				}
			}
		}
	}

	// TODO: Store failure metrics in database for analysis
	// This could help identify patterns and improve bot strategies
}

// trackSwapSuccess logs and tracks successful swap attempts
func (s *BotSwapService) trackSwapSuccess(plan *RandomSwapPlan, result *SwapResult) {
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

	if !r.Success {
		// For failed swaps, use the same format but indicate failure
		fromAmount := r.FromAmount
		if fromAmount == "" {
			fromAmount = "0"
		}

		toAmount := r.ToAmount
		if toAmount == "" {
			toAmount = "0"
		}

		errorMsg := r.ErrorMsg
		if errorMsg == "" {
			errorMsg = "Unknown error"
		}

		return fmt.Sprintf("Swapped %s %s → %s %s (Failed: %s)",
			fromAmount, fromSymbol,
			toAmount, toSymbol,
			errorMsg)
	}

	// For successful swaps
	return fmt.Sprintf("Swapped %s %s → %s %s (Tx: %s)",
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
			return
		}

		// TODO: Temporarily commented out websocket broadcast
		// Send real-time update to all connected clients
		// s.wsService.Broadcast("trade_update", update)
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
