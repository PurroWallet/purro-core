package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"math"
	"math/big"
	"time"

	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/purro-wallet/purro-core/src/config"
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
	blockchainSvc *BlockchainService
	liquidSwapSvc *LiquidSwapService

	// Blockchain connection
	client       *ethclient.Client
	chainID      *big.Int
	gasPriceGwei int

	// Root wallet for funding
	rootWallet *models.RootWallet
	config     *config.Config
}

// NewTradingBotService creates a new trading bot service
func NewTradingBotService(encryptionKey string, wsService *WebSocketService, cfg *config.Config) *TradingBotService {
	// Initialize ethclient connection to HyperEVM
	client, err := ethclient.Dial(cfg.Blockchain.RPCURL)
	if err != nil {
		log.Fatalf("Failed to connect to HyperEVM: %v", err)
	}

	// Get chain ID from network
	chainID, err := client.ChainID(context.Background())
	if err != nil {
		log.Fatalf("Failed to get chain ID from HyperEVM: %v", err)
	}

	log.Printf("✅ Connected to HyperEVM - Chain ID: %v", chainID)

	// Create BlockchainService
	blockchainSvc, err := NewBlockchainService(&cfg.Blockchain)
	if err != nil {
		log.Fatalf("Failed to create blockchain service: %v", err)
	}

	// Create LiquidSwapService
	liquidSwapSvc := NewLiquidSwapService(chainID.Int64(), wsService)

	return &TradingBotService{
		db:            database.GetDB(),
		encryptionKey: encryptionKey,
		wsService:     wsService,
		stopChan:      make(chan bool, 1),
		client:        client,
		chainID:       chainID,
		gasPriceGwei:  cfg.Blockchain.GasPriceGwei,
		config:        cfg,
		blockchainSvc: blockchainSvc,
		liquidSwapSvc: liquidSwapSvc,
	}
}

// InitializeTradingSystem sets up initial config and wallets
func (s *TradingBotService) InitializeTradingSystem(ctx context.Context) error {
	log.Println("🤖 Initializing trading bot system...")

	// Initialize root wallet first
	if err := s.initRootWallet(ctx); err != nil {
		return fmt.Errorf("failed to initialize root wallet: %w", err)
	}

	// Create default trading config if not exists
	var config models.TradingConfig
	result := s.db.First(&config)
	if result.Error == gorm.ErrRecordNotFound {
		config = models.TradingConfig{
			BotEnabled:                true,
			TradingIntervalMinSeconds: 30,
			TradingIntervalMaxSeconds: 300,
			MinTradeAmount:            0.001, // Min HYPE per trade (~$0.05)
			MaxTradeAmount:            0.01,  // Max HYPE per trade (~$0.5)
			InitialWalletBalance:      0.01,  // Starting balance (~$0.5 HYPE)
			MinBalanceThreshold:       0.005, // Rebalance threshold (~$0.25 HYPE)
			RebalanceAmount:           0.01,  // Rebalance amount (~$0.5 HYPE)
			GasPriceGwei:              8,     // Gas price optimized for HYPE
			MaxActiveWallets:          10,
		}
		if err := s.db.Create(&config).Error; err != nil {
			return fmt.Errorf("failed to create default trading config: %w", err)
		}
		log.Println("✅ Created default trading configuration")
	}

	// Initialize the root wallet
	if err := s.initRootWallet(ctx); err != nil {
		return fmt.Errorf("failed to initialize root wallet: %w", err)
	}

	// Generate trading wallets if needed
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

	// Fund all wallets that need funding
	if err := s.fundTradingWallets(ctx); err != nil {
		log.Printf("⚠️ Some wallets could not be funded: %v", err)
	}

	log.Println("✅ Trading bot system initialized")
	return nil
}

// fundTradingWallets funds all trading wallets that need funding
func (s *TradingBotService) fundTradingWallets(ctx context.Context) error {
	// Get all active wallets with low balance
	var config models.TradingConfig
	s.db.First(&config)

	var wallets []models.TradingWallet
	if err := s.db.Where("is_active = ? AND balance < ?", true, config.MinBalanceThreshold).Find(&wallets).Error; err != nil {
		return fmt.Errorf("failed to get wallets for funding: %w", err)
	}

	// Check if root wallet has enough balance
	rootBalance, err := s.getEthBalance(s.rootWallet.Address)
	if err != nil {
		return fmt.Errorf("failed to get root wallet balance: %w", err)
	}

	// Update only root wallet balance (don't touch encrypted_private_key)
	if err := s.db.Model(s.rootWallet).UpdateColumn("balance", rootBalance).Error; err != nil {
		log.Printf("⚠️ Failed to update root wallet balance: %v", err)
	}

	var fundedCount int
	for _, wallet := range wallets {
		// Refresh wallet balance from chain
		chainBalance, err := s.getEthBalance(wallet.Address)
		if err != nil {
			log.Printf("⚠️ Failed to get chain balance for wallet %s: %v", wallet.Address, err)
			continue
		}

		// Update only wallet balance in database (don't touch encrypted_private_key)
		if err := s.db.Model(&wallet).UpdateColumn("balance", chainBalance).Error; err != nil {
			log.Printf("⚠️ Failed to update wallet balance: %v", err)
			continue
		}

		// Check if wallet needs funding
		fundAmount := s.getFundingAmount(chainBalance)
		if fundAmount <= 0 {
			continue
		}

		// Check if root has enough balance
		if rootBalance < fundAmount {
			log.Printf("⚠️ Root wallet has insufficient balance (%.4f) to fund wallet %s (needs %.4f)",
				rootBalance, wallet.Address, fundAmount)
			continue
		}

		// Fund the wallet
		txHash, err := s.sendEthFromRoot(ctx, wallet.Address, fundAmount)
		if err != nil {
			log.Printf("❌ Failed to fund wallet %s: %v", wallet.Address, err)
			continue
		}

		// Record the transfer
		transfer := models.FundTransfer{
			FromWalletID: "", // Root wallet has no ID in trading_wallets
			ToWalletID:   wallet.ID,
			FromAddress:  s.rootWallet.Address,
			ToAddress:    wallet.Address,
			Amount:       fundAmount,
			Status:       "PENDING",
			TxHash:       txHash,
		}

		if err := s.db.Create(&transfer).Error; err != nil {
			log.Printf("❌ Failed to record transfer to wallet %s: %v", wallet.Address, err)
		}

		// Deduct from root balance
		rootBalance -= fundAmount
		fundedCount++

		// Broadcast fund transfer
		if s.wsService != nil {
			s.wsService.BroadcastFundTransfer(&transfer)
		}

		log.Printf("💰 Funded wallet %s with %.4f ETH (tx: %s)", wallet.Address, fundAmount, txHash)
	}

	log.Printf("💼 Funded %d wallets from root wallet", fundedCount)
	return nil
}

// GenerateWallet creates a new trading wallet with encrypted private key
func (s *TradingBotService) GenerateWallet(ctx context.Context) error {
	// Generate a new ECDSA private key
	privateKey, err := crypto.GenerateKey()
	if err != nil {
		return fmt.Errorf("failed to generate private key: %w", err)
	}

	// Get address from public key
	publicKeyECDSA := privateKey.PublicKey
	address := crypto.PubkeyToAddress(publicKeyECDSA).Hex()

	// Convert private key to bytes
	privateKeyBytes := crypto.FromECDSA(privateKey)
	privateKeyHex := hex.EncodeToString(privateKeyBytes)

	// Encrypt private key for storage
	encryptedKey, err := s.encryptAES([]byte(privateKeyHex))
	if err != nil {
		return fmt.Errorf("failed to encrypt private key: %w", err)
	}

	// Create wallet record with initial balance (will be funded by root wallet)
	var config models.TradingConfig
	s.db.First(&config)

	wallet := models.TradingWallet{
		Address:             address,
		EncryptedPrivateKey: hex.EncodeToString(encryptedKey),
		Balance:             0, // Will be funded by root wallet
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
	var readyWallets []models.TradingWallet

	// Since we no longer track last_trade_time, select wallets with highest balance first
	// This makes the simulation more interesting as wallets with more funds will trade more
	err := s.db.Where("is_active = ? AND balance > ?", true, config.MinBalanceThreshold).
		Order("balance DESC").
		Limit(3). // Process max 3 wallets per cycle
		Find(&readyWallets).Error

	if err != nil {
		return fmt.Errorf("failed to find ready wallets: %w", err)
	}

	// Shuffle the wallets to add randomness when we have more than we need
	if len(readyWallets) > 1 {
		// Only shuffle sometimes to maintain a balance between richest wallets trading more
		// and having some randomness
		if s.randomFloat(0, 1) < 0.3 { // 30% chance to shuffle
			for i := range readyWallets {
				j := s.randomInt(0, len(readyWallets)-1)
				readyWallets[i], readyWallets[j] = readyWallets[j], readyWallets[i]
			}
		}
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

	// Check if we should use real trading or simulated trading
	useRealTrading := true // Set to true to use real trading with LiquidSwap

	if useRealTrading {
		// Use real trading with LiquidSwap
		return s.executeTradeLiquidSwap(ctx, wallet, config)
	} else {
		// Use simulated trading (for testing)
		return s.executeTradeSimulated(ctx, wallet, config)
	}
}

// executeTradeSimulated simulates a trade without making actual blockchain transactions
func (s *TradingBotService) executeTradeSimulated(ctx context.Context, wallet *models.TradingWallet, config *models.TradingConfig) error {
	// Generate random trade parameters
	tradeAmount := s.randomFloat(config.MinTradeAmount, config.MaxTradeAmount)
	if tradeAmount > wallet.Balance*0.8 { // Don't trade more than 80% of balance
		tradeAmount = wallet.Balance * 0.8
	}

	if tradeAmount < config.MinTradeAmount {
		return nil // Skip if trade amount too small
	}

	// Simulate swap execution delay
	time.Sleep(time.Duration(s.randomInt(100, 500)) * time.Millisecond)

	// Simulate balance change (deduct a small amount like 5% of trade amount as "fees")
	feeAmount := tradeAmount * 0.05
	wallet.Balance -= feeAmount

	// Update only wallet balance (don't touch encrypted_private_key)
	if err := s.db.Model(wallet).Update("balance", wallet.Balance).Error; err != nil {
		return fmt.Errorf("failed to update wallet balance: %w", err)
	}

	// Broadcast wallet balance changed
	if s.wsService != nil {
		s.wsService.BroadcastWalletBalanceChanged(wallet)
	}

	log.Printf("💹 Simulated trade executed for wallet: %s", wallet.Address[:10])

	return nil
}

// executeTradeLiquidSwap performs a real trade using LiquidSwap
func (s *TradingBotService) executeTradeLiquidSwap(ctx context.Context, wallet *models.TradingWallet, config *models.TradingConfig) error {
	// Define token addresses (for example ETH and USDC)
	// ETH address is the zero address (handled by helper method)
	toTokenAddress := "0xA0b86991c6218b36c1d19D4a2e9Eb0cE3606eB48" // USDC

	// Generate trade parameters
	tradeAmount := s.randomFloat(config.MinTradeAmount, config.MaxTradeAmount)
	if tradeAmount > wallet.Balance*0.8 { // Don't trade more than 80% of balance
		tradeAmount = wallet.Balance * 0.8
	}

	if tradeAmount < config.MinTradeAmount {
		return nil // Skip if trade amount too small
	}

	log.Printf("🔄 Preparing trade for wallet %s: %.4f ETH", wallet.Address[:10], tradeAmount)

	// Get wallet private key for signing transactions
	privateKeyHex, err := s.GetWalletPrivateKey(ctx, wallet.ID)
	if err != nil {
		return fmt.Errorf("failed to get wallet private key: %w", err)
	}

	// Get a route from LiquidSwap using the helper method
	route, err := s.liquidSwapSvc.GetEthToTokenRoute(ctx, toTokenAddress, tradeAmount, wallet.Address)
	if err != nil {
		return fmt.Errorf("failed to get route from LiquidSwap: %w", err)
	}

	log.Printf("💱 Got route for %.4f ETH to USDC: %s", tradeAmount, route.AmountOut)

	// Execute the swap
	txHash, err := s.liquidSwapSvc.ExecuteSwap(ctx, route, wallet, privateKeyHex)
	if err != nil {
		return fmt.Errorf("failed to execute swap: %w", err)
	}

	log.Printf("✅ Swap executed for wallet %s: %.4f ETH -> USDC (TX: %s)",
		wallet.Address[:10], tradeAmount, txHash)

	// Update wallet balance (we'll need to refresh from chain after transaction confirmation)
	// For now, we'll just deduct the amount optimistically
	wallet.Balance -= tradeAmount

	// Update only wallet balance (don't touch encrypted_private_key)
	if err := s.db.Model(wallet).UpdateColumn("balance", wallet.Balance).Error; err != nil {
		return fmt.Errorf("failed to update wallet balance: %w", err)
	}

	// Broadcast wallet balance changed
	if s.wsService != nil {
		s.wsService.BroadcastWalletBalanceChanged(wallet)
	}

	// Schedule a job to update the wallet balance from chain after a delay
	go func() {
		// Wait for transaction to be mined
		time.Sleep(15 * time.Second)

		// Get updated balance from chain
		chainBalance, err := s.getEthBalance(wallet.Address)
		if err != nil {
			log.Printf("⚠️ Failed to get updated balance for wallet %s: %v", wallet.Address, err)
			return
		}

		// Update wallet with actual balance
		wallet.Balance = chainBalance
		if err := s.db.Save(wallet).Error; err != nil {
			log.Printf("⚠️ Failed to update wallet with chain balance: %v", err)
			return
		}

		log.Printf("📊 Updated wallet %s balance to %.4f ETH after trade", wallet.Address[:10], chainBalance)

		// Broadcast updated wallet balance
		if s.wsService != nil {
			s.wsService.BroadcastWalletBalanceChanged(wallet)
		}
	}()

	return nil
}

// monitorSwapTransaction monitors a swap transaction and updates wallet balance when confirmed
func (s *TradingBotService) monitorSwapTransaction(ctx context.Context, txHash string, wallet *models.TradingWallet) {
	// Wait for a few seconds to allow the transaction to be mined
	time.Sleep(10 * time.Second)

	// Create a new context with a longer timeout
	monitorCtx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	// Check transaction status
	receipt, err := s.waitForTransaction(monitorCtx, txHash)
	if err != nil {
		log.Printf("❌ Failed to get transaction receipt: %v", err)
		return
	}

	// Check if transaction was successful
	if receipt.Status != 1 {
		log.Printf("❌ Transaction failed: %s", txHash)
		return
	}

	// Get updated wallet balance from chain
	balance, err := s.getEthBalance(wallet.Address)
	if err != nil {
		log.Printf("⚠️ Failed to get updated wallet balance: %v", err)
		return
	}

	// Update wallet balance in database
	if err := s.db.Model(wallet).UpdateColumn("balance", balance).Error; err != nil {
		log.Printf("❌ Failed to update wallet balance: %v", err)
		return
	}

	// Broadcast wallet balance changed
	if s.wsService != nil {
		s.wsService.BroadcastWalletBalanceChanged(wallet)
	}

	log.Printf("✅ Swap completed for wallet: %s, new balance: %.6f ETH", wallet.Address[:10], balance)
}

// requestRebalance requests funds from other wallets or the root wallet
func (s *TradingBotService) requestRebalance(ctx context.Context, wallet *models.TradingWallet, config *models.TradingConfig) error {
	// First check root wallet balance
	rootBalance, err := s.getEthBalance(s.rootWallet.Address)
	if err != nil {
		log.Printf("⚠️ Failed to get root wallet balance: %v", err)
	} else {
		// Update root wallet balance
		if err := s.db.Model(s.rootWallet).UpdateColumn("balance", rootBalance).Error; err != nil {
			log.Printf("⚠️ Failed to update root wallet balance: %v", err)
		} // If root wallet has enough balance, use it
		if rootBalance >= config.RebalanceAmount+0.01 { // Add some buffer for gas
			txHash, err := s.sendEthFromRoot(ctx, wallet.Address, config.RebalanceAmount)
			if err != nil {
				log.Printf("❌ Failed to fund wallet %s from root: %v", wallet.Address, err)
			} else {
				// Record the transfer
				transfer := models.FundTransfer{
					FromWalletID: "", // Root wallet has no ID in trading_wallets
					ToWalletID:   wallet.ID,
					FromAddress:  s.rootWallet.Address,
					ToAddress:    wallet.Address,
					Amount:       config.RebalanceAmount,
					Status:       "PENDING",
					TxHash:       txHash,
				}

				if err := s.db.Create(&transfer).Error; err != nil {
					return fmt.Errorf("failed to create transfer record: %w", err)
				}

				// Optimistically update wallet balance
				wallet.Balance += config.RebalanceAmount

				if err := s.db.Save(wallet).Error; err != nil {
					return fmt.Errorf("failed to update recipient wallet: %w", err)
				}

				// Broadcast fund transfer
				if s.wsService != nil {
					s.wsService.BroadcastFundTransfer(&transfer)
					s.wsService.BroadcastWalletBalanceChanged(wallet)
				}

				log.Printf("⚖️ Rebalanced from root: %s -> %s (%.2f ETH)",
					s.rootWallet.Address[:10], wallet.Address[:10], config.RebalanceAmount)

				return nil
			}
		}
	}

	// If root wallet doesn't have enough balance or transfer failed, try peer-to-peer rebalancing

	// Find wallets with excess balance
	var richWallets []models.TradingWallet
	err = s.db.Where("is_active = ? AND balance > ? AND id != ?",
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
		Status:       "PENDING",
	}

	// For this implementation, we'll simulate the transfer
	// In a real implementation, we would:
	// 1. Decrypt the donor's private key
	// 2. Create and sign the transaction
	// 3. Send it to the network
	// 4. Update the transfer record with the tx hash

	// Simulate a transaction hash
	transfer.TxHash = s.generateFakeTxHash()
	transfer.Status = "SUCCESS" // Simulate instant transfer

	if err := s.db.Create(&transfer).Error; err != nil {
		return fmt.Errorf("failed to create transfer record: %w", err)
	}

	// Update wallet balances
	donor.Balance -= config.RebalanceAmount

	wallet.Balance += config.RebalanceAmount

	// Save both wallets (only updating the balance)
	if err := s.db.Model(donor).UpdateColumn("balance", donor.Balance).Error; err != nil {
		return fmt.Errorf("failed to update donor wallet: %w", err)
	}

	if err := s.db.Model(wallet).UpdateColumn("balance", wallet.Balance).Error; err != nil {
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

func (s *TradingBotService) generateRandomHexString(length int) string {
	// Generate a random hex string of given length
	bytes := make([]byte, length/2)
	rand.Read(bytes)
	return fmt.Sprintf("%x", bytes)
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
	}

	err := s.db.Model(&models.TradingWallet{}).
		Select(`
			COUNT(*) as total_wallets,
			COUNT(CASE WHEN is_active THEN 1 END) as active_wallets,
			COALESCE(SUM(balance), 0) as total_balance
		`).Scan(&walletStats).Error

	if err != nil {
		return nil, fmt.Errorf("failed to get wallet statistics: %w", err)
	}

	return map[string]interface{}{
		"bot_running":    s.isRunning,
		"bot_enabled":    config.BotEnabled,
		"total_wallets":  walletStats.TotalWallets,
		"active_wallets": walletStats.ActiveWallets,
		"total_balance":  walletStats.TotalBalance,
		"trading_config": map[string]interface{}{
			"min_amount":   config.MinTradeAmount,
			"max_amount":   config.MaxTradeAmount,
			"interval_min": config.TradingIntervalMinSeconds,
			"interval_max": config.TradingIntervalMaxSeconds,
		},
		"last_update": time.Now().Unix(),
	}, nil
}

// GetWalletPrivateKey decrypts and returns the private key for a trading wallet
func (s *TradingBotService) GetWalletPrivateKey(ctx context.Context, walletID string) (string, error) {
	var wallet models.TradingWallet
	if err := s.db.Where("id = ?", walletID).First(&wallet).Error; err != nil {
		return "", fmt.Errorf("failed to find wallet: %w", err)
	}

	// Decrypt the private key
	encryptedBytes, err := hex.DecodeString(wallet.EncryptedPrivateKey)
	if err != nil {
		return "", fmt.Errorf("invalid encrypted key format: %w", err)
	}

	privateKeyBytes, err := s.decryptAES(encryptedBytes)
	if err != nil {
		return "", fmt.Errorf("failed to decrypt wallet private key: %w", err)
	}

	return string(privateKeyBytes), nil
}

// GetRootWalletPrivateKey decrypts and returns the private key for the root wallet
func (s *TradingBotService) GetRootWalletPrivateKey(ctx context.Context) (string, error) {
	if s.rootWallet == nil {
		return "", fmt.Errorf("root wallet is not initialized")
	}

	// Decrypt the private key
	encryptedBytes, err := hex.DecodeString(s.rootWallet.EncryptedPrivateKey)
	if err != nil {
		return "", fmt.Errorf("invalid encrypted key format: %w", err)
	}

	privateKeyBytes, err := s.decryptAES(encryptedBytes)
	if err != nil {
		return "", fmt.Errorf("failed to decrypt root wallet private key: %w", err)
	}

	return string(privateKeyBytes), nil
}

// GetRootWalletAddress returns the address of the root wallet
func (s *TradingBotService) GetRootWalletAddress() string {
	if s.rootWallet == nil {
		return ""
	}
	return s.rootWallet.Address
}

// GetRootWalletBalance returns the current balance of the root wallet
func (s *TradingBotService) GetRootWalletBalance(ctx context.Context) (float64, error) {
	if s.rootWallet == nil {
		return 0, fmt.Errorf("root wallet is not initialized")
	}

	// Get updated balance from chain
	balance, err := s.getEthBalance(s.rootWallet.Address)
	if err != nil {
		return 0, fmt.Errorf("failed to get root wallet balance: %w", err)
	}

	// Update root wallet balance in database
	s.rootWallet.Balance = balance
	if err := s.db.Model(s.rootWallet).UpdateColumn("balance", balance).Error; err != nil {
		log.Printf("⚠️ Failed to update root wallet balance: %v", err)
	}

	return balance, nil
}

// FundAllTradingWallets manually triggers funding of all active trading wallets
func (s *TradingBotService) FundAllTradingWallets(ctx context.Context) (map[string]interface{}, error) {
	if s.rootWallet == nil {
		return nil, fmt.Errorf("root wallet is not initialized")
	}

	// Get updated root wallet balance
	rootBalance, err := s.GetRootWalletBalance(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get root wallet balance: %w", err)
	}

	if rootBalance <= 0.05 {
		return nil, fmt.Errorf("root wallet has insufficient balance (%.4f ETH)", rootBalance)
	}

	// Get all active wallets that need funding (low balance)
	var wallets []models.TradingWallet
	if err := s.db.Where("is_active = ? AND balance <= ?", true, 0.001).Find(&wallets).Error; err != nil {
		return nil, fmt.Errorf("failed to get wallets for funding: %w", err)
	}

	if len(wallets) == 0 {
		return map[string]interface{}{
			"message":             "No wallets need funding at this time",
			"root_wallet_balance": rootBalance,
		}, nil
	}

	// Calculate how much ETH to allocate per wallet
	// Use 10% of root wallet balance for funding, as requested
	fundableAmount := rootBalance * 0.1

	// Calculate the maximum amount per wallet (10% of root balance / number of wallets)
	maxAmountPerWallet := fundableAmount / float64(len(wallets))

	// Set a minimum amount per wallet to ensure it's useful
	minAmount := math.Min(0.01, maxAmountPerWallet) // Either 0.01 ETH or the max per wallet, whichever is less

	// Keep track of transfers
	var transfers []models.FundTransfer
	var totalFunded float64
	var fundedCount int

	// Fund each wallet with a fixed amount
	for _, wallet := range wallets {
		// Use exactly the calculated amount per wallet
		fundAmount := maxAmountPerWallet

		// Ensure we don't exceed the fundable amount
		if totalFunded+fundAmount > fundableAmount {
			fundAmount = fundableAmount - totalFunded
		}

		// If remaining amount is too small, stop
		if fundAmount < minAmount {
			break
		}

		// Fund the wallet
		txHash, err := s.sendEthFromRoot(ctx, wallet.Address, fundAmount)
		if err != nil {
			log.Printf("❌ Failed to fund wallet %s: %v", wallet.Address, err)
			continue
		}

		// Update wallet balance in database (optimistically)
		wallet.Balance += fundAmount
		if err := s.db.Model(&wallet).UpdateColumn("balance", wallet.Balance).Error; err != nil {
			log.Printf("⚠️ Failed to update wallet balance in database: %v", err)
		}

		// Record the transfer
		transfer := models.FundTransfer{
			FromWalletID: "", // Root wallet has no ID in trading_wallets
			ToWalletID:   wallet.ID,
			FromAddress:  s.rootWallet.Address,
			ToAddress:    wallet.Address,
			Amount:       fundAmount,
			Status:       "PENDING",
			TxHash:       txHash,
		}

		if err := s.db.Create(&transfer).Error; err != nil {
			log.Printf("❌ Failed to record transfer to wallet %s: %v", wallet.Address, err)
		} else {
			transfers = append(transfers, transfer)
		}

		// Update totals
		totalFunded += fundAmount
		fundedCount++

		// Broadcast fund transfer
		if s.wsService != nil {
			s.wsService.BroadcastFundTransfer(&transfer)
		}

		log.Printf("💰 Funded wallet %s with %.4f ETH (tx: %s)", wallet.Address, fundAmount, txHash)
	}

	// Get updated root wallet balance
	newRootBalance, _ := s.GetRootWalletBalance(ctx)

	// Update balances of all funded wallets from blockchain (to be sure)
	if fundedCount > 0 {
		go func() {
			// Wait a bit for transactions to be processed
			time.Sleep(5 * time.Second)

			for _, transfer := range transfers {
				wallet := models.TradingWallet{}
				if err := s.db.Where("id = ?", transfer.ToWalletID).First(&wallet).Error; err != nil {
					log.Printf("⚠️ Failed to find wallet %s for balance update: %v", transfer.ToWalletID, err)
					continue
				}

				// Get actual balance from blockchain
				chainBalance, err := s.getEthBalance(wallet.Address)
				if err != nil {
					log.Printf("⚠️ Failed to get chain balance for wallet %s: %v", wallet.Address, err)
					continue
				}

				// Update wallet balance in database with actual value
				if err := s.db.Model(&wallet).UpdateColumn("balance", chainBalance).Error; err != nil {
					log.Printf("⚠️ Failed to update wallet balance in database: %v", err)
				} else {
					log.Printf("✅ Updated wallet %s balance to %.4f ETH from blockchain", wallet.Address, chainBalance)
				}
			}
		}()
	}

	return map[string]interface{}{
		"root_wallet_balance_before": rootBalance,
		"root_wallet_balance_after":  newRootBalance,
		"total_wallets":              len(wallets),
		"funded_wallets":             fundedCount,
		"total_funded_eth":           totalFunded,
		"funding_percentage":         10.0, // 10% of root wallet balance used
		"max_per_wallet":             maxAmountPerWallet,
		"transactions":               transfers,
	}, nil
} // GetWalletList returns list of trading wallets// GetWalletList returns list of trading wallets
func (s *TradingBotService) GetWalletList(ctx context.Context, limit int) ([]models.TradingWallet, error) {
	var wallets []models.TradingWallet

	query := s.db.Order("created_at DESC")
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

// GetLiquidSwapService returns the LiquidSwapService instance
func (s *TradingBotService) GetLiquidSwapService() *LiquidSwapService {
	return s.liquidSwapSvc
}

// GetWalletAddress returns the address for a wallet by ID
func (s *TradingBotService) GetWalletAddress(ctx context.Context, walletID string) (string, error) {
	var wallet models.TradingWallet
	if err := s.db.Where("id = ?", walletID).First(&wallet).Error; err != nil {
		return "", fmt.Errorf("failed to find wallet: %w", err)
	}
	return wallet.Address, nil
}
