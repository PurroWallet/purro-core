package dtos

// ====================
// Test Swap API DTOs
// ====================

// SwapRequest represents a unified swap request
type SwapRequest struct {
	FromToken       string               `json:"fromToken" example:"0x0000000000000000000000000000000000000000"` // Native HYPE or token address
	ToToken         string               `json:"toToken" example:"0xA0b86991c6218b36c1d19D4a2e9Eb0cE3606eB48"`   // Target token address
	Amount          float64              `json:"amount" example:"0.01"`                                          // Amount of fromToken to swap
	WalletID        string               `json:"walletId,omitempty"`                                             // Optional: If provided, use this wallet
	ExecuteSwap     bool                 `json:"executeSwap" example:"false"`                                    // If true, execute; if false, quote only
	AutoWrap        bool                 `json:"autoWrap" example:"true"`                                        // If true, automatically wrap HYPE to WHYPE if needed
	TransactionData *SwapTransactionData `json:"transactionData,omitempty"`                                      // Optional: Raw transaction data for direct execution
}

// Legacy - kept for backward compatibility
type TestSwapRequest struct {
	FromToken   string  `json:"fromToken" example:"0x0000000000000000000000000000000000000000"` // ETH is zero address
	ToToken     string  `json:"toToken" example:"0xA0b86991c6218b36c1d19D4a2e9Eb0cE3606eB48"`   // USDC
	Amount      float64 `json:"amount" example:"0.01"`                                          // Amount of fromToken to swap
	WalletID    string  `json:"walletId,omitempty"`                                             // Optional: If provided, use this wallet for the swap
	ExecuteSwap bool    `json:"executeSwap" example:"false"`                                    // If true, execute the swap; if false, just get a quote
}

// SwapTransactionData represents transaction data sent from frontend
type SwapTransactionData struct {
	To      string `json:"to"`                // Contract address to send transaction to
	Data    string `json:"data"`              // Transaction calldata
	Value   string `json:"value"`             // Transaction value in hex format
	ChainId string `json:"chainId,omitempty"` // Chain ID in hex format (e.g., "0x3e7")
}

// TestSwapResponse represents a response with swap details
type TestSwapResponse struct {
	Success           bool   `json:"success"`
	Message           string `json:"message,omitempty"`
	FromToken         string `json:"fromToken,omitempty"`
	ToToken           string `json:"toToken,omitempty"`
	FromAmount        string `json:"fromAmount,omitempty"`
	ToAmount          string `json:"toAmount,omitempty"`
	EstimatedGasUsd   string `json:"estimatedGasUsd,omitempty"`
	Protocol          string `json:"protocol,omitempty"`
	FeeRecipient      string `json:"feeRecipient,omitempty"`
	FeeBips           int    `json:"feeBips,omitempty"`
	TxHash            string `json:"txHash,omitempty"`
	AggregatorAddress string `json:"aggregatorAddress,omitempty"`
}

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
	AmountIn         string  `json:"amount_in"`           // Raw amount
	AmountOut        string  `json:"amount_out"`          // Raw amount
	AmountInDecimal  float64 `json:"amount_in_decimal"`   // Real amount (from DB)
	AmountOutDecimal float64 `json:"amount_out_decimal"`  // Real amount (from DB)
	TokenInPriceUSD  float64 `json:"token_in_price_usd"`  // Token IN price (from DB)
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

// ====================
// Swap Transactions API DTOs
// ====================

// SwapTransactionsRequest represents request parameters for swap transactions API
type SwapTransactionsRequest struct {
	Page      int    `json:"page"`                     // Page number (default: 1)
	Limit     int    `json:"limit"`                    // Records per page (default: 10, max: 100)
	StartTime int64  `json:"start_time,omitempty"`     // Unix timestamp start time
	EndTime   int64  `json:"end_time,omitempty"`       // Unix timestamp end time
	SortBy    string `json:"sort_by,omitempty"`        // Field to sort by: timestamp, volume_usd, block_number (default: timestamp)
	SortOrder string `json:"sort_order,omitempty"`     // Sort order: asc, desc (default: desc)
}

// SwapTransactionsResponse represents the complete swap transactions response
type SwapTransactionsResponse struct {
	Transactions []SwapTransactionDTO `json:"transactions"`
	Pagination   PaginationInfo       `json:"pagination"`
	StartTime    int64                `json:"start_time"`
	EndTime      int64                `json:"end_time"`
}
