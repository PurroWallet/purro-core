package dtos

// StatsRequest represents request parameters for general statistics
type StatsRequest struct {
	StartTime int64 `json:"start_time,omitempty"` // Filter by start time (Unix timestamp in seconds)
	EndTime   int64 `json:"end_time,omitempty"`   // Filter by end time (Unix timestamp in seconds)
}

// StatsResponse represents the general platform statistics
type StatsResponse struct {
	TotalTraders           int                     `json:"total_traders"`             // Total unique traders
	TotalSwapVolume        float64                 `json:"total_swap_volume"`         // Total USD volume
	TotalTransactions      int                     `json:"total_transactions"`        // Total number of transactions
	UniqueTokens           int                     `json:"unique_tokens"`             // Number of unique tokens traded
	UniqueRouters          int                     `json:"unique_routers"`            // Number of unique DEX routers used
	AvgVolumePerTrade      float64                 `json:"avg_volume_per_trade"`      // Average USD volume per trade
	AvgTradesPerTrader     float64                 `json:"avg_trades_per_trader"`     // Average trades per trader
	TopTraders             []TraderRanking         `json:"top_traders,omitempty"`     // Top 5 traders by volume
	TopTokens              []TokenStats            `json:"top_tokens,omitempty"`      // Top 5 tokens by volume
	TopDEXes               []DEXStats              `json:"top_dexes,omitempty"`       // Top 5 DEXes by volume
	VolumeTimeSeries       []VolumeTimePoint       `json:"volume_time_series"`        // Volume over time
	TraderGrowthTimeSeries []TraderGrowthTimePoint `json:"trader_growth_time_series"` // New traders over time
	StartTime              int64                   `json:"start_time"`                // Start time of the period (Unix timestamp)
	EndTime                int64                   `json:"end_time"`                  // End time of the period (Unix timestamp)
	SyncInfo               SyncInfo                `json:"sync_info"`                 // Sync status information
}

// TokenStats represents statistics for a token
type TokenStats struct {
	Address       string  `json:"address"`
	Symbol        string  `json:"symbol"`
	Name          string  `json:"name,omitempty"`
	VolumeUSD     float64 `json:"volume_usd"`
	Transactions  int     `json:"transactions"`
	UniqueTraders int     `json:"unique_traders"`
	VolumePercent float64 `json:"volume_percent"` // Percentage of total volume
}

// DEXStats represents statistics for a DEX
type DEXStats struct {
	Address       string  `json:"address"`
	Name          string  `json:"name"`
	VolumeUSD     float64 `json:"volume_usd"`
	Transactions  int     `json:"transactions"`
	UniqueTraders int     `json:"unique_traders"`
	VolumePercent float64 `json:"volume_percent"` // Percentage of total volume
}

// VolumeTimePoint represents a single point in the volume time series
type VolumeTimePoint struct {
	Timestamp int64   `json:"timestamp"` // Unix timestamp for the hour
	VolumeUSD float64 `json:"volume_usd"`
	Trades    int     `json:"trades"`
}

// TraderGrowthTimePoint represents a single point in the trader growth time series
type TraderGrowthTimePoint struct {
	Timestamp    int64 `json:"timestamp"` // Unix timestamp for the day
	NewTraders   int   `json:"new_traders"`
	TotalTraders int   `json:"total_traders"`
}
