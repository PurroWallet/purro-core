package repository

import (
	"context"

	"github.com/purro-wallet/purro-core/src/models"
)

// TokenRepository defines the interface for token data operations
type TokenRepository interface {
	// Token operations
	CreateToken(ctx context.Context, token *models.TokenInfo) error
	GetTokenByID(ctx context.Context, id int64) (*models.TokenInfo, error)
	GetTokenByBlockchainAndAddress(ctx context.Context, blockchain, address string) (*models.TokenInfo, error)
	GetAllTokens(ctx context.Context, active bool) ([]*models.TokenInfo, error)
	UpdateToken(ctx context.Context, token *models.TokenInfo) error

	// Price operations
	AddTokenPrice(ctx context.Context, price *models.PriceHistory) error
	ImportTokenPrices(ctx context.Context, prices []*models.PriceHistory) error
	GetLatestTokenPrice(ctx context.Context, tokenID int64) (*models.PriceHistory, error)
	GetPriceChange(ctx context.Context, tokenID int64, intervalCode string) (*models.PriceHistory, error)
	GetAllPriceChanges(ctx context.Context, intervalCode string) ([]*models.PriceHistory, error)
	CleanupOldPrices(ctx context.Context, days int) (int64, error)

	// Time interval operations - TODO: Create TimeInterval model if needed
	// GetTimeIntervalByCode(ctx context.Context, code string) (*models.TimeInterval, error)
	// GetAllTimeIntervals(ctx context.Context) ([]*models.TimeInterval, error)
}
