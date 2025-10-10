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
	if req.Page < 1 {
		req.Page = 1
	}
	if req.Limit < 1 || req.Limit > 50 {
		req.Limit = 10
	}

	// Calculate date range - Sử dụng giá trị mặc định rất rộng để bao quát tất cả dữ liệu
	var startTimestamp int64 = 0                               // Từ thời điểm 0 Unix timestamp
	endTimestamp := time.Now().Add(24 * 30 * time.Hour).Unix() // Tương lai 1 tháng

	// If start time is provided, use it
	if req.StartTime > 0 {
		startTimestamp = req.StartTime
	}

	// If end time is provided, use it
	if req.EndTime > 0 {
		endTimestamp = req.EndTime
	}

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
			(
				SELECT COUNT(DISTINCT token) FROM (
					SELECT from_token as token FROM swap_transactions st2
					WHERE st2.user_address = user_trading_activities.address
					UNION
					SELECT to_token as token FROM swap_transactions st3
					WHERE st3.user_address = user_trading_activities.address
				) unique_tokens_subquery
			) as total_unique_tokens
		`)

	// Chỉ áp dụng điều kiện thời gian nếu được cung cấp
	if req.StartTime > 0 && req.EndTime > 0 {
		query = query.Where("hour >= ? AND hour <= ?", req.StartTime, req.EndTime)
	} else if req.StartTime > 0 {
		query = query.Where("hour >= ?", req.StartTime)
	} else if req.EndTime > 0 {
		query = query.Where("hour <= ?", req.EndTime)
	}

	query = query.Group("address")

	// Apply filters (need to use HAVING because we use aggregation)
	if req.MinVolume > 0 {
		query = query.Having("COALESCE(SUM(total_volume_usd), 0) >= ?", req.MinVolume)
	}
	if req.MinTransactions > 0 {
		query = query.Having("COALESCE(SUM(transaction_count), 0) >= ?", req.MinTransactions)
	}

	// Execute query first, then calculate points and sort
	err := query.Find(&userRankings).Error
	if err != nil {
		return nil, fmt.Errorf("failed to query leaderboard: %w", err)
	}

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
		Rankings:   rankings,
		Pagination: pagination,
		SyncInfo:   syncInfo,
		StartTime:  startTimestamp,
		EndTime:    endTimestamp,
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
	// Calculate date range - Sử dụng giá trị mặc định rất rộng để bao quát tất cả dữ liệu
	var startTimestamp int64 = 0                               // Từ thời điểm 0 Unix timestamp
	endTimestamp := time.Now().Add(24 * 30 * time.Hour).Unix() // Tương lai 1 tháng

	// If start time is provided, use it
	if req.StartTime > 0 {
		startTimestamp = req.StartTime
	}

	// If end time is provided, use it
	if req.EndTime > 0 {
		endTimestamp = req.EndTime
	}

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
	fmt.Printf("Executing trader detail query for address %s\n", address)

	query := s.db.Table("user_trading_activities").
		Select(`
			COALESCE(SUM(total_volume_usd), 0) as total_volume_usd,
			COALESCE(SUM(transaction_count), 0) as total_transactions,
			COALESCE((
				SELECT COUNT(DISTINCT token) FROM (
					SELECT from_token as token FROM swap_transactions st2
					WHERE st2.user_address = user_trading_activities.address
					UNION
					SELECT to_token as token FROM swap_transactions st3
					WHERE st3.user_address = user_trading_activities.address
				) unique_tokens_subquery
			), 0) as total_unique_tokens,
			COALESCE(SUM(volume_points), 0) as volume_points,
			COALESCE(SUM(transaction_points), 0) as transaction_points,
			COALESCE(SUM(token_points), 0) as token_points,
			COALESCE(SUM(points), 0) as total_points
		`).
		Where("address = ?", address)

	// Chỉ áp dụng điều kiện thời gian nếu được cung cấp
	if req.StartTime > 0 && req.EndTime > 0 {
		query = query.Where("hour >= ? AND hour <= ?", req.StartTime, req.EndTime)
	} else if req.StartTime > 0 {
		query = query.Where("hour >= ?", req.StartTime)
	} else if req.EndTime > 0 {
		query = query.Where("hour <= ?", req.EndTime)
	}

	err := query.Group("address").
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
	rankQuery := s.db.Table("user_trading_activities").
		Select("COUNT(DISTINCT address) + 1").
		Where("address != ?", address)

	// Áp dụng điều kiện thời gian nếu có
	if req.StartTime > 0 && req.EndTime > 0 {
		rankQuery = rankQuery.Where(`
			hour >= ? AND hour <= ? AND
			address IN (
				SELECT address FROM user_trading_activities 
				WHERE hour >= ? AND hour <= ?
				GROUP BY address 
				HAVING (
					SUM(total_volume_usd) * ? + 
					SUM(transaction_count) * ? + 
					(
						SELECT COUNT(DISTINCT token) FROM (
							SELECT from_token as token FROM swap_transactions st2
							WHERE st2.user_address = user_trading_activities.address
							UNION
							SELECT to_token as token FROM swap_transactions st3
							WHERE st3.user_address = user_trading_activities.address
						) unique_tokens_subquery
					) * ?
				) > ?
			)
		`, req.StartTime, req.EndTime, req.StartTime, req.EndTime,
			s.pointSystem.VolumeMultiplier,
			s.pointSystem.TransactionPoints,
			s.pointSystem.UniqueTokenPoints,
			totalPoints)
	} else {
		rankQuery = rankQuery.Where(`
			address IN (
				SELECT address FROM user_trading_activities
				GROUP BY address 
				HAVING (
					SUM(total_volume_usd) * ? + 
					SUM(transaction_count) * ? + 
					(
						SELECT COUNT(DISTINCT token) FROM (
							SELECT from_token as token FROM swap_transactions st2
							WHERE st2.user_address = user_trading_activities.address
							UNION
							SELECT to_token as token FROM swap_transactions st3
							WHERE st3.user_address = user_trading_activities.address
						) unique_tokens_subquery
					) * ?
				) > ?
			)
		`,
			s.pointSystem.VolumeMultiplier,
			s.pointSystem.TransactionPoints,
			s.pointSystem.UniqueTokenPoints,
			totalPoints)
	}

	rankQuery.Scan(&rank)

	// Get recent swap transactions
	var recentSwaps []models.SwapTransaction
	swapQuery := s.db.Where("user_address = ?", address)

	// Áp dụng điều kiện thời gian nếu có
	if req.StartTime > 0 && req.EndTime > 0 {
		swapQuery = swapQuery.Where("timestamp >= ? AND timestamp <= ?", req.StartTime, req.EndTime)
	} else if req.StartTime > 0 {
		swapQuery = swapQuery.Where("timestamp >= ?", req.StartTime)
	} else if req.EndTime > 0 {
		swapQuery = swapQuery.Where("timestamp <= ?", req.EndTime)
	}

	swapQuery.Order("timestamp DESC").
		Limit(10).
		Find(&recentSwaps)

	// Convert to DTOs - map trực tiếp từ database
	var recentActivity []dtos.SwapTransactionDTO
	for _, swap := range recentSwaps {
		recentActivity = append(recentActivity, dtos.SwapTransactionDTO{
			Hash:             swap.TxHash,
			BlockNumber:      swap.BlockNumber,
			UserAddress:      swap.UserAddress,
			DEXAddress:       swap.DEXRouter,
			DEXName:          swap.DEXName,
			TokenInAddress:   swap.FromToken,
			TokenOutAddress:  swap.ToToken,
			TokenInSymbol:    swap.FromSymbol,
			TokenOutSymbol:   swap.ToSymbol,
			AmountIn:         swap.AmountIn,         // Raw amount
			AmountOut:        swap.AmountOut,        // Raw amount
			AmountInDecimal:  swap.AmountInDecimal,  // Real amount (from DB)
			AmountOutDecimal: swap.AmountOutDecimal, // Real amount (from DB)
			TokenInPriceUSD:  swap.FromTokenPrice,   // Token IN price (from DB)
			TokenOutPriceUSD: swap.ToTokenPrice,     // Token OUT price (from DB)
			VolumeUSD:        swap.VolumeUSD,
			Timestamp:        swap.Timestamp, // Already Unix timestamp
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
		StartTime:      startTimestamp,
		EndTime:        endTimestamp,
	}, nil
}

// GetSwapTransactions gets swap transactions with filtering and pagination
func (s *DatabaseLeaderboardService) GetSwapTransactions(ctx context.Context, req *dtos.SwapTransactionsRequest) (*dtos.SwapTransactionsResponse, error) {
	// Validate and set defaults
	if req.Page < 1 {
		req.Page = 1
	}
	if req.Limit < 1 || req.Limit > 100 {
		req.Limit = 10
	}
	if req.SortBy == "" {
		req.SortBy = "timestamp"
	}
	if req.SortOrder == "" {
		req.SortOrder = "desc"
	}

	// Validate sort fields
	validSortFields := map[string]bool{
		"timestamp":    true,
		"volume_usd":   true,
		"block_number": true,
	}
	if !validSortFields[req.SortBy] {
		req.SortBy = "timestamp"
	}
	if req.SortOrder != "asc" && req.SortOrder != "desc" {
		req.SortOrder = "desc"
	}

	// Set time range defaults
	var startTimestamp int64 = 0
	endTimestamp := time.Now().Add(24 * time.Hour).Unix()

	if req.StartTime > 0 {
		startTimestamp = req.StartTime
	}
	if req.EndTime > 0 {
		endTimestamp = req.EndTime
	}

	// Build base query
	query := s.db.Model(&models.SwapTransaction{})

	// Apply time filters
	if req.StartTime > 0 && req.EndTime > 0 {
		query = query.Where("timestamp >= ? AND timestamp <= ?", req.StartTime, req.EndTime)
	} else if req.StartTime > 0 {
		query = query.Where("timestamp >= ?", req.StartTime)
	} else if req.EndTime > 0 {
		query = query.Where("timestamp <= ?", req.EndTime)
	}

	// Count total records for pagination
	var totalCount int64
	countQuery := query
	countQuery.Count(&totalCount)

	// Apply sorting
	orderClause := fmt.Sprintf("%s %s", req.SortBy, req.SortOrder)
	query = query.Order(orderClause)

	// Apply pagination
	offset := (req.Page - 1) * req.Limit
	query = query.Offset(offset).Limit(req.Limit)

	// Execute query
	var swapTransactions []models.SwapTransaction
	err := query.Find(&swapTransactions).Error
	if err != nil {
		return nil, fmt.Errorf("failed to query swap transactions: %w", err)
	}

	// Convert to DTOs
	var transactions []dtos.SwapTransactionDTO
	for _, swap := range swapTransactions {
		transactions = append(transactions, dtos.SwapTransactionDTO{
			Hash:             swap.TxHash,
			BlockNumber:      swap.BlockNumber,
			UserAddress:      swap.UserAddress,
			DEXAddress:       swap.DEXRouter,
			DEXName:          swap.DEXName,
			TokenInAddress:   swap.FromToken,
			TokenOutAddress:  swap.ToToken,
			TokenInSymbol:    swap.FromSymbol,
			TokenOutSymbol:   swap.ToSymbol,
			AmountIn:         swap.AmountIn,
			AmountOut:        swap.AmountOut,
			AmountInDecimal:  swap.AmountInDecimal,
			AmountOutDecimal: swap.AmountOutDecimal,
			TokenInPriceUSD:  swap.FromTokenPrice,
			TokenOutPriceUSD: swap.ToTokenPrice,
			VolumeUSD:        swap.VolumeUSD,
			Timestamp:        swap.Timestamp,
		})
	}

	// Build pagination info
	totalPages := int((totalCount + int64(req.Limit) - 1) / int64(req.Limit))
	pagination := dtos.PaginationInfo{
		Page:       req.Page,
		Limit:      req.Limit,
		TotalPages: totalPages,
		HasNext:    req.Page < totalPages,
		HasPrev:    req.Page > 1,
	}

	return &dtos.SwapTransactionsResponse{
		Transactions: transactions,
		Pagination:   pagination,
		StartTime:    startTimestamp,
		EndTime:      endTimestamp,
	}, nil
}
