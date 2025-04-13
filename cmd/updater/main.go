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

// API URLs
const (
	// HyperliquidAPIBaseURL is the base URL for Hyperliquid API
	HyperliquidAPIBaseURL = "https://api.hyperliquid.xyz"

	// HyperliquidInfoURL is the URL for Hyperliquid info API
	HyperliquidInfoURL = HyperliquidAPIBaseURL + "/info"
)

// Blockchain constants
const (
	// BlockchainName is the name of the blockchain
	BlockchainName = "hyperliquid_dex"
)

// Local constants
const (
	DefaultInterval = 1 * time.Hour
	LogFile         = "price_updater.log"
)

func main() {
	logFile, err := os.OpenFile(LogFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
	if err != nil {
		log.Fatalf("Failed to open log file: %v", err)
	}
	defer logFile.Close()

	log.SetOutput(io.MultiWriter(os.Stdout, logFile))

	// Parse interval from command line arguments
	interval := DefaultInterval
	if len(os.Args) > 1 {
		intervalStr := os.Args[1]
		parsedInterval, err := time.ParseDuration(intervalStr)
		if err != nil {
			log.Fatalf("Invalid interval format: %v. Use format like 1h, 30m, etc.", err)
		}
		interval = parsedInterval
	}

	log.Printf("Price updater started with interval: %s. Logs are being written to %s", interval, LogFile)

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

	// Set up ticker for periodic updates
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	// Set up signal handling for graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	// Do an initial update
	updatePrices(db)

	// Main loop
	for {
		select {
		case <-ticker.C:
			updatePrices(db)
		case sig := <-sigChan:
			log.Printf("Received signal %v, shutting down...", sig)
			return
		}
	}
}

func updatePrices(db *sql.DB) {
	log.Println("Updating prices from Hyperliquid...")

	// Get all active tokens
	rows, err := db.Query("SELECT id, address FROM tokens WHERE active = true")
	if err != nil {
		log.Printf("Failed to get tokens: %v", err)
		return
	}
	defer rows.Close()

	var tokens []struct {
		ID      int64
		Address string
	}

	for rows.Next() {
		var token struct {
			ID      int64
			Address string
		}
		err := rows.Scan(&token.ID, &token.Address)
		if err != nil {
			log.Printf("Failed to scan token: %v", err)
			return
		}
		tokens = append(tokens, token)
	}

	if err = rows.Err(); err != nil {
		log.Printf("Error iterating tokens: %v", err)
		return
	}

	// Get prices for all tokens
	prices, err := getPrices()
	if err != nil {
		log.Printf("Failed to get prices: %v", err)
		return
	}

	// Begin transaction
	tx, err := db.Begin()
	if err != nil {
		log.Printf("Failed to begin transaction: %v", err)
		return
	}
	defer func() {
		if err != nil {
			tx.Rollback()
			return
		}
		err = tx.Commit()
		if err != nil {
			log.Printf("Failed to commit transaction: %v", err)
		}
	}()

	// Prepare statement for inserting prices
	stmt, err := tx.Prepare("INSERT INTO token_prices (token_id, price_usd, recorded_at) VALUES ($1, $2, $3)")
	if err != nil {
		log.Printf("Failed to prepare statement: %v", err)
		return
	}
	defer stmt.Close()

	// Insert prices for each token
	count := 0
	now := time.Now()
	for _, token := range tokens {
		price, ok := prices[token.Address]
		if !ok {
			continue
		}

		_, err = stmt.Exec(token.ID, price, now)
		if err != nil {
			log.Printf("Failed to insert price for token %d: %v", token.ID, err)
			continue
		}
		count++
	}

	log.Printf("Successfully updated %d token prices", count)
}

func getPrices() (map[string]float64, error) {
	// Create request body
	requestBody := map[string]interface{}{
		"type": "meta",
	}

	// Marshal request body
	requestJSON, err := json.Marshal(requestBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	// Create request
	req, err := http.NewRequest("POST", HyperliquidInfoURL, bytes.NewBuffer(requestJSON))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	// Set headers
	req.Header.Set("Content-Type", "application/json")

	// Send request
	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	// Read response body
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	// Parse response
	var response struct {
		Universe []struct {
			Name  string `json:"name"`
			Szabo string `json:"szabo"`
		} `json:"universe"`
	}

	err = json.Unmarshal(body, &response)
	if err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	// Extract prices
	prices := make(map[string]float64)
	for _, token := range response.Universe {
		// Convert price from szabo (10^-6 ETH) to USD
		priceStr := strings.TrimSpace(token.Szabo)
		if priceStr == "" {
			continue
		}

		var price float64
		_, err := fmt.Sscanf(priceStr, "%f", &price)
		if err != nil {
			log.Printf("Failed to parse price for token %s: %v", token.Name, err)
			continue
		}

		// Store price
		prices[token.Name] = price
	}

	return prices, nil
}
