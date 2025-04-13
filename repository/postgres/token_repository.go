package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/purro-wallet/purro-core/domain/entity"
	"github.com/purro-wallet/purro-core/repository"
)

// TokenRepositoryImpl implements the TokenRepository interface using PostgreSQL
type TokenRepositoryImpl struct {
	db *sql.DB
}

// NewTokenRepository creates a new TokenRepositoryImpl
func NewTokenRepository(db *sql.DB) repository.TokenRepository {
	return &TokenRepositoryImpl{
		db: db,
	}
}

// CreateToken creates a new token in the database
func (r *TokenRepositoryImpl) CreateToken(ctx context.Context, token *entity.Token) error {
	query := `
		INSERT INTO tokens (blockchain, address, symbol, name, metadata, created_at, updated_at, active)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id
	`
	
	now := time.Now()
	token.CreatedAt = now
	token.UpdatedAt = now
	
	err := r.db.QueryRowContext(
		ctx,
		query,
		token.Blockchain,
		token.Address,
		token.Symbol,
		token.Name,
		token.Metadata,
		token.CreatedAt,
		token.UpdatedAt,
		token.Active,
	).Scan(&token.ID)
	
	return err
}

// GetTokenByID retrieves a token by its ID
func (r *TokenRepositoryImpl) GetTokenByID(ctx context.Context, id int64) (*entity.Token, error) {
	query := `
		SELECT id, blockchain, address, symbol, name, metadata, created_at, updated_at, active
		FROM tokens
		WHERE id = $1
	`
	
	token := &entity.Token{}
	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&token.ID,
		&token.Blockchain,
		&token.Address,
		&token.Symbol,
		&token.Name,
		&token.Metadata,
		&token.CreatedAt,
		&token.UpdatedAt,
		&token.Active,
	)
	
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("token with ID %d not found", id)
		}
		return nil, err
	}
	
	return token, nil
}

// GetTokenByBlockchainAndAddress retrieves a token by blockchain and address
func (r *TokenRepositoryImpl) GetTokenByBlockchainAndAddress(ctx context.Context, blockchain, address string) (*entity.Token, error) {
	query := `
		SELECT id, blockchain, address, symbol, name, metadata, created_at, updated_at, active
		FROM tokens
		WHERE blockchain = $1 AND address = $2
	`
	
	token := &entity.Token{}
	err := r.db.QueryRowContext(ctx, query, blockchain, address).Scan(
		&token.ID,
		&token.Blockchain,
		&token.Address,
		&token.Symbol,
		&token.Name,
		&token.Metadata,
		&token.CreatedAt,
		&token.UpdatedAt,
		&token.Active,
	)
	
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("token with blockchain %s and address %s not found", blockchain, address)
		}
		return nil, err
	}
	
	return token, nil
}

// GetAllTokens retrieves all tokens with the specified active status
func (r *TokenRepositoryImpl) GetAllTokens(ctx context.Context, active bool) ([]*entity.Token, error) {
	query := `
		SELECT id, blockchain, address, symbol, name, metadata, created_at, updated_at, active
		FROM tokens
		WHERE active = $1
	`
	
	rows, err := r.db.QueryContext(ctx, query, active)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	
	var tokens []*entity.Token
	for rows.Next() {
		token := &entity.Token{}
		err := rows.Scan(
			&token.ID,
			&token.Blockchain,
			&token.Address,
			&token.Symbol,
			&token.Name,
			&token.Metadata,
			&token.CreatedAt,
			&token.UpdatedAt,
			&token.Active,
		)
		if err != nil {
			return nil, err
		}
		tokens = append(tokens, token)
	}
	
	if err = rows.Err(); err != nil {
		return nil, err
	}
	
	return tokens, nil
}

// UpdateToken updates a token in the database
func (r *TokenRepositoryImpl) UpdateToken(ctx context.Context, token *entity.Token) error {
	query := `
		UPDATE tokens
		SET blockchain = $1, address = $2, symbol = $3, name = $4, metadata = $5, updated_at = $6, active = $7
		WHERE id = $8
	`
	
	token.UpdatedAt = time.Now()
	
	_, err := r.db.ExecContext(
		ctx,
		query,
		token.Blockchain,
		token.Address,
		token.Symbol,
		token.Name,
		token.Metadata,
		token.UpdatedAt,
		token.Active,
		token.ID,
	)
	
	return err
}

// AddTokenPrice adds a new token price record
func (r *TokenRepositoryImpl) AddTokenPrice(ctx context.Context, price *entity.TokenPrice) error {
	query := `
		INSERT INTO token_prices (token_id, price_usd, volume_24h, market_cap, recorded_at)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id
	`
	
	if price.RecordedAt.IsZero() {
		price.RecordedAt = time.Now()
	}
	
	err := r.db.QueryRowContext(
		ctx,
		query,
		price.TokenID,
		price.PriceUSD,
		price.Volume24h,
		price.MarketCap,
		price.RecordedAt,
	).Scan(&price.ID)
	
	return err
}

// ImportTokenPrices imports multiple token prices
func (r *TokenRepositoryImpl) ImportTokenPrices(ctx context.Context, prices []*entity.TokenPriceImport) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	
	for _, price := range prices {
		// Get token ID by blockchain and address
		var tokenID int64
		err := tx.QueryRowContext(
			ctx,
			"SELECT id FROM tokens WHERE blockchain = $1 AND address = $2",
			price.Blockchain,
			price.Address,
		).Scan(&tokenID)
		
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				// Skip tokens that don't exist in our database
				continue
			}
			return err
		}
		
		// Insert price record
		_, err = tx.ExecContext(
			ctx,
			`INSERT INTO token_prices (token_id, price_usd, volume_24h, market_cap, recorded_at)
			VALUES ($1, $2, $3, $4, $5)`,
			tokenID,
			price.PriceUSD,
			price.Volume24h,
			price.MarketCap,
			time.Now(),
		)
		
		if err != nil {
			return err
		}
	}
	
	return tx.Commit()
}

// GetLatestTokenPrice gets the latest price for a token
func (r *TokenRepositoryImpl) GetLatestTokenPrice(ctx context.Context, tokenID int64) (*entity.TokenPrice, error) {
	query := `
		SELECT id, token_id, price_usd, volume_24h, market_cap, recorded_at
		FROM token_prices
		WHERE token_id = $1
		ORDER BY recorded_at DESC
		LIMIT 1
	`
	
	price := &entity.TokenPrice{}
	err := r.db.QueryRowContext(ctx, query, tokenID).Scan(
		&price.ID,
		&price.TokenID,
		&price.PriceUSD,
		&price.Volume24h,
		&price.MarketCap,
		&price.RecordedAt,
	)
	
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("no price records found for token ID %d", tokenID)
		}
		return nil, err
	}
	
	return price, nil
}

// GetPriceChange calculates the price change for a token over a time interval
func (r *TokenRepositoryImpl) GetPriceChange(ctx context.Context, tokenID int64, intervalCode string) (*entity.PriceChange, error) {
	// Get the time interval
	interval, err := r.GetTimeIntervalByCode(ctx, intervalCode)
	if err != nil {
		return nil, err
	}
	
	// Get token details
	token, err := r.GetTokenByID(ctx, tokenID)
	if err != nil {
		return nil, err
	}
	
	// Get current price
	currentPrice, err := r.GetLatestTokenPrice(ctx, tokenID)
	if err != nil {
		return nil, err
	}
	
	// Calculate the time for the previous price
	previousTime := currentPrice.RecordedAt.Add(-time.Duration(interval.Hours) * time.Hour)
	
	// Get the closest price to the previous time
	query := `
		SELECT price_usd
		FROM token_prices
		WHERE token_id = $1 AND recorded_at <= $2
		ORDER BY recorded_at DESC
		LIMIT 1
	`
	
	var previousPriceUSD float64
	err = r.db.QueryRowContext(ctx, query, tokenID, previousTime).Scan(&previousPriceUSD)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("no previous price found for token ID %d at interval %s", tokenID, intervalCode)
		}
		return nil, err
	}
	
	// Calculate percent change
	var changePercent float64
	if previousPriceUSD > 0 {
		changePercent = ((currentPrice.PriceUSD - previousPriceUSD) / previousPriceUSD) * 100
	}
	
	return &entity.PriceChange{
		TokenID:       tokenID,
		Blockchain:    token.Blockchain,
		Address:       token.Address,
		Symbol:        token.Symbol,
		Name:          token.Name,
		CurrentPrice:  currentPrice.PriceUSD,
		PreviousPrice: previousPriceUSD,
		ChangePercent: changePercent,
		TimeInterval:  intervalCode,
	}, nil
}

// GetAllPriceChanges gets price changes for all active tokens
func (r *TokenRepositoryImpl) GetAllPriceChanges(ctx context.Context, intervalCode string) ([]*entity.PriceChange, error) {
	// Get all active tokens
	tokens, err := r.GetAllTokens(ctx, true)
	if err != nil {
		return nil, err
	}
	
	var priceChanges []*entity.PriceChange
	for _, token := range tokens {
		priceChange, err := r.GetPriceChange(ctx, token.ID, intervalCode)
		if err != nil {
			// Skip tokens with no price data
			continue
		}
		priceChanges = append(priceChanges, priceChange)
	}
	
	return priceChanges, nil
}

// CleanupOldPrices removes price records older than the specified number of days
func (r *TokenRepositoryImpl) CleanupOldPrices(ctx context.Context, days int) (int64, error) {
	cutoffDate := time.Now().AddDate(0, 0, -days)
	
	query := `
		DELETE FROM token_prices
		WHERE recorded_at < $1
	`
	
	result, err := r.db.ExecContext(ctx, query, cutoffDate)
	if err != nil {
		return 0, err
	}
	
	return result.RowsAffected()
}

// GetTimeIntervalByCode gets a time interval by its code
func (r *TokenRepositoryImpl) GetTimeIntervalByCode(ctx context.Context, code string) (*entity.TimeInterval, error) {
	query := `
		SELECT id, code, description, hours
		FROM time_intervals
		WHERE code = $1
	`
	
	interval := &entity.TimeInterval{}
	err := r.db.QueryRowContext(ctx, query, code).Scan(
		&interval.ID,
		&interval.Code,
		&interval.Description,
		&interval.Hours,
	)
	
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("time interval with code %s not found", code)
		}
		return nil, err
	}
	
	return interval, nil
}

// GetAllTimeIntervals gets all time intervals
func (r *TokenRepositoryImpl) GetAllTimeIntervals(ctx context.Context) ([]*entity.TimeInterval, error) {
	query := `
		SELECT id, code, description, hours
		FROM time_intervals
		ORDER BY hours
	`
	
	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	
	var intervals []*entity.TimeInterval
	for rows.Next() {
		interval := &entity.TimeInterval{}
		err := rows.Scan(
			&interval.ID,
			&interval.Code,
			&interval.Description,
			&interval.Hours,
		)
		if err != nil {
			return nil, err
		}
		intervals = append(intervals, interval)
	}
	
	if err = rows.Err(); err != nil {
		return nil, err
	}
	
	return intervals, nil
}
