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

// Token represents a cryptocurrency token
type Token struct {
	ID         int64     `json:"id"`
	Blockchain string    `json:"blockchain"`
	Address    string    `json:"address"`
	Symbol     string    `json:"symbol"`
	Name       string    `json:"name"`
	PriceUSD   float64   `json:"price_usd"`
	Active     bool      `json:"active"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// TokenPrice represents a token price record
type TokenPrice struct {
	ID         int64     `json:"id"`
	TokenID    int64     `json:"token_id"`
	PriceUSD   float64   `json:"price_usd"`
	RecordedAt time.Time `json:"recorded_at"`
}

// DebugPriceChange represents a token price change with additional debug info
type DebugPriceChange struct {
	TokenID       int64     `json:"token_id"`
	Blockchain    string    `json:"blockchain"`
	Address       string    `json:"address"`
	Symbol        string    `json:"symbol"`
	Name          string    `json:"name"`
	CurrentPrice  float64   `json:"current_price"`
	PreviousPrice float64   `json:"previous_price"`
	ChangePercent float64   `json:"change_percent"`
	TimeInterval  string    `json:"time_interval"`
	CurrentTime   time.Time `json:"current_time"`
	PreviousTime  time.Time `json:"previous_time"`
}

func main() {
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
	fmt.Println("Connected to database successfully")

	// Parse command line arguments
	if len(os.Args) < 2 {
		printUsage()
		return
	}

	command := os.Args[1]

	switch command {
	case "latest-prices":
		// Get latest prices for all tokens or specific token
		var tokenID int64
		var limit int = 10

		if len(os.Args) > 2 {
			tokenID, _ = strconv.ParseInt(os.Args[2], 10, 64)
		}

		if len(os.Args) > 3 {
			limit, _ = strconv.Atoi(os.Args[3])
		}

		getLatestPrices(db, tokenID, limit)

	case "price-history":
		// Get price history for a specific token
		if len(os.Args) < 3 {
			fmt.Println("Error: Token ID is required for price-history command")
			printUsage()
			return
		}

		tokenID, _ := strconv.ParseInt(os.Args[2], 10, 64)
		limit := 10

		if len(os.Args) > 3 {
			limit, _ = strconv.Atoi(os.Args[3])
		}

		getPriceHistory(db, tokenID, limit)

	case "price-change":
		// Calculate price change for a specific token and interval
		if len(os.Args) < 4 {
			fmt.Println("Error: Token ID and interval are required for price-change command")
			printUsage()
			return
		}

		tokenID, _ := strconv.ParseInt(os.Args[2], 10, 64)
		interval := os.Args[3]

		calculatePriceChange(db, tokenID, interval)

	case "update-frequency":
		// Check update frequency for a specific token
		var tokenID int64

		if len(os.Args) > 2 {
			tokenID, _ = strconv.ParseInt(os.Args[2], 10, 64)
		}

		checkUpdateFrequency(db, tokenID)

	case "top-gainers":
		// Get top gainers for a specific interval
		interval := "1h"
		limit := 5

		if len(os.Args) > 2 {
			interval = os.Args[2]
		}

		if len(os.Args) > 3 {
			limit, _ = strconv.Atoi(os.Args[3])
		}

		getTopGainersLosers(db, interval, limit, true)

	case "top-losers":
		// Get top losers for a specific interval
		interval := "1h"
		limit := 5

		if len(os.Args) > 2 {
			interval = os.Args[2]
		}

		if len(os.Args) > 3 {
			limit, _ = strconv.Atoi(os.Args[3])
		}

		getTopGainersLosers(db, interval, limit, false)

	case "list-tokens":
		// List all tokens
		listTokens(db)

	default:
		fmt.Printf("Unknown command: %s\n", command)
		printUsage()
	}
}

func printUsage() {
	fmt.Println("Usage:")
	fmt.Println("  go run debug_price_changes.go latest-prices [token_id] [limit]")
	fmt.Println("  go run debug_price_changes.go price-history <token_id> [limit]")
	fmt.Println("  go run debug_price_changes.go price-change <token_id> <interval>")
	fmt.Println("  go run debug_price_changes.go update-frequency [token_id]")
	fmt.Println("  go run debug_price_changes.go top-gainers [interval] [limit]")
	fmt.Println("  go run debug_price_changes.go top-losers [interval] [limit]")
	fmt.Println("  go run debug_price_changes.go list-tokens")
	fmt.Println("\nExamples:")
	fmt.Println("  go run debug_price_changes.go latest-prices")
	fmt.Println("  go run debug_price_changes.go latest-prices 94 20")
	fmt.Println("  go run debug_price_changes.go price-history 94 20")
	fmt.Println("  go run debug_price_changes.go price-change 94 1h")
	fmt.Println("  go run debug_price_changes.go update-frequency 94")
	fmt.Println("  go run debug_price_changes.go top-gainers 1h 10")
	fmt.Println("  go run debug_price_changes.go top-losers 1h 10")
	fmt.Println("  go run debug_price_changes.go list-tokens")
}

func getLatestPrices(db *sql.DB, tokenID int64, limit int) {
	var query string
	var rows *sql.Rows
	var err error

	if tokenID > 0 {
		// Get latest prices for a specific token
		query = `
			SELECT t.id, t.symbol, t.name, tp.price_usd, tp.recorded_at
			FROM tokens t
			JOIN token_prices tp ON t.id = tp.token_id
			WHERE t.id = $1
			ORDER BY tp.recorded_at DESC
			LIMIT $2
		`
		rows, err = db.Query(query, tokenID, limit)
	} else {
		// Get latest prices for all tokens
		query = `
			WITH latest_prices AS (
				SELECT DISTINCT ON (token_id) token_id, price_usd, recorded_at
				FROM token_prices
				ORDER BY token_id, recorded_at DESC
			)
			SELECT t.id, t.symbol, t.name, lp.price_usd, lp.recorded_at
			FROM tokens t
			JOIN latest_prices lp ON t.id = lp.token_id
			ORDER BY t.symbol
			LIMIT $1
		`
		rows, err = db.Query(query, limit)
	}

	if err != nil {
		fmt.Printf("Error querying latest prices: %v\n", err)
		return
	}
	defer rows.Close()

	fmt.Println("Latest Prices:")
	fmt.Println("--------------------------------------------------")
	fmt.Printf("%-5s %-10s %-20s %-15s %-25s\n", "ID", "Symbol", "Name", "Price (USD)", "Recorded At")
	fmt.Println("--------------------------------------------------")

	for rows.Next() {
		var id int64
		var symbol, name string
		var price float64
		var recordedAt time.Time

		err := rows.Scan(&id, &symbol, &name, &price, &recordedAt)
		if err != nil {
			fmt.Printf("Error scanning row: %v\n", err)
			continue
		}

		fmt.Printf("%-5d %-10s %-20s %-15.6f %-25s\n", id, symbol, name, price, recordedAt.Format(time.RFC3339))
	}

	if err = rows.Err(); err != nil {
		fmt.Printf("Error iterating rows: %v\n", err)
	}
}

func getPriceHistory(db *sql.DB, tokenID int64, limit int) {
	// Get token details
	var token Token
	query := `SELECT id, symbol, name FROM tokens WHERE id = $1`
	err := db.QueryRow(query, tokenID).Scan(&token.ID, &token.Symbol, &token.Name)
	if err != nil {
		fmt.Printf("Error getting token details: %v\n", err)
		return
	}

	// Get price history
	query = `
		SELECT price_usd, recorded_at
		FROM token_prices
		WHERE token_id = $1
		ORDER BY recorded_at DESC
		LIMIT $2
	`

	rows, err := db.Query(query, tokenID, limit)
	if err != nil {
		fmt.Printf("Error querying price history: %v\n", err)
		return
	}
	defer rows.Close()

	fmt.Printf("Price History for %s (%s):\n", token.Symbol, token.Name)
	fmt.Println("--------------------------------------------------")
	fmt.Printf("%-15s %-25s\n", "Price (USD)", "Recorded At")
	fmt.Println("--------------------------------------------------")

	for rows.Next() {
		var price float64
		var recordedAt time.Time

		err := rows.Scan(&price, &recordedAt)
		if err != nil {
			fmt.Printf("Error scanning row: %v\n", err)
			continue
		}

		fmt.Printf("%-15.6f %-25s\n", price, recordedAt.Format(time.RFC3339))
	}

	if err = rows.Err(); err != nil {
		fmt.Printf("Error iterating rows: %v\n", err)
	}
}

func calculatePriceChange(db *sql.DB, tokenID int64, interval string) {
	// Get token details
	var token Token
	query := `SELECT id, symbol, name FROM tokens WHERE id = $1`
	err := db.QueryRow(query, tokenID).Scan(&token.ID, &token.Symbol, &token.Name)
	if err != nil {
		fmt.Printf("Error getting token details: %v\n", err)
		return
	}

	// Validate interval
	validIntervals := map[string]bool{
		"1h":  true,
		"4h":  true,
		"12h": true,
		"1d":  true,
		"7d":  true,
	}

	if !validIntervals[interval] {
		fmt.Printf("Invalid interval: %s. Must be one of: 1h, 4h, 12h, 1d, 7d\n", interval)
		return
	}

	// Get interval hours
	var hours int
	switch interval {
	case "1h":
		hours = 1
	case "4h":
		hours = 4
	case "12h":
		hours = 12
	case "1d":
		hours = 24
	case "7d":
		hours = 168
	}

	// Get current price
	var currentPrice float64
	var currentTime time.Time
	query = `
		SELECT price_usd, recorded_at
		FROM token_prices
		WHERE token_id = $1
		ORDER BY recorded_at DESC
		LIMIT 1
	`

	err = db.QueryRow(query, tokenID).Scan(&currentPrice, &currentTime)
	if err != nil {
		fmt.Printf("Error getting current price: %v\n", err)
		return
	}

	// Calculate the target time for previous price (current time minus interval)
	previousTime := currentTime.Add(-time.Duration(hours) * time.Hour)

	// Get the closest price to the target time that is older than the target time
	var previousPrice float64
	var actualPreviousTime time.Time
	query = `
		SELECT price_usd, recorded_at
		FROM token_prices
		WHERE token_id = $1 AND recorded_at <= $2
		ORDER BY recorded_at DESC
		LIMIT 1
	`

	err = db.QueryRow(query, tokenID, previousTime).Scan(&previousPrice, &actualPreviousTime)
	if err != nil {
		// If no previous price found at the exact interval, try to get any older price
		if err == sql.ErrNoRows {
			query = `
				SELECT price_usd, recorded_at
				FROM token_prices
				WHERE token_id = $1 AND recorded_at < $2
				ORDER BY recorded_at DESC
				LIMIT 1
			`
			err = db.QueryRow(query, tokenID, currentTime).Scan(&previousPrice, &actualPreviousTime)
			if err != nil {
				fmt.Printf("Error getting previous price: %v\n", err)
				return
			}
		} else {
			fmt.Printf("Error getting previous price: %v\n", err)
			return
		}
	}

	// Calculate change percent
	var changePercent float64
	if previousPrice > 0 {
		changePercent = ((currentPrice - previousPrice) / previousPrice) * 100
	}

	// Print results
	fmt.Printf("Price Change for %s (%s) over %s:\n", token.Symbol, token.Name, interval)
	fmt.Println("--------------------------------------------------")
	fmt.Printf("Current Price: $%.6f at %s\n", currentPrice, currentTime.Format(time.RFC3339))
	fmt.Printf("Previous Price: $%.6f at %s\n", previousPrice, actualPreviousTime.Format(time.RFC3339))
	fmt.Printf("Change Percent: %.2f%%\n", changePercent)
	fmt.Printf("Time Difference: %.2f hours\n", currentTime.Sub(actualPreviousTime).Hours())
}

func checkUpdateFrequency(db *sql.DB, tokenID int64) {
	var query string
	var rows *sql.Rows
	var err error

	if tokenID > 0 {
		// Check update frequency for a specific token
		query = `
			SELECT t.id, t.symbol, t.name,
				   MIN(tp2.recorded_at - tp1.recorded_at) as min_interval,
				   AVG(tp2.recorded_at - tp1.recorded_at) as avg_interval,
				   MAX(tp2.recorded_at - tp1.recorded_at) as max_interval,
				   COUNT(tp1.id) as update_count
			FROM tokens t
			JOIN token_prices tp1 ON t.id = tp1.token_id
			JOIN token_prices tp2 ON tp1.token_id = tp2.token_id AND tp1.recorded_at < tp2.recorded_at
			WHERE t.id = $1
			GROUP BY t.id, t.symbol, t.name
		`
		rows, err = db.Query(query, tokenID)
	} else {
		// Check update frequency for all tokens
		query = `
			SELECT t.id, t.symbol, t.name,
				   MIN(tp2.recorded_at - tp1.recorded_at) as min_interval,
				   AVG(tp2.recorded_at - tp1.recorded_at) as avg_interval,
				   MAX(tp2.recorded_at - tp1.recorded_at) as max_interval,
				   COUNT(tp1.id) as update_count
			FROM tokens t
			JOIN token_prices tp1 ON t.id = tp1.token_id
			JOIN token_prices tp2 ON tp1.token_id = tp2.token_id AND tp1.recorded_at < tp2.recorded_at
			GROUP BY t.id, t.symbol, t.name
			ORDER BY t.symbol
		`
		rows, err = db.Query(query)
	}

	if err != nil {
		fmt.Printf("Error querying update frequency: %v\n", err)
		return
	}
	defer rows.Close()

	fmt.Println("Update Frequency:")
	fmt.Println("--------------------------------------------------")
	fmt.Printf("%-5s %-10s %-20s %-15s %-15s %-15s %-10s\n",
		"ID", "Symbol", "Name", "Min Interval", "Avg Interval", "Max Interval", "Updates")
	fmt.Println("--------------------------------------------------")

	for rows.Next() {
		var id int64
		var symbol, name string
		var minInterval, avgInterval, maxInterval sql.NullFloat64
		var updateCount int

		err := rows.Scan(&id, &symbol, &name, &minInterval, &avgInterval, &maxInterval, &updateCount)
		if err != nil {
			fmt.Printf("Error scanning row: %v\n", err)
			continue
		}

		// Convert intervals to minutes
		var minMinutes, avgMinutes, maxMinutes float64

		if minInterval.Valid {
			minMinutes = minInterval.Float64 / 60
		}

		if avgInterval.Valid {
			avgMinutes = avgInterval.Float64 / 60
		}

		if maxInterval.Valid {
			maxMinutes = maxInterval.Float64 / 60
		}

		fmt.Printf("%-5d %-10s %-20s %-15.2f %-15.2f %-15.2f %-10d\n",
			id, symbol, name, minMinutes, avgMinutes, maxMinutes, updateCount)
	}

	if err = rows.Err(); err != nil {
		fmt.Printf("Error iterating rows: %v\n", err)
	}
}

func getTopGainersLosers(db *sql.DB, interval string, limit int, gainers bool) {
	// Validate interval
	validIntervals := map[string]bool{
		"1h":  true,
		"4h":  true,
		"12h": true,
		"1d":  true,
		"7d":  true,
	}

	if !validIntervals[interval] {
		fmt.Printf("Invalid interval: %s. Must be one of: 1h, 4h, 12h, 1d, 7d\n", interval)
		return
	}

	// Get interval hours
	var hours int
	switch interval {
	case "1h":
		hours = 1
	case "4h":
		hours = 4
	case "12h":
		hours = 12
	case "1d":
		hours = 24
	case "7d":
		hours = 168
	}

	// Get all active tokens
	query := `
		SELECT id, blockchain, address, symbol, name
		FROM tokens
		WHERE active = true
	`

	rows, err := db.Query(query)
	if err != nil {
		fmt.Printf("Failed to get tokens: %v\n", err)
		return
	}
	defer rows.Close()

	var tokens []Token
	for rows.Next() {
		var token Token
		err := rows.Scan(
			&token.ID,
			&token.Blockchain,
			&token.Address,
			&token.Symbol,
			&token.Name,
		)
		if err != nil {
			fmt.Printf("Failed to scan token: %v\n", err)
			return
		}
		tokens = append(tokens, token)
	}

	if err = rows.Err(); err != nil {
		fmt.Printf("Error iterating tokens: %v\n", err)
		return
	}

	// Calculate price changes for each token
	var priceChanges []DebugPriceChange
	for _, token := range tokens {
		// Get current price
		var currentPrice float64
		var currentTime time.Time
		query = `
			SELECT price_usd, recorded_at
			FROM token_prices
			WHERE token_id = $1
			ORDER BY recorded_at DESC
			LIMIT 1
		`

		err = db.QueryRow(query, token.ID).Scan(&currentPrice, &currentTime)
		if err != nil {
			// Skip tokens with no price data
			if err == sql.ErrNoRows {
				continue
			}
			fmt.Printf("Failed to get current price for %s: %v\n", token.Symbol, err)
			continue
		}

		// Calculate the target time for previous price (current time minus interval)
		previousTime := currentTime.Add(-time.Duration(hours) * time.Hour)

		// Get the closest price to the target time that is older than the target time
		var previousPrice float64
		var actualPreviousTime time.Time
		query = `
			SELECT price_usd, recorded_at
			FROM token_prices
			WHERE token_id = $1 AND recorded_at <= $2
			ORDER BY recorded_at DESC
			LIMIT 1
		`

		err = db.QueryRow(query, token.ID, previousTime).Scan(&previousPrice, &actualPreviousTime)
		if err != nil {
			// If no previous price found at the exact interval, try to get any older price
			if err == sql.ErrNoRows {
				query = `
					SELECT price_usd, recorded_at
					FROM token_prices
					WHERE token_id = $1 AND recorded_at < $2
					ORDER BY recorded_at DESC
					LIMIT 1
				`
				err = db.QueryRow(query, token.ID, currentTime).Scan(&previousPrice, &actualPreviousTime)
				if err != nil {
					// Skip tokens with no previous price data
					if err == sql.ErrNoRows {
						continue
					}
					fmt.Printf("Failed to get previous price for %s: %v\n", token.Symbol, err)
					continue
				}
			} else {
				fmt.Printf("Failed to get previous price for %s: %v\n", token.Symbol, err)
				continue
			}
		}

		// Calculate change percent
		var changePercent float64
		if previousPrice > 0 {
			changePercent = ((currentPrice - previousPrice) / previousPrice) * 100
		}

		// Create price change object
		priceChange := DebugPriceChange{
			TokenID:       token.ID,
			Blockchain:    token.Blockchain,
			Address:       token.Address,
			Symbol:        token.Symbol,
			Name:          token.Name,
			CurrentPrice:  currentPrice,
			PreviousPrice: previousPrice,
			ChangePercent: changePercent,
			TimeInterval:  interval,
			CurrentTime:   currentTime,
			PreviousTime:  actualPreviousTime,
		}

		priceChanges = append(priceChanges, priceChange)
	}

	// Sort price changes
	if gainers {
		// Sort by change percent in descending order (highest first)
		for i := 0; i < len(priceChanges); i++ {
			for j := i + 1; j < len(priceChanges); j++ {
				if priceChanges[i].ChangePercent < priceChanges[j].ChangePercent {
					priceChanges[i], priceChanges[j] = priceChanges[j], priceChanges[i]
				}
			}
		}
	} else {
		// Sort by change percent in ascending order (lowest first)
		for i := 0; i < len(priceChanges); i++ {
			for j := i + 1; j < len(priceChanges); j++ {
				if priceChanges[i].ChangePercent > priceChanges[j].ChangePercent {
					priceChanges[i], priceChanges[j] = priceChanges[j], priceChanges[i]
				}
			}
		}
	}

	// Limit results
	if len(priceChanges) > limit {
		priceChanges = priceChanges[:limit]
	}

	// Print results
	if gainers {
		fmt.Printf("Top %d Gainers over %s:\n", limit, interval)
	} else {
		fmt.Printf("Top %d Losers over %s:\n", limit, interval)
	}
	fmt.Println("--------------------------------------------------")
	fmt.Printf("%-5s %-10s %-20s %-15s %-15s %-15s %-15s\n",
		"ID", "Symbol", "Name", "Current Price", "Previous Price", "Change %", "Time Diff (h)")
	fmt.Println("--------------------------------------------------")

	for _, pc := range priceChanges {
		timeDiff := pc.CurrentTime.Sub(pc.PreviousTime).Hours()
		fmt.Printf("%-5d %-10s %-20s %-15.6f %-15.6f %-15.2f %-15.2f\n",
			pc.TokenID, pc.Symbol, pc.Name, pc.CurrentPrice, pc.PreviousPrice, pc.ChangePercent, timeDiff)
	}
}

func listTokens(db *sql.DB) {
	query := `
		SELECT id, blockchain, address, symbol, name, active
		FROM tokens
		ORDER BY symbol
	`

	rows, err := db.Query(query)
	if err != nil {
		fmt.Printf("Error querying tokens: %v\n", err)
		return
	}
	defer rows.Close()

	fmt.Println("Tokens:")
	fmt.Println("--------------------------------------------------")
	fmt.Printf("%-5s %-10s %-20s %-15s %-20s %-10s\n",
		"ID", "Symbol", "Name", "Blockchain", "Address", "Active")
	fmt.Println("--------------------------------------------------")

	for rows.Next() {
		var id int64
		var blockchain, address, symbol, name string
		var active bool

		err := rows.Scan(&id, &blockchain, &address, &symbol, &name, &active)
		if err != nil {
			fmt.Printf("Error scanning row: %v\n", err)
			continue
		}

		// Truncate address if too long
		if len(address) > 15 {
			address = address[:12] + "..."
		}

		fmt.Printf("%-5d %-10s %-20s %-15s %-20s %-10t\n",
			id, symbol, name, blockchain, address, active)
	}

	if err = rows.Err(); err != nil {
		fmt.Printf("Error iterating rows: %v\n", err)
	}
}
