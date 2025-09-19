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

	// Swap transactions API with filtering and pagination
	router.HandleFunc("/transactions", h.GetSwapTransactions).Methods("GET")
}

// GetLeaderboard handles GET /leaderboard
// @Summary Get trading leaderboard
// @Description Returns trading leaderboard with rankings, pagination, and sync information
// @Tags leaderboard
// @Accept json
// @Produce json
// @Param page query int false "Page number" default(1) minimum(1)
// @Param limit query int false "Records per page" default(10) minimum(1) maximum(50)
// @Param start_time query int false "Start time filter (Unix timestamp)"
// @Param end_time query int false "End time filter (Unix timestamp)"
// @Param min_volume query number false "Minimum volume filter"
// @Param min_transactions query int false "Minimum transactions filter"
// @Success 200 {object} dtos.LeaderboardResponse "Successful response"
// @Failure 400 {object} map[string]string "Bad request"
// @Failure 500 {object} map[string]string "Internal server error"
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

	utils.SetCacheHeaders(w)

	utils.RespondWithJSON(w, http.StatusOK, leaderboard)
}

// GetTraderDetail handles GET /leaderboard/trader/{address}
// @Summary Get trader detail
// @Description Returns detailed information for a specific trader including ranking and recent activity
// @Tags leaderboard
// @Accept json
// @Produce json
// @Param address path string true "Trader wallet address"
// @Param page query int false "Page number" default(1) minimum(1)
// @Param limit query int false "Records per page" default(10) minimum(1) maximum(50)
// @Param start_time query int false "Start time filter (Unix timestamp)"
// @Param end_time query int false "End time filter (Unix timestamp)"
// @Param min_volume query number false "Minimum volume filter"
// @Param min_transactions query int false "Minimum transactions filter"
// @Success 200 {object} dtos.TraderDetailResponse "Successful response"
// @Failure 400 {object} map[string]string "Bad request"
// @Failure 500 {object} map[string]string "Internal server error"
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

	utils.SetCacheHeaders(w)

	utils.RespondWithJSON(w, http.StatusOK, traderDetail)
}

// parseLeaderboardRequest parses query parameters into LeaderboardRequest
func (h *LeaderboardHandler) parseLeaderboardRequest(r *http.Request) (*dtos.LeaderboardRequest, error) {
	req := &dtos.LeaderboardRequest{}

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

	// Parse timestamp filters (Unix timestamp in seconds)
	startTimeStr := r.URL.Query().Get("start_time")
	if startTimeStr != "" {
		startTime, err := strconv.ParseInt(startTimeStr, 10, 64)
		if err == nil {
			req.StartTime = startTime
		}
	}

	endTimeStr := r.URL.Query().Get("end_time")
	if endTimeStr != "" {
		endTime, err := strconv.ParseInt(endTimeStr, 10, 64)
		if err == nil {
			req.EndTime = endTime
		}
	}

	return req, nil
}

// GetSwapTransactions handles GET /transactions
// @Summary Get swap transactions
// @Description Returns paginated list of swap transactions with filtering and sorting options
// @Tags transactions
// @Accept json
// @Produce json
// @Param page query int false "Page number" default(1) minimum(1)
// @Param limit query int false "Records per page" default(10) minimum(1) maximum(100)
// @Param start_time query int false "Start time filter (Unix timestamp)"
// @Param end_time query int false "End time filter (Unix timestamp)"
// @Param sort_by query string false "Sort field" default(timestamp) Enums(timestamp, volume_usd, block_number)
// @Param sort_order query string false "Sort order" default(desc) Enums(asc, desc)
// @Success 200 {object} dtos.SwapTransactionsResponse "Successful response"
// @Failure 400 {object} map[string]string "Bad request"
// @Failure 500 {object} map[string]string "Internal server error"
// @Router /api/v1/transactions [get]
func (h *LeaderboardHandler) GetSwapTransactions(w http.ResponseWriter, r *http.Request) {
	// Parse query parameters
	req, err := h.parseSwapTransactionsRequest(r)
	if err != nil {
		utils.RespondWithError(w, http.StatusBadRequest, "Invalid request parameters: "+err.Error())
		return
	}

	// Get swap transactions data
	swapTransactions, err := h.leaderboardService.GetSwapTransactions(r.Context(), req)
	if err != nil {
		utils.RespondWithError(w, http.StatusInternalServerError, "Failed to get swap transactions: "+err.Error())
		return
	}

	utils.SetCacheHeaders(w)

	utils.RespondWithJSON(w, http.StatusOK, swapTransactions)
}

// parseSwapTransactionsRequest parses query parameters into SwapTransactionsRequest
func (h *LeaderboardHandler) parseSwapTransactionsRequest(r *http.Request) (*dtos.SwapTransactionsRequest, error) {
	req := &dtos.SwapTransactionsRequest{}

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

	// Parse limit (default: 10, max: 100)
	limitStr := r.URL.Query().Get("limit")
	if limitStr == "" {
		req.Limit = 10
	} else {
		limit, err := strconv.Atoi(limitStr)
		if err != nil || limit < 1 {
			req.Limit = 10
		} else if limit > 100 {
			req.Limit = 100
		} else {
			req.Limit = limit
		}
	}

	// Parse timestamp filters (Unix timestamp in seconds)
	startTimeStr := r.URL.Query().Get("start_time")
	if startTimeStr != "" {
		startTime, err := strconv.ParseInt(startTimeStr, 10, 64)
		if err == nil {
			req.StartTime = startTime
		}
	}

	endTimeStr := r.URL.Query().Get("end_time")
	if endTimeStr != "" {
		endTime, err := strconv.ParseInt(endTimeStr, 10, 64)
		if err == nil {
			req.EndTime = endTime
		}
	}

	// Parse sorting parameters
	req.SortBy = r.URL.Query().Get("sort_by")
	if req.SortBy == "" {
		req.SortBy = "timestamp"
	}

	req.SortOrder = r.URL.Query().Get("sort_order")
	if req.SortOrder == "" {
		req.SortOrder = "desc"
	}

	return req, nil
}
