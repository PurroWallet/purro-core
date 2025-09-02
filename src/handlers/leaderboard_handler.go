package handler

import (
	"net/http"
	"strconv"
	"time"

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
// @Summary Get trading leaderboard
// @Description Returns trading leaderboard with rankings, pagination, and sync information
// @Tags leaderboard
// @Accept json
// @Produce json
// @Param timeframe query string false "Time period for leaderboard data" Enums(24h, 7d) default(24h)
// @Param page query int false "Page number for pagination" minimum(1) default(1)
// @Param limit query int false "Number of records per page" minimum(1) maximum(50) default(10)
// @Param min_volume query number false "Filter by minimum volume in USD"
// @Param min_transactions query int false "Filter by minimum number of transactions" minimum(1)
// @Param start_time query string false "Filter by start time (RFC3339 format, converted to Unix timestamp)"
// @Param end_time query string false "Filter by end time (RFC3339 format, converted to Unix timestamp)"
// @Param start_timestamp query int false "Filter by start time (Unix timestamp in seconds)"
// @Param end_timestamp query int false "Filter by end time (Unix timestamp in seconds)"
// @Success 200 {object} dtos.LeaderboardResponse "Leaderboard retrieved successfully"
// @Failure 400 {object} map[string]string "Invalid request parameters"
// @Failure 500 {object} map[string]string "Failed to get leaderboard"
// @Router /api/v1/leaderboard [get]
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
// @Summary Get trader details
// @Description Returns detailed information about a specific trader including point breakdown and recent activity
// @Tags leaderboard
// @Accept json
// @Produce json
// @Param address path string true "Trader's wallet address" format(address)
// @Param timeframe query string false "Time period for trader data" Enums(24h, 7d) default(24h)
// @Param start_time query string false "Filter by start time (RFC3339 format, converted to Unix timestamp)"
// @Param end_time query string false "Filter by end time (RFC3339 format, converted to Unix timestamp)"
// @Param start_timestamp query int false "Filter by start time (Unix timestamp in seconds)"
// @Param end_timestamp query int false "Filter by end time (Unix timestamp in seconds)"
// @Success 200 {object} dtos.TraderDetailResponse "Trader details retrieved successfully"
// @Failure 400 {object} map[string]string "Invalid address format"
// @Failure 500 {object} map[string]string "Failed to get trader details"
// @Router /api/v1/leaderboard/trader/{address} [get]
func (h *LeaderboardHandler) GetTraderDetail(w http.ResponseWriter, r *http.Request) {
	// Extract address from URL
	vars := mux.Vars(r)
	address := vars["address"]

	// Validate address format
	if !utils.IsValidAddress(address) {
		utils.RespondWithError(w, http.StatusBadRequest, "Invalid address format")
		return
	}

	// Parse query parameters
	req, err := h.parseLeaderboardRequest(r)
	if err != nil {
		utils.RespondWithError(w, http.StatusBadRequest, "Invalid request parameters: "+err.Error())
		return
	}

	// Get trader detail
	traderDetail, err := h.leaderboardService.GetTraderDetail(r.Context(), address, req)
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

	// Parse timestamp filters - handle RFC3339 format by converting to Unix timestamp
	startTimeStr := r.URL.Query().Get("start_time")
	if startTimeStr != "" {
		startTime, err := time.Parse(time.RFC3339, startTimeStr)
		if err == nil {
			req.StartTimestamp = startTime.Unix()
		}
	}

	endTimeStr := r.URL.Query().Get("end_time")
	if endTimeStr != "" {
		endTime, err := time.Parse(time.RFC3339, endTimeStr)
		if err == nil {
			req.EndTimestamp = endTime.Unix()
		}
	}

	// Parse unix epoch timestamp filters
	startTimestampStr := r.URL.Query().Get("start_timestamp")
	if startTimestampStr != "" {
		startTimestamp, err := strconv.ParseInt(startTimestampStr, 10, 64)
		if err == nil {
			req.StartTimestamp = startTimestamp
		}
	}

	endTimestampStr := r.URL.Query().Get("end_timestamp")
	if endTimestampStr != "" {
		endTimestamp, err := strconv.ParseInt(endTimestampStr, 10, 64)
		if err == nil {
			req.EndTimestamp = endTimestamp
		}
	}

	return req, nil
}
