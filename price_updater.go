package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	_ "github.com/lib/pq"
)

// Local constants
const (
	// DefaultInterval is the default interval for price updates
	DefaultInterval = 1 * time.Hour
	// LogFile is the log file for price updater
	LogFile = "price_updater.log"
	// DataRetentionDays is the number of days to keep price data
	DataRetentionDays = 7
)

func main() {
	logFile, err := os.OpenFile(LogFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
	if err != nil {
		log.Fatalf("Failed to open log file: %v", err)
	}
	defer logFile.Close()
	log.SetOutput(logFile)

	// Parse command line arguments
	interval := DefaultInterval
	if len(os.Args) > 1 {
		// Try to parse interval
		if d, err := time.ParseDuration(os.Args[1]); err == nil {
			interval = d
		}
	}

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

	log.Printf("Starting price updater with interval: %v", interval)
	fmt.Printf("Price updater started with interval: %v. Logs are being written to %s\n", interval, LogFile)

	// Set up signal handling
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	// Set up ticker
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	// Run immediately on startup
	updatePrices(db)

	// Main loop
	for {
		select {
		case <-ticker.C:
			updatePrices(db)
		case sig := <-sigChan:
			log.Printf("Received signal %v, shutting down", sig)
			fmt.Printf("Received signal %v, shutting down\n", sig)
			return
		}
	}
}

// updatePrices fetches prices from Hyperliquid and updates the database
func updatePrices(db *sql.DB) {
	log.Printf("Updating prices from Hyperliquid...")
	fmt.Printf("Updating prices from Hyperliquid...\n")

	// Fetch data from Hyperliquid
	data, err := fetchHyperliquidData()
	if err != nil {
		log.Printf("Failed to fetch data: %v", err)
		fmt.Printf("Failed to fetch data: %v\n", err)
		return
	}

	// Start transaction
	tx, err := db.Begin()
	if err != nil {
		log.Printf("Failed to begin transaction: %v", err)
		fmt.Printf("Failed to begin transaction: %v\n", err)
		return
	}
	defer tx.Rollback()

	count := 0
	now := time.Now()

	for symbol, priceStr := range data {
		// Skip tokens with @ prefix (they are internal IDs)
		if strings.HasPrefix(symbol, "@") {
			continue
		}

		// Parse price
		var price float64
		_, err := fmt.Sscanf(priceStr, "%f", &price)
		if err != nil {
			log.Printf("Failed to parse price for %s: %v", symbol, err)
			continue
		}

		// Get token ID
		var tokenID int64
		err = tx.QueryRow(
			"SELECT id FROM tokens WHERE blockchain = $1 AND address = $2",
			BlockchainName,
			symbol,
		).Scan(&tokenID)

		if err != nil {
			if err == sql.ErrNoRows {
				// Token doesn't exist, create it
				err = tx.QueryRow(
					`INSERT INTO tokens (blockchain, address, symbol, name, created_at, updated_at, active)
					VALUES ($1, $2, $3, $4, $5, $6, $7)
					RETURNING id`,
					BlockchainName,
					symbol,
					symbol,
					symbol,
					now,
					now,
					true,
				).Scan(&tokenID)

				if err != nil {
					log.Printf("Failed to insert token %s: %v", symbol, err)
					continue
				}
				log.Printf("Added new token: %s", symbol)
			} else {
				log.Printf("Failed to get token ID for %s: %v", symbol, err)
				continue
			}
		}

		// Insert price
		_, err = tx.Exec(
			`INSERT INTO token_prices (token_id, price_usd, recorded_at)
			VALUES ($1, $2, $3)`,
			tokenID,
			price,
			now,
		)

		if err != nil {
			log.Printf("Failed to insert price for %s: %v", symbol, err)
			continue
		}

		count++
	}

	// Commit transaction
	if err := tx.Commit(); err != nil {
		log.Printf("Failed to commit transaction: %v", err)
		fmt.Printf("Failed to commit transaction: %v\n", err)
		return
	}

	log.Printf("Successfully updated %d token prices", count)
	fmt.Printf("Successfully updated %d token prices\n", count)

	// Clean up old price data
	err = CleanupOldPrices(db, DataRetentionDays)
	if err != nil {
		log.Printf("Failed to clean up old prices: %v", err)
		fmt.Printf("Failed to clean up old prices: %v\n", err)
	}
}

// fetchHyperliquidData fetches data from Hyperliquid API
func fetchHyperliquidData() (map[string]string, error) {
	// Create request body
	requestBody := map[string]string{
		"type": "allMids",
	}

	requestJSON, err := json.Marshal(requestBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	// Create request
	req, err := http.NewRequest("POST", HyperliquidAPIURL, bytes.NewBuffer(requestJSON))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	// Execute request
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to execute request: %w", err)
	}
	defer resp.Body.Close()

	// Check response status
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API returned non-OK status: %d", resp.StatusCode)
	}

	// Read response body
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	// Parse response
	var response map[string]string
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	return response, nil
}
