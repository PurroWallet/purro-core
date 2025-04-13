package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"time"
)

const (
	HyperliquidAPIURL = "https://api.hyperliquid.xyz/info"
)

func main() {
	// Get current price
	currentPrice, err := getBTCPrice()
	if err != nil {
		log.Fatalf("Failed to get current BTC price: %v", err)
	}

	fmt.Printf("Current BTC price: $%.2f\n", currentPrice)

	// Store the current price with timestamp
	err = storePrice(currentPrice)
	if err != nil {
		log.Printf("Warning: Failed to store price: %v", err)
	}

	// Get previous prices
	previousPrices, err := getPreviousPrices()
	if err != nil {
		log.Fatalf("Failed to get previous prices: %v", err)
	}

	// Calculate and display price changes for different intervals
	intervals := []struct {
		name     string
		duration time.Duration
	}{
		{"1 hour", 1 * time.Hour},
		{"4 hours", 4 * time.Hour},
		{"12 hours", 12 * time.Hour},
		{"1 day", 24 * time.Hour},
		{"7 days", 7 * 24 * time.Hour},
	}

	now := time.Now()
	fmt.Println("\nBTC Price Changes:")
	fmt.Println("------------------")

	for _, interval := range intervals {
		targetTime := now.Add(-interval.duration)
		var closestPrice float64
		var closestTime time.Time
		var closestDiff time.Duration = 24 * 365 * time.Hour // 1 year as max diff

		for timestamp, price := range previousPrices {
			recordTime, err := time.Parse(time.RFC3339, timestamp)
			if err != nil {
				continue
			}

			diff := targetTime.Sub(recordTime)
			if diff < 0 {
				diff = -diff
			}

			if diff < closestDiff {
				closestDiff = diff
				closestPrice = price
				closestTime = recordTime
			}
		}

		if closestPrice > 0 {
			changePercent := ((currentPrice - closestPrice) / closestPrice) * 100
			timeDiff := now.Sub(closestTime).Round(time.Minute)
			fmt.Printf("%-8s: %.2f%% (from $%.2f %s ago)\n", 
				interval.name, 
				changePercent, 
				closestPrice,
				formatDuration(timeDiff),
			)
		} else {
			fmt.Printf("%-8s: No data available\n", interval.name)
		}
	}
}

// getBTCPrice fetches the current BTC price from Hyperliquid
func getBTCPrice() (float64, error) {
	// Create request body
	requestBody := map[string]string{
		"type": "allMids",
	}
	
	requestJSON, err := json.Marshal(requestBody)
	if err != nil {
		return 0, fmt.Errorf("failed to marshal request: %w", err)
	}
	
	// Create request
	req, err := http.NewRequest("POST", HyperliquidAPIURL, bytes.NewBuffer(requestJSON))
	if err != nil {
		return 0, fmt.Errorf("failed to create request: %w", err)
	}
	
	req.Header.Set("Content-Type", "application/json")
	
	// Execute request
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("failed to execute request: %w", err)
	}
	defer resp.Body.Close()
	
	// Check response status
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("API returned non-OK status: %d", resp.StatusCode)
	}
	
	// Read response body
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, fmt.Errorf("failed to read response body: %w", err)
	}
	
	// Parse response
	var response map[string]string
	if err := json.Unmarshal(body, &response); err != nil {
		return 0, fmt.Errorf("failed to parse response: %w", err)
	}
	
	// Get BTC price
	priceStr, ok := response["BTC"]
	if !ok {
		return 0, fmt.Errorf("BTC price not found in response")
	}
	
	// Parse price
	var price float64
	_, err = fmt.Sscanf(priceStr, "%f", &price)
	if err != nil {
		return 0, fmt.Errorf("failed to parse price: %w", err)
	}
	
	return price, nil
}

// storePrice stores the current price with timestamp
func storePrice(price float64) error {
	// Create prices directory if it doesn't exist
	if _, err := os.Stat("prices"); os.IsNotExist(err) {
		err := os.Mkdir("prices", 0755)
		if err != nil {
			return fmt.Errorf("failed to create prices directory: %w", err)
		}
	}

	// Store price in prices.json
	pricesFile := "prices/btc_prices.json"
	
	// Read existing prices
	prices := make(map[string]float64)
	if _, err := os.Stat(pricesFile); !os.IsNotExist(err) {
		data, err := os.ReadFile(pricesFile)
		if err != nil {
			return fmt.Errorf("failed to read prices file: %w", err)
		}
		
		if len(data) > 0 {
			err = json.Unmarshal(data, &prices)
			if err != nil {
				return fmt.Errorf("failed to parse prices file: %w", err)
			}
		}
	}
	
	// Add current price
	prices[time.Now().Format(time.RFC3339)] = price
	
	// Write prices to file
	data, err := json.MarshalIndent(prices, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal prices: %w", err)
	}
	
	err = os.WriteFile(pricesFile, data, 0644)
	if err != nil {
		return fmt.Errorf("failed to write prices file: %w", err)
	}
	
	return nil
}

// getPreviousPrices gets previous prices from the prices file
func getPreviousPrices() (map[string]float64, error) {
	pricesFile := "prices/btc_prices.json"
	
	// Check if prices file exists
	if _, err := os.Stat(pricesFile); os.IsNotExist(err) {
		return make(map[string]float64), nil
	}
	
	// Read prices file
	data, err := os.ReadFile(pricesFile)
	if err != nil {
		return nil, fmt.Errorf("failed to read prices file: %w", err)
	}
	
	// Parse prices
	var prices map[string]float64
	if len(data) > 0 {
		err = json.Unmarshal(data, &prices)
		if err != nil {
			return nil, fmt.Errorf("failed to parse prices file: %w", err)
		}
	} else {
		prices = make(map[string]float64)
	}
	
	return prices, nil
}

// formatDuration formats a duration in a human-readable way
func formatDuration(d time.Duration) string {
	if d.Hours() >= 24 {
		days := int(d.Hours() / 24)
		hours := int(d.Hours()) % 24
		if hours == 0 {
			return fmt.Sprintf("%d days", days)
		}
		return fmt.Sprintf("%d days %d hours", days, hours)
	} else if d.Hours() >= 1 {
		hours := int(d.Hours())
		minutes := int(d.Minutes()) % 60
		if minutes == 0 {
			return fmt.Sprintf("%d hours", hours)
		}
		return fmt.Sprintf("%d hours %d minutes", hours, minutes)
	} else {
		minutes := int(d.Minutes())
		return fmt.Sprintf("%d minutes", minutes)
	}
}
