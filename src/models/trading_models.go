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

func (BotTrade) TableName() string {
	return "bot_trades"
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
	ID                     string  `gorm:"primaryKey;type:uuid;default:gen_random_uuid()" json:"id"`
	Address                string  `gorm:"type:varchar(42);unique;not null;index" json:"address"`
	EncryptedPrivateKey    string  `gorm:"type:text;not null" json:"-"`                                    // Never expose in JSON
	Balance                float64 `gorm:"type:decimal(20,8);default:0" json:"balance"`                   // ETH balance
	IsActive               bool    `gorm:"default:true" json:"is_active"`                                  // Can be disabled
	LastTradeTime          int64   `gorm:"index" json:"last_trade_time,omitempty"`                        // Unix timestamp
	TotalTrades            int     `gorm:"default:0" json:"total_trades"`                                  // Number of trades made
	TotalVolume            float64 `gorm:"type:decimal(20,8);default:0" json:"total_volume"`              // Total volume traded
	TotalProfit            float64 `gorm:"type:decimal(20,8);default:0" json:"total_profit"`              // Total profit/loss
	WinCount               int     `gorm:"default:0" json:"win_count"`                                     // Winning trades
	LossCount              int     `gorm:"default:0" json:"loss_count"`                                    // Losing trades
	CurrentStreak          int     `gorm:"default:0" json:"current_streak"`                               // Current win/loss streak (+ for wins, - for losses)
	BestStreak             int     `gorm:"default:0" json:"best_streak"`                                   // Best winning streak
	LastRebalanceTime      int64   `json:"last_rebalance_time,omitempty"`                                 // Last time funds were rebalanced
	PendingRebalanceAmount float64 `gorm:"type:decimal(20,8);default:0" json:"pending_rebalance_amount"` // Amount waiting to be rebalanced
	CreatedAt              int64   `gorm:"autoCreateTime:milli" json:"created_at"`
	UpdatedAt              int64   `gorm:"autoUpdateTime:milli" json:"updated_at"`
}

// BotTrade represents individual trades made by trading bots
type BotTrade struct {
	ID          string  `gorm:"primaryKey;type:uuid;default:gen_random_uuid()" json:"id"`
	WalletID    string  `gorm:"type:uuid;not null;index" json:"wallet_id"`
	WalletAddr  string  `gorm:"type:varchar(42);not null;index" json:"wallet_address"` // Denormalized for easy queries
	TokenPair   string  `gorm:"type:varchar(20);not null;index" json:"token_pair"`     // e.g., "ETH/USDT"
	TradeType   string  `gorm:"type:varchar(4);not null" json:"trade_type"`            // "BUY" or "SELL"
	Amount      float64 `gorm:"type:decimal(20,8);not null" json:"amount"`             // Amount traded
	Price       float64 `gorm:"type:decimal(20,8);not null" json:"price"`              // Price at trade
	TxHash      string  `gorm:"type:varchar(66);unique;index" json:"tx_hash"`          // Blockchain transaction hash
	Status      string  `gorm:"type:varchar(10);not null;index" json:"status"`        // "PENDING", "SUCCESS", "FAILED"
	GasUsed     int64   `json:"gas_used,omitempty"`                                    // Gas consumed
	Profit      float64 `gorm:"type:decimal(20,8)" json:"profit,omitempty"`           // Profit/loss for this trade
	Timestamp   int64   `gorm:"index;not null" json:"timestamp"`                      // When trade was executed (Unix timestamp)
	BlockNumber int64   `gorm:"index" json:"block_number,omitempty"`                  // Block number where trade was mined
	CreatedAt   int64   `gorm:"autoCreateTime:milli" json:"created_at"`

	// Relationships
	Wallet TradingWallet `gorm:"foreignKey:WalletID" json:"wallet,omitempty"`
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
	Status       string  `gorm:"type:varchar(10);not null;index" json:"status"`      // "PENDING", "SUCCESS", "FAILED"
	GasUsed      int64   `json:"gas_used,omitempty"`                                  // Gas consumed
	Reason       string  `gorm:"type:varchar(50)" json:"reason"`                      // "REBALANCE", "INITIAL_FUND"
	Timestamp    int64   `gorm:"index;not null" json:"timestamp"`                    // When transfer was initiated (Unix timestamp)
	CreatedAt    int64   `gorm:"autoCreateTime:milli" json:"created_at"`

	// Relationships
	FromWallet TradingWallet `gorm:"foreignKey:FromWalletID" json:"from_wallet,omitempty"`
	ToWallet   TradingWallet `gorm:"foreignKey:ToWalletID" json:"to_wallet,omitempty"`
}

// TradingConfig stores bot configuration
type TradingConfig struct {
	ID                        uint    `gorm:"primaryKey;autoIncrement" json:"id"`
	BotEnabled                bool    `gorm:"default:true" json:"bot_enabled"`                                              // Master switch
	TradingIntervalMinSeconds int     `gorm:"default:30" json:"trading_interval_min_seconds"`                               // Min seconds between trades
	TradingIntervalMaxSeconds int     `gorm:"default:300" json:"trading_interval_max_seconds"`                              // Max seconds between trades
	MinTradeAmount            float64 `gorm:"type:decimal(20,8);default:0.1" json:"min_trade_amount"`                       // Min ETH per trade
	MaxTradeAmount            float64 `gorm:"type:decimal(20,8);default:10" json:"max_trade_amount"`                        // Max ETH per trade
	InitialWalletBalance      float64 `gorm:"type:decimal(20,8);default:100" json:"initial_wallet_balance"`                 // Starting balance for new wallets
	MinBalanceThreshold       float64 `gorm:"type:decimal(20,8);default:1" json:"min_balance_threshold"`                    // Rebalance when below this
	RebalanceAmount           float64 `gorm:"type:decimal(20,8);default:50" json:"rebalance_amount"`                        // Amount to transfer during rebalance
	GasPriceGwei              int     `gorm:"default:20" json:"gas_price_gwei"`                                             // Gas price in Gwei
	MaxActiveWallets          int     `gorm:"default:100" json:"max_active_wallets"`                                        // Max wallets that can trade
	WinRateBias               float64 `gorm:"type:decimal(5,4);default:0.6" json:"win_rate_bias"`                           // Simulate 60% win rate
	ProfitLossRatio           float64 `gorm:"type:decimal(5,4);default:1.5" json:"profit_loss_ratio"`                       // Winners gain 1.5x what losers lose
	UpdatedAt                 int64   `gorm:"autoUpdateTime:milli" json:"updated_at"`
	CreatedAt                 int64   `gorm:"autoCreateTime:milli" json:"created_at"`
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
//   - INDEX (last_trade_time) - For scheduling trades
//
// bot_trades:
//   - PRIMARY KEY (id) - UUID
//   - INDEX (wallet_id) - Foreign key to trading_wallets
//   - INDEX (wallet_addr) - For easy queries without joins
//   - INDEX (token_pair) - For pair-specific queries
//   - UNIQUE INDEX (tx_hash) - Blockchain transaction hash
//   - INDEX (status) - Trade status queries
//   - INDEX (timestamp) - Time-based queries
//
// fund_transfers:
//   - PRIMARY KEY (id) - UUID
//   - INDEX (from_wallet_id, to_wallet_id) - Transfer relationships
//   - INDEX (from_address, to_address) - Address-based queries
//   - UNIQUE INDEX (tx_hash) - Blockchain transaction hash
//   - INDEX (status) - Transfer status queries
//   - INDEX (timestamp) - Time-based queries
//
// trading_configs:
//   - PRIMARY KEY (id) - Only one config record should exist
