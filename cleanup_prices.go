package main

import (
	"database/sql"
	"fmt"
	"log"
	"os"
	"strconv"
	"time"

	_ "github.com/lib/pq"
)

const (
	DefaultCleanupDays = 90
	LogFile            = "cleanup_prices.log"
)

func main() {
	// Set up logging to file
	logFile, err := os.OpenFile(LogFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
	if err != nil {
		log.Fatalf("Failed to open log file: %v", err)
	}
	defer logFile.Close()
	log.SetOutput(logFile)

	// Parse command line arguments
	days := DefaultCleanupDays
	if len(os.Args) > 1 {
		if d, err := strconv.Atoi(os.Args[1]); err == nil && d > 0 {
			days = d
		}
	}

	// Connect to database
	connStr := "user=postgres password=123123 dbname=purro_token_prices sslmode=disable"
	db, err := sql.Open("postgres", connStr)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	// Test connection
	err = db.Ping()
	if err != nil {
		log.Fatalf("Failed to ping database: %v", err)
	}
	log.Printf("Connected to database successfully")

	log.Printf("Cleaning up price data older than %d days", days)
	fmt.Printf("Cleaning up price data older than %d days\n", days)

	// Delete old price data
	cutoffDate := time.Now().AddDate(0, 0, -days)
	result, err := db.Exec(
		"DELETE FROM token_prices WHERE recorded_at < $1",
		cutoffDate,
	)
	if err != nil {
		log.Fatalf("Failed to delete old price data: %v", err)
	}

	// Get number of deleted rows
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		log.Fatalf("Failed to get rows affected: %v", err)
	}

	log.Printf("Successfully deleted %d old price records", rowsAffected)
	fmt.Printf("Successfully deleted %d old price records\n", rowsAffected)
}
