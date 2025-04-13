package entity

import (
	"time"
)

// TokenPrice represents a price record for a token at a specific time
type TokenPrice struct {
	ID         int64     `json:"id"`
	TokenID    int64     `json:"token_id"`
	PriceUSD   float64   `json:"price_usd"`
	Volume24h  float64   `json:"volume_24h"`
	MarketCap  float64   `json:"market_cap"`
	RecordedAt time.Time `json:"recorded_at"`
}

// PriceChange represents the price change for a token over a time interval
type PriceChange struct {
	TokenID       int64   `json:"token_id"`
	Blockchain    string  `json:"blockchain"`
	Address       string  `json:"address"`
	Symbol        string  `json:"symbol"`
	Name          string  `json:"name"`
	CurrentPrice  float64 `json:"current_price"`
	PreviousPrice float64 `json:"previous_price"`
	ChangePercent float64 `json:"change_percent"`
	TimeInterval  string  `json:"time_interval"`
}

// TokenPriceImport represents the data structure for importing token prices
type TokenPriceImport struct {
	Blockchain string  `json:"blockchain"`
	Address    string  `json:"address"`
	PriceUSD   float64 `json:"price_usd"`
	Volume24h  float64 `json:"volume_24h"`
	MarketCap  float64 `json:"market_cap"`
}
