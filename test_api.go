package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/ioutil"
	"net/http"
)

type TokenPriceChangeRequest struct {
	TokenID  int64  `json:"token_id"`
	Interval string `json:"interval"`
}

type PriceChange struct {
	TokenID       int64   `json:"token_id"`
	Blockchain    string  `json:"blockchain"`
	Address       string  `json:"address"`
	Symbol        string  `json:"symbol"`
	Name          string  `json:"name"`
	CurrentPrice  float64 `json:"current_price"`
	PreviousPrice float64 `json:"previous_price"`
	ChangePercent float64 `json:"change_percent"`
	TimeInterval  string  `json:"time_interval"`
}

type APIResponse struct {
	Success bool        `json:"success"`
	Data    PriceChange `json:"data,omitempty"`
	Error   string      `json:"error,omitempty"`
}

func main() {
	// Test token price change endpoint
	req := TokenPriceChangeRequest{
		TokenID:  94, // BTC
		Interval: "1h",
	}

	reqBody, err := json.Marshal(req)
	if err != nil {
		fmt.Printf("Failed to marshal request: %v\n", err)
		return
	}

	resp, err := http.Post(
		"http://localhost:8080/api/v1/token-price-change",
		"application/json",
		bytes.NewBuffer(reqBody),
	)
	if err != nil {
		fmt.Printf("Failed to send request: %v\n", err)
		return
	}
	defer resp.Body.Close()

	body, err := ioutil.ReadAll(resp.Body)
	if err != nil {
		fmt.Printf("Failed to read response: %v\n", err)
		return
	}

	var apiResp APIResponse
	err = json.Unmarshal(body, &apiResp)
	if err != nil {
		fmt.Printf("Failed to unmarshal response: %v\n", err)
		fmt.Printf("Response body: %s\n", string(body))
		return
	}

	if apiResp.Success {
		fmt.Printf("Success! Price change for %s (%s):\n", apiResp.Data.Symbol, apiResp.Data.Name)
		fmt.Printf("Current price: $%.2f\n", apiResp.Data.CurrentPrice)
		fmt.Printf("Previous price: $%.2f\n", apiResp.Data.PreviousPrice)
		fmt.Printf("Change percent: %.2f%%\n", apiResp.Data.ChangePercent)
		fmt.Printf("Time interval: %s\n", apiResp.Data.TimeInterval)
	} else {
		fmt.Printf("Error: %s\n", apiResp.Error)
	}
}
