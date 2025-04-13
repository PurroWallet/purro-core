package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/didip/tollbooth"
	"github.com/didip/tollbooth/limiter"
	"github.com/gorilla/mux"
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
	UpdatedAt  time.Time `json:"updated_at"`
}

// PriceChange represents a price change for a token
type PriceChange struct {
	TokenID       int64   `json:"token_id"`
	Blockchain    string  `json:"blockchain"`
	Address       string  `json:"address"`
	Symbol        string  `json:"symbol"`
	Name          string  `json:"name"`
	CurrentPrice  float64 `json:"current_price"`
	PreviousPrice float64 `json:"previous_price"`
	ChangePercent float64 `json:"change_percent"`
	TimeInterval  string  `json:"time_interval"`
}

// TokenPriceChangeRequest represents a request for token price change
type TokenPriceChangeRequest struct {
	TokenID  int64  `json:"token_id"`
	Interval string `json:"interval"`
}

// PriceChangesRequest represents a request for all price changes
type PriceChangesRequest struct {
	Interval  string `json:"interval"`
	SortBy    string `json:"sort_by,omitempty"`
	SortOrder string `json:"sort_order,omitempty"`
}

// Response represents a JSON response
type Response struct {
	Success bool        `json:"success"`
	Data    interface{} `json:"data,omitempty"`
	Error   string      `json:"error,omitempty"`
}

var db *sql.DB

func main() {
	// Connect to database
	var err error
	connStr := "user=postgres password=123123 dbname=purro_token_prices sslmode=disable"
	db, err = sql.Open("postgres", connStr)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	// Test connection
	err = db.Ping()
	if err != nil {
		log.Fatalf("Failed to ping database: %v", err)
	}
	log.Println("Connected to database successfully")

	// Create rate limiter: 10 requests per minute per IP
	lmt := tollbooth.NewLimiter(10, &limiter.ExpirableOptions{
		DefaultExpirationTTL: time.Hour,
	})

	// Configure limiter
	lmt.SetIPLookups([]string{"RemoteAddr", "X-Forwarded-For", "X-Real-IP"})
	lmt.SetMessage("Rate limit exceeded. Please try again later.")

	// Create router
	r := mux.NewRouter()

	// Add CORS middleware to the main router
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Set CORS headers
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS, PUT, DELETE")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, Accept")

			// Handle preflight requests
			if r.Method == "OPTIONS" {
				w.WriteHeader(http.StatusOK)
				return
			}

			// Call the next handler
			next.ServeHTTP(w, r)
		})
	})

	// API routes
	api := r.PathPrefix("/api/v1").Subrouter()

	// Apply rate limiting to all API routes
	api.Use(func(next http.Handler) http.Handler {
		return tollbooth.LimitHandler(lmt, next)
	})

	// Define routes
	// GET routes
	api.HandleFunc("/tokens", getTokensHandler).Methods("GET")
	api.HandleFunc("/tokens/{id:[0-9]+}", getTokenHandler).Methods("GET")

	// POST routes with request bodies
	api.HandleFunc("/token-price-change", getTokenPriceChangeHandlerPost).Methods("POST")
	api.HandleFunc("/price-changes", getAllPriceChangesHandlerPost).Methods("POST")

	// Keep old routes for backward compatibility
	api.HandleFunc("/tokens/{id:[0-9]+}/price-changes/{interval}", getTokenPriceChangeHandler).Methods("GET")
	api.HandleFunc("/price-changes/{interval}", getAllPriceChangesHandler).Methods("GET")

	// Start server
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	log.Printf("Server starting on port %s", port)
	if err := http.ListenAndServe(":"+port, r); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}

// respondWithJSON sends a JSON response
func respondWithJSON(w http.ResponseWriter, code int, payload interface{}) {
	response := Response{
		Success: code >= 200 && code < 300,
		Data:    payload,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)

	if err := json.NewEncoder(w).Encode(response); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

// respondWithError sends an error response
func respondWithError(w http.ResponseWriter, code int, message string) {
	response := Response{
		Success: false,
		Error:   message,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)

	if err := json.NewEncoder(w).Encode(response); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

// getTokensHandler handles GET /api/v1/tokens
func getTokensHandler(w http.ResponseWriter, r *http.Request) {
	// Parse query parameters
	activeOnly := true
	if r.URL.Query().Get("active") == "false" {
		activeOnly = false
	}

	// Parse sorting parameters
	sortBy := r.URL.Query().Get("sort_by")
	sortOrder := r.URL.Query().Get("sort_order")

	// Default sorting
	if sortBy == "" {
		sortBy = "symbol"
	}

	// Validate sort_by parameter
	validSortFields := map[string]string{
		"id":         "t.id",
		"blockchain": "t.blockchain",
		"address":    "t.address",
		"symbol":     "t.symbol",
		"name":       "t.name",
		"price":      "tp.price_usd",
		"updated":    "t.updated_at",
	}

	sortField, valid := validSortFields[sortBy]
	if !valid {
		respondWithError(w, http.StatusBadRequest, "Invalid sort_by parameter. Valid values: id, blockchain, address, symbol, name, price, updated")
		return
	}

	// Validate sort_order parameter
	if sortOrder != "" && sortOrder != "asc" && sortOrder != "desc" {
		respondWithError(w, http.StatusBadRequest, "Invalid sort_order parameter. Valid values: asc, desc")
		return
	}

	// Default to ascending order
	if sortOrder == "" {
		sortOrder = "asc"
	}

	// Build the query
	query := fmt.Sprintf(`
		SELECT t.id, t.blockchain, t.address, t.symbol, t.name,
		       COALESCE(tp.price_usd, 0) as price_usd, t.updated_at
		FROM tokens t
		LEFT JOIN (
			SELECT DISTINCT ON (token_id) token_id, price_usd, recorded_at
			FROM token_prices
			ORDER BY token_id, recorded_at DESC
		) tp ON t.id = tp.token_id
		WHERE t.active = $1
		ORDER BY %s %s
	`, sortField, sortOrder)

	rows, err := db.Query(query, activeOnly)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Failed to get tokens: "+err.Error())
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
			&token.PriceUSD,
			&token.UpdatedAt,
		)
		if err != nil {
			respondWithError(w, http.StatusInternalServerError, "Failed to scan token: "+err.Error())
			return
		}
		tokens = append(tokens, token)
	}

	if err = rows.Err(); err != nil {
		respondWithError(w, http.StatusInternalServerError, "Error iterating tokens: "+err.Error())
		return
	}

	respondWithJSON(w, http.StatusOK, tokens)
}

// getTokenHandler handles GET /api/v1/tokens/{id}
func getTokenHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id, err := strconv.ParseInt(vars["id"], 10, 64)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Invalid token ID")
		return
	}

	query := `
		SELECT t.id, t.blockchain, t.address, t.symbol, t.name,
		       COALESCE(tp.price_usd, 0) as price_usd, t.updated_at
		FROM tokens t
		LEFT JOIN (
			SELECT DISTINCT ON (token_id) token_id, price_usd, recorded_at
			FROM token_prices
			ORDER BY token_id, recorded_at DESC
		) tp ON t.id = tp.token_id
		WHERE t.id = $1
	`

	var token Token
	err = db.QueryRow(query, id).Scan(
		&token.ID,
		&token.Blockchain,
		&token.Address,
		&token.Symbol,
		&token.Name,
		&token.PriceUSD,
		&token.UpdatedAt,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			respondWithError(w, http.StatusNotFound, "Token not found")
		} else {
			respondWithError(w, http.StatusInternalServerError, "Failed to get token: "+err.Error())
		}
		return
	}

	respondWithJSON(w, http.StatusOK, token)
}

// getTokenPriceChangeHandler handles GET /api/v1/tokens/{id}/price-changes/{interval}
func getTokenPriceChangeHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id, err := strconv.ParseInt(vars["id"], 10, 64)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Invalid token ID")
		return
	}

	interval := vars["interval"]

	// Validate interval
	validIntervals := map[string]bool{
		"1h":  true,
		"4h":  true,
		"12h": true,
		"1d":  true,
		"7d":  true,
	}

	if !validIntervals[interval] {
		respondWithError(w, http.StatusBadRequest, "Invalid interval. Must be one of: 1h, 4h, 12h, 1d, 7d")
		return
	}

	// Calculate the price change manually
	// Get token details
	var token Token
	query := `
		SELECT id, blockchain, address, symbol, name
		FROM tokens
		WHERE id = $1
	`

	err = db.QueryRow(query, id).Scan(
		&token.ID,
		&token.Blockchain,
		&token.Address,
		&token.Symbol,
		&token.Name,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			respondWithError(w, http.StatusNotFound, "Token not found")
		} else {
			respondWithError(w, http.StatusInternalServerError, "Failed to get token: "+err.Error())
		}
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

	err = db.QueryRow(query, id).Scan(&currentPrice, &currentTime)
	if err != nil {
		if err == sql.ErrNoRows {
			respondWithError(w, http.StatusNotFound, "No price data found for token")
		} else {
			respondWithError(w, http.StatusInternalServerError, "Failed to get current price: "+err.Error())
		}
		return
	}

	// Get previous price
	previousTime := currentTime.Add(-time.Duration(hours) * time.Hour)
	var previousPrice float64
	query = `
		SELECT price_usd
		FROM token_prices
		WHERE token_id = $1 AND recorded_at <= $2
		ORDER BY recorded_at DESC
		LIMIT 1
	`

	err = db.QueryRow(query, id, previousTime).Scan(&previousPrice)
	if err != nil {
		if err == sql.ErrNoRows {
			respondWithError(w, http.StatusNotFound, "No previous price data found for token")
		} else {
			respondWithError(w, http.StatusInternalServerError, "Failed to get previous price: "+err.Error())
		}
		return
	}

	// Calculate change percent
	var changePercent float64
	if previousPrice > 0 {
		changePercent = ((currentPrice - previousPrice) / previousPrice) * 100
	}

	// Create price change object
	priceChange := PriceChange{
		TokenID:       token.ID,
		Blockchain:    token.Blockchain,
		Address:       token.Address,
		Symbol:        token.Symbol,
		Name:          token.Name,
		CurrentPrice:  currentPrice,
		PreviousPrice: previousPrice,
		ChangePercent: changePercent,
		TimeInterval:  interval,
	}

	respondWithJSON(w, http.StatusOK, priceChange)
}

// getAllPriceChangesHandler handles GET /api/v1/price-changes/{interval}
func getAllPriceChangesHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	interval := vars["interval"]

	// Create a PriceChangesRequest from the URL parameters
	req := PriceChangesRequest{
		Interval:  interval,
		SortBy:    r.URL.Query().Get("sort_by"),
		SortOrder: r.URL.Query().Get("sort_order"),
	}

	// Call the POST handler with the request
	// This ensures both endpoints use the same logic
	r.Body = io.NopCloser(strings.NewReader(`{"interval":"` + req.Interval + `","sort_by":"` + req.SortBy + `","sort_order":"` + req.SortOrder + `"}`))
	r.Header.Set("Content-Type", "application/json")
	getAllPriceChangesHandlerPost(w, r)
}

// getTokenPriceChangeHandlerPost handles POST /api/v1/token-price-change
func getTokenPriceChangeHandlerPost(w http.ResponseWriter, r *http.Request) {
	// Parse request body
	var req TokenPriceChangeRequest
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(&req); err != nil {
		respondWithError(w, http.StatusBadRequest, "Invalid request payload: "+err.Error())
		return
	}
	defer r.Body.Close()

	// Validate token ID
	if req.TokenID <= 0 {
		respondWithError(w, http.StatusBadRequest, "Invalid token ID")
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

	if !validIntervals[req.Interval] {
		respondWithError(w, http.StatusBadRequest, "Invalid interval. Must be one of: 1h, 4h, 12h, 1d, 7d")
		return
	}

	// Calculate the price change manually
	// Get token details
	var token Token
	query := `
		SELECT id, blockchain, address, symbol, name
		FROM tokens
		WHERE id = $1
	`

	err := db.QueryRow(query, req.TokenID).Scan(
		&token.ID,
		&token.Blockchain,
		&token.Address,
		&token.Symbol,
		&token.Name,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			respondWithError(w, http.StatusNotFound, "Token not found")
		} else {
			respondWithError(w, http.StatusInternalServerError, "Failed to get token: "+err.Error())
		}
		return
	}

	// Get interval hours
	var hours int
	switch req.Interval {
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

	err = db.QueryRow(query, req.TokenID).Scan(&currentPrice, &currentTime)
	if err != nil {
		if err == sql.ErrNoRows {
			respondWithError(w, http.StatusNotFound, "No price data found for token")
		} else {
			respondWithError(w, http.StatusInternalServerError, "Failed to get current price: "+err.Error())
		}
		return
	}

	// Calculate the target time for previous price (current time minus interval)
	previousTime := currentTime.Add(-time.Duration(hours) * time.Hour)

	// Get the closest price to the target time that is older than the target time
	// This ensures we always have a previous price even if it's not exactly at the interval
	var previousPrice float64
	query = `
		SELECT price_usd
		FROM token_prices
		WHERE token_id = $1 AND recorded_at <= $2
		ORDER BY recorded_at DESC
		LIMIT 1
	`

	err = db.QueryRow(query, req.TokenID, previousTime).Scan(&previousPrice)
	if err != nil {
		// If no previous price found at the exact interval, try to get any older price
		if err == sql.ErrNoRows {
			query = `
				SELECT price_usd
				FROM token_prices
				WHERE token_id = $1 AND recorded_at < $2
				ORDER BY recorded_at DESC
				LIMIT 1
			`
			err = db.QueryRow(query, req.TokenID, currentTime).Scan(&previousPrice)
			if err != nil {
				if err == sql.ErrNoRows {
					respondWithError(w, http.StatusNotFound, "No previous price data found for token")
				} else {
					respondWithError(w, http.StatusInternalServerError, "Failed to get previous price: "+err.Error())
				}
				return
			}
		} else {
			respondWithError(w, http.StatusInternalServerError, "Failed to get previous price: "+err.Error())
			return
		}
	}

	// Calculate change percent
	var changePercent float64
	if previousPrice > 0 {
		changePercent = ((currentPrice - previousPrice) / previousPrice) * 100
	}

	// Create price change object
	priceChange := PriceChange{
		TokenID:       token.ID,
		Blockchain:    token.Blockchain,
		Address:       token.Address,
		Symbol:        token.Symbol,
		Name:          token.Name,
		CurrentPrice:  currentPrice,
		PreviousPrice: previousPrice,
		ChangePercent: changePercent,
		TimeInterval:  req.Interval,
	}

	respondWithJSON(w, http.StatusOK, priceChange)
}

// getAllPriceChangesHandlerPost handles POST /api/v1/price-changes
func getAllPriceChangesHandlerPost(w http.ResponseWriter, r *http.Request) {
	// Parse request body
	var req PriceChangesRequest
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(&req); err != nil {
		respondWithError(w, http.StatusBadRequest, "Invalid request payload: "+err.Error())
		return
	}
	defer r.Body.Close()

	// Validate interval
	validIntervals := map[string]bool{
		"1h":  true,
		"4h":  true,
		"12h": true,
		"1d":  true,
		"7d":  true,
	}

	if !validIntervals[req.Interval] {
		respondWithError(w, http.StatusBadRequest, "Invalid interval. Must be one of: 1h, 4h, 12h, 1d, 7d")
		return
	}

	// Get interval hours
	var hours int
	switch req.Interval {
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
		respondWithError(w, http.StatusInternalServerError, "Failed to get tokens: "+err.Error())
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
			respondWithError(w, http.StatusInternalServerError, "Failed to scan token: "+err.Error())
			return
		}
		tokens = append(tokens, token)
	}

	if err = rows.Err(); err != nil {
		respondWithError(w, http.StatusInternalServerError, "Error iterating tokens: "+err.Error())
		return
	}

	// Calculate price changes for each token
	var priceChanges []PriceChange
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
			respondWithError(w, http.StatusInternalServerError, "Failed to get current price: "+err.Error())
			return
		}

		// Calculate the target time for previous price (current time minus interval)
		previousTime := currentTime.Add(-time.Duration(hours) * time.Hour)

		// Get the closest price to the target time that is older than the target time
		// This ensures we always have a previous price even if it's not exactly at the interval
		var previousPrice float64
		query = `
			SELECT price_usd
			FROM token_prices
			WHERE token_id = $1 AND recorded_at <= $2
			ORDER BY recorded_at DESC
			LIMIT 1
		`

		err = db.QueryRow(query, token.ID, previousTime).Scan(&previousPrice)
		if err != nil {
			// If no previous price found at the exact interval, try to get any older price
			if err == sql.ErrNoRows {
				query = `
					SELECT price_usd
					FROM token_prices
					WHERE token_id = $1 AND recorded_at < $2
					ORDER BY recorded_at DESC
					LIMIT 1
				`
				err = db.QueryRow(query, token.ID, currentTime).Scan(&previousPrice)
				if err != nil {
					// Skip tokens with no previous price data
					if err == sql.ErrNoRows {
						continue
					}
					respondWithError(w, http.StatusInternalServerError, "Failed to get previous price: "+err.Error())
					return
				}
			} else {
				respondWithError(w, http.StatusInternalServerError, "Failed to get previous price: "+err.Error())
				return
			}
		}

		// Calculate change percent
		var changePercent float64
		if previousPrice > 0 {
			changePercent = ((currentPrice - previousPrice) / previousPrice) * 100
		}

		// Create price change object
		priceChange := PriceChange{
			TokenID:       token.ID,
			Blockchain:    token.Blockchain,
			Address:       token.Address,
			Symbol:        token.Symbol,
			Name:          token.Name,
			CurrentPrice:  currentPrice,
			PreviousPrice: previousPrice,
			ChangePercent: changePercent,
			TimeInterval:  req.Interval,
		}

		priceChanges = append(priceChanges, priceChange)
	}

	// Sort the price changes
	if req.SortBy != "" {
		// Validate sort_by parameter
		validSortFields := map[string]bool{
			"token_id":       true,
			"blockchain":     true,
			"address":        true,
			"symbol":         true,
			"name":           true,
			"current_price":  true,
			"previous_price": true,
			"change_percent": true,
		}

		if !validSortFields[req.SortBy] {
			respondWithError(w, http.StatusBadRequest, "Invalid sort_by parameter. Valid values: token_id, blockchain, address, symbol, name, current_price, previous_price, change_percent")
			return
		}

		// Validate sort_order parameter
		if req.SortOrder != "" && req.SortOrder != "asc" && req.SortOrder != "desc" {
			respondWithError(w, http.StatusBadRequest, "Invalid sort_order parameter. Valid values: asc, desc")
			return
		}

		// Default to descending order for change_percent, ascending for others
		sortOrder := req.SortOrder
		if sortOrder == "" {
			if req.SortBy == "change_percent" {
				sortOrder = "desc"
			} else {
				sortOrder = "asc"
			}
		}

		// Sort the slice based on the requested field and order
		sort.Slice(priceChanges, func(i, j int) bool {
			var result bool

			switch req.SortBy {
			case "token_id":
				result = priceChanges[i].TokenID < priceChanges[j].TokenID
			case "blockchain":
				result = priceChanges[i].Blockchain < priceChanges[j].Blockchain
			case "address":
				result = priceChanges[i].Address < priceChanges[j].Address
			case "symbol":
				result = priceChanges[i].Symbol < priceChanges[j].Symbol
			case "name":
				result = priceChanges[i].Name < priceChanges[j].Name
			case "current_price":
				result = priceChanges[i].CurrentPrice < priceChanges[j].CurrentPrice
			case "previous_price":
				result = priceChanges[i].PreviousPrice < priceChanges[j].PreviousPrice
			case "change_percent":
				result = priceChanges[i].ChangePercent < priceChanges[j].ChangePercent
			default:
				// Default to sorting by change percent
				result = priceChanges[i].ChangePercent < priceChanges[j].ChangePercent
			}

			// Reverse the result for descending order
			if sortOrder == "desc" {
				result = !result
			}

			return result
		})
	} else {
		// Default sorting: by change percent descending
		sort.Slice(priceChanges, func(i, j int) bool {
			return priceChanges[i].ChangePercent > priceChanges[j].ChangePercent
		})
	}

	respondWithJSON(w, http.StatusOK, priceChanges)
}
