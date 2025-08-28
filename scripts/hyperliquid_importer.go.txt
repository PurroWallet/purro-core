package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	_ "github.com/lib/pq"
	"github.com/purro-wallet/purro-core/config"
	"github.com/purro-wallet/purro-core/domain/entity"
	"github.com/purro-wallet/purro-core/infrastructure/database"
	"github.com/purro-wallet/purro-core/repository/postgres"
	"github.com/purro-wallet/purro-core/service"
)

const (
	HyperliquidAPIURL = "https://api.hyperliquid.xyz/info"
	BlockchainName    = "hyperliquid_dex"
)

// HyperliquidResponse represents the response from Hyperliquid API
type HyperliquidResponse map[string]string

func main() {
	// Load configuration
	cfg, err := config.LoadConfig("config/app.ini")
	if err != nil {
		log.Fatalf("Failed to load configuration: %v", err)
	}

	// Connect to database
	db, err := database.NewPostgresConnection(cfg)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	// Initialize database
	if err := database.InitializeDatabase(db); err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}

	// Create repository and service
	tokenRepo := postgres.NewTokenRepository(db)
	tokenService := service.NewTokenService(tokenRepo, cfg)

	// Check command line arguments
	if len(os.Args) > 1 && os.Args[1] == "import-tokens" {
		// Import all tokens
		if err := importAllTokens(tokenService); err != nil {
			log.Fatalf("Failed to import tokens: %v", err)
		}
	} else if len(os.Args) > 1 && os.Args[1] == "import-prices" {
		// Import latest prices
		if err := importLatestPrices(tokenService); err != nil {
			log.Fatalf("Failed to import prices: %v", err)
		}
	} else if len(os.Args) > 1 && os.Args[1] == "daemon" {
		// Run as daemon
		interval := cfg.TokenPrice.ImportInterval
		log.Printf("Running as daemon, importing prices every %v", interval)

		for {
			if err := importLatestPrices(tokenService); err != nil {
				log.Printf("Failed to import prices: %v", err)
			} else {
				log.Printf("Successfully imported prices at %v", time.Now().Format(time.RFC3339))
			}

			time.Sleep(interval)
		}
	} else {
		log.Println("Usage:")
		log.Println("  go run scripts/hyperliquid_importer.go import-tokens  # Import all tokens")
		log.Println("  go run scripts/hyperliquid_importer.go import-prices  # Import latest prices")
		log.Println("  go run scripts/hyperliquid_importer.go daemon         # Run as daemon")
	}
}

// fetchHyperliquidData fetches data from Hyperliquid API
func fetchHyperliquidData() (HyperliquidResponse, error) {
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

	// Print response for debugging
	fmt.Println("Response from Hyperliquid API:")
	fmt.Println(string(body))

	// Parse response
	var response HyperliquidResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	return response, nil
}

// importAllTokens imports all tokens from Hyperliquid
func importAllTokens(tokenService service.TokenService) error {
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

		// Create token
		token := &entity.Token{
			Blockchain: BlockchainName,
			Address:    symbol, // Using symbol as address since Hyperliquid doesn't provide addresses
			Symbol:     symbol,
			Name:       symbol, // Using symbol as name since Hyperliquid doesn't provide names
			Active:     true,
			Metadata:   entity.Metadata{},
		}

		// Try to create token (ignore errors if token already exists)
		err := tokenService.CreateToken(ctx, token)
		if err != nil {
			// If token already exists, just log and continue
			if strings.Contains(err.Error(), "already exists") {
				log.Printf("Token %s already exists, skipping", symbol)
				continue
			}
			return err
		}

		count++
		log.Printf("Added token: %s", symbol)
	}

	log.Printf("Successfully imported %d tokens", count)
	return nil
}

// importLatestPrices imports latest prices from Hyperliquid
func importLatestPrices(tokenService service.TokenService) error {
	log.Println("Importing latest prices from Hyperliquid...")

	// Fetch data from Hyperliquid
	data, err := fetchHyperliquidData()
	if err != nil {
		return err
	}

	// Prepare price imports
	var prices []*entity.TokenPriceImport

	for symbol, priceStr := range data {
		// Skip tokens with @ prefix (they are internal IDs)
		if strings.HasPrefix(symbol, "@") {
			continue
		}

		// Parse price
		price, err := parsePrice(priceStr)
		if err != nil {
			log.Printf("Failed to parse price for %s: %v", symbol, err)
			continue
		}

		// Add to prices
		prices = append(prices, &entity.TokenPriceImport{
			Blockchain: BlockchainName,
			Address:    symbol,
			PriceUSD:   price,
			// Volume and market cap are not provided by Hyperliquid API
		})
	}

	// Import prices
	ctx := context.Background()
	err = tokenService.ImportTokenPrices(ctx, prices)
	if err != nil {
		return err
	}

	log.Printf("Successfully imported %d prices", len(prices))
	return nil
}

// parsePrice parses a price string to float64
func parsePrice(priceStr string) (float64, error) {
	var price float64
	_, err := fmt.Sscanf(priceStr, "%f", &price)
	if err != nil {
		return 0, err
	}
	return price, nil
}
