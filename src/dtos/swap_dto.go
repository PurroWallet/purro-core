package dtos

// ====================
// Swap Volume API DTOs
// ====================

// SwapVolumeRequest represents request parameters for swap volume API
type SwapVolumeRequest struct {
	Address   string `json:"address" validate:"required"`
	Timeframe string `json:"timeframe" validate:"required"`  // "24h", "7d"
	Page      int    `json:"page" validate:"min=1"`          // Page number (default: 1)
	Limit     int    `json:"limit" validate:"min=1,max=100"` // Records per page (default: 10, max: 100)
}

// SwapVolumeResponse represents the complete swap volume response
type SwapVolumeResponse struct {
	Address      string               `json:"address"`
	Timeframe    string               `json:"timeframe"`
	Summary      SwapVolumeSummary    `json:"summary"`
	Breakdown    SwapVolumeBreakdown  `json:"breakdown"`
	Transactions []SwapTransactionDTO `json:"transactions"`
	Pagination   SwapVolumePagination `json:"pagination"`
}

// SwapVolumeSummary represents aggregated volume metrics
type SwapVolumeSummary struct {
	TotalVolumeUSD   float64 `json:"total_volume_usd"`
	TransactionCount int     `json:"transaction_count"`
	UniqueTokens     int     `json:"unique_tokens"`
	UniqueDEXes      int     `json:"unique_dexes"`
}

// SwapVolumeBreakdown represents volume breakdown by DEX and token
type SwapVolumeBreakdown struct {
	ByDEX   []DEXVolume   `json:"by_dex"`
	ByToken []TokenVolume `json:"by_token"`
}

// DEXVolume represents volume breakdown by DEX
type DEXVolume struct {
	Name       string  `json:"name"`
	Address    string  `json:"address"`
	VolumeUSD  float64 `json:"volume_usd"`
	TxCount    int     `json:"tx_count"`
	Percentage float64 `json:"percentage"`
}

// TokenVolume represents volume breakdown by token
type TokenVolume struct {
	Symbol     string  `json:"symbol"`
	Address    string  `json:"address"`
	VolumeUSD  float64 `json:"volume_usd"`
	TxCount    int     `json:"tx_count"`
	Percentage float64 `json:"percentage"`
}

// SwapTransactionDTO represents a single swap transaction for API response
type SwapTransactionDTO struct {
	Hash             string  `json:"hash"`
	BlockNumber      int64   `json:"block_number"`
	UserAddress      string  `json:"user_address"`
	DEXAddress       string  `json:"dex_address"`
	DEXName          string  `json:"dex_name"`
	TokenInAddress   string  `json:"token_in_address"`
	TokenOutAddress  string  `json:"token_out_address"`
	TokenInSymbol    string  `json:"token_in_symbol"`
	TokenOutSymbol   string  `json:"token_out_symbol"`
	AmountIn         string  `json:"amount_in"`          // Raw amount
	AmountOut        string  `json:"amount_out"`         // Raw amount
	AmountInDecimal  float64 `json:"amount_in_decimal"`  // Real amount (from DB)
	AmountOutDecimal float64 `json:"amount_out_decimal"` // Real amount (from DB)
	TokenInPriceUSD  float64 `json:"token_in_price_usd"` // Token IN price (from DB)
	TokenOutPriceUSD float64 `json:"token_out_price_usd"` // Token OUT price (from DB)
	VolumeUSD        float64 `json:"volume_usd"`
	Timestamp        int64   `json:"timestamp"` // Unix timestamp
}

// SwapVolumePagination represents pagination info
type SwapVolumePagination struct {
	Page         int  `json:"page"`          // Current page number
	Limit        int  `json:"limit"`         // Records per page
	TotalRecords int  `json:"total_records"` // Total number of records
	TotalPages   int  `json:"total_pages"`   // Total number of pages
	HasNext      bool `json:"has_next"`      // Whether there are more pages
	HasPrev      bool `json:"has_prev"`      // Whether there are previous pages
}
