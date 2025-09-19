package models

// ====================
// GORM Database Models for Trading System
// ====================

// SyncStatus tracks blockchain sync progress for cronjob
type SyncStatus struct {
	ID              uint   `gorm:"primaryKey;autoIncrement" json:"id"`
	LastSyncedBlock int64  `gorm:"not null;default:0" json:"last_synced_block"` // Last block processed
	CurrentBlock    int64  `gorm:"not null;default:0" json:"current_block"`     // Latest block from chain
	SyncInProgress  bool   `gorm:"default:false" json:"sync_in_progress"`       // Prevent concurrent syncs
	LastSyncTime    int64  `gorm:"autoUpdateTime:milli" json:"last_sync_time"`  // When last sync completed (Unix timestamp)
	ErrorMessage    string `gorm:"type:text" json:"error_message,omitempty"`    // Last sync error if any
	TransfersFound  int    `gorm:"default:0" json:"transfers_found"`            // Transfers found in last sync
	SwapsDetected   int    `gorm:"default:0" json:"swaps_detected"`             // Swaps detected in last sync
	CreatedAt       int64  `gorm:"autoCreateTime:milli" json:"created_at"`      // Creation time (Unix timestamp)
}

// UserTradingActivity stores aggregated trading data per user per hour
type UserTradingActivity struct {
	ID      uint   `gorm:"primaryKey;autoIncrement" json:"id"`
	Address string `gorm:"type:varchar(42);index;not null" json:"address"` // Wallet address
	Hour    int64  `gorm:"index;not null" json:"hour"`                     // Trading hour as Unix timestamp

	// Volume metrics
	TotalVolumeUSD   float64 `gorm:"type:decimal(20,8);default:0" json:"total_volume_usd"` // Total USD volume
	TransactionCount int     `gorm:"default:0" json:"transaction_count"`                   // Number of transactions
	UniqueTokens     int     `gorm:"default:0" json:"unique_tokens"`                       // Number of unique tokens

	// Points calculation (0.1 * volume + 100 * tx + 25 * tokens)
	Points            int `gorm:"default:0" json:"points"`             // Total points
	VolumePoints      int `gorm:"default:0" json:"volume_points"`      // Points from volume
	TransactionPoints int `gorm:"default:0" json:"transaction_points"` // Points from transactions
	TokenPoints       int `gorm:"default:0" json:"token_points"`       // Points from unique tokens

	// Metadata
	LastUpdated int64 `gorm:"autoUpdateTime:milli" json:"last_updated"` // Last update time (Unix timestamp)
	CreatedAt   int64 `gorm:"autoCreateTime:milli" json:"created_at"`   // Creation time (Unix timestamp)
}

// SwapTransaction stores individual swap transaction details
type SwapTransaction struct {
	ID          uint   `gorm:"primaryKey;autoIncrement" json:"id"`
	UserAddress string `gorm:"type:varchar(42);index;not null" json:"user_address"` // User wallet address
	TxHash      string `gorm:"type:varchar(66);unique;not null" json:"tx_hash"`     // Transaction hash
	BlockNumber int64  `gorm:"index" json:"block_number"`                           // Block number
	Timestamp   int64  `gorm:"index" json:"timestamp"`                              // Transaction timestamp (Unix timestamp)

	// Token details
	FromToken  string `gorm:"type:varchar(42);not null" json:"from_token"` // Input token contract
	ToToken    string `gorm:"type:varchar(42);not null" json:"to_token"`   // Output token contract
	FromSymbol string `gorm:"type:varchar(20)" json:"from_symbol"`         // Input token symbol
	ToSymbol   string `gorm:"type:varchar(20)" json:"to_symbol"`           // Output token symbol

	// Amounts (stored as strings to handle big numbers)
	AmountIn  string  `gorm:"type:varchar(100)" json:"amount_in"`   // Input amount (raw)
	AmountOut string  `gorm:"type:varchar(100)" json:"amount_out"`  // Output amount (raw)
	VolumeUSD float64 `gorm:"type:decimal(20,8)" json:"volume_usd"` // USD value

	// Decimal amounts and prices at transaction time
	AmountInDecimal  float64 `gorm:"type:decimal(20,8)" json:"amount_in_decimal"`  // Input amount (decimal)
	AmountOutDecimal float64 `gorm:"type:decimal(20,8)" json:"amount_out_decimal"` // Output amount (decimal)
	FromTokenPrice   float64 `gorm:"type:decimal(20,8)" json:"from_token_price"`   // FROM token price at transaction time
	ToTokenPrice     float64 `gorm:"type:decimal(20,8)" json:"to_token_price"`     // TO token price at transaction time

	// DEX information
	DEXRouter string `gorm:"type:varchar(42)" json:"dex_router"` // DEX router address
	DEXName   string `gorm:"type:varchar(50)" json:"dex_name"`   // DEX name

	CreatedAt int64 `gorm:"autoCreateTime:milli" json:"created_at"` // Creation time (Unix timestamp)
}

// TokenInfo caches token information
type TokenInfo struct {
	Address  string  `gorm:"primaryKey;type:varchar(42)" json:"address"` // Token contract address
	Symbol   string  `gorm:"type:varchar(20)" json:"symbol"`             // Token symbol (ETH, USDT, etc.)
	Name     string  `gorm:"type:varchar(100)" json:"name"`              // Full token name
	Decimals int     `gorm:"default:18" json:"decimals"`                 // Token decimals
	PriceUSD float64 `gorm:"type:decimal(20,8)" json:"price_usd"`        // Current USD price

	LastUpdated int64 `gorm:"autoUpdateTime:milli" json:"last_updated"` // Last update time (Unix timestamp)
	CreatedAt   int64 `gorm:"autoCreateTime:milli" json:"created_at"`   // Creation time (Unix timestamp)
}

// PriceHistory stores historical token prices (from existing price.go)
type PriceHistory struct {
	ID             int     `gorm:"primaryKey;autoIncrement" json:"id"`
	TokenID        int     `gorm:"index;not null" json:"token_id"`
	Blockchain     string  `gorm:"type:varchar(50);index;not null" json:"blockchain"`
	Address        string  `gorm:"type:varchar(255);index;not null" json:"address"`
	Symbol         string  `gorm:"type:varchar(20);not null" json:"symbol"`
	Name           string  `gorm:"type:varchar(100);not null" json:"name"`
	PriceUSD       float64 `gorm:"type:decimal(24,8);not null" json:"price_usd"`
	Volume24h      float64 `gorm:"type:decimal(24,2)" json:"volume_24h"`
	MarketCap      float64 `gorm:"type:decimal(24,2)" json:"market_cap"`
	RecordedAt     int64   `gorm:"index;autoCreateTime:milli" json:"recorded_at"` // Recorded time (Unix timestamp)
	KeepForHistory bool    `gorm:"default:false" json:"keep_for_history"`
}

// ====================
// Table Name Overrides
// ====================

func (SyncStatus) TableName() string {
	return "sync_status"
}

func (UserTradingActivity) TableName() string {
	return "user_trading_activities"
}

func (SwapTransaction) TableName() string {
	return "swap_transactions"
}

func (TokenInfo) TableName() string {
	return "token_infos"
}

func (PriceHistory) TableName() string {
	return "prices"
}

func (TradingWallet) TableName() string {
	return "trading_wallets"
}

func (FundTransfer) TableName() string {
	return "fund_transfers"
}

func (TradingConfig) TableName() string {
	return "trading_configs"
}

// ====================
// Trading Bot Models
// ====================

// TradingWallet represents a bot wallet for automated trading
type TradingWallet struct {
	ID                  string `gorm:"primaryKey;type:uuid;default:gen_random_uuid()" json:"id"`
	Address             string `gorm:"type:varchar(42);unique;not null;index" json:"address"`
	EncryptedPrivateKey string `gorm:"type:text;not null" json:"-"`   // Never expose in JSON
	IsActive            bool   `gorm:"default:true" json:"is_active"` // Can be disabled
	CreatedAt           int64  `gorm:"autoCreateTime:milli" json:"created_at"`
	UpdatedAt           int64  `gorm:"autoUpdateTime:milli" json:"updated_at"`
}

// FundTransfer tracks transfers between wallets for rebalancing
type FundTransfer struct {
	ID           string  `gorm:"primaryKey;type:uuid;default:gen_random_uuid()" json:"id"`
	FromWalletID string  `gorm:"type:uuid;not null;index" json:"from_wallet_id"`
	ToWalletID   string  `gorm:"type:uuid;not null;index" json:"to_wallet_id"`
	FromAddress  string  `gorm:"type:varchar(42);not null;index" json:"from_address"` // Denormalized
	ToAddress    string  `gorm:"type:varchar(42);not null;index" json:"to_address"`   // Denormalized
	Amount       float64 `gorm:"type:decimal(20,8);not null" json:"amount"`           // Amount transferred
	TxHash       string  `gorm:"type:varchar(66);unique;index" json:"tx_hash"`        // Blockchain transaction hash
	Status       string  `gorm:"type:varchar(10);not null;index" json:"status"`       // "PENDING", "SUCCESS", "FAILED"
	CreatedAt    int64   `gorm:"autoCreateTime:milli" json:"created_at"`

	// Relationships
	FromWallet TradingWallet `gorm:"foreignKey:FromWalletID" json:"from_wallet,omitempty"`
	ToWallet   TradingWallet `gorm:"foreignKey:ToWalletID" json:"to_wallet,omitempty"`
}

// TradingConfig stores bot configuration
type TradingConfig struct {
	ID uint `gorm:"primaryKey;autoIncrement" json:"id"`

	// Bot control
	BotEnabled bool `gorm:"default:true" json:"bot_enabled"` // Master switch

	// Timing controls
	TradingIntervalMinSeconds int `gorm:"default:30" json:"trading_interval_min_seconds"`  // Min seconds between bot swaps
	TradingIntervalMaxSeconds int `gorm:"default:300" json:"trading_interval_max_seconds"` // Max seconds between bot swaps
	SwapExecutionDelayMs      int `gorm:"default:500" json:"swap_execution_delay_ms"`      // Delay before each swap execution
	SwapConfirmationWaitMs    int `gorm:"default:2000" json:"swap_confirmation_wait_ms"`   // Wait after swap submission

	// Balance thresholds
	MinBalanceThreshold  float64 `gorm:"type:decimal(20,8);default:0.01" json:"min_balance_threshold"`   // Bot rebalance threshold
	RootWalletMinBalance float64 `gorm:"type:decimal(20,8);default:0.01" json:"root_wallet_min_balance"` // Root wallet minimum for funding

	// Funding settings
	FundingMultiplier float64 `gorm:"type:decimal(4,2);default:1.5" json:"funding_multiplier"` // Fund amount = threshold * multiplier
	GasReserve        float64 `gorm:"type:decimal(20,8);default:0.002" json:"gas_reserve"`     // Gas reserve for funding transactions
	EnableAutoFunding bool    `gorm:"default:true" json:"enable_auto_funding"`                 // Enable automatic funding

	// API settings
	ApiRetryAttempts     int `gorm:"default:3" json:"api_retry_attempts"`      // Max API retry attempts for 500 errors
	ApiRetryDelaySeconds int `gorm:"default:1" json:"api_retry_delay_seconds"` // Base delay for exponential backoff

	// Session defaults
	DefaultMinBalanceThreshold float64 `gorm:"type:decimal(20,8);default:0.01" json:"default_min_balance_threshold"` // Default threshold for sessions
	MaxBotsPerSession          int     `gorm:"default:5" json:"max_bots_per_session"`                                // Maximum bots per trading session

	// Gas Reserve Settings
	GasReserveWellFunded float64 `gorm:"type:decimal(20,8);default:0.003" json:"gas_reserve_well_funded"` // Gas reserve for well-funded bots (>= 0.1)
	GasReserveMedium     float64 `gorm:"type:decimal(20,8);default:0.002" json:"gas_reserve_medium"`      // Gas reserve for medium bots (>= 0.05)
	GasReserveLow        float64 `gorm:"type:decimal(20,8);default:0.0015" json:"gas_reserve_low"`        // Gas reserve for low balance bots (>= 0.01)
	GasReserveEmergency  float64 `gorm:"type:decimal(20,8);default:0.001" json:"gas_reserve_emergency"`   // Emergency gas reserve for very low balance

	// Balance Thresholds
	WellFundedThreshold float64 `gorm:"type:decimal(20,8);default:0.1" json:"well_funded_threshold"`   // Threshold for well-funded classification
	MediumThreshold     float64 `gorm:"type:decimal(20,8);default:0.05" json:"medium_threshold"`       // Threshold for medium-funded classification
	LowThreshold        float64 `gorm:"type:decimal(20,8);default:0.01" json:"low_threshold"`          // Threshold for low-funded classification

	// Swap Percentages
	MaxSwapPercentHype         float64 `gorm:"type:decimal(4,2);default:0.8" json:"max_swap_percent_hype"`         // Max % of HYPE to swap (80%)
	MaxSwapPercentTokens       float64 `gorm:"type:decimal(4,2);default:0.9" json:"max_swap_percent_tokens"`       // Max % of tokens to swap (90%)
	LargestHoldingSwapPercent  float64 `gorm:"type:decimal(4,2);default:0.75" json:"largest_holding_swap_percent"`  // Average swap % for largest holding (75%)

	// Session Timing
	SessionTargetSeconds int `gorm:"default:10" json:"session_target_seconds"` // Target session duration in seconds

	// Wait Times
	WrapConfirmationMs int `gorm:"default:3000" json:"wrap_confirmation_ms"` // Wait time after wrap operations (ms)
	SwapConfirmationMs int `gorm:"default:5000" json:"swap_confirmation_ms"` // Wait time after swap operations (ms)

	// Timestamps
	UpdatedAt int64 `gorm:"autoUpdateTime:milli" json:"updated_at"`
	CreatedAt int64 `gorm:"autoCreateTime:milli" json:"created_at"`
}

// ====================
// Index Definitions (GORM auto-creates these based on struct tags)
// ====================
// sync_status:
//   - PRIMARY KEY (id)
//   - Only one record should exist
//
// user_trading_activities:
//   - PRIMARY KEY (id)
//   - INDEX (address)
//   - INDEX (date)
//   - UNIQUE INDEX (address, hour) - one record per user per hour
//
// swap_transactions:
//   - PRIMARY KEY (id)
//   - INDEX (user_address)
//   - UNIQUE INDEX (tx_hash)
//   - INDEX (block_number)
//   - INDEX (timestamp)
//
// token_infos:
//   - PRIMARY KEY (address)
//
// prices:
//   - PRIMARY KEY (id)
//   - INDEX (token_id)
//   - INDEX (blockchain)
//   - INDEX (address)
//   - INDEX (recorded_at)
//
// trading_wallets:
//   - PRIMARY KEY (id) - UUID
//   - UNIQUE INDEX (address) - Wallet address
//   - INDEX (is_active) - For finding active wallets
//
// fund_transfers:
//   - PRIMARY KEY (id) - UUID
//   - INDEX (from_wallet_id, to_wallet_id) - Transfer relationships
//   - INDEX (from_address, to_address) - Address-based queries
//   - UNIQUE INDEX (tx_hash) - Blockchain transaction hash
//   - INDEX (status) - Transfer status queries
//
// trading_configs:
//   - PRIMARY KEY (id) - Only one config record should exist
