package service

import (
	"context"

	"github.com/purro-wallet/purro-core/domain/entity"
)

// TokenService defines the interface for token business logic
type TokenService interface {
	// Token operations
	CreateToken(ctx context.Context, token *entity.Token) error
	GetTokenByID(ctx context.Context, id int64) (*entity.Token, error)
	GetTokenByBlockchainAndAddress(ctx context.Context, blockchain, address string) (*entity.Token, error)
	GetAllTokens(ctx context.Context, active bool) ([]*entity.Token, error)
	UpdateToken(ctx context.Context, token *entity.Token) error
	
	// Price operations
	AddTokenPrice(ctx context.Context, price *entity.TokenPrice) error
	ImportTokenPrices(ctx context.Context, prices []*entity.TokenPriceImport) error
	GetLatestTokenPrice(ctx context.Context, tokenID int64) (*entity.TokenPrice, error)
	GetPriceChange(ctx context.Context, tokenID int64, intervalCode string) (*entity.PriceChange, error)
	GetAllPriceChanges(ctx context.Context, intervalCode string) ([]*entity.PriceChange, error)
	CleanupOldPrices(ctx context.Context, days int) (int64, error)
	ImportPricesFromExternalAPI(ctx context.Context) error
	
	// Time interval operations
	GetTimeIntervalByCode(ctx context.Context, code string) (*entity.TimeInterval, error)
	GetAllTimeIntervals(ctx context.Context) ([]*entity.TimeInterval, error)
}
