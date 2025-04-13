package main

import (
	"bytes"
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
)

const (
	HyperliquidAPIURL = "https://api.hyperliquid.xyz/info"
	BlockchainName    = "hyperliquid_dex"
	DefaultInterval   = 1 * time.Hour
	DefaultOutputDir  = "data"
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
	// Parse command line arguments
	interval := DefaultInterval
	outputDir := DefaultOutputDir
	
	if len(os.Args) > 1 {
		// Try to parse interval
		if d, err := time.ParseDuration(os.Args[1]); err == nil {
			interval = d
		}
	}
	
	if len(os.Args) > 2 {
		outputDir = os.Args[2]
	}
	
	// Create output directory if it doesn't exist
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		log.Fatalf("Failed to create output directory: %v", err)
	}
	
	log.Printf("Starting Hyperliquid price fetcher daemon")
	log.Printf("Interval: %v", interval)
	log.Printf("Output directory: %s", outputDir)
	
	// Set up signal handling
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	
	// Set up ticker
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	
	// Run immediately on startup
	fetchAndSave(outputDir)
	
	// Main loop
	for {
		select {
		case <-ticker.C:
			fetchAndSave(outputDir)
		case sig := <-sigChan:
			log.Printf("Received signal %v, shutting down", sig)
			return
		}
	}
}

// fetchAndSave fetches data from Hyperliquid and saves it to a file
func fetchAndSave(outputDir string) {
	log.Printf("Fetching data from Hyperliquid...")
	
	// Fetch data
	data, err := fetchHyperliquidData()
	if err != nil {
		log.Printf("Failed to fetch data: %v", err)
		return
	}
	
	// Process tokens
	var tokens []Token
	timestamp := time.Now()
	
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
			Timestamp:  timestamp.Format(time.RFC3339),
		})
	}
	
	// Save to file
	filename := fmt.Sprintf("%s/hyperliquid_tokens_%s.json", outputDir, timestamp.Format("20060102_150405"))
	
	jsonData, err := json.MarshalIndent(tokens, "", "  ")
	if err != nil {
		log.Printf("Failed to marshal JSON: %v", err)
		return
	}
	
	err = os.WriteFile(filename, jsonData, 0644)
	if err != nil {
		log.Printf("Failed to write file: %v", err)
		return
	}
	
	// Also save to latest file
	latestFile := fmt.Sprintf("%s/hyperliquid_tokens_latest.json", outputDir)
	err = os.WriteFile(latestFile, jsonData, 0644)
	if err != nil {
		log.Printf("Failed to write latest file: %v", err)
		return
	}
	
	log.Printf("Successfully saved %d tokens to %s", len(tokens), filename)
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
