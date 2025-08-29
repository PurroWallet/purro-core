package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// GeckoTerminalAPI handles price data from GeckoTerminal
type GeckoTerminalAPI struct {
	baseURL    string
	httpClient *http.Client
}

// NewGeckoTerminalAPI creates a new GeckoTerminal API client
func NewGeckoTerminalAPI() *GeckoTerminalAPI {
	return &GeckoTerminalAPI{
		baseURL: "https://api.geckoterminal.com/api/v2",
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

// TokenPriceResponse represents GeckoTerminal price response
type TokenPriceResponse struct {
	Data []struct {
		ID         string `json:"id"`
		Type       string `json:"type"`
		Attributes struct {
			TokenPrices map[string]string `json:"token_prices"`
		} `json:"attributes"`
	} `json:"data"`
}

// GetTokenPrice gets current USD price for a token by contract address
func (g *GeckoTerminalAPI) GetTokenPrice(contractAddress string) (float64, error) {
	return g.GetTokenPriceOnNetwork("hyperevm", contractAddress)
}

// GetTokenPriceOnNetwork gets current USD price for a token by contract address on specific network
func (g *GeckoTerminalAPI) GetTokenPriceOnNetwork(network, contractAddress string) (float64, error) {
	// Normalize address to lowercase
	address := strings.ToLower(contractAddress)

	// GeckoTerminal API endpoint: GET /simple/networks/{network}/token_price/{addresses}
	url := fmt.Sprintf("%s/simple/networks/%s/token_price/%s",
		g.baseURL, network, address)

	resp, err := g.httpClient.Get(url)
	if err != nil {
		return 0, fmt.Errorf("failed to fetch price from GeckoTerminal: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("GeckoTerminal API returned status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, fmt.Errorf("failed to read response body: %w", err)
	}

	var response TokenPriceResponse
	err = json.Unmarshal(body, &response)
	if err != nil {
		return 0, fmt.Errorf("failed to unmarshal price response: %w", err)
	}

	// Extract USD price from token_prices map
	if len(response.Data) > 0 {
		if priceStr, exists := response.Data[0].Attributes.TokenPrices[address]; exists {
			var price float64
			if _, err := fmt.Sscanf(priceStr, "%f", &price); err == nil {
				return price, nil
			}
		}
	}

	return 0, fmt.Errorf("price not found for token %s on network %s", address, network)
}

// GetMultipleTokenPrices gets prices for multiple tokens at once (up to 30 addresses)
func (g *GeckoTerminalAPI) GetMultipleTokenPrices(contractAddresses []string) (map[string]float64, error) {
	return g.GetMultipleTokenPricesOnNetwork("hyperevm", contractAddresses)
}

// GetMultipleTokenPricesOnNetwork gets prices for multiple tokens on specific network
func (g *GeckoTerminalAPI) GetMultipleTokenPricesOnNetwork(network string, contractAddresses []string) (map[string]float64, error) {
	if len(contractAddresses) == 0 {
		return make(map[string]float64), nil
	}

	// Limit to 30 addresses as per API specification
	if len(contractAddresses) > 30 {
		contractAddresses = contractAddresses[:30]
	}

	// Normalize addresses and join with commas
	var normalizedAddresses []string
	for _, addr := range contractAddresses {
		normalizedAddresses = append(normalizedAddresses, strings.ToLower(addr))
	}
	addresses := strings.Join(normalizedAddresses, ",")

	// GeckoTerminal API endpoint: GET /simple/networks/{network}/token_price/{addresses}
	url := fmt.Sprintf("%s/simple/networks/%s/token_price/%s",
		g.baseURL, network, addresses)

	resp, err := g.httpClient.Get(url)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch prices from GeckoTerminal: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GeckoTerminal API returned status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	var response TokenPriceResponse
	err = json.Unmarshal(body, &response)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal price response: %w", err)
	}

	// Convert to simple map
	result := make(map[string]float64)
	if len(response.Data) > 0 {
		for address, priceStr := range response.Data[0].Attributes.TokenPrices {
			var price float64
			if _, err := fmt.Sscanf(priceStr, "%f", &price); err == nil {
				result[address] = price
			}
		}
	}

	return result, nil
}

// Well-known token addresses for fallback pricing
var WellKnownTokens = map[string]float64{
	"0xdac17f958d2ee523a2206206994597c13d831ec7": 1.0, // USDT
	"0xa0b86a33e6e1d8f9c5f6c21b9b9e6cd17a0e8c8b": 1.0, // USDC
	"0x6b175474e89094c44da98b954eedeac495271d0f": 1.0, // DAI
	"0x4fabb145d64652a948d72533023f6e7a623c7c53": 1.0, // BUSD
}

// GetTokenPriceWithFallback tries GeckoTerminal first, then fallback methods
func (g *GeckoTerminalAPI) GetTokenPriceWithFallback(contractAddress string) float64 {
	// Try GeckoTerminal first on hyperevm network
	if price, err := g.GetTokenPrice(contractAddress); err == nil && price > 0 {
		return price
	}

	// Check well-known tokens
	normalizedAddr := strings.ToLower(contractAddress)
	if price, exists := WellKnownTokens[normalizedAddr]; exists {
		return price
	}

	// ETH mainnet address
	if normalizedAddr == "0x0000000000000000000000000000000000000000" ||
		normalizedAddr == "0xeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee" {
		// Try to get ETH price via WETH or fallback
		if ethPrice, err := g.GetTokenPriceOnNetwork("hyperevm", "0xc02aaa39b223fe8d0a0e5c4f27ead9083c756cc2"); err == nil {
			return ethPrice
		}
		return 1800.0 // ETH fallback price
	}

	// Default fallback for unknown tokens
	return 1.0
}
