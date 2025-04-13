package handler

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/gorilla/mux"
	"github.com/purro-wallet/purro-core/domain/entity"
	"github.com/purro-wallet/purro-core/service"
	"github.com/purro-wallet/purro-core/utils"
)

// TokenHandler handles HTTP requests for token operations
type TokenHandler struct {
	tokenService service.TokenService
}

// NewTokenHandler creates a new TokenHandler
func NewTokenHandler(tokenService service.TokenService) *TokenHandler {
	return &TokenHandler{
		tokenService: tokenService,
	}
}

// RegisterRoutes registers the token routes
func (h *TokenHandler) RegisterRoutes(router *mux.Router) {
	router.HandleFunc("/tokens", h.GetAllTokens).Methods("GET")
	router.HandleFunc("/tokens", h.CreateToken).Methods("POST")
	router.HandleFunc("/tokens/{id:[0-9]+}", h.GetToken).Methods("GET")
	router.HandleFunc("/tokens/{id:[0-9]+}", h.UpdateToken).Methods("PUT")
	
	router.HandleFunc("/tokens/{id:[0-9]+}/prices", h.AddTokenPrice).Methods("POST")
	router.HandleFunc("/tokens/{id:[0-9]+}/prices/latest", h.GetLatestTokenPrice).Methods("GET")
	router.HandleFunc("/tokens/{id:[0-9]+}/price-changes/{interval}", h.GetPriceChange).Methods("GET")
	
	router.HandleFunc("/price-changes/{interval}", h.GetAllPriceChanges).Methods("GET")
	router.HandleFunc("/prices/import", h.ImportTokenPrices).Methods("POST")
	router.HandleFunc("/prices/import-from-api", h.ImportPricesFromExternalAPI).Methods("POST")
	router.HandleFunc("/prices/cleanup", h.CleanupOldPrices).Methods("POST")
	
	router.HandleFunc("/time-intervals", h.GetAllTimeIntervals).Methods("GET")
}

// GetAllTokens handles GET /tokens
func (h *TokenHandler) GetAllTokens(w http.ResponseWriter, r *http.Request) {
	// Parse query parameters
	activeOnly := true
	if r.URL.Query().Get("active") == "false" {
		activeOnly = false
	}
	
	// Get tokens
	tokens, err := h.tokenService.GetAllTokens(r.Context(), activeOnly)
	if err != nil {
		utils.RespondWithError(w, http.StatusInternalServerError, "Failed to get tokens: "+err.Error())
		return
	}
	
	utils.RespondWithJSON(w, http.StatusOK, tokens)
}

// CreateToken handles POST /tokens
func (h *TokenHandler) CreateToken(w http.ResponseWriter, r *http.Request) {
	var token entity.Token
	if err := json.NewDecoder(r.Body).Decode(&token); err != nil {
		utils.RespondWithError(w, http.StatusBadRequest, "Invalid request payload: "+err.Error())
		return
	}
	
	if err := h.tokenService.CreateToken(r.Context(), &token); err != nil {
		utils.RespondWithError(w, http.StatusInternalServerError, "Failed to create token: "+err.Error())
		return
	}
	
	utils.RespondWithJSON(w, http.StatusCreated, token)
}

// GetToken handles GET /tokens/{id}
func (h *TokenHandler) GetToken(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id, err := strconv.ParseInt(vars["id"], 10, 64)
	if err != nil {
		utils.RespondWithError(w, http.StatusBadRequest, "Invalid token ID")
		return
	}
	
	token, err := h.tokenService.GetTokenByID(r.Context(), id)
	if err != nil {
		utils.RespondWithError(w, http.StatusNotFound, "Token not found: "+err.Error())
		return
	}
	
	utils.RespondWithJSON(w, http.StatusOK, token)
}

// UpdateToken handles PUT /tokens/{id}
func (h *TokenHandler) UpdateToken(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id, err := strconv.ParseInt(vars["id"], 10, 64)
	if err != nil {
		utils.RespondWithError(w, http.StatusBadRequest, "Invalid token ID")
		return
	}
	
	var token entity.Token
	if err := json.NewDecoder(r.Body).Decode(&token); err != nil {
		utils.RespondWithError(w, http.StatusBadRequest, "Invalid request payload: "+err.Error())
		return
	}
	
	token.ID = id
	
	if err := h.tokenService.UpdateToken(r.Context(), &token); err != nil {
		utils.RespondWithError(w, http.StatusInternalServerError, "Failed to update token: "+err.Error())
		return
	}
	
	utils.RespondWithJSON(w, http.StatusOK, token)
}

// AddTokenPrice handles POST /tokens/{id}/prices
func (h *TokenHandler) AddTokenPrice(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id, err := strconv.ParseInt(vars["id"], 10, 64)
	if err != nil {
		utils.RespondWithError(w, http.StatusBadRequest, "Invalid token ID")
		return
	}
	
	var price entity.TokenPrice
	if err := json.NewDecoder(r.Body).Decode(&price); err != nil {
		utils.RespondWithError(w, http.StatusBadRequest, "Invalid request payload: "+err.Error())
		return
	}
	
	price.TokenID = id
	
	if err := h.tokenService.AddTokenPrice(r.Context(), &price); err != nil {
		utils.RespondWithError(w, http.StatusInternalServerError, "Failed to add token price: "+err.Error())
		return
	}
	
	utils.RespondWithJSON(w, http.StatusCreated, price)
}

// GetLatestTokenPrice handles GET /tokens/{id}/prices/latest
func (h *TokenHandler) GetLatestTokenPrice(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id, err := strconv.ParseInt(vars["id"], 10, 64)
	if err != nil {
		utils.RespondWithError(w, http.StatusBadRequest, "Invalid token ID")
		return
	}
	
	price, err := h.tokenService.GetLatestTokenPrice(r.Context(), id)
	if err != nil {
		utils.RespondWithError(w, http.StatusNotFound, "Token price not found: "+err.Error())
		return
	}
	
	utils.RespondWithJSON(w, http.StatusOK, price)
}

// GetPriceChange handles GET /tokens/{id}/price-changes/{interval}
func (h *TokenHandler) GetPriceChange(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id, err := strconv.ParseInt(vars["id"], 10, 64)
	if err != nil {
		utils.RespondWithError(w, http.StatusBadRequest, "Invalid token ID")
		return
	}
	
	interval := vars["interval"]
	
	priceChange, err := h.tokenService.GetPriceChange(r.Context(), id, interval)
	if err != nil {
		utils.RespondWithError(w, http.StatusNotFound, "Price change not found: "+err.Error())
		return
	}
	
	utils.RespondWithJSON(w, http.StatusOK, priceChange)
}

// GetAllPriceChanges handles GET /price-changes/{interval}
func (h *TokenHandler) GetAllPriceChanges(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	interval := vars["interval"]
	
	priceChanges, err := h.tokenService.GetAllPriceChanges(r.Context(), interval)
	if err != nil {
		utils.RespondWithError(w, http.StatusInternalServerError, "Failed to get price changes: "+err.Error())
		return
	}
	
	utils.RespondWithJSON(w, http.StatusOK, priceChanges)
}

// ImportTokenPrices handles POST /prices/import
func (h *TokenHandler) ImportTokenPrices(w http.ResponseWriter, r *http.Request) {
	var prices []*entity.TokenPriceImport
	if err := json.NewDecoder(r.Body).Decode(&prices); err != nil {
		utils.RespondWithError(w, http.StatusBadRequest, "Invalid request payload: "+err.Error())
		return
	}
	
	if err := h.tokenService.ImportTokenPrices(r.Context(), prices); err != nil {
		utils.RespondWithError(w, http.StatusInternalServerError, "Failed to import token prices: "+err.Error())
		return
	}
	
	utils.RespondWithJSON(w, http.StatusOK, map[string]string{"message": "Token prices imported successfully"})
}

// ImportPricesFromExternalAPI handles POST /prices/import-from-api
func (h *TokenHandler) ImportPricesFromExternalAPI(w http.ResponseWriter, r *http.Request) {
	if err := h.tokenService.ImportPricesFromExternalAPI(r.Context()); err != nil {
		utils.RespondWithError(w, http.StatusInternalServerError, "Failed to import prices from external API: "+err.Error())
		return
	}
	
	utils.RespondWithJSON(w, http.StatusOK, map[string]string{"message": "Token prices imported successfully from external API"})
}

// CleanupOldPrices handles POST /prices/cleanup
func (h *TokenHandler) CleanupOldPrices(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Days int `json:"days"`
	}
	
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		// Use default value if request body is empty or invalid
		request.Days = 0
	}
	
	count, err := h.tokenService.CleanupOldPrices(r.Context(), request.Days)
	if err != nil {
		utils.RespondWithError(w, http.StatusInternalServerError, "Failed to cleanup old prices: "+err.Error())
		return
	}
	
	utils.RespondWithJSON(w, http.StatusOK, map[string]int64{"deleted_count": count})
}

// GetAllTimeIntervals handles GET /time-intervals
func (h *TokenHandler) GetAllTimeIntervals(w http.ResponseWriter, r *http.Request) {
	intervals, err := h.tokenService.GetAllTimeIntervals(r.Context())
	if err != nil {
		utils.RespondWithError(w, http.StatusInternalServerError, "Failed to get time intervals: "+err.Error())
		return
	}
	
	utils.RespondWithJSON(w, http.StatusOK, intervals)
}
