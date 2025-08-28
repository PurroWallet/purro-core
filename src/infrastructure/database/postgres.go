package database

import (
	"database/sql"
	"fmt"

	_ "github.com/lib/pq"
	"github.com/purro-wallet/purro-core/config"
)

// NewPostgresConnection creates a new PostgreSQL connection
func NewPostgresConnection(cfg *config.Config) (*sql.DB, error) {
	connStr := fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		cfg.Database.Host,
		cfg.Database.Port,
		cfg.Database.User,
		cfg.Database.Password,
		cfg.Database.DBName,
		cfg.Database.SSLMode,
	)
	
	db, err := sql.Open("postgres", connStr)
	if err != nil {
		return nil, err
	}
	
	// Set connection pool parameters
	db.SetMaxIdleConns(cfg.Database.MaxIdleConns)
	db.SetMaxOpenConns(cfg.Database.MaxOpenConns)
	db.SetConnMaxLifetime(cfg.Database.ConnMaxLifetime)
	
	// Test the connection
	if err := db.Ping(); err != nil {
		return nil, err
	}
	
	return db, nil
}

// InitializeDatabase creates the necessary tables and functions
func InitializeDatabase(db *sql.DB) error {
	// Create tables
	if err := createTables(db); err != nil {
		return err
	}
	
	// Create functions
	if err := createFunctions(db); err != nil {
		return err
	}
	
	// Create views
	if err := createViews(db); err != nil {
		return err
	}
	
	// Insert predefined time intervals
	if err := insertTimeIntervals(db); err != nil {
		return err
	}
	
	return nil
}

// createTables creates the necessary tables
func createTables(db *sql.DB) error {
	queries := []string{
		`CREATE TABLE IF NOT EXISTS blockchains (
			id SERIAL PRIMARY KEY,
			name VARCHAR(50) NOT NULL UNIQUE,
			display_name VARCHAR(100) NOT NULL,
			metadata JSONB DEFAULT '{}'::jsonb,
			created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
			updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
			active BOOLEAN DEFAULT TRUE
		)`,
		
		`CREATE TABLE IF NOT EXISTS tokens (
			id SERIAL PRIMARY KEY,
			blockchain VARCHAR(50) NOT NULL,
			address VARCHAR(255) NOT NULL,
			symbol VARCHAR(20) NOT NULL,
			name VARCHAR(100) NOT NULL,
			metadata JSONB DEFAULT '{}'::jsonb,
			created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
			updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
			active BOOLEAN DEFAULT TRUE,
			UNIQUE(blockchain, address)
		)`,
		
		`CREATE TABLE IF NOT EXISTS token_prices (
			id SERIAL PRIMARY KEY,
			token_id INTEGER NOT NULL REFERENCES tokens(id),
			price_usd NUMERIC(24, 8) NOT NULL,
			volume_24h NUMERIC(24, 2),
			market_cap NUMERIC(24, 2),
			recorded_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
			UNIQUE(token_id, recorded_at)
		)`,
		
		`CREATE TABLE IF NOT EXISTS time_intervals (
			id SERIAL PRIMARY KEY,
			code VARCHAR(10) NOT NULL UNIQUE,
			description VARCHAR(50) NOT NULL,
			hours INTEGER NOT NULL
		)`,
		
		`CREATE INDEX IF NOT EXISTS idx_token_prices_token_id ON token_prices(token_id)`,
		`CREATE INDEX IF NOT EXISTS idx_token_prices_recorded_at ON token_prices(recorded_at)`,
		`CREATE INDEX IF NOT EXISTS idx_tokens_blockchain_address ON tokens(blockchain, address)`,
		`CREATE INDEX IF NOT EXISTS idx_tokens_active ON tokens(active)`,
	}
	
	for _, query := range queries {
		_, err := db.Exec(query)
		if err != nil {
			return fmt.Errorf("error executing query: %s - %w", query, err)
		}
	}
	
	return nil
}

// createFunctions creates the necessary PostgreSQL functions
func createFunctions(db *sql.DB) error {
	queries := []string{
		`CREATE OR REPLACE FUNCTION add_token(
			p_blockchain VARCHAR,
			p_address VARCHAR,
			p_symbol VARCHAR,
			p_name VARCHAR,
			p_metadata JSONB DEFAULT '{}'::jsonb
		) RETURNS INTEGER AS $$
		DECLARE
			v_token_id INTEGER;
		BEGIN
			INSERT INTO tokens (blockchain, address, symbol, name, metadata)
			VALUES (p_blockchain, p_address, p_symbol, p_name, p_metadata)
			ON CONFLICT (blockchain, address) DO UPDATE
			SET symbol = p_symbol, name = p_name, metadata = p_metadata, updated_at = NOW()
			RETURNING id INTO v_token_id;
			
			RETURN v_token_id;
		END;
		$$ LANGUAGE plpgsql;`,
		
		`CREATE OR REPLACE FUNCTION add_token_price(
			p_blockchain VARCHAR,
			p_address VARCHAR,
			p_price_usd NUMERIC,
			p_volume_24h NUMERIC DEFAULT NULL,
			p_market_cap NUMERIC DEFAULT NULL
		) RETURNS INTEGER AS $$
		DECLARE
			v_token_id INTEGER;
			v_price_id INTEGER;
		BEGIN
			-- Get token ID
			SELECT id INTO v_token_id
			FROM tokens
			WHERE blockchain = p_blockchain AND address = p_address;
			
			IF v_token_id IS NULL THEN
				RAISE EXCEPTION 'Token not found: blockchain=%, address=%', p_blockchain, p_address;
			END IF;
			
			-- Insert price
			INSERT INTO token_prices (token_id, price_usd, volume_24h, market_cap, recorded_at)
			VALUES (v_token_id, p_price_usd, p_volume_24h, p_market_cap, NOW())
			RETURNING id INTO v_price_id;
			
			RETURN v_price_id;
		END;
		$$ LANGUAGE plpgsql;`,
		
		`CREATE OR REPLACE FUNCTION import_token_prices_json(p_json_data JSONB) RETURNS INTEGER AS $$
		DECLARE
			v_record JSONB;
			v_token_id INTEGER;
			v_count INTEGER := 0;
		BEGIN
			FOR v_record IN SELECT * FROM jsonb_array_elements(p_json_data)
			LOOP
				-- Get token ID
				SELECT id INTO v_token_id
				FROM tokens
				WHERE blockchain = v_record->>'blockchain' AND address = v_record->>'address';
				
				IF v_token_id IS NOT NULL THEN
					-- Insert price
					INSERT INTO token_prices (token_id, price_usd, volume_24h, market_cap, recorded_at)
					VALUES (
						v_token_id,
						(v_record->>'price_usd')::NUMERIC,
						(v_record->>'volume_24h')::NUMERIC,
						(v_record->>'market_cap')::NUMERIC,
						NOW()
					);
					
					v_count := v_count + 1;
				END IF;
			END LOOP;
			
			RETURN v_count;
		END;
		$$ LANGUAGE plpgsql;`,
		
		`CREATE OR REPLACE FUNCTION get_price_change(
			p_token_id INTEGER,
			p_interval_code VARCHAR
		) RETURNS TABLE (
			token_id INTEGER,
			blockchain VARCHAR,
			address VARCHAR,
			symbol VARCHAR,
			name VARCHAR,
			current_price NUMERIC,
			previous_price NUMERIC,
			change_percent NUMERIC,
			time_interval VARCHAR
		) AS $$
		DECLARE
			v_hours INTEGER;
			v_current_price NUMERIC;
			v_previous_price NUMERIC;
			v_current_time TIMESTAMP WITH TIME ZONE;
			v_previous_time TIMESTAMP WITH TIME ZONE;
			v_token RECORD;
		BEGIN
			-- Get token details
			SELECT t.id, t.blockchain, t.address, t.symbol, t.name INTO v_token
			FROM tokens t
			WHERE t.id = p_token_id;
			
			IF v_token IS NULL THEN
				RAISE EXCEPTION 'Token not found: id=%', p_token_id;
			END IF;
			
			-- Get interval hours
			SELECT hours INTO v_hours
			FROM time_intervals
			WHERE code = p_interval_code;
			
			IF v_hours IS NULL THEN
				RAISE EXCEPTION 'Invalid time interval: %', p_interval_code;
			END IF;
			
			-- Get current price
			SELECT price_usd, recorded_at INTO v_current_price, v_current_time
			FROM token_prices
			WHERE token_id = p_token_id
			ORDER BY recorded_at DESC
			LIMIT 1;
			
			IF v_current_price IS NULL THEN
				RAISE EXCEPTION 'No price data found for token: id=%', p_token_id;
			END IF;
			
			-- Get previous price
			v_previous_time := v_current_time - (v_hours || ' hours')::INTERVAL;
			
			SELECT price_usd INTO v_previous_price
			FROM token_prices
			WHERE token_id = p_token_id AND recorded_at <= v_previous_time
			ORDER BY recorded_at DESC
			LIMIT 1;
			
			IF v_previous_price IS NULL THEN
				RAISE EXCEPTION 'No previous price data found for token: id=%, interval=%', p_token_id, p_interval_code;
			END IF;
			
			-- Return result
			RETURN QUERY
			SELECT
				v_token.id,
				v_token.blockchain,
				v_token.address,
				v_token.symbol,
				v_token.name,
				v_current_price,
				v_previous_price,
				CASE
					WHEN v_previous_price = 0 THEN 0
					ELSE ((v_current_price - v_previous_price) / v_previous_price) * 100
				END,
				p_interval_code;
		END;
		$$ LANGUAGE plpgsql;`,
		
		`CREATE OR REPLACE FUNCTION get_all_price_changes(
			p_interval_code VARCHAR
		) RETURNS TABLE (
			token_id INTEGER,
			blockchain VARCHAR,
			address VARCHAR,
			symbol VARCHAR,
			name VARCHAR,
			current_price NUMERIC,
			previous_price NUMERIC,
			change_percent NUMERIC,
			time_interval VARCHAR
		) AS $$
		DECLARE
			v_token_id INTEGER;
		BEGIN
			FOR v_token_id IN
				SELECT id FROM tokens WHERE active = TRUE
			LOOP
				BEGIN
					RETURN QUERY
					SELECT * FROM get_price_change(v_token_id, p_interval_code);
				EXCEPTION
					WHEN OTHERS THEN
						-- Skip tokens with errors
						CONTINUE;
				END;
			END LOOP;
		END;
		$$ LANGUAGE plpgsql;`,
		
		`CREATE OR REPLACE FUNCTION cleanup_old_prices(p_days INTEGER) RETURNS INTEGER AS $$
		DECLARE
			v_count INTEGER;
		BEGIN
			DELETE FROM token_prices
			WHERE recorded_at < NOW() - (p_days || ' days')::INTERVAL
			RETURNING COUNT(*) INTO v_count;
			
			RETURN v_count;
		END;
		$$ LANGUAGE plpgsql;`,
	}
	
	for _, query := range queries {
		_, err := db.Exec(query)
		if err != nil {
			return fmt.Errorf("error executing function: %w", err)
		}
	}
	
	return nil
}

// createViews creates the necessary views
func createViews(db *sql.DB) error {
	queries := []string{
		`CREATE OR REPLACE VIEW v_tokens AS
		SELECT
			t.id,
			t.blockchain,
			t.address,
			t.symbol,
			t.name,
			t.metadata,
			t.created_at,
			t.updated_at,
			t.active
		FROM tokens t;`,
		
		`CREATE OR REPLACE VIEW v_latest_token_prices AS
		SELECT DISTINCT ON (tp.token_id)
			tp.token_id,
			t.blockchain,
			t.address,
			t.symbol,
			t.name,
			tp.price_usd,
			tp.volume_24h,
			tp.market_cap,
			tp.recorded_at
		FROM token_prices tp
		JOIN tokens t ON tp.token_id = t.id
		ORDER BY tp.token_id, tp.recorded_at DESC;`,
	}
	
	for _, query := range queries {
		_, err := db.Exec(query)
		if err != nil {
			return fmt.Errorf("error creating view: %w", err)
		}
	}
	
	return nil
}

// insertTimeIntervals inserts the predefined time intervals
func insertTimeIntervals(db *sql.DB) error {
	// Check if time intervals already exist
	var count int
	err := db.QueryRow("SELECT COUNT(*) FROM time_intervals").Scan(&count)
	if err != nil {
		return err
	}
	
	// Skip if time intervals already exist
	if count > 0 {
		return nil
	}
	
	// Insert time intervals
	intervals := []struct {
		Code        string
		Description string
		Hours       int
	}{
		{"1h", "1 hour", 1},
		{"4h", "4 hours", 4},
		{"12h", "12 hours", 12},
		{"1d", "1 day", 24},
		{"7d", "7 days", 168},
	}
	
	for _, interval := range intervals {
		_, err := db.Exec(
			"INSERT INTO time_intervals (code, description, hours) VALUES ($1, $2, $3)",
			interval.Code,
			interval.Description,
			interval.Hours,
		)
		if err != nil {
			return err
		}
	}
	
	return nil
}
