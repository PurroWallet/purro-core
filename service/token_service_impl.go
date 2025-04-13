package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/purro-wallet/purro-core/config"
	"github.com/purro-wallet/purro-core/domain/entity"
	"github.com/purro-wallet/purro-core/repository"
)

// TokenServiceImpl implements the TokenService interface
type TokenServiceImpl struct {
	repo   repository.TokenRepository
	config *config.Config
}

// NewTokenService creates a new TokenServiceImpl
func NewTokenService(repo repository.TokenRepository, cfg *config.Config) TokenService {
	return &TokenServiceImpl{
		repo:   repo,
		config: cfg,
	}
}

// CreateToken creates a new token
func (s *TokenServiceImpl) CreateToken(ctx context.Context, token *entity.Token) error {
	// Set default values
	if token.Active == false {
		token.Active = true
	}

	// Validate token data
	if token.Blockchain == "" {
		return fmt.Errorf("blockchain is required")
	}
	if token.Address == "" {
		return fmt.Errorf("address is required")
	}
	if token.Symbol == "" {
		return fmt.Errorf("symbol is required")
	}

	// Check if token already exists
	existingToken, err := s.repo.GetTokenByBlockchainAndAddress(ctx, token.Blockchain, token.Address)
	if err == nil && existingToken != nil {
		return fmt.Errorf("token with blockchain %s and address %s already exists", token.Blockchain, token.Address)
	}

	return s.repo.CreateToken(ctx, token)
}

// GetTokenByID retrieves a token by its ID
func (s *TokenServiceImpl) GetTokenByID(ctx context.Context, id int64) (*entity.Token, error) {
	return s.repo.GetTokenByID(ctx, id)
}

// GetTokenByBlockchainAndAddress retrieves a token by blockchain and address
func (s *TokenServiceImpl) GetTokenByBlockchainAndAddress(ctx context.Context, blockchain, address string) (*entity.Token, error) {
	return s.repo.GetTokenByBlockchainAndAddress(ctx, blockchain, address)
}

// GetAllTokens retrieves all tokens with the specified active status
func (s *TokenServiceImpl) GetAllTokens(ctx context.Context, active bool) ([]*entity.Token, error) {
	return s.repo.GetAllTokens(ctx, active)
}

// UpdateToken updates a token
func (s *TokenServiceImpl) UpdateToken(ctx context.Context, token *entity.Token) error {
	// Validate token exists
	_, err := s.repo.GetTokenByID(ctx, token.ID)
	if err != nil {
		return err
	}

	// Update token
	return s.repo.UpdateToken(ctx, token)
}

// AddTokenPrice adds a new token price record
func (s *TokenServiceImpl) AddTokenPrice(ctx context.Context, price *entity.TokenPrice) error {
	// Validate token exists
	_, err := s.repo.GetTokenByID(ctx, price.TokenID)
	if err != nil {
		return err
	}

	// Validate price
	if price.PriceUSD <= 0 {
		return fmt.Errorf("price must be greater than zero")
	}

	return s.repo.AddTokenPrice(ctx, price)
}

// ImportTokenPrices imports multiple token prices
func (s *TokenServiceImpl) ImportTokenPrices(ctx context.Context, prices []*entity.TokenPriceImport) error {
	return s.repo.ImportTokenPrices(ctx, prices)
}

// GetLatestTokenPrice gets the latest price for a token
func (s *TokenServiceImpl) GetLatestTokenPrice(ctx context.Context, tokenID int64) (*entity.TokenPrice, error) {
	return s.repo.GetLatestTokenPrice(ctx, tokenID)
}

// GetPriceChange calculates the price change for a token over a time interval
func (s *TokenServiceImpl) GetPriceChange(ctx context.Context, tokenID int64, intervalCode string) (*entity.PriceChange, error) {
	return s.repo.GetPriceChange(ctx, tokenID, intervalCode)
}

// GetAllPriceChanges gets price changes for all active tokens
func (s *TokenServiceImpl) GetAllPriceChanges(ctx context.Context, intervalCode string) ([]*entity.PriceChange, error) {
	return s.repo.GetAllPriceChanges(ctx, intervalCode)
}

// CleanupOldPrices removes price records older than the specified number of days
func (s *TokenServiceImpl) CleanupOldPrices(ctx context.Context, days int) (int64, error) {
	if days <= 0 {
		days = s.config.TokenPrice.CleanupDays
	}
	return s.repo.CleanupOldPrices(ctx, days)
}

// ImportPricesFromExternalAPI imports token prices from the external API
func (s *TokenServiceImpl) ImportPricesFromExternalAPI(ctx context.Context) error {
	// Create HTTP client with timeout
	client := &http.Client{
		Timeout: s.config.ExternalAPI.Timeout,
	}

	// Create request
	req, err := http.NewRequestWithContext(ctx, "GET", s.config.ExternalAPI.BaseURL+"/prices", nil)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	// Add API key if configured
	if s.config.ExternalAPI.APIKey != "" {
		req.Header.Add("Authorization", "Bearer "+s.config.ExternalAPI.APIKey)
	}

	// Execute request
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to execute request: %w", err)
	}
	defer resp.Body.Close()

	// Check response status
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("API returned non-OK status: %d", resp.StatusCode)
	}

	// Read response body
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("failed to read response body: %w", err)
	}

	// Parse response
	var prices []*entity.TokenPriceImport
	if err := json.Unmarshal(body, &prices); err != nil {
		return fmt.Errorf("failed to parse response: %w", err)
	}

	// Import prices
	return s.ImportTokenPrices(ctx, prices)
}

// GetTimeIntervalByCode gets a time interval by its code
func (s *TokenServiceImpl) GetTimeIntervalByCode(ctx context.Context, code string) (*entity.TimeInterval, error) {
	return s.repo.GetTimeIntervalByCode(ctx, code)
}

// GetAllTimeIntervals gets all time intervals
func (s *TokenServiceImpl) GetAllTimeIntervals(ctx context.Context) ([]*entity.TimeInterval, error) {
	return s.repo.GetAllTimeIntervals(ctx)
}
