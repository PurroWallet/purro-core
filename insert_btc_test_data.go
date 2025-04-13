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

	// Insert test prices for BTC (ID: 94)
	// Current time
	now := time.Now()
	
	// Insert prices for the last 24 hours (one entry per hour)
	// Starting price: $80,000
	// Ending price: $84,000
	// This will show an overall 5% increase over 24 hours
	startPrice := 80000.0
	endPrice := 84000.0
	
	// Calculate price increment per hour
	priceIncrement := (endPrice - startPrice) / 24.0
	
	// Insert prices
	for i := 24; i >= 0; i-- {
		timestamp := now.Add(-time.Duration(i) * time.Hour)
		price := startPrice + (priceIncrement * float64(24-i))
		
		_, err := db.Exec(
			"INSERT INTO token_prices (token_id, price_usd, recorded_at) VALUES ($1, $2, $3)",
			94, // BTC token ID
			price,
			timestamp,
		)
		if err != nil {
			log.Printf("Failed to insert price for BTC at %v: %v", timestamp, err)
			continue
		}
		
		log.Printf("Inserted BTC price: $%.2f at %v", price, timestamp)
	}
	
	fmt.Println("Successfully inserted test price data for BTC")
}
