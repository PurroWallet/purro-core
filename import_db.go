package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	_ "github.com/lib/pq"
)

const (
	HyperliquidAPIURL = "https://api.hyperliquid.xyz/info"
	BlockchainName    = "hyperliquid_dex"
)

// Token represents a cryptocurrency token
type Token struct {
	Blockchain string  `json:"blockchain"`
	Address    string  `json:"address"`
	Symbol     string  `json:"symbol"`
	Name       string  `json:"name"`
	PriceUSD   float64 `json:"price_usd"`
	Timestamp  string  `json:"timestamp"`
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
	log.Println("Connected to database successfully")

	// Fetch data from Hyperliquid
	data, err := fetchHyperliquidData()
	if err != nil {
		log.Fatalf("Failed to fetch data: %v", err)
	}

	// Import tokens and prices
	count, err := importTokensAndPrices(db, data)
	if err != nil {
		log.Fatalf("Failed to import tokens and prices: %v", err)
	}

	log.Printf("Successfully imported %d tokens and prices", count)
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

// importTokensAndPrices imports tokens and prices to the database
func importTokensAndPrices(db *sql.DB, data map[string]string) (int, error) {
	// Start transaction
	tx, err := db.Begin()
	if err != nil {
		return 0, fmt.Errorf("failed to begin transaction: %w", err)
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

		// Insert or update token
		var tokenID int64
		err = tx.QueryRow(
			`INSERT INTO tokens (blockchain, address, symbol, name, created_at, updated_at, active)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (blockchain, address) DO UPDATE
			SET updated_at = $6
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
			return 0, fmt.Errorf("failed to insert token %s: %w", symbol, err)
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
			return 0, fmt.Errorf("failed to insert price for %s: %w", symbol, err)
		}

		count++
	}

	// Commit transaction
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("failed to commit transaction: %w", err)
	}

	return count, nil
}
