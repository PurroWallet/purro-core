package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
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
	// Fetch data from Hyperliquid
	data, err := fetchHyperliquidData()
	if err != nil {
		log.Fatalf("Failed to fetch data: %v", err)
	}

	// Process tokens
	var tokens []Token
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

		// Add token
		tokens = append(tokens, Token{
			Blockchain: BlockchainName,
			Address:    symbol,
			Symbol:     symbol,
			Name:       symbol,
			PriceUSD:   price,
			Timestamp:  time.Now().Format(time.RFC3339),
		})
	}

	// Save to file
	outputFile := "hyperliquid_tokens.json"
	if len(os.Args) > 1 {
		outputFile = os.Args[1]
	}

	// Create directory if it doesn't exist
	dir := ""
	if idx := strings.LastIndex(outputFile, "/"); idx != -1 {
		dir = outputFile[:idx]
		if err := os.MkdirAll(dir, 0755); err != nil {
			log.Fatalf("Failed to create directory %s: %v", dir, err)
		}
	}

	jsonData, err := json.MarshalIndent(tokens, "", "  ")
	if err != nil {
		log.Fatalf("Failed to marshal JSON: %v", err)
	}

	err = os.WriteFile(outputFile, jsonData, 0644)
	if err != nil {
		log.Fatalf("Failed to write file: %v", err)
	}

	log.Printf("Successfully exported %d tokens to %s", len(tokens), outputFile)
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
