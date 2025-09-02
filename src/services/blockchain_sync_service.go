package service

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/purro-wallet/purro-core/src/constants"
	"github.com/purro-wallet/purro-core/src/dtos"
	"github.com/purro-wallet/purro-core/src/infrastructure/api"
	"github.com/purro-wallet/purro-core/src/infrastructure/database"
	"github.com/purro-wallet/purro-core/src/models"
	"gorm.io/gorm"
)

// BlockchainSyncService handles syncing blockchain data to database
type BlockchainSyncService struct {
	etherscanAPI     *api.EtherscanAPI
	geckoTerminalAPI *api.GeckoTerminalAPI
	db               *gorm.DB
}

// NewBlockchainSyncService creates a new BlockchainSyncService
func NewBlockchainSyncService(etherscanAPI *api.EtherscanAPI) *BlockchainSyncService {
	return &BlockchainSyncService{
		etherscanAPI:     etherscanAPI,
		geckoTerminalAPI: api.NewGeckoTerminalAPI(),
		db:               database.GetDB(),
	}
}

// SyncBlockchainData syncs new blockchain data (called by cronjob every minute)
func (s *BlockchainSyncService) SyncBlockchainData(ctx context.Context) error {
	// Step 1: Check if sync is already in progress
	var syncStatus models.SyncStatus
	result := s.db.First(&syncStatus)
	if result.Error != nil {
		if result.Error == gorm.ErrRecordNotFound {
			// Initialize sync status
			syncStatus = models.SyncStatus{
				LastSyncedBlock: 12290000, // Start from a reasonable block
				SyncInProgress:  false,
			}
			s.db.Create(&syncStatus)
		} else {
			return fmt.Errorf("failed to get sync status: %w", result.Error)
		}
	}

	// Prevent concurrent syncs
	if syncStatus.SyncInProgress {
		return nil
	}

	// Step 2: Set sync in progress
	s.db.Model(&syncStatus).Updates(map[string]interface{}{
		"sync_in_progress": true,
		"error_message":    "",
	})

	defer func() {
		// Always reset sync in progress flag
		s.db.Model(&syncStatus).Update("sync_in_progress", false)
	}()

	// Step 3: Get latest block number
	latestBlock, err := s.etherscanAPI.GetLatestBlockNumber()
	if err != nil {
		errorMsg := fmt.Sprintf("Failed to get latest block: %v", err)
		s.db.Model(&syncStatus).Update("error_message", errorMsg)
		return fmt.Errorf("%s", errorMsg)
	}

	// Step 4: Calculate sync range (limit to max 500 blocks per sync to avoid timeouts)
	fromBlock := syncStatus.LastSyncedBlock + 1
	toBlock := latestBlock
	if toBlock-fromBlock > 500 {
		toBlock = fromBlock + 500
	}

	if fromBlock > latestBlock {
		s.db.Model(&syncStatus).Update("current_block", latestBlock)
		return nil // Already up to date, no log needed
	}

	fmt.Printf("🔍 Syncing blocks %d to %d...\n", fromBlock, toBlock)

	// Step 5: Get token transfers in range
	transfers, err := s.etherscanAPI.GetAllTokenTransfersInRange(fromBlock, toBlock)
	if err != nil {
		errorMsg := fmt.Sprintf("Failed to get transfers: %v", err)
		s.db.Model(&syncStatus).Update("error_message", errorMsg)
		return fmt.Errorf("%s", errorMsg)
	}

	// Step 6: Process transfers and detect swaps
	swapsDetected := s.processTransfers(transfers.Result)

	// Step 7: Update user trading activities (aggregate daily data)
	err = s.updateUserTradingActivities()
	if err != nil {
		errorMsg := fmt.Sprintf("Failed to update user activities: %v", err)
		s.db.Model(&syncStatus).Update("error_message", errorMsg)
		return fmt.Errorf("%s", errorMsg)
	}

	// Step 8: Update sync status
	s.db.Model(&syncStatus).Updates(map[string]interface{}{
		"last_synced_block": toBlock,
		"current_block":     latestBlock,
		"transfers_found":   len(transfers.Result),
		"swaps_detected":    swapsDetected,
		"error_message":     "",
	})

	return nil
}

// processTransfers analyzes transfers and saves swap transactions
func (s *BlockchainSyncService) processTransfers(transfers []dtos.TokenTransferEvent) int {
	// Group transfers by transaction hash
	txGroups := make(map[string][]dtos.TokenTransferEvent)
	for _, transfer := range transfers {
		txGroups[transfer.Hash] = append(txGroups[transfer.Hash], transfer)
	}

	swapsDetected := 0
	for txHash, txTransfers := range txGroups {
		// Detect potential users in this transaction
		userAddresses := s.findUsersInTransaction(txTransfers)

		for _, userAddr := range userAddresses {
			swap := s.detectSwapFromTransfers(txTransfers, userAddr, txHash)
			if swap != nil {
				// Save swap transaction to database
				dbSwap := &models.SwapTransaction{
					UserAddress: swap.UserAddress,
					TxHash:      swap.Hash,
					BlockNumber: swap.BlockNumber,
					Timestamp:   swap.Timestamp,
					FromToken:   swap.TokenInAddress,
					ToToken:     swap.TokenOutAddress,
					FromSymbol:  swap.TokenInSymbol,
					ToSymbol:    swap.TokenOutSymbol,
					AmountIn:    swap.AmountIn,
					AmountOut:   swap.AmountOut,
					VolumeUSD:   swap.VolumeUSD,
					DEXRouter:   swap.DEXAddress,
					DEXName:     swap.DEXName,
				}

				// Use GORM's FirstOrCreate to handle duplicates by tx_hash only
				result := s.db.Where("tx_hash = ?", dbSwap.TxHash).FirstOrCreate(&dbSwap)

				if result.Error == nil && result.RowsAffected > 0 {
					swapsDetected++
				}
			}
		}
	}

	return swapsDetected
}

// findUsersInTransaction identifies potential user addresses (exclude DEX routers)
func (s *BlockchainSyncService) findUsersInTransaction(transfers []dtos.TokenTransferEvent) []string {
	addressMap := make(map[string]bool)
	var users []string

	for _, transfer := range transfers {
		// Check 'from' address
		if !constants.IsDEXRouter(transfer.From) && !addressMap[transfer.From] {
			addressMap[transfer.From] = true
			users = append(users, transfer.From)
		}

		// Check 'to' address
		if !constants.IsDEXRouter(transfer.To) && !addressMap[transfer.To] {
			addressMap[transfer.To] = true
			users = append(users, transfer.To)
		}
	}

	return users
}

// detectSwapFromTransfers detects if a user made a swap in a transaction
func (s *BlockchainSyncService) detectSwapFromTransfers(transfers []dtos.TokenTransferEvent, userAddress string, txHash string) *dtos.SwapTransactionDTO {
	var tokenOut, tokenIn *dtos.TokenTransferEvent

	// Look for pattern: User sends Token A, User receives Token B
	for i := range transfers {
		transfer := &transfers[i]

		// User sending token (Token In)
		if strings.EqualFold(transfer.From, userAddress) && constants.IsDEXRouter(transfer.To) {
			tokenIn = transfer
		}

		// User receiving token (Token Out)
		if strings.EqualFold(transfer.To, userAddress) && constants.IsDEXRouter(transfer.From) {
			tokenOut = transfer
		}
	}

	// Valid swap: user sends one token and receives a different token
	if tokenIn != nil && tokenOut != nil &&
		!strings.EqualFold(tokenIn.ContractAddress, tokenOut.ContractAddress) {

		blockNum, _ := strconv.ParseInt(tokenIn.BlockNumber, 10, 64)
		timestamp, _ := strconv.ParseInt(tokenIn.TimeStamp, 10, 64)

		// Get DEX info
		dexRouter, _ := constants.GetDEXRouter(tokenIn.To)

		return &dtos.SwapTransactionDTO{
			Hash:            txHash,
			BlockNumber:     blockNum,
			UserAddress:     userAddress,
			DEXAddress:      tokenIn.To,
			DEXName:         dexRouter.Name,
			TokenInAddress:  tokenIn.ContractAddress,
			TokenOutAddress: tokenOut.ContractAddress,
			TokenInSymbol:   tokenIn.TokenSymbol,
			TokenOutSymbol:  tokenOut.TokenSymbol,
			AmountIn:        tokenIn.Value,
			AmountOut:       tokenOut.Value,
			VolumeUSD:       s.estimateVolumeUSD(tokenIn, tokenOut),
			Timestamp:       timestamp, // Use Unix timestamp directly
		}
	}

	return nil
}

// estimateVolumeUSD estimates USD volume using GeckoTerminal API
func (s *BlockchainSyncService) estimateVolumeUSD(tokenIn, tokenOut *dtos.TokenTransferEvent) float64 {
	// Parse token amounts
	amountIn := s.parseTokenAmount(tokenIn.Value)
	amountOut := s.parseTokenAmount(tokenOut.Value)

	// Get token prices from GeckoTerminal
	priceIn := s.geckoTerminalAPI.GetTokenPriceWithFallback(tokenIn.ContractAddress)
	priceOut := s.geckoTerminalAPI.GetTokenPriceWithFallback(tokenOut.ContractAddress)

	// Calculate USD values
	valueIn := amountIn * priceIn
	valueOut := amountOut * priceOut

	// Use the larger of the two values (more conservative estimate)
	if valueIn > valueOut {
		return valueIn
	}
	return valueOut
}

// parseTokenAmount converts token amount string to float (handles decimals)
func (s *BlockchainSyncService) parseTokenAmount(value string) float64 {
	if amount, err := strconv.ParseFloat(value, 64); err == nil {
		// Assume 18 decimals for most ERC-20 tokens
		return amount / 1e18
	}
	return 0.0
}

// updateUserTradingActivities aggregates swap data into hourly user activities
func (s *BlockchainSyncService) updateUserTradingActivities() error {
	// Find all unprocessed hours from swap_transactions
	type HourData struct {
		Hour int64 `gorm:"column:hour"`
	}
	var unprocessedHours []HourData
	err := s.db.Raw(`
		SELECT DISTINCT (timestamp - timestamp % 3600) as hour
		FROM swap_transactions 
		WHERE (timestamp - timestamp % 3600) NOT IN (
			SELECT DISTINCT hour FROM user_trading_activities
		)
		ORDER BY hour
	`).Scan(&unprocessedHours).Error

	if err != nil {
		return fmt.Errorf("failed to find unprocessed hours: %w", err)
	}

	if len(unprocessedHours) == 0 {
		// No new hours to process
		return nil
	}

	fmt.Printf("📈 Processing %d unprocessed hours\n", len(unprocessedHours))

	// Process each unprocessed hour
	for _, hourData := range unprocessedHours {
		err := s.processHourlyData(hourData.Hour)
		if err != nil {
			t := time.Unix(hourData.Hour, 0)
			return fmt.Errorf("failed to process hour %s: %w", t.Format("2006-01-02 15:04"), err)
		}
	}

	return nil
}

// processHourlyData processes trading data for a specific hour
func (s *BlockchainSyncService) processHourlyData(hourTimestamp int64) error {
	// Query this hour's swaps grouped by user
	type UserHourlyStats struct {
		UserAddress      string  `gorm:"column:user_address"`
		TransactionCount int     `gorm:"column:transaction_count"`
		TotalVolumeUSD   float64 `gorm:"column:total_volume_usd"`
		UniqueTokens     int     `gorm:"column:unique_tokens"`
	}

	var userStats []UserHourlyStats
	err := s.db.Raw(`
		SELECT 
			user_address,
			COUNT(*) as transaction_count,
			COALESCE(SUM(volume_usd), 0) as total_volume_usd,
			COUNT(DISTINCT from_token) + COUNT(DISTINCT to_token) as unique_tokens
		FROM swap_transactions 
		WHERE timestamp >= ? AND timestamp < ?
		GROUP BY user_address
	`, hourTimestamp, hourTimestamp+3600).Scan(&userStats).Error

	if err != nil {
		t := time.Unix(hourTimestamp, 0)
		return fmt.Errorf("failed to query user stats for hour %s: %w", t.Format("2006-01-02 15:04"), err)
	}

	// Update or create user trading activities
	if len(userStats) > 0 {
		t := time.Unix(hourTimestamp, 0)
		fmt.Printf("� Processing hour %s: %d users found\n", t.Format("2006-01-02 15:04"), len(userStats))
	}

	for _, stat := range userStats {
		// Calculate points
		volumePoints := int(stat.TotalVolumeUSD * 0.1)   // 0.1 pts per $1
		transactionPoints := stat.TransactionCount * 100 // 100 pts per tx
		tokenPoints := stat.UniqueTokens * 25            // 25 pts per unique token
		totalPoints := volumePoints + transactionPoints + tokenPoints

		activity := models.UserTradingActivity{
			Address:           stat.UserAddress,
			Hour:              hourTimestamp,
			TotalVolumeUSD:    stat.TotalVolumeUSD,
			TransactionCount:  stat.TransactionCount,
			UniqueTokens:      stat.UniqueTokens,
			Points:            totalPoints,
			VolumePoints:      volumePoints,
			TransactionPoints: transactionPoints,
			TokenPoints:       tokenPoints,
		}

		// Use GORM's FirstOrCreate to handle duplicates
		s.db.Where("address = ? AND hour = ?", activity.Address, activity.Hour).
			Assign(map[string]interface{}{
				"total_volume_usd":   activity.TotalVolumeUSD,
				"transaction_count":  activity.TransactionCount,
				"unique_tokens":      activity.UniqueTokens,
				"points":             activity.Points,
				"volume_points":      activity.VolumePoints,
				"transaction_points": activity.TransactionPoints,
				"token_points":       activity.TokenPoints,
			}).FirstOrCreate(&activity)
	}

	return nil
}

// GetSyncStatus returns current sync status
func (s *BlockchainSyncService) GetSyncStatus(ctx context.Context) (*models.SyncStatus, error) {
	var syncStatus models.SyncStatus
	result := s.db.First(&syncStatus)
	if result.Error != nil {
		return nil, result.Error
	}
	return &syncStatus, nil
}
