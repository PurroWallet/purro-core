package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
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
	ID         int64
	Blockchain string
	Address    string
	Symbol     string
	Name       string
	Active     bool
}

func main() {
	// Connect to database
	db, err := sql.Open("postgres", "user=postgres dbname=purro_token_prices sslmode=disable")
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

	// Check command line arguments
	if len(os.Args) > 1 && os.Args[1] == "import-tokens" {
		// Import all tokens
		if err := importAllTokens(db); err != nil {
			log.Fatalf("Failed to import tokens: %v", err)
		}
	} else if len(os.Args) > 1 && os.Args[1] == "import-prices" {
		// Import latest prices
		if err := importLatestPrices(db); err != nil {
			log.Fatalf("Failed to import prices: %v", err)
		}
	} else {
		log.Println("Usage:")
		log.Println("  go run scripts/import_hyperliquid.go import-tokens  # Import all tokens")
		log.Println("  go run scripts/import_hyperliquid.go import-prices  # Import latest prices")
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

// importAllTokens imports all tokens from Hyperliquid
func importAllTokens(db *sql.DB) error {
	log.Println("Importing all tokens from Hyperliquid...")
	
	// Fetch data from Hyperliquid
	data, err := fetchHyperliquidData()
	if err != nil {
		return err
	}
	
	// Import tokens
	ctx := context.Background()
	count := 0
	
	for symbol := range data {
		// Skip tokens with @ prefix (they are internal IDs)
		if strings.HasPrefix(symbol, "@") {
			continue
		}
		
		// Check if token already exists
		var exists bool
		err := db.QueryRowContext(
			ctx,
			"SELECT EXISTS(SELECT 1 FROM tokens WHERE blockchain = $1 AND address = $2)",
			BlockchainName,
			symbol,
		).Scan(&exists)
		
		if err != nil {
			return fmt.Errorf("failed to check if token exists: %w", err)
		}
		
		if exists {
			log.Printf("Token %s already exists, skipping", symbol)
			continue
		}
		
		// Insert token
		_, err = db.ExecContext(
			ctx,
			`INSERT INTO tokens (blockchain, address, symbol, name, created_at, updated_at, active)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			BlockchainName,
			symbol,
			symbol,
			symbol,
			time.Now(),
			time.Now(),
			true,
		)
		
		if err != nil {
			return fmt.Errorf("failed to insert token %s: %w", symbol, err)
		}
		
		count++
		log.Printf("Added token: %s", symbol)
	}
	
	log.Printf("Successfully imported %d tokens", count)
	return nil
}

// importLatestPrices imports latest prices from Hyperliquid
func importLatestPrices(db *sql.DB) error {
	log.Println("Importing latest prices from Hyperliquid...")
	
	// Fetch data from Hyperliquid
	data, err := fetchHyperliquidData()
	if err != nil {
		return err
	}
	
	// Import prices
	ctx := context.Background()
	count := 0
	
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
		err = db.QueryRowContext(
			ctx,
			"SELECT id FROM tokens WHERE blockchain = $1 AND address = $2",
			BlockchainName,
			symbol,
		).Scan(&tokenID)
		
		if err != nil {
			if err == sql.ErrNoRows {
				log.Printf("Token %s not found, skipping", symbol)
				continue
			}
			return fmt.Errorf("failed to get token ID for %s: %w", symbol, err)
		}
		
		// Insert price
		_, err = db.ExecContext(
			ctx,
			`INSERT INTO token_prices (token_id, price_usd, recorded_at)
			VALUES ($1, $2, $3)`,
			tokenID,
			price,
			time.Now(),
		)
		
		if err != nil {
			return fmt.Errorf("failed to insert price for %s: %w", symbol, err)
		}
		
		count++
	}
	
	log.Printf("Successfully imported %d prices", count)
	return nil
}
