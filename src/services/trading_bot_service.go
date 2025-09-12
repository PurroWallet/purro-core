package service

import (
	"context"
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

	service := &TradingBotService{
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

	// Initialize root wallet
	if err := service.initRootWallet(context.Background()); err != nil {
		log.Fatalf("Failed to initialize root wallet: %v", err)
	}

	return service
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

	if rootBalance <= 0.01 {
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
