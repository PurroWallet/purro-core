package dtos

import "time"

// ====================
// Leaderboard API DTOs
// ====================

// LeaderboardRequest represents request parameters for leaderboard
type LeaderboardRequest struct {
	Timeframe       string  `json:"timeframe"`                  // "24h", "7d"
	Page            int     `json:"page"`                       // Page number (default: 1)
	Limit           int     `json:"limit"`                      // Records per page (default: 10, max: 50)
	MinVolume       float64 `json:"min_volume,omitempty"`       // Filter by minimum volume
	MinTransactions int     `json:"min_transactions,omitempty"` // Filter by minimum transactions
}

// LeaderboardResponse represents the complete leaderboard response
type LeaderboardResponse struct {
	Timeframe  string          `json:"timeframe"`
	Rankings   []TraderRanking `json:"rankings"`
	Pagination PaginationInfo  `json:"pagination"`
}

// TraderRanking represents a trader's position in leaderboard
type TraderRanking struct {
	Rank         int     `json:"rank"`
	Address      string  `json:"address"` // Changed from User to Address
	Points       int     `json:"points"`
	VolumeUSD    float64 `json:"volume_usd"`
	Transactions int     `json:"transactions"`
	Tokens       int     `json:"tokens"`
	RankChange   int     `json:"rank_change,omitempty"` // +1 up, -1 down, 0 no change
}

// TraderDetailResponse represents detailed trader information
type TraderDetailResponse struct {
	Address        string               `json:"address"` // Changed from User to Address
	Rank           int                  `json:"rank"`
	Points         int                  `json:"points"`
	VolumeUSD      float64              `json:"volume_usd"`
	Transactions   int                  `json:"transactions"`
	Tokens         int                  `json:"tokens"`
	PointBreakdown PointBreakdown       `json:"point_breakdown"`
	RecentActivity []SwapTransactionDTO `json:"recent_activity,omitempty"`
}

// PointBreakdown shows how points were calculated
type PointBreakdown struct {
	FromVolume       int `json:"from_volume"`        // Points from volume
	FromTransactions int `json:"from_transactions"`  // Points from transaction count
	FromUniqueTokens int `json:"from_unique_tokens"` // Points from unique tokens
	Total            int `json:"total"`              // Total points
}

// PointSystem defines how points are calculated
type PointSystem struct {
	VolumeMultiplier  float64 `json:"volume_multiplier"`   // 0.1 pts per $1 volume
	TransactionPoints int     `json:"transaction_points"`  // 100 pts per transaction
	UniqueTokenPoints int     `json:"unique_token_points"` // 25 pts per unique token
}

// PaginationInfo represents pagination information
type PaginationInfo struct {
	Page       int  `json:"page"`        // Current page number
	Limit      int  `json:"limit"`       // Records per page
	TotalPages int  `json:"total_pages"` // Total number of pages
	HasNext    bool `json:"has_next"`    // Whether there are more pages
	HasPrev    bool `json:"has_prev"`    // Whether there are previous pages
}

// AddressActivity tracks activity metrics for an address
type AddressActivity struct {
	Address       string    `json:"address"`
	TransferCount int       `json:"transfer_count"`
	VolumeUSD     float64   `json:"volume_usd"`
	UniqueTokens  int       `json:"unique_tokens"`
	LastActivity  time.Time `json:"last_activity"`
}
