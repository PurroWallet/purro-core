package main

import (
	"database/sql"
	"fmt"
	"log"
	"time"
)

// CleanupOldPrices removes price data older than the specified retention period
// while ensuring we have at least one data point per day for historical analysis
func CleanupOldPrices(db *sql.DB, retentionDays int) error {
	log.Printf("Cleaning up price data older than %d days...", retentionDays)

	// Start a transaction
	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() {
		if err != nil {
			tx.Rollback()
			return
		}
	}()

	// Calculate the cutoff date (7 days ago)
	cutoffDate := time.Now().AddDate(0, 0, -retentionDays)
	
	// First, keep at least one price point per day for each token for historical data
	// This query marks one record per day per token to keep
	_, err = tx.Exec(`
		WITH daily_prices AS (
			SELECT 
				id,
				token_id,
				recorded_at,
				ROW_NUMBER() OVER (PARTITION BY token_id, DATE(recorded_at) ORDER BY recorded_at DESC) as rn
			FROM token_prices
			WHERE recorded_at < $1
		)
		UPDATE token_prices
		SET keep_for_history = true
		FROM daily_prices
		WHERE token_prices.id = daily_prices.id AND daily_prices.rn = 1
	`, cutoffDate)
	
	if err != nil {
		return fmt.Errorf("failed to mark historical prices: %w", err)
	}

	// Delete old price data that isn't needed for historical analysis
	result, err := tx.Exec(`
		DELETE FROM token_prices
		WHERE recorded_at < $1 AND (keep_for_history IS NULL OR keep_for_history = false)
	`, cutoffDate)
	
	if err != nil {
		return fmt.Errorf("failed to delete old prices: %w", err)
	}

	rowsAffected, _ := result.RowsAffected()
	log.Printf("Deleted %d old price records", rowsAffected)

	// Commit the transaction
	err = tx.Commit()
	if err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}
