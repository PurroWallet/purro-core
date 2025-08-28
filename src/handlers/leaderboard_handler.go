package handler

import (
	"net/http"
	"strconv"

	"github.com/gorilla/mux"
	"github.com/purro-wallet/purro-core/src/dtos"
	service "github.com/purro-wallet/purro-core/src/services"
	"github.com/purro-wallet/purro-core/src/utils"
)

// LeaderboardHandler handles leaderboard-related HTTP requests
type LeaderboardHandler struct {
	leaderboardService *service.DatabaseLeaderboardService
}

// NewLeaderboardHandler creates a new LeaderboardHandler
func NewLeaderboardHandler(leaderboardService *service.DatabaseLeaderboardService) *LeaderboardHandler {
	return &LeaderboardHandler{
		leaderboardService: leaderboardService,
	}
}

// RegisterRoutes registers the leaderboard routes
func (h *LeaderboardHandler) RegisterRoutes(router *mux.Router) {
	// Main leaderboard API (now from database)
	router.HandleFunc("/leaderboard", h.GetLeaderboard).Methods("GET")

	// Trader detail API (now from database) - includes swap volume info
	router.HandleFunc("/leaderboard/trader/{address}", h.GetTraderDetail).Methods("GET")
} // GetLeaderboard handles GET /leaderboard
// Returns: Trading Aggregator Leaderboard with rankings
func (h *LeaderboardHandler) GetLeaderboard(w http.ResponseWriter, r *http.Request) {
	// Parse query parameters
	req, err := h.parseLeaderboardRequest(r)
	if err != nil {
		utils.RespondWithError(w, http.StatusBadRequest, "Invalid request parameters: "+err.Error())
		return
	}

	// Get leaderboard data
	leaderboard, err := h.leaderboardService.GetLeaderboard(r.Context(), req)
	if err != nil {
		utils.RespondWithError(w, http.StatusInternalServerError, "Failed to get leaderboard: "+err.Error())
		return
	}

	utils.RespondWithJSON(w, http.StatusOK, leaderboard)
}

// GetTraderDetail handles GET /leaderboard/trader/{address}
// Returns: Detailed trader information with point breakdown
func (h *LeaderboardHandler) GetTraderDetail(w http.ResponseWriter, r *http.Request) {
	// Extract address from URL
	vars := mux.Vars(r)
	address := vars["address"]

	// Validate address format
	if !utils.IsValidAddress(address) {
		utils.RespondWithError(w, http.StatusBadRequest, "Invalid address format")
		return
	}

	// Parse timeframe parameter
	timeframe := r.URL.Query().Get("timeframe")
	if timeframe == "" {
		timeframe = "24h"
	} else if timeframe != "24h" && timeframe != "7d" {
		timeframe = "24h"
	}

	// Get trader detail
	traderDetail, err := h.leaderboardService.GetTraderDetail(r.Context(), address, timeframe)
	if err != nil {
		utils.RespondWithError(w, http.StatusInternalServerError, "Failed to get trader detail: "+err.Error())
		return
	}

	utils.RespondWithJSON(w, http.StatusOK, traderDetail)
}

// parseLeaderboardRequest parses query parameters into LeaderboardRequest
func (h *LeaderboardHandler) parseLeaderboardRequest(r *http.Request) (*dtos.LeaderboardRequest, error) {
	req := &dtos.LeaderboardRequest{}

	// Parse timeframe (default: 24h)
	timeframe := r.URL.Query().Get("timeframe")
	if timeframe == "" {
		req.Timeframe = "24h"
	} else if timeframe == "24h" || timeframe == "7d" {
		req.Timeframe = timeframe
	} else {
		req.Timeframe = "24h" // fallback to default
	}

	// Parse page (default: 1)
	pageStr := r.URL.Query().Get("page")
	if pageStr == "" {
		req.Page = 1
	} else {
		page, err := strconv.Atoi(pageStr)
		if err != nil || page < 1 {
			req.Page = 1
		} else {
			req.Page = page
		}
	}

	// Parse limit (default: 10, max: 50)
	limitStr := r.URL.Query().Get("limit")
	if limitStr == "" {
		req.Limit = 10
	} else {
		limit, err := strconv.Atoi(limitStr)
		if err != nil || limit < 1 {
			req.Limit = 10
		} else if limit > 50 {
			req.Limit = 50
		} else {
			req.Limit = limit
		}
	}

	// Parse optional filters
	minVolumeStr := r.URL.Query().Get("min_volume")
	if minVolumeStr != "" {
		if minVolume, err := strconv.ParseFloat(minVolumeStr, 64); err == nil {
			req.MinVolume = minVolume
		}
	}

	minTxStr := r.URL.Query().Get("min_transactions")
	if minTxStr != "" {
		if minTx, err := strconv.Atoi(minTxStr); err == nil {
			req.MinTransactions = minTx
		}
	}

	return req, nil
}
