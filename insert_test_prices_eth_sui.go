package main

import (
	"database/sql"
	"fmt"
	"log"
	"time"

	_ "github.com/lib/pq"
)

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

	// Insert test prices for ETH (ID: 134)
	insertTestPrices(db, 134, "ETH", 1603.95, -2.5) // ETH down 2.5%

	// Insert test prices for SUI (ID: 26)
	insertTestPrices(db, 26, "SUI", 2.3296, 5.8) // SUI up 5.8%

	fmt.Println("Successfully inserted test price data for ETH and SUI")
}

func insertTestPrices(db *sql.DB, tokenID int64, symbol string, currentPrice float64, changePercent float64) {
	// Get current price
	var existingPrice float64
	var currentTime time.Time
	err := db.QueryRow(
		"SELECT price_usd, recorded_at FROM token_prices WHERE token_id = $1 ORDER BY recorded_at DESC LIMIT 1",
		tokenID,
	).Scan(&existingPrice, &currentTime)
	if err != nil {
		if err == sql.ErrNoRows {
			log.Printf("No current price found for %s, using provided price", symbol)
			existingPrice = currentPrice
			currentTime = time.Now()
		} else {
			log.Fatalf("Failed to get current price for %s: %v", symbol, err)
		}
	}

	// Calculate previous price based on change percent
	previousPrice := existingPrice / (1 + (changePercent / 100))
	previousTime := currentTime.Add(-2 * time.Hour)

	// Insert previous price
	_, err = db.Exec(
		"INSERT INTO token_prices (token_id, price_usd, recorded_at) VALUES ($1, $2, $3)",
		tokenID,
		previousPrice,
		previousTime,
	)
	if err != nil {
		log.Fatalf("Failed to insert previous price for %s: %v", symbol, err)
	}
	log.Printf("Inserted previous %s price: $%.2f at %v", symbol, previousPrice, previousTime)

	fmt.Printf("Token: %s\n", symbol)
	fmt.Printf("Current price: $%.2f at %v\n", existingPrice, currentTime)
	fmt.Printf("Previous price: $%.2f at %v\n", previousPrice, previousTime)
	fmt.Printf("Expected change: %.2f%%\n\n", changePercent)
}
