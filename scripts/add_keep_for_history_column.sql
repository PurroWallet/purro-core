-- Add a column to mark records that should be kept for historical analysis
ALTER TABLE token_prices ADD COLUMN IF NOT EXISTS keep_for_history BOOLEAN DEFAULT FALSE;

-- Create an index on recorded_at for faster cleanup queries
CREATE INDEX IF NOT EXISTS idx_token_prices_recorded_at ON token_prices(recorded_at);

-- Create an index on token_id and recorded_at for faster queries
CREATE INDEX IF NOT EXISTS idx_token_prices_token_id_recorded_at ON token_prices(token_id, recorded_at);
