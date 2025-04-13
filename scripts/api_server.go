package main

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strconv"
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

	// API routes
	api := r.PathPrefix("/api/v1").Subrouter()

	// Apply rate limiting to all API routes
	api.Use(func(next http.Handler) http.Handler {
		return tollbooth.LimitHandler(lmt, next)
	})

	// Define routes
	api.HandleFunc("/tokens", getTokensHandler).Methods("GET")
	api.HandleFunc("/tokens/{id:[0-9]+}", getTokenHandler).Methods("GET")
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

	// Get tokens
	query := `
		SELECT t.id, t.blockchain, t.address, t.symbol, t.name,
		       COALESCE(tp.price_usd, 0) as price_usd, t.updated_at
		FROM tokens t
		LEFT JOIN (
			SELECT DISTINCT ON (token_id) token_id, price_usd, recorded_at
			FROM token_prices
			ORDER BY token_id, recorded_at DESC
		) tp ON t.id = tp.token_id
		WHERE t.active = $1
		ORDER BY t.symbol
	`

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

	// Get price change
	query := `SELECT * FROM get_price_change($1, $2)`

	var priceChange PriceChange
	err = db.QueryRow(query, id, interval).Scan(
		&priceChange.TokenID,
		&priceChange.Blockchain,
		&priceChange.Address,
		&priceChange.Symbol,
		&priceChange.Name,
		&priceChange.CurrentPrice,
		&priceChange.PreviousPrice,
		&priceChange.ChangePercent,
		&priceChange.TimeInterval,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			respondWithError(w, http.StatusNotFound, "Price change data not found")
		} else {
			respondWithError(w, http.StatusInternalServerError, "Failed to get price change: "+err.Error())
		}
		return
	}

	respondWithJSON(w, http.StatusOK, priceChange)
}

// getAllPriceChangesHandler handles GET /api/v1/price-changes/{interval}
func getAllPriceChangesHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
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

	// Get all price changes
	query := `SELECT * FROM get_all_price_changes($1)`

	rows, err := db.Query(query, interval)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Failed to get price changes: "+err.Error())
		return
	}
	defer rows.Close()

	var priceChanges []PriceChange
	for rows.Next() {
		var pc PriceChange
		err := rows.Scan(
			&pc.TokenID,
			&pc.Blockchain,
			&pc.Address,
			&pc.Symbol,
			&pc.Name,
			&pc.CurrentPrice,
			&pc.PreviousPrice,
			&pc.ChangePercent,
			&pc.TimeInterval,
		)
		if err != nil {
			respondWithError(w, http.StatusInternalServerError, "Failed to scan price change: "+err.Error())
			return
		}
		priceChanges = append(priceChanges, pc)
	}

	if err = rows.Err(); err != nil {
		respondWithError(w, http.StatusInternalServerError, "Error iterating price changes: "+err.Error())
		return
	}

	// Sort by change percent (descending)
	// Note: In a real application, you might want to add sorting options
	// and implement proper sorting in SQL or Go

	respondWithJSON(w, http.StatusOK, priceChanges)
}
