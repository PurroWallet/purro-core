package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

func main() {
	// Create request body
	requestBody := map[string]string{
		"type": "allMids",
	}
	
	requestJSON, err := json.Marshal(requestBody)
	if err != nil {
		fmt.Printf("Failed to marshal request: %v\n", err)
		return
	}
	
	// Create request
	req, err := http.NewRequest("POST", "https://api.hyperliquid.xyz/info", bytes.NewBuffer(requestJSON))
	if err != nil {
		fmt.Printf("Failed to create request: %v\n", err)
		return
	}
	
	req.Header.Set("Content-Type", "application/json")
	
	// Execute request
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		fmt.Printf("Failed to execute request: %v\n", err)
		return
	}
	defer resp.Body.Close()
	
	// Check response status
	if resp.StatusCode != http.StatusOK {
		fmt.Printf("API returned non-OK status: %d\n", resp.StatusCode)
		return
	}
	
	// Read response body
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		fmt.Printf("Failed to read response body: %v\n", err)
		return
	}
	
	// Print response
	fmt.Println("Response from Hyperliquid API:")
	fmt.Println(string(body))
	
	// Parse response
	var response map[string]string
	if err := json.Unmarshal(body, &response); err != nil {
		fmt.Printf("Failed to parse response: %v\n", err)
		return
	}
	
	// Print parsed response
	fmt.Println("\nParsed response:")
	count := 0
	for symbol, price := range response {
		if count < 10 {
			fmt.Printf("%s: %s\n", symbol, price)
			count++
		} else {
			break
		}
	}
	fmt.Printf("Total tokens: %d\n", len(response))
}
