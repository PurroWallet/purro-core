package service

import (
	"context"
	"fmt"
	"time"

	"github.com/purro-wallet/purro-core/src/dtos"
	"github.com/purro-wallet/purro-core/src/infrastructure/database"
	"github.com/purro-wallet/purro-core/src/models"
	"gorm.io/gorm"
)

// StatsService handles platform-wide statistics
type StatsService struct {
	db *gorm.DB
}

// NewStatsService creates a new StatsService
func NewStatsService() *StatsService {
	return &StatsService{
		db: database.GetDB(),
	}
}

// GetPlatformStats returns general statistics for the platform
func (s *StatsService) GetPlatformStats(ctx context.Context, req *dtos.StatsRequest) (*dtos.StatsResponse, error) {
	// Calculate date range
	var startTimestamp int64
	endTimestamp := time.Now().Unix()

	// If start time is provided, use it
	if req.StartTime > 0 {
		startTimestamp = req.StartTime
	} else {
		// Default to 24 hours ago
		startTimestamp = time.Now().Unix() - (24 * 60 * 60)
	}

	// If end time is provided, use it
	if req.EndTime > 0 {
		endTimestamp = req.EndTime
	}

	// Build the response structure
	response := &dtos.StatsResponse{
		StartTime: startTimestamp,
		EndTime:   endTimestamp,
	}

	// 1. Get total traders (unique addresses)
	var totalTraders int64
	err := s.db.Model(&models.SwapTransaction{}).
		Where("timestamp >= ? AND timestamp <= ?", startTimestamp, endTimestamp).
		Distinct("user_address").
		Count(&totalTraders).Error
	if err != nil {
		return nil, fmt.Errorf("failed to get total traders: %w", err)
	}
	response.TotalTraders = int(totalTraders)

	// 2. Get total swap volume and transaction count
	var volumeResult struct {
		TotalVolume float64
		TotalTrades int
	}
	err = s.db.Model(&models.SwapTransaction{}).
		Select("COALESCE(SUM(volume_usd), 0) as total_volume, COUNT(*) as total_trades").
		Where("timestamp >= ? AND timestamp <= ?", startTimestamp, endTimestamp).
		Scan(&volumeResult).Error
	if err != nil {
		return nil, fmt.Errorf("failed to get volume statistics: %w", err)
	}
	response.TotalSwapVolume = volumeResult.TotalVolume
	response.TotalTransactions = volumeResult.TotalTrades

	// 3. Count unique tokens
	var uniqueTokens int64
	err = s.db.Model(&models.SwapTransaction{}).
		Where("timestamp >= ? AND timestamp <= ?", startTimestamp, endTimestamp).
		Distinct("from_token").
		Count(&uniqueTokens).Error
	if err != nil {
		return nil, fmt.Errorf("failed to count unique tokens: %w", err)
	}
	response.UniqueTokens = int(uniqueTokens)

	// 4. Count unique DEX routers
	var uniqueRouters int64
	err = s.db.Model(&models.SwapTransaction{}).
		Where("timestamp >= ? AND timestamp <= ?", startTimestamp, endTimestamp).
		Distinct("dex_router").
		Count(&uniqueRouters).Error
	if err != nil {
		return nil, fmt.Errorf("failed to count unique routers: %w", err)
	}
	response.UniqueRouters = int(uniqueRouters)

	// 5. Calculate averages
	if response.TotalTransactions > 0 {
		response.AvgVolumePerTrade = response.TotalSwapVolume / float64(response.TotalTransactions)
	}
	if response.TotalTraders > 0 {
		response.AvgTradesPerTrader = float64(response.TotalTransactions) / float64(response.TotalTraders)
	}

	// 6. Get top 5 traders
	type TraderData struct {
		Address      string  `gorm:"column:user_address"`
		VolumeUSD    float64 `gorm:"column:volume_usd"`
		Transactions int     `gorm:"column:tx_count"`
	}
	var topTraders []TraderData
	err = s.db.Model(&models.SwapTransaction{}).
		Select("user_address, SUM(volume_usd) as volume_usd, COUNT(*) as tx_count").
		Where("timestamp >= ? AND timestamp <= ?", startTimestamp, endTimestamp).
		Group("user_address").
		Order("volume_usd DESC").
		Limit(5).
		Find(&topTraders).Error
	if err != nil {
		return nil, fmt.Errorf("failed to get top traders: %w", err)
	}

	for i, trader := range topTraders {
		response.TopTraders = append(response.TopTraders, dtos.TraderRanking{
			Rank:         i + 1,
			Address:      trader.Address,
			VolumeUSD:    trader.VolumeUSD,
			Transactions: trader.Transactions,
		})
	}

	// 7. Get top 5 tokens by volume
	type TokenData struct {
		Address       string  `gorm:"column:token"`
		Symbol        string  `gorm:"column:symbol"`
		VolumeUSD     float64 `gorm:"column:volume_usd"`
		Transactions  int     `gorm:"column:tx_count"`
		UniqueTraders int     `gorm:"column:unique_traders"`
	}
	var topTokens []TokenData

	// Use raw SQL since GORM doesn't directly support UNION and complex queries
	tokenQuery := `
		WITH token_stats AS (
			SELECT 
				from_token as token,
				from_symbol as symbol,
				SUM(volume_usd) as volume_usd,
				COUNT(*) as tx_count,
				COUNT(DISTINCT user_address) as unique_traders
			FROM swap_transactions
			WHERE timestamp >= ? AND timestamp <= ?
			GROUP BY from_token, from_symbol
			
			UNION ALL
			
			SELECT 
				to_token as token,
				to_symbol as symbol,
				SUM(volume_usd) as volume_usd,
				COUNT(*) as tx_count,
				COUNT(DISTINCT user_address) as unique_traders
			FROM swap_transactions
			WHERE timestamp >= ? AND timestamp <= ?
			GROUP BY to_token, to_symbol
		)
		SELECT 
			token, 
			symbol,
			SUM(volume_usd) as volume_usd,
			SUM(tx_count) as tx_count,
			SUM(unique_traders) as unique_traders
		FROM token_stats
		GROUP BY token, symbol
		ORDER BY volume_usd DESC
		LIMIT 5
	`

	err = s.db.Raw(tokenQuery, startTimestamp, endTimestamp, startTimestamp, endTimestamp).Scan(&topTokens).Error
	if err != nil {
		return nil, fmt.Errorf("failed to get top tokens: %w", err)
	}

	for _, token := range topTokens {
		var volumePercent float64
		if response.TotalSwapVolume > 0 {
			volumePercent = (token.VolumeUSD / response.TotalSwapVolume) * 100
		}

		response.TopTokens = append(response.TopTokens, dtos.TokenStats{
			Address:       token.Address,
			Symbol:        token.Symbol,
			VolumeUSD:     token.VolumeUSD,
			Transactions:  token.Transactions,
			UniqueTraders: token.UniqueTraders,
			VolumePercent: volumePercent,
		})
	}

	// 8. Get top 5 DEXes by volume
	type DEXData struct {
		Address       string  `gorm:"column:dex_router"`
		Name          string  `gorm:"column:dex_name"`
		VolumeUSD     float64 `gorm:"column:volume_usd"`
		Transactions  int     `gorm:"column:tx_count"`
		UniqueTraders int     `gorm:"column:unique_traders"`
	}
	var topDEXes []DEXData
	err = s.db.Model(&models.SwapTransaction{}).
		Select(`
			dex_router,
			dex_name,
			SUM(volume_usd) as volume_usd,
			COUNT(*) as tx_count,
			COUNT(DISTINCT user_address) as unique_traders
		`).
		Where("timestamp >= ? AND timestamp <= ?", startTimestamp, endTimestamp).
		Group("dex_router, dex_name").
		Order("volume_usd DESC").
		Limit(5).
		Find(&topDEXes).Error
	if err != nil {
		return nil, fmt.Errorf("failed to get top DEXes: %w", err)
	}

	for _, dex := range topDEXes {
		var volumePercent float64
		if response.TotalSwapVolume > 0 {
			volumePercent = (dex.VolumeUSD / response.TotalSwapVolume) * 100
		}

		response.TopDEXes = append(response.TopDEXes, dtos.DEXStats{
			Address:       dex.Address,
			Name:          dex.Name,
			VolumeUSD:     dex.VolumeUSD,
			Transactions:  dex.Transactions,
			UniqueTraders: dex.UniqueTraders,
			VolumePercent: volumePercent,
		})
	}

	// 9. Get volume time series data
	// For short timeframes (up to 7 days), group by hour
	// For longer timeframes, group by day
	var timeInterval string
	var timeRangeInSeconds = endTimestamp - startTimestamp
	if timeRangeInSeconds <= 7*24*60*60 { // 7 days or less
		timeInterval = "hour"
	} else {
		timeInterval = "day"
	}

	type TimeSeriesPoint struct {
		Timestamp int64   `gorm:"column:ts"`
		VolumeUSD float64 `gorm:"column:volume_usd"`
		Trades    int     `gorm:"column:trades"`
	}
	var volumeTimeSeries []TimeSeriesPoint

	timeSeriesQuery := fmt.Sprintf(`
		WITH time_series AS (
			SELECT 
				(date_trunc('%s', to_timestamp(timestamp/1000)) AT TIME ZONE 'UTC')::timestamp as time_bucket,
				SUM(volume_usd) as volume_usd,
				COUNT(*) as trades
			FROM swap_transactions
			WHERE timestamp >= ? AND timestamp <= ?
			GROUP BY time_bucket
			ORDER BY time_bucket
		)
		SELECT 
			EXTRACT(EPOCH FROM time_bucket)::bigint * 1000 as ts,
			volume_usd,
			trades
		FROM time_series
	`, timeInterval)

	err = s.db.Raw(timeSeriesQuery, startTimestamp, endTimestamp).Scan(&volumeTimeSeries).Error
	if err != nil {
		return nil, fmt.Errorf("failed to get volume time series: %w", err)
	}

	for _, point := range volumeTimeSeries {
		response.VolumeTimeSeries = append(response.VolumeTimeSeries, dtos.VolumeTimePoint{
			Timestamp: point.Timestamp,
			VolumeUSD: point.VolumeUSD,
			Trades:    point.Trades,
		})
	}

	// 10. Get trader growth time series
	type TraderGrowthPoint struct {
		Timestamp    int64 `gorm:"column:ts"`
		NewTraders   int   `gorm:"column:new_traders"`
		TotalTraders int   `gorm:"column:total_traders"`
	}
	var traderGrowthSeries []TraderGrowthPoint

	traderGrowthQuery := `
		WITH first_trade AS (
			SELECT 
				user_address,
				MIN(timestamp) as first_timestamp
			FROM swap_transactions
			WHERE timestamp >= ? AND timestamp <= ?
			GROUP BY user_address
		),
		daily_new_traders AS (
			SELECT 
				(date_trunc('day', to_timestamp(first_timestamp/1000)) AT TIME ZONE 'UTC')::timestamp as day,
				COUNT(*) as new_traders
			FROM first_trade
			GROUP BY day
			ORDER BY day
		)
		SELECT 
			EXTRACT(EPOCH FROM day)::bigint * 1000 as ts,
			new_traders,
			SUM(new_traders) OVER (ORDER BY day) as total_traders
		FROM daily_new_traders
	`

	err = s.db.Raw(traderGrowthQuery, startTimestamp, endTimestamp).Scan(&traderGrowthSeries).Error
	if err != nil {
		return nil, fmt.Errorf("failed to get trader growth time series: %w", err)
	}

	for _, point := range traderGrowthSeries {
		response.TraderGrowthTimeSeries = append(response.TraderGrowthTimeSeries, dtos.TraderGrowthTimePoint{
			Timestamp:    point.Timestamp,
			NewTraders:   point.NewTraders,
			TotalTraders: point.TotalTraders,
		})
	}

	// 11. Get sync info for countdown timer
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
	response.SyncInfo = syncInfo

	return response, nil
}

// getSyncInfo retrieves sync status and calculates next sync countdown
func (s *StatsService) getSyncInfo() (dtos.SyncInfo, error) {
	var syncStatus models.SyncStatus
	err := s.db.First(&syncStatus).Error
	if err != nil {
		return dtos.SyncInfo{}, fmt.Errorf("failed to get sync status: %w", err)
	}

	now := time.Now().Unix()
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
