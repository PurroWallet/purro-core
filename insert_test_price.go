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

	// Get BTC token ID
	var tokenID int64
	err = db.QueryRow("SELECT id FROM tokens WHERE symbol = 'BTC'").Scan(&tokenID)
	if err != nil {
		log.Fatalf("Failed to get BTC token ID: %v", err)
	}
	log.Printf("BTC token ID: %d", tokenID)

	// Get current price
	var currentPrice float64
	var currentTime time.Time
	err = db.QueryRow(
		"SELECT price_usd, recorded_at FROM token_prices WHERE token_id = $1 ORDER BY recorded_at DESC LIMIT 1",
		tokenID,
	).Scan(&currentPrice, &currentTime)
	if err != nil {
		log.Fatalf("Failed to get current price: %v", err)
	}
	log.Printf("Current BTC price: $%.2f at %v", currentPrice, currentTime)

	// Insert a previous price (2 hours ago, 5% lower)
	previousTime := currentTime.Add(-2 * time.Hour)
	previousPrice := currentPrice * 0.95 // 5% lower than current price

	_, err = db.Exec(
		"INSERT INTO token_prices (token_id, price_usd, recorded_at) VALUES ($1, $2, $3)",
		tokenID,
		previousPrice,
		previousTime,
	)
	if err != nil {
		log.Fatalf("Failed to insert previous price: %v", err)
	}
	log.Printf("Inserted previous BTC price: $%.2f at %v", previousPrice, previousTime)

	fmt.Printf("Successfully inserted test price data for BTC:\n")
	fmt.Printf("Current price: $%.2f at %v\n", currentPrice, currentTime)
	fmt.Printf("Previous price: $%.2f at %v\n", previousPrice, previousTime)
	fmt.Printf("Expected change: +5.26%%\n")
}
