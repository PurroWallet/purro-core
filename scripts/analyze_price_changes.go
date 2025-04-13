package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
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

// PriceChange represents a price change for a token
type PriceChange struct {
	Symbol        string
	CurrentPrice  float64
	PreviousPrice float64
	ChangePercent float64
	TimeInterval  string
}

func main() {
	// Parse command line arguments
	if len(os.Args) < 2 {
		fmt.Println("Usage: go run scripts/analyze_price_changes.go <data_directory> [interval]")
		fmt.Println("  interval: 1h, 4h, 12h, 1d, 7d (default: 1h)")
		os.Exit(1)
	}
	
	dataDir := os.Args[1]
	interval := "1h"
	if len(os.Args) > 2 {
		interval = os.Args[2]
	}
	
	// Parse interval
	var intervalDuration time.Duration
	switch interval {
	case "1h":
		intervalDuration = 1 * time.Hour
	case "4h":
		intervalDuration = 4 * time.Hour
	case "12h":
		intervalDuration = 12 * time.Hour
	case "1d":
		intervalDuration = 24 * time.Hour
	case "7d":
		intervalDuration = 7 * 24 * time.Hour
	default:
		log.Fatalf("Invalid interval: %s", interval)
	}
	
	// Get latest data
	latestFile := filepath.Join(dataDir, "hyperliquid_tokens_latest.json")
	latestTokens, err := loadTokens(latestFile)
	if err != nil {
		log.Fatalf("Failed to load latest tokens: %v", err)
	}
	
	// Get all files in the directory
	files, err := os.ReadDir(dataDir)
	if err != nil {
		log.Fatalf("Failed to read directory: %v", err)
	}
	
	// Find the file closest to the interval ago
	now := time.Now()
	targetTime := now.Add(-intervalDuration)
	
	var closestFile string
	var closestDiff time.Duration = 24 * 365 * time.Hour // 1 year as max diff
	
	for _, file := range files {
		if file.IsDir() || file.Name() == "hyperliquid_tokens_latest.json" {
			continue
		}
		
		if !strings.HasPrefix(file.Name(), "hyperliquid_tokens_") || !strings.HasSuffix(file.Name(), ".json") {
			continue
		}
		
		// Parse timestamp from filename
		// Format: hyperliquid_tokens_20060102_150405.json
		timeStr := strings.TrimPrefix(file.Name(), "hyperliquid_tokens_")
		timeStr = strings.TrimSuffix(timeStr, ".json")
		fileTime, err := time.Parse("20060102_150405", timeStr)
		if err != nil {
			log.Printf("Failed to parse time from filename %s: %v", file.Name(), err)
			continue
		}
		
		// Calculate difference
		diff := targetTime.Sub(fileTime)
		if diff < 0 {
			diff = -diff
		}
		
		if diff < closestDiff {
			closestDiff = diff
			closestFile = filepath.Join(dataDir, file.Name())
		}
	}
	
	if closestFile == "" {
		log.Fatalf("No suitable file found for interval %s", interval)
	}
	
	log.Printf("Using file %s for comparison (interval: %s)", closestFile, interval)
	
	// Load previous tokens
	previousTokens, err := loadTokens(closestFile)
	if err != nil {
		log.Fatalf("Failed to load previous tokens: %v", err)
	}
	
	// Calculate price changes
	priceChanges := calculatePriceChanges(latestTokens, previousTokens, interval)
	
	// Sort by change percent (descending)
	sort.Slice(priceChanges, func(i, j int) bool {
		return priceChanges[i].ChangePercent > priceChanges[j].ChangePercent
	})
	
	// Print top gainers
	fmt.Printf("\nTop 10 Gainers (%s):\n", interval)
	fmt.Println("Symbol\tCurrent\tPrevious\tChange%")
	for i, change := range priceChanges {
		if i >= 10 {
			break
		}
		fmt.Printf("%s\t%.6f\t%.6f\t%.2f%%\n", change.Symbol, change.CurrentPrice, change.PreviousPrice, change.ChangePercent)
	}
	
	// Sort by change percent (ascending)
	sort.Slice(priceChanges, func(i, j int) bool {
		return priceChanges[i].ChangePercent < priceChanges[j].ChangePercent
	})
	
	// Print top losers
	fmt.Printf("\nTop 10 Losers (%s):\n", interval)
	fmt.Println("Symbol\tCurrent\tPrevious\tChange%")
	for i, change := range priceChanges {
		if i >= 10 {
			break
		}
		fmt.Printf("%s\t%.6f\t%.6f\t%.2f%%\n", change.Symbol, change.CurrentPrice, change.PreviousPrice, change.ChangePercent)
	}
}

// loadTokens loads tokens from a file
func loadTokens(filename string) (map[string]Token, error) {
	// Read file
	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, fmt.Errorf("failed to read file: %w", err)
	}
	
	// Parse JSON
	var tokens []Token
	if err := json.Unmarshal(data, &tokens); err != nil {
		return nil, fmt.Errorf("failed to parse JSON: %w", err)
	}
	
	// Convert to map
	tokenMap := make(map[string]Token)
	for _, token := range tokens {
		tokenMap[token.Symbol] = token
	}
	
	return tokenMap, nil
}

// calculatePriceChanges calculates price changes between two sets of tokens
func calculatePriceChanges(latestTokens, previousTokens map[string]Token, interval string) []PriceChange {
	var changes []PriceChange
	
	for symbol, latestToken := range latestTokens {
		previousToken, ok := previousTokens[symbol]
		if !ok {
			// Skip tokens that don't have previous data
			continue
		}
		
		// Calculate change percent
		var changePercent float64
		if previousToken.PriceUSD > 0 {
			changePercent = ((latestToken.PriceUSD - previousToken.PriceUSD) / previousToken.PriceUSD) * 100
		}
		
		changes = append(changes, PriceChange{
			Symbol:        symbol,
			CurrentPrice:  latestToken.PriceUSD,
			PreviousPrice: previousToken.PriceUSD,
			ChangePercent: changePercent,
			TimeInterval:  interval,
		})
	}
	
	return changes
}
