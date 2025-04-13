package main

import (
	"database/sql"
	"fmt"
	"log"
	"time"

	_ "github.com/lib/pq"
)

type TokenData struct {
	ID            int64
	Symbol        string
	CurrentPrice  float64
	ChangePercent float64
}

func main() {
	// Connect to database
	connStr := "user=postgres password=123123 dbname=purro_token_prices sslmode=disable"
	db, err := sql.Open("postgres", connStr)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	// Test connection
	err = db.Ping()
	if err != nil {
		log.Fatalf("Failed to ping database: %v", err)
	}
	log.Printf("Connected to database successfully")

	// Define tokens with their change percentages
	tokens := []TokenData{
		{ID: 94, Symbol: "BTC", CurrentPrice: 84476.5, ChangePercent: 5.26},    // BTC up 5.26%
		{ID: 134, Symbol: "ETH", CurrentPrice: 1603.95, ChangePercent: -2.5},   // ETH down 2.5%
		{ID: 26, Symbol: "SUI", CurrentPrice: 2.3296, ChangePercent: 5.8},      // SUI up 5.8%
		{ID: 158, Symbol: "SOL", CurrentPrice: 129.705, ChangePercent: 3.2},    // SOL up 3.2%
		{ID: 69, Symbol: "BNB", CurrentPrice: 587.095, ChangePercent: -1.8},    // BNB down 1.8%
		{ID: 43, Symbol: "LINK", CurrentPrice: 12.8615, ChangePercent: 7.4},    // LINK up 7.4%
		{ID: 154, Symbol: "DOGE", CurrentPrice: 0.16483, ChangePercent: -4.3},  // DOGE down 4.3%
		{ID: 61, Symbol: "XRP", CurrentPrice: 2.182, ChangePercent: 2.1},       // XRP up 2.1%
		{ID: 142, Symbol: "ADA", CurrentPrice: 0.650235, ChangePercent: -0.9},  // ADA down 0.9%
		{ID: 7, Symbol: "UNI", CurrentPrice: 5.4088, ChangePercent: 1.5},       // UNI up 1.5%
		{ID: 82, Symbol: "AVAX", CurrentPrice: 19.8695, ChangePercent: -3.7},   // AVAX down 3.7%
		{ID: 66, Symbol: "RNDR", CurrentPrice: 6.8952, ChangePercent: 9.2},     // RNDR up 9.2%
		{ID: 51, Symbol: "OP", CurrentPrice: 0.68876, ChangePercent: -5.1},     // OP down 5.1%
		{ID: 6, Symbol: "TIA", CurrentPrice: 2.5517, ChangePercent: 8.3},       // TIA up 8.3%
		{ID: 140, Symbol: "INJ", CurrentPrice: 8.2709, ChangePercent: -6.7},    // INJ down 6.7%
	}

	// Insert test prices for each token
	for _, token := range tokens {
		insertTestPrices(db, token.ID, token.Symbol, token.CurrentPrice, token.ChangePercent)
	}

	fmt.Println("Successfully inserted test price data for multiple tokens")
}

func insertTestPrices(db *sql.DB, tokenID int64, symbol string, currentPrice float64, changePercent float64) {
	// Get current time
	currentTime := time.Now()
	
	// Calculate previous price based on change percent
	previousPrice := currentPrice / (1 + (changePercent / 100))
	previousTime := currentTime.Add(-2 * time.Hour)

	// Insert previous price
	_, err := db.Exec(
		"INSERT INTO token_prices (token_id, price_usd, recorded_at) VALUES ($1, $2, $3)",
		tokenID,
		previousPrice,
		previousTime,
	)
	if err != nil {
		log.Printf("Failed to insert previous price for %s: %v", symbol, err)
		return
	}
	
	// Insert current price (if it doesn't exist)
	var count int
	err = db.QueryRow("SELECT COUNT(*) FROM token_prices WHERE token_id = $1 AND recorded_at > $2", tokenID, currentTime.Add(-10*time.Minute)).Scan(&count)
	if err != nil {
		log.Printf("Failed to check for existing current price for %s: %v", symbol, err)
		return
	}
	
	if count == 0 {
		_, err = db.Exec(
			"INSERT INTO token_prices (token_id, price_usd, recorded_at) VALUES ($1, $2, $3)",
			tokenID,
			currentPrice,
			currentTime,
		)
		if err != nil {
			log.Printf("Failed to insert current price for %s: %v", symbol, err)
			return
		}
	}

	log.Printf("Inserted price data for %s (ID: %d)", symbol, tokenID)
	fmt.Printf("Token: %s\n", symbol)
	fmt.Printf("Current price: $%.2f\n", currentPrice)
	fmt.Printf("Previous price: $%.2f\n", previousPrice)
	fmt.Printf("Expected change: %.2f%%\n\n", changePercent)
}
