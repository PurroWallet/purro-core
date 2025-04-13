-- Fix the get_price_change function to be more flexible with time intervals
CREATE OR REPLACE FUNCTION get_price_change(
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

    -- Calculate the target time for previous price (current time minus interval)
    v_previous_time := v_current_time - (v_hours || ' hours')::INTERVAL;

    -- Get the closest price to the target time that is older than the target time
    -- This ensures we always have a previous price even if it's not exactly at the interval
    SELECT price_usd INTO v_previous_price
    FROM token_prices
    WHERE token_id = p_token_id
      AND recorded_at <= v_previous_time
    ORDER BY recorded_at DESC
    LIMIT 1;

    -- If no previous price found, try to get any older price
    IF v_previous_price IS NULL THEN
        SELECT price_usd INTO v_previous_price
        FROM token_prices
        WHERE token_id = p_token_id
          AND recorded_at < v_current_time
        ORDER BY recorded_at DESC
        LIMIT 1;

        -- If still no previous price, raise exception
        IF v_previous_price IS NULL THEN
            RAISE EXCEPTION 'No previous price data found for token: id=%', p_token_id;
        END IF;
    END IF;

    -- Return result
    RETURN QUERY
    SELECT
        v_token.id AS token_id,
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
$$ LANGUAGE plpgsql;

-- Fix the get_all_price_changes function
CREATE OR REPLACE FUNCTION get_all_price_changes(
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
            SELECT pc.token_id, pc.blockchain, pc.address, pc.symbol, pc.name,
                   pc.current_price, pc.previous_price, pc.change_percent, pc.time_interval
            FROM get_price_change(v_token_id, p_interval_code) pc;
        EXCEPTION
            WHEN OTHERS THEN
                -- Skip tokens with errors
                CONTINUE;
        END;
    END LOOP;
END;
$$ LANGUAGE plpgsql;
