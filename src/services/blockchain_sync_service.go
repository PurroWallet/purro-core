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
	etherscanAPI *api.EtherscanAPI
	db           *gorm.DB
}

// NewBlockchainSyncService creates a new BlockchainSyncService
func NewBlockchainSyncService(etherscanAPI *api.EtherscanAPI) *BlockchainSyncService {
	return &BlockchainSyncService{
		etherscanAPI: etherscanAPI,
		db:           database.GetDB(),
	}
}

// SyncBlockchainData syncs new blockchain data (called by cronjob every minute)
func (s *BlockchainSyncService) SyncBlockchainData(ctx context.Context) error {
	fmt.Println("🔄 Starting blockchain sync...")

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
		fmt.Println("⏸️ Sync already in progress, skipping...")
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

	fmt.Printf("📊 Current block: %d, Last synced: %d\n", latestBlock, syncStatus.LastSyncedBlock)

	// Step 4: Calculate sync range (limit to max 500 blocks per sync to avoid timeouts)
	fromBlock := syncStatus.LastSyncedBlock + 1
	toBlock := latestBlock
	if toBlock-fromBlock > 500 {
		toBlock = fromBlock + 500
	}

	if fromBlock > latestBlock {
		fmt.Println("✅ Already up to date!")
		s.db.Model(&syncStatus).Update("current_block", latestBlock)
		return nil
	}

	fmt.Printf("🔍 Syncing blocks %d to %d...\n", fromBlock, toBlock)

	// Step 5: Get token transfers in range
	transfers, err := s.etherscanAPI.GetAllTokenTransfersInRange(fromBlock, toBlock)
	if err != nil {
		errorMsg := fmt.Sprintf("Failed to get transfers: %v", err)
		s.db.Model(&syncStatus).Update("error_message", errorMsg)
		return fmt.Errorf("%s", errorMsg)
	}

	fmt.Printf("📥 Found %d token transfers\n", len(transfers.Result))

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

	fmt.Printf("✅ Sync complete! Processed %d transfers, detected %d swaps\n", len(transfers.Result), swapsDetected)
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

				// Use GORM's OnConflict to handle duplicates
				result := s.db.Where("tx_hash = ? AND user_address = ?", dbSwap.TxHash, dbSwap.UserAddress).
					FirstOrCreate(dbSwap)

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
			Timestamp:       time.Unix(timestamp, 0),
		}
	}

	return nil
}

// estimateVolumeUSD estimates USD volume (simplified calculation)
func (s *BlockchainSyncService) estimateVolumeUSD(tokenIn, tokenOut *dtos.TokenTransferEvent) float64 {
	// Simplified volume estimation based on well-known tokens
	// In production, you'd use a price oracle or CoinGecko API

	// Check if either token is a stablecoin (USDT, USDC, DAI)
	stablecoins := map[string]bool{
		"USDT": true,
		"USDC": true,
		"DAI":  true,
		"BUSD": true,
	}

	if stablecoins[tokenIn.TokenSymbol] {
		// If input is stablecoin, parse amount
		if amount, err := strconv.ParseFloat(tokenIn.Value, 64); err == nil {
			return amount / 1e18 // Assume 18 decimals
		}
	}

	if stablecoins[tokenOut.TokenSymbol] {
		// If output is stablecoin, parse amount
		if amount, err := strconv.ParseFloat(tokenOut.Value, 64); err == nil {
			return amount / 1e18 // Assume 18 decimals
		}
	}

	// For other tokens, use rough estimation
	// This should be replaced with actual price data
	return 100.0 // Placeholder volume
}

// updateUserTradingActivities aggregates swap data into daily user activities
func (s *BlockchainSyncService) updateUserTradingActivities() error {
	fmt.Println("📊 Updating user trading activities...")

	// Get today's date
	today := time.Now().Truncate(24 * time.Hour)

	// Query today's swaps grouped by user
	type UserDailyStats struct {
		UserAddress      string  `gorm:"column:user_address"`
		TransactionCount int     `gorm:"column:transaction_count"`
		TotalVolumeUSD   float64 `gorm:"column:total_volume_usd"`
		UniqueTokens     int     `gorm:"column:unique_tokens"`
	}

	var userStats []UserDailyStats
	err := s.db.Raw(`
		SELECT 
			user_address,
			COUNT(*) as transaction_count,
			COALESCE(SUM(volume_usd), 0) as total_volume_usd,
			COUNT(DISTINCT from_token) + COUNT(DISTINCT to_token) as unique_tokens
		FROM swap_transactions 
		WHERE DATE(timestamp) = DATE(?)
		GROUP BY user_address
	`, today).Scan(&userStats).Error

	if err != nil {
		return fmt.Errorf("failed to query user stats: %w", err)
	}

	fmt.Printf("📈 Updating activities for %d users\n", len(userStats))

	// Update or create user trading activities
	for _, stat := range userStats {
		// Calculate points
		volumePoints := int(stat.TotalVolumeUSD * 0.1)   // 0.1 pts per $1
		transactionPoints := stat.TransactionCount * 100 // 100 pts per tx
		tokenPoints := stat.UniqueTokens * 25            // 25 pts per unique token
		totalPoints := volumePoints + transactionPoints + tokenPoints

		activity := models.UserTradingActivity{
			Address:           stat.UserAddress,
			Date:              today,
			TotalVolumeUSD:    stat.TotalVolumeUSD,
			TransactionCount:  stat.TransactionCount,
			UniqueTokens:      stat.UniqueTokens,
			Points:            totalPoints,
			VolumePoints:      volumePoints,
			TransactionPoints: transactionPoints,
			TokenPoints:       tokenPoints,
		}

		// Use GORM's OnConflict to update existing records
		s.db.Where("address = ? AND date = ?", activity.Address, activity.Date).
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
