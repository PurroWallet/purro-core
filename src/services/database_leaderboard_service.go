package service

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/purro-wallet/purro-core/src/dtos"
	"github.com/purro-wallet/purro-core/src/infrastructure/database"
	"github.com/purro-wallet/purro-core/src/models"
	"gorm.io/gorm"
)

// DatabaseLeaderboardService handles leaderboard calculations from database
type DatabaseLeaderboardService struct {
	db          *gorm.DB
	pointSystem dtos.PointSystem
}

// NewDatabaseLeaderboardService creates a new DatabaseLeaderboardService
func NewDatabaseLeaderboardService() *DatabaseLeaderboardService {
	return &DatabaseLeaderboardService{
		db: database.GetDB(),
		pointSystem: dtos.PointSystem{
			VolumeMultiplier:  0.1, // 0.1 pts per $1 volume
			TransactionPoints: 100, // 100 pts per transaction
			UniqueTokenPoints: 25,  // 25 pts per unique token
		},
	}
}

// GetLeaderboard gets trader leaderboard with ranking from database
func (s *DatabaseLeaderboardService) GetLeaderboard(ctx context.Context, req *dtos.LeaderboardRequest) (*dtos.LeaderboardResponse, error) {
	// Validate inputs
	if req.Timeframe != "1h" && req.Timeframe != "12h" && req.Timeframe != "24h" && req.Timeframe != "7d" {
		req.Timeframe = "24h"
	}
	if req.Page < 1 {
		req.Page = 1
	}
	if req.Limit < 1 || req.Limit > 50 {
		req.Limit = 10
	}

	// Calculate date range
	var startTimestamp int64
	endTimestamp := time.Now().Unix()

	// If timestamp filters are provided, use them
	if req.StartTimestamp > 0 {
		startTimestamp = req.StartTimestamp
	} else {
		// Default timeframe-based calculation
		now := time.Now().Unix()
		switch req.Timeframe {
		case "1h":
			startTimestamp = now - (60 * 60) // 1 hour ago in seconds
		case "12h":
			startTimestamp = now - (12 * 60 * 60) // 12 hours ago in seconds
		case "24h":
			startTimestamp = now - (24 * 60 * 60) // 24 hours ago in seconds
		case "7d":
			startTimestamp = now - (7 * 24 * 60 * 60) // 7 days ago in seconds
		default:
			startTimestamp = now - (24 * 60 * 60) // Default to 24h
		}
	}

	// If end time is provided, use it
	if req.EndTimestamp > 0 {
		endTimestamp = req.EndTimestamp
	}

	startDate := time.Unix(startTimestamp, 0)
	endDate := time.Unix(endTimestamp, 0)
	fmt.Printf("📊 Getting leaderboard for period %s to %s\n",
		startDate.Format("2006-01-02 15:04:05"), endDate.Format("2006-01-02 15:04:05"))

	// Query aggregated data from database
	type UserRankingData struct {
		Address           string  `gorm:"column:address"`
		TotalVolumeUSD    float64 `gorm:"column:total_volume_usd"`
		TotalTransactions int     `gorm:"column:total_transactions"`
		TotalUniqueTokens int     `gorm:"column:total_unique_tokens"`
	}

	var userRankings []UserRankingData

	query := s.db.Table("user_trading_activities").
		Select(`
			address,
			SUM(total_volume_usd) as total_volume_usd,
			SUM(transaction_count) as total_transactions,
			MAX(unique_tokens) as total_unique_tokens
		`).
		Where("hour >= ? AND hour <= ?", startTimestamp, endTimestamp).
		Group("address")

	// Apply filters (need to use HAVING because we use aggregation)
	if req.MinVolume > 0 {
		query = query.Having("COALESCE(SUM(volume_usd), 0) >= ?", req.MinVolume)
	}
	if req.MinTransactions > 0 {
		query = query.Having("COUNT(*) >= ?", req.MinTransactions)
	}

	// Execute query first, then calculate points and sort
	err := query.Find(&userRankings).Error
	if err != nil {
		return nil, fmt.Errorf("failed to query leaderboard: %w", err)
	}

	fmt.Printf("📈 Found %d traders for leaderboard\n", len(userRankings))

	// Convert to DTOs, calculate points, and assign ranks
	var rankings []dtos.TraderRanking
	for _, user := range userRankings {
		// Calculate points using point system
		volumePoints := int(user.TotalVolumeUSD * s.pointSystem.VolumeMultiplier)
		transactionPoints := user.TotalTransactions * s.pointSystem.TransactionPoints
		tokenPoints := user.TotalUniqueTokens * s.pointSystem.UniqueTokenPoints
		totalPoints := volumePoints + transactionPoints + tokenPoints

		rankings = append(rankings, dtos.TraderRanking{
			Rank:         0, // Will be assigned after sorting
			Address:      user.Address,
			Points:       totalPoints,
			VolumeUSD:    user.TotalVolumeUSD,
			Transactions: user.TotalTransactions,
			Tokens:       user.TotalUniqueTokens,
		})
	}

	// Sort by points descending
	sort.Slice(rankings, func(i, j int) bool {
		return rankings[i].Points > rankings[j].Points
	})

	// Assign ranks
	for i := range rankings {
		rankings[i].Rank = i + 1
	}

	// Apply pagination
	totalRecords := len(rankings)
	startIdx := (req.Page - 1) * req.Limit
	endIdx := startIdx + req.Limit

	if startIdx >= totalRecords {
		rankings = []dtos.TraderRanking{}
	} else if endIdx > totalRecords {
		rankings = rankings[startIdx:]
	} else {
		rankings = rankings[startIdx:endIdx]
	}

	// Build pagination info
	totalPages := (totalRecords + req.Limit - 1) / req.Limit
	pagination := dtos.PaginationInfo{
		Page:       req.Page,
		Limit:      req.Limit,
		TotalPages: totalPages,
		HasNext:    req.Page < totalPages,
		HasPrev:    req.Page > 1,
	}

	// Get sync info for countdown timer
	syncInfo, err := s.getSyncInfo()
	if err != nil {
		// If sync info fails, use default values
		syncInfo = dtos.SyncInfo{
			LastSyncTime:    time.Now().Add(-1 * time.Minute).Unix(),
			NextSyncTime:    time.Now().Add(1 * time.Minute).Unix(),
			SecondsToNext:   60,
			SyncInProgress:  false,
			LastSyncedBlock: 0,
			CurrentBlock:    0,
		}
	}

	return &dtos.LeaderboardResponse{
		Timeframe:  req.Timeframe,
		Rankings:   rankings,
		Pagination: pagination,
		SyncInfo:   syncInfo,
	}, nil
}

// getSyncInfo retrieves sync status and calculates next sync countdown
func (s *DatabaseLeaderboardService) getSyncInfo() (dtos.SyncInfo, error) {
	var syncStatus models.SyncStatus
	err := s.db.First(&syncStatus).Error
	if err != nil {
		return dtos.SyncInfo{}, fmt.Errorf("failed to get sync status: %w", err)
	}

	now := time.Now().Unix()
	// LastSyncTime is now stored as Unix timestamp
	lastSyncTime := syncStatus.LastSyncTime
	nextSyncTime := lastSyncTime + 60 // Add 60 seconds (1 minute)
	secondsToNext := int(nextSyncTime - now)

	// If next sync is overdue, set to 0
	if secondsToNext < 0 {
		secondsToNext = 0
		nextSyncTime = now
	}

	return dtos.SyncInfo{
		LastSyncTime:    lastSyncTime,
		NextSyncTime:    nextSyncTime,
		SecondsToNext:   secondsToNext,
		SyncInProgress:  syncStatus.SyncInProgress,
		LastSyncedBlock: syncStatus.LastSyncedBlock,
		CurrentBlock:    syncStatus.CurrentBlock,
	}, nil
}

// GetTraderDetail gets detailed information for a specific trader from database
func (s *DatabaseLeaderboardService) GetTraderDetail(ctx context.Context, address string, req *dtos.LeaderboardRequest) (*dtos.TraderDetailResponse, error) {
	// Validate timeframe
	if req.Timeframe != "1h" && req.Timeframe != "12h" && req.Timeframe != "24h" && req.Timeframe != "7d" {
		req.Timeframe = "24h"
	}

	// Calculate date range
	var startTimestamp int64
	endTimestamp := time.Now().Unix()

	// If timestamp filters are provided, use them
	if req.StartTimestamp > 0 {
		startTimestamp = req.StartTimestamp
	} else {
		// Default timeframe-based calculation
		now := time.Now().Unix()
		switch req.Timeframe {
		case "1h":
			startTimestamp = now - (60 * 60) // 1 hour ago in seconds
		case "12h":
			startTimestamp = now - (12 * 60 * 60) // 12 hours ago in seconds
		case "24h":
			startTimestamp = now - (24 * 60 * 60) // 24 hours ago in seconds
		case "7d":
			startTimestamp = now - (7 * 24 * 60 * 60) // 7 days ago in seconds
		default:
			startTimestamp = now - (24 * 60 * 60) // Default to 24h
		}
	}

	// If end time is provided, use it
	if req.EndTimestamp > 0 {
		endTimestamp = req.EndTimestamp
	}

	startDate := time.Unix(startTimestamp, 0)
	endDate := time.Unix(endTimestamp, 0)
	fmt.Printf("👤 Getting trader detail for %s (%s to %s)\n", address,
		startDate.Format("2006-01-02 15:04:05"), endDate.Format("2006-01-02 15:04:05"))

	// Get aggregated user data
	type UserDetailData struct {
		TotalVolumeUSD    float64 `gorm:"column:total_volume_usd"`
		TotalTransactions int     `gorm:"column:total_transactions"`
		TotalUniqueTokens int     `gorm:"column:total_unique_tokens"`
		VolumePoints      int     `gorm:"column:volume_points"`
		TransactionPoints int     `gorm:"column:transaction_points"`
		TokenPoints       int     `gorm:"column:token_points"`
		TotalPoints       int     `gorm:"column:total_points"`
	}

	var userDetail UserDetailData

	// Query from user_trading_activities for better performance
	err := s.db.Table("user_trading_activities").
		Select(`
			COALESCE(SUM(total_volume_usd), 0) as total_volume_usd,
			COALESCE(SUM(transaction_count), 0) as total_transactions,
			COALESCE(MAX(unique_tokens), 0) as total_unique_tokens,
			COALESCE(SUM(volume_points), 0) as volume_points,
			COALESCE(SUM(transaction_points), 0) as transaction_points,
			COALESCE(SUM(token_points), 0) as token_points,
			COALESCE(SUM(points), 0) as total_points
		`).
		Where("address = ? AND hour >= ? AND hour <= ?", address, startTimestamp, endTimestamp).
		Group("address").
		Take(&userDetail).Error

	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return &dtos.TraderDetailResponse{
				Address: address, // Show full address, changed from User
				Rank:    0,
				Points:  0,
				PointBreakdown: dtos.PointBreakdown{
					FromVolume:       0,
					FromTransactions: 0,
					FromUniqueTokens: 0,
					Total:            0,
				},
				RecentActivity: []dtos.SwapTransactionDTO{},
			}, nil
		}
		return nil, fmt.Errorf("failed to get trader detail: %w", err)
	}

	// Calculate points based on real data
	volumePoints := int(userDetail.TotalVolumeUSD * s.pointSystem.VolumeMultiplier)
	transactionPoints := userDetail.TotalTransactions * int(s.pointSystem.TransactionPoints)
	tokenPoints := userDetail.TotalUniqueTokens * int(s.pointSystem.UniqueTokenPoints)
	totalPoints := volumePoints + transactionPoints + tokenPoints

	// Update userDetail with calculated points
	userDetail.VolumePoints = volumePoints
	userDetail.TransactionPoints = transactionPoints
	userDetail.TokenPoints = tokenPoints
	userDetail.TotalPoints = totalPoints

	// Get user's rank by counting users with higher points from user_trading_activities
	var rank int64
	s.db.Table("user_trading_activities").
		Select("COUNT(DISTINCT address) + 1").
		Where(`
			hour >= ? AND hour <= ? AND address != ? AND
			address IN (
				SELECT address FROM user_trading_activities 
				WHERE hour >= ? AND hour <= ?
				GROUP BY address 
				HAVING (
					SUM(total_volume_usd) * ? + 
					SUM(transaction_count) * ? + 
					MAX(unique_tokens) * ?
				) > ?
			)
		`, startTimestamp, endTimestamp, address, startTimestamp, endTimestamp,
			s.pointSystem.VolumeMultiplier,
			s.pointSystem.TransactionPoints,
			s.pointSystem.UniqueTokenPoints,
			totalPoints).
		Scan(&rank)

	// Get recent swap transactions
	var recentSwaps []models.SwapTransaction
	s.db.Where("user_address = ? AND timestamp >= ? AND timestamp <= ?", address, startTimestamp, endTimestamp).
		Order("timestamp DESC").
		Limit(10).
		Find(&recentSwaps)

	// Convert to DTOs
	var recentActivity []dtos.SwapTransactionDTO
	for _, swap := range recentSwaps {
		recentActivity = append(recentActivity, dtos.SwapTransactionDTO{
			Hash:            swap.TxHash,
			BlockNumber:     swap.BlockNumber,
			UserAddress:     swap.UserAddress,
			DEXAddress:      swap.DEXRouter,
			DEXName:         swap.DEXName,
			TokenInAddress:  swap.FromToken,
			TokenOutAddress: swap.ToToken,
			TokenInSymbol:   swap.FromSymbol,
			TokenOutSymbol:  swap.ToSymbol,
			AmountIn:        swap.AmountIn,
			AmountOut:       swap.AmountOut,
			VolumeUSD:       swap.VolumeUSD,
			Timestamp:       swap.Timestamp, // Already Unix timestamp
		})
	}

	// Build point breakdown
	breakdown := dtos.PointBreakdown{
		FromVolume:       userDetail.VolumePoints,
		FromTransactions: userDetail.TransactionPoints,
		FromUniqueTokens: userDetail.TokenPoints,
		Total:            userDetail.TotalPoints,
	}

	return &dtos.TraderDetailResponse{
		Address:        address, // Show full address, changed from User
		Rank:           int(rank),
		Points:         userDetail.TotalPoints,
		VolumeUSD:      userDetail.TotalVolumeUSD,
		Transactions:   userDetail.TotalTransactions,
		Tokens:         userDetail.TotalUniqueTokens,
		PointBreakdown: breakdown,
		RecentActivity: recentActivity,
	}, nil
}
