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
	if req.Timeframe != "24h" && req.Timeframe != "7d" {
		req.Timeframe = "24h"
	}
	if req.Page < 1 {
		req.Page = 1
	}
	if req.Limit < 1 || req.Limit > 50 {
		req.Limit = 10
	}

	// Calculate date range
	var startDate time.Time
	now := time.Now()
	if req.Timeframe == "24h" {
		startDate = now.Add(-24 * time.Hour) // Exactly 24 hours ago
	} else { // 7d
		startDate = now.Add(-7 * 24 * time.Hour) // Exactly 7 days ago
	}

	fmt.Printf("📊 Getting leaderboard for %s (from %s to %s)\n", req.Timeframe,
		startDate.Format("2006-01-02 15:04:05"), now.Format("2006-01-02 15:04:05"))

	// Query aggregated data from database
	type UserRankingData struct {
		Address           string  `gorm:"column:address"`
		TotalVolumeUSD    float64 `gorm:"column:total_volume_usd"`
		TotalTransactions int     `gorm:"column:total_transactions"`
		TotalUniqueTokens int     `gorm:"column:total_unique_tokens"`
	}

	var userRankings []UserRankingData

	// Build query with filters - query from swap_transactions for real-time accuracy
	query := s.db.Table("swap_transactions").
		Select(`
			user_address as address,
			COUNT(*) as total_transactions,
			COALESCE(SUM(volume_usd), 0) as total_volume_usd,
			COUNT(DISTINCT from_token) + COUNT(DISTINCT to_token) as total_unique_tokens
		`).
		Where("timestamp >= ?", startDate).
		Group("user_address")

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

	return &dtos.LeaderboardResponse{
		Timeframe:  req.Timeframe,
		Rankings:   rankings,
		Pagination: pagination,
	}, nil
}

// GetTraderDetail gets detailed information for a specific trader from database
func (s *DatabaseLeaderboardService) GetTraderDetail(ctx context.Context, address string, timeframe string) (*dtos.TraderDetailResponse, error) {
	// Validate timeframe
	if timeframe != "24h" && timeframe != "7d" {
		timeframe = "24h"
	}

	// Calculate date range
	var startDate time.Time
	now := time.Now()
	if timeframe == "24h" {
		startDate = now.AddDate(0, 0, -1).Truncate(24 * time.Hour)
	} else {
		startDate = now.AddDate(0, 0, -7).Truncate(24 * time.Hour)
	}

	fmt.Printf("👤 Getting trader detail for %s (%s)\n", address, timeframe)

	// Get aggregated user data
	type UserDetailData struct {
		TotalPoints       int     `gorm:"column:total_points"`
		TotalVolumeUSD    float64 `gorm:"column:total_volume_usd"`
		TotalTransactions int     `gorm:"column:total_transactions"`
		TotalUniqueTokens int     `gorm:"column:total_unique_tokens"`
		VolumePoints      int     `gorm:"column:volume_points"`
		TransactionPoints int     `gorm:"column:transaction_points"`
		TokenPoints       int     `gorm:"column:token_points"`
	}

	var userDetail UserDetailData
	err := s.db.Table("user_trading_activities").
		Select(`
			SUM(points) as total_points,
			SUM(total_volume_usd) as total_volume_usd,
			SUM(transaction_count) as total_transactions,
			MAX(unique_tokens) as total_unique_tokens,
			SUM(volume_points) as volume_points,
			SUM(transaction_points) as transaction_points,
			SUM(token_points) as token_points
		`).
		Where("address = ? AND date >= ?", address, startDate).
		First(&userDetail).Error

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

	// Get user's rank
	var rank int64
	s.db.Table("user_trading_activities").
		Select("COUNT(DISTINCT address) + 1").
		Where(`
			date >= ? AND address != ? AND
			address IN (
				SELECT address FROM user_trading_activities 
				WHERE date >= ? 
				GROUP BY address 
				HAVING SUM(points) > ?
			)
		`, startDate, address, startDate, userDetail.TotalPoints).
		Scan(&rank)

	// Get recent swap transactions
	var recentSwaps []models.SwapTransaction
	s.db.Where("user_address = ? AND timestamp >= ?", address, startDate).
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
			Timestamp:       swap.Timestamp,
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

// calculateSummaryFromDB calculates summary from database records
func (s *DatabaseLeaderboardService) calculateSummaryFromDB(swaps []models.SwapTransaction) dtos.SwapVolumeSummary {
	uniqueTokens := make(map[string]bool)
	uniqueDEXes := make(map[string]bool)
	totalVolumeUSD := 0.0

	for _, swap := range swaps {
		uniqueTokens[swap.FromToken] = true
		uniqueTokens[swap.ToToken] = true
		uniqueDEXes[swap.DEXRouter] = true
		totalVolumeUSD += swap.VolumeUSD
	}

	return dtos.SwapVolumeSummary{
		TotalVolumeUSD:   totalVolumeUSD,
		TransactionCount: len(swaps),
		UniqueTokens:     len(uniqueTokens),
		UniqueDEXes:      len(uniqueDEXes),
	}
}

// calculateBreakdownFromDB calculates breakdown from database records
func (s *DatabaseLeaderboardService) calculateBreakdownFromDB(swaps []models.SwapTransaction) dtos.SwapVolumeBreakdown {
	dexVolumes := make(map[string]*dtos.DEXVolume)
	tokenVolumes := make(map[string]*dtos.TokenVolume)
	totalVolume := 0.0

	// Calculate totals first
	for _, swap := range swaps {
		totalVolume += swap.VolumeUSD
	}

	// Calculate DEX breakdown
	for _, swap := range swaps {
		if dexVolumes[swap.DEXRouter] == nil {
			dexVolumes[swap.DEXRouter] = &dtos.DEXVolume{
				Name:      swap.DEXName,
				Address:   swap.DEXRouter,
				VolumeUSD: 0,
				TxCount:   0,
			}
		}
		dexVolumes[swap.DEXRouter].VolumeUSD += swap.VolumeUSD
		dexVolumes[swap.DEXRouter].TxCount++
	}

	// Calculate token breakdown
	for _, swap := range swaps {
		// Count input token
		if tokenVolumes[swap.FromToken] == nil {
			tokenVolumes[swap.FromToken] = &dtos.TokenVolume{
				Symbol:    swap.FromSymbol,
				Address:   swap.FromToken,
				VolumeUSD: 0,
				TxCount:   0,
			}
		}
		tokenVolumes[swap.FromToken].VolumeUSD += swap.VolumeUSD
		tokenVolumes[swap.FromToken].TxCount++

		// Count output token
		if tokenVolumes[swap.ToToken] == nil {
			tokenVolumes[swap.ToToken] = &dtos.TokenVolume{
				Symbol:    swap.ToSymbol,
				Address:   swap.ToToken,
				VolumeUSD: 0,
				TxCount:   0,
			}
		}
		tokenVolumes[swap.ToToken].VolumeUSD += swap.VolumeUSD
		tokenVolumes[swap.ToToken].TxCount++
	}

	// Convert maps to slices and calculate percentages
	var dexBreakdown []dtos.DEXVolume
	for _, dex := range dexVolumes {
		if totalVolume > 0 {
			dex.Percentage = (dex.VolumeUSD / totalVolume) * 100
		}
		dexBreakdown = append(dexBreakdown, *dex)
	}

	var tokenBreakdown []dtos.TokenVolume
	for _, token := range tokenVolumes {
		if totalVolume > 0 {
			token.Percentage = (token.VolumeUSD / totalVolume) * 100
		}
		tokenBreakdown = append(tokenBreakdown, *token)
	}

	return dtos.SwapVolumeBreakdown{
		ByDEX:   dexBreakdown,
		ByToken: tokenBreakdown,
	}
}
