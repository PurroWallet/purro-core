package dtos

// ====================
// Leaderboard API DTOs
// ====================

// LeaderboardRequest represents request parameters for leaderboard
type LeaderboardRequest struct {
	Page            int     `json:"page"`                       // Page number (default: 1)
	Limit           int     `json:"limit"`                      // Records per page (default: 10, max: 50)
	MinVolume       float64 `json:"min_volume,omitempty"`       // Filter by minimum volume
	MinTransactions int     `json:"min_transactions,omitempty"` // Filter by minimum transactions
	StartTime       int64   `json:"start_time,omitempty"`       // Filter by start time (Unix timestamp in seconds)
	EndTime         int64   `json:"end_time,omitempty"`         // Filter by end time (Unix timestamp in seconds)
}

// LeaderboardResponse represents the complete leaderboard response
type LeaderboardResponse struct {
	StartTime  int64           `json:"start_time"` // Start time of the period (Unix timestamp)
	EndTime    int64           `json:"end_time"`   // End time of the period (Unix timestamp)
	Rankings   []TraderRanking `json:"rankings"`
	Pagination PaginationInfo  `json:"pagination"`
	SyncInfo   SyncInfo        `json:"sync_info"`
}

// SyncInfo provides information about data freshness and next update
type SyncInfo struct {
	LastSyncTime    int64 `json:"last_sync_time"`    // When data was last updated (Unix timestamp)
	NextSyncTime    int64 `json:"next_sync_time"`    // When next update is expected (Unix timestamp)
	SecondsToNext   int   `json:"seconds_to_next"`   // Countdown to next sync
	SyncInProgress  bool  `json:"sync_in_progress"`  // Whether sync is currently running
	LastSyncedBlock int64 `json:"last_synced_block"` // Last processed block
	CurrentBlock    int64 `json:"current_block"`     // Latest blockchain block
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
	StartTime      int64                `json:"start_time"` // Start time of the period (Unix timestamp)
	EndTime        int64                `json:"end_time"`   // End time of the period (Unix timestamp)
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
	Address       string  `json:"address"`
	TransferCount int     `json:"transfer_count"`
	VolumeUSD     float64 `json:"volume_usd"`
	UniqueTokens  int     `json:"unique_tokens"`
	LastActivity  int64   `json:"last_activity"` // Unix timestamp
}
