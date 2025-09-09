package service

import (
	"context"
	"crypto/rand"
	"fmt"
	"log"
	"math/big"
	"time"

	"github.com/purro-wallet/purro-core/src/infrastructure/database"
	"github.com/purro-wallet/purro-core/src/models"
	"gorm.io/gorm"
)

// TradingBotService handles all trading bot operations
type TradingBotService struct {
	db            *gorm.DB
	isRunning     bool
	stopChan      chan bool
	encryptionKey string // For encrypting private keys
	wsService     *WebSocketService
}

// NewTradingBotService creates a new trading bot service
func NewTradingBotService(encryptionKey string, wsService *WebSocketService) *TradingBotService {
	return &TradingBotService{
		db:            database.GetDB(),
		encryptionKey: encryptionKey,
		wsService:     wsService,
		stopChan:      make(chan bool, 1),
	}
}

// InitializeTradingSystem sets up initial config and wallets
func (s *TradingBotService) InitializeTradingSystem(ctx context.Context) error {
	log.Println("🤖 Initializing trading bot system...")

	// Create default trading config if not exists
	var config models.TradingConfig
	result := s.db.First(&config)
	if result.Error == gorm.ErrRecordNotFound {
		config = models.TradingConfig{
			BotEnabled:                true,
			TradingIntervalMinSeconds: 30,
			TradingIntervalMaxSeconds: 300,
			MinTradeAmount:            0.1,
			MaxTradeAmount:            10,
			InitialWalletBalance:      100,
			MinBalanceThreshold:       1,
			RebalanceAmount:           50,
			GasPriceGwei:              20,
			MaxActiveWallets:          100,
			WinRateBias:               0.6,
			ProfitLossRatio:           1.5,
		}
		if err := s.db.Create(&config).Error; err != nil {
			return fmt.Errorf("failed to create default trading config: %w", err)
		}
		log.Println("✅ Created default trading configuration")
	}

	// Generate wallets if needed
	var walletCount int64
	s.db.Model(&models.TradingWallet{}).Count(&walletCount)

	if walletCount < int64(config.MaxActiveWallets) {
		walletsNeeded := int(config.MaxActiveWallets) - int(walletCount)
		log.Printf("📝 Generating %d trading wallets...", walletsNeeded)

		for i := 0; i < walletsNeeded; i++ {
			if err := s.GenerateWallet(ctx); err != nil {
				log.Printf("❌ Failed to generate wallet %d: %v", i+1, err)
				continue
			}
		}

		log.Printf("✅ Generated %d trading wallets", walletsNeeded)
	}

	log.Println("✅ Trading bot system initialized")
	return nil
}

// GenerateWallet creates a new trading wallet with encrypted private key (simulated)
func (s *TradingBotService) GenerateWallet(ctx context.Context) error {
	// Generate fake wallet address (42 chars hex)
	addressBytes := make([]byte, 20)
	rand.Read(addressBytes)
	address := fmt.Sprintf("0x%x", addressBytes)

	// Generate fake private key (64 chars hex)
	privateKeyBytes := make([]byte, 32)
	rand.Read(privateKeyBytes)
	encryptedKey := s.encryptPrivateKey(privateKeyBytes)

	// Create wallet record with initial balance
	var config models.TradingConfig
	s.db.First(&config)

	wallet := models.TradingWallet{
		Address:             address,
		EncryptedPrivateKey: encryptedKey,
		Balance:             config.InitialWalletBalance, // Start with initial balance
		IsActive:            true,
	}

	if err := s.db.Create(&wallet).Error; err != nil {
		return fmt.Errorf("failed to save wallet to database: %w", err)
	}

	log.Printf("💳 Generated wallet: %s", address)
	return nil
}

// StartTradingBot begins the automated trading process
func (s *TradingBotService) StartTradingBot(ctx context.Context) error {
	if s.isRunning {
		return fmt.Errorf("trading bot is already running")
	}

	s.isRunning = true
	log.Println("🚀 Starting trading bot...")

	go s.tradingLoop(ctx)

	// Broadcast system status update
	if s.wsService != nil {
		status := map[string]interface{}{
			"bot_running": true,
			"message":     "Trading bot started",
			"timestamp":   time.Now().Unix(),
		}
		s.wsService.BroadcastSystemStatus(status)
	}

	return nil
}

// StopTradingBot stops the automated trading process
func (s *TradingBotService) StopTradingBot() error {
	if !s.isRunning {
		return fmt.Errorf("trading bot is not running")
	}

	s.stopChan <- true
	s.isRunning = false
	log.Println("🛑 Trading bot stopped")

	// Broadcast system status update
	if s.wsService != nil {
		status := map[string]interface{}{
			"bot_running": false,
			"message":     "Trading bot stopped",
			"timestamp":   time.Now().Unix(),
		}
		s.wsService.BroadcastSystemStatus(status)
	}

	return nil
}

// tradingLoop is the main trading loop that runs continuously
func (s *TradingBotService) tradingLoop(ctx context.Context) {
	log.Println("🔄 Trading loop started")

	ticker := time.NewTicker(5 * time.Second) // Check every 5 seconds
	defer ticker.Stop()

	for {
		select {
		case <-s.stopChan:
			log.Println("📴 Trading loop stopped by user")
			return
		case <-ctx.Done():
			log.Println("📴 Trading loop stopped by context")
			return
		case <-ticker.C:
			if err := s.processTradingCycle(ctx); err != nil {
				log.Printf("❌ Trading cycle error: %v", err)
			}
		}
	}
}

// processTradingCycle handles one cycle of trading operations
func (s *TradingBotService) processTradingCycle(ctx context.Context) error {
	// Get trading config
	var config models.TradingConfig
	if err := s.db.First(&config).Error; err != nil {
		return fmt.Errorf("failed to get trading config: %w", err)
	}

	if !config.BotEnabled {
		return nil // Bot is disabled
	}

	// Find wallets ready to trade
	now := time.Now().Unix()
	var readyWallets []models.TradingWallet

	err := s.db.Where("is_active = ? AND (last_trade_time IS NULL OR last_trade_time < ?)",
		true, now-int64(config.TradingIntervalMinSeconds)).
		Order("last_trade_time ASC NULLS FIRST").
		Limit(3). // Process max 3 wallets per cycle
		Find(&readyWallets).Error

	if err != nil {
		return fmt.Errorf("failed to find ready wallets: %w", err)
	}

	// Debug: Log how many ready wallets found
	log.Printf("🔍 Found %d wallets ready to trade", len(readyWallets))

	// Execute trades for ready wallets
	for _, wallet := range readyWallets {
		if err := s.executeTrade(ctx, &wallet, &config); err != nil {
			log.Printf("❌ Failed to execute trade for wallet %s: %v", wallet.Address, err)
		}

		// Small delay between trades
		time.Sleep(500 * time.Millisecond)
	}

	// Periodically broadcast trading overview
	if len(readyWallets) > 0 {
		go s.broadcastTradingOverview()
	}

	return nil
}

// executeTrade performs a single trade for a wallet
func (s *TradingBotService) executeTrade(ctx context.Context, wallet *models.TradingWallet, config *models.TradingConfig) error {
	// Check if wallet needs rebalancing first
	if wallet.Balance < config.MinBalanceThreshold {
		if err := s.requestRebalance(ctx, wallet, config); err != nil {
			log.Printf("⚖️ Failed to rebalance wallet %s: %v", wallet.Address, err)
		}
		return nil // Don't trade if balance is too low
	}

	// Generate random trade parameters
	tradeAmount := s.randomFloat(config.MinTradeAmount, config.MaxTradeAmount)
	if tradeAmount > wallet.Balance*0.8 { // Don't trade more than 80% of balance
		tradeAmount = wallet.Balance * 0.8
	}

	if tradeAmount < config.MinTradeAmount {
		return nil // Skip if trade amount too small
	}

	// Random token pair (simulate different tokens)
	tokenPairs := []string{"ETH/USDT", "ETH/USDC", "ETH/WBTC", "ETH/DAI", "ETH/LINK", "ETH/UNI"}
	tokenPair := tokenPairs[s.randomInt(0, len(tokenPairs)-1)]

	// Random trade type
	tradeType := "BUY"
	if s.randomFloat(0, 1) > 0.5 {
		tradeType = "SELL"
	}

	// Simulate price (random price around current ETH price ~$3000)
	price := s.randomFloat(2800, 3200)

	// Create trade record
	trade := models.BotTrade{
		WalletID:   wallet.ID,
		WalletAddr: wallet.Address,
		TokenPair:  tokenPair,
		TradeType:  tradeType,
		Amount:     tradeAmount,
		Price:      price,
		Status:     "PENDING",
		Timestamp:  time.Now().Unix(),
	}

	// Save trade to database
	if err := s.db.Create(&trade).Error; err != nil {
		return fmt.Errorf("failed to create trade record: %w", err)
	}

	// Simulate trade execution delay
	time.Sleep(time.Duration(s.randomInt(100, 500)) * time.Millisecond)

	// Determine if trade is profitable
	isWin := s.randomFloat(0, 1) < config.WinRateBias

	var profit float64
	if isWin {
		profit = tradeAmount * 0.05 * config.ProfitLossRatio // 5% gain multiplied by ratio
	} else {
		profit = -tradeAmount * 0.05 // 5% loss
	}

	// Update trade with results
	trade.Status = "SUCCESS"
	trade.Profit = profit
	trade.TxHash = s.generateFakeTxHash() // Generate fake transaction hash

	if err := s.db.Save(&trade).Error; err != nil {
		return fmt.Errorf("failed to update trade record: %w", err)
	}

	// Update wallet stats
	wallet.Balance += profit
	wallet.TotalTrades++
	wallet.TotalVolume += tradeAmount
	wallet.TotalProfit += profit
	wallet.LastTradeTime = time.Now().Unix()

	if isWin {
		wallet.WinCount++
		if wallet.CurrentStreak >= 0 {
			wallet.CurrentStreak++
		} else {
			wallet.CurrentStreak = 1
		}
		if wallet.CurrentStreak > wallet.BestStreak {
			wallet.BestStreak = wallet.CurrentStreak
		}
	} else {
		wallet.LossCount++
		if wallet.CurrentStreak <= 0 {
			wallet.CurrentStreak--
		} else {
			wallet.CurrentStreak = -1
		}
	}

	if err := s.db.Save(wallet).Error; err != nil {
		return fmt.Errorf("failed to update wallet stats: %w", err)
	}

	// Broadcast trade executed
	if s.wsService != nil {
		s.wsService.BroadcastTradeExecuted(&trade)
		s.wsService.BroadcastWalletBalanceChanged(wallet)
	}

	log.Printf("💹 Trade: %s %s %.2f %s at $%.2f (P&L: %+.2f)",
		wallet.Address[:10], tradeType, tradeAmount, tokenPair, price, profit)

	return nil
}

// requestRebalance requests funds from other wallets
func (s *TradingBotService) requestRebalance(ctx context.Context, wallet *models.TradingWallet, config *models.TradingConfig) error {
	// Find wallets with excess balance
	var richWallets []models.TradingWallet
	err := s.db.Where("is_active = ? AND balance > ? AND id != ?",
		true, config.RebalanceAmount+config.MinBalanceThreshold, wallet.ID).
		Order("balance DESC").
		Limit(3).
		Find(&richWallets).Error

	if err != nil {
		return fmt.Errorf("failed to find wallets for rebalancing: %w", err)
	}

	if len(richWallets) == 0 {
		return fmt.Errorf("no wallets available for rebalancing")
	}

	// Use the richest wallet as donor
	donor := &richWallets[0]

	// Create transfer record
	transfer := models.FundTransfer{
		FromWalletID: donor.ID,
		ToWalletID:   wallet.ID,
		FromAddress:  donor.Address,
		ToAddress:    wallet.Address,
		Amount:       config.RebalanceAmount,
		Status:       "SUCCESS", // Simulate instant transfer
		Reason:       "REBALANCE",
		Timestamp:    time.Now().Unix(),
		TxHash:       s.generateFakeTxHash(),
	}

	if err := s.db.Create(&transfer).Error; err != nil {
		return fmt.Errorf("failed to create transfer record: %w", err)
	}

	// Update wallet balances
	donor.Balance -= config.RebalanceAmount
	donor.LastRebalanceTime = time.Now().Unix()

	wallet.Balance += config.RebalanceAmount
	wallet.LastRebalanceTime = time.Now().Unix()

	// Save both wallets
	if err := s.db.Save(donor).Error; err != nil {
		return fmt.Errorf("failed to update donor wallet: %w", err)
	}

	if err := s.db.Save(wallet).Error; err != nil {
		return fmt.Errorf("failed to update recipient wallet: %w", err)
	}

	// Broadcast fund transfer
	if s.wsService != nil {
		s.wsService.BroadcastFundTransfer(&transfer)
		s.wsService.BroadcastWalletBalanceChanged(donor)
		s.wsService.BroadcastWalletBalanceChanged(wallet)
	}

	log.Printf("⚖️ Rebalanced: %s -> %s (%.2f ETH)",
		donor.Address[:10], wallet.Address[:10], config.RebalanceAmount)

	return nil
}

// broadcastTradingOverview sends trading statistics via websocket
func (s *TradingBotService) broadcastTradingOverview() {
	if s.wsService == nil {
		return
	}

	stats, err := s.GetTradingStatus(context.Background())
	if err != nil {
		log.Printf("❌ Failed to get trading stats for broadcast: %v", err)
		return
	}

	s.wsService.BroadcastTradingOverview(stats)
}

// Helper functions
func (s *TradingBotService) encryptPrivateKey(key []byte) string {
	// Simple XOR encryption for demo (use proper encryption in production)
	encrypted := make([]byte, len(key))
	keyBytes := []byte(s.encryptionKey)

	for i, b := range key {
		encrypted[i] = b ^ keyBytes[i%len(keyBytes)]
	}

	return fmt.Sprintf("%x", encrypted)
}

func (s *TradingBotService) randomFloat(min, max float64) float64 {
	r, _ := rand.Int(rand.Reader, big.NewInt(1000000))
	return min + (max-min)*float64(r.Int64())/1000000.0
}

func (s *TradingBotService) randomInt(min, max int) int {
	r, _ := rand.Int(rand.Reader, big.NewInt(int64(max-min+1)))
	return min + int(r.Int64())
}

func (s *TradingBotService) generateFakeTxHash() string {
	// Generate a fake transaction hash for demo
	bytes := make([]byte, 32)
	rand.Read(bytes)
	return "0x" + fmt.Sprintf("%x", bytes)
}

// GetTradingStatus returns current bot status
func (s *TradingBotService) GetTradingStatus(ctx context.Context) (map[string]interface{}, error) {
	var config models.TradingConfig
	if err := s.db.First(&config).Error; err != nil {
		return nil, fmt.Errorf("failed to get trading config: %w", err)
	}

	var walletStats struct {
		TotalWallets  int64   `gorm:"column:total_wallets"`
		ActiveWallets int64   `gorm:"column:active_wallets"`
		TotalBalance  float64 `gorm:"column:total_balance"`
		TotalTrades   int64   `gorm:"column:total_trades"`
		TotalVolume   float64 `gorm:"column:total_volume"`
		TotalProfit   float64 `gorm:"column:total_profit"`
		WinCount      int64   `gorm:"column:win_count"`
		LossCount     int64   `gorm:"column:loss_count"`
	}

	err := s.db.Model(&models.TradingWallet{}).
		Select(`
			COUNT(*) as total_wallets,
			COUNT(CASE WHEN is_active THEN 1 END) as active_wallets,
			COALESCE(SUM(balance), 0) as total_balance,
			COALESCE(SUM(total_trades), 0) as total_trades,
			COALESCE(SUM(total_volume), 0) as total_volume,
			COALESCE(SUM(total_profit), 0) as total_profit,
			COALESCE(SUM(win_count), 0) as win_count,
			COALESCE(SUM(loss_count), 0) as loss_count
		`).Scan(&walletStats).Error

	if err != nil {
		return nil, fmt.Errorf("failed to get wallet statistics: %w", err)
	}

	// Calculate overall win rate
	var winRate float64
	totalTrades := walletStats.WinCount + walletStats.LossCount
	if totalTrades > 0 {
		winRate = float64(walletStats.WinCount) / float64(totalTrades) * 100
	}

	return map[string]interface{}{
		"bot_running":     s.isRunning,
		"bot_enabled":     config.BotEnabled,
		"total_wallets":   walletStats.TotalWallets,
		"active_wallets":  walletStats.ActiveWallets,
		"total_balance":   walletStats.TotalBalance,
		"total_trades":    walletStats.TotalTrades,
		"total_volume":    walletStats.TotalVolume,
		"total_profit":    walletStats.TotalProfit,
		"win_rate":        winRate,
		"win_rate_bias":   config.WinRateBias,
		"profit_ratio":    config.ProfitLossRatio,
		"last_update":     time.Now().Unix(),
	}, nil
}

// GetWalletList returns list of trading wallets
func (s *TradingBotService) GetWalletList(ctx context.Context, limit int) ([]models.TradingWallet, error) {
	var wallets []models.TradingWallet

	query := s.db.Order("total_profit DESC")
	if limit > 0 {
		query = query.Limit(limit)
	}

	if err := query.Find(&wallets).Error; err != nil {
		return nil, fmt.Errorf("failed to get wallet list: %w", err)
	}

	// Clear sensitive data
	for i := range wallets {
		wallets[i].EncryptedPrivateKey = ""
	}

	return wallets, nil
}

// Close cleans up the service
func (s *TradingBotService) Close() error {
	if s.isRunning {
		s.StopTradingBot()
	}

	return nil
}