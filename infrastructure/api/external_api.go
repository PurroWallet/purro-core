package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/purro-wallet/purro-core/config"
	"github.com/purro-wallet/purro-core/domain/entity"
)

// ExternalAPI handles communication with external APIs
type ExternalAPI struct {
	config *config.Config
	client *http.Client
}

// NewExternalAPI creates a new ExternalAPI
func NewExternalAPI(cfg *config.Config) *ExternalAPI {
	return &ExternalAPI{
		config: cfg,
		client: &http.Client{
			Timeout: cfg.ExternalAPI.Timeout,
		},
	}
}

// FetchTokenPrices fetches token prices from the external API
func (api *ExternalAPI) FetchTokenPrices(ctx context.Context) ([]*entity.TokenPriceImport, error) {
	// Create request
	req, err := http.NewRequestWithContext(ctx, "GET", api.config.ExternalAPI.BaseURL+"/prices", nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	
	// Add API key if configured
	if api.config.ExternalAPI.APIKey != "" {
		req.Header.Add("Authorization", "Bearer "+api.config.ExternalAPI.APIKey)
	}
	
	// Execute request
	resp, err := api.client.Do(req)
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
	var prices []*entity.TokenPriceImport
	if err := json.Unmarshal(body, &prices); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}
	
	return prices, nil
}
