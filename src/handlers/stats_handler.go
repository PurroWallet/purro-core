package handler

import (
	"net/http"
	"strconv"

	"github.com/gorilla/mux"
	"github.com/purro-wallet/purro-core/src/dtos"
	service "github.com/purro-wallet/purro-core/src/services"
	"github.com/purro-wallet/purro-core/src/utils"
)

// StatsHandler handles statistics-related HTTP requests
type StatsHandler struct {
	statsService *service.StatsService
}

// NewStatsHandler creates a new StatsHandler
func NewStatsHandler(statsService *service.StatsService) *StatsHandler {
	return &StatsHandler{
		statsService: statsService,
	}
}

// RegisterRoutes registers the stats routes
func (h *StatsHandler) RegisterRoutes(router *mux.Router) {
	// Platform statistics API
	router.HandleFunc("/stats", h.GetPlatformStats).Methods("GET")
}

// GetPlatformStats handles GET /api/v1/stats
// @Summary Get platform statistics
// @Description Returns platform-wide statistics including volume, traders, and rankings
// @Tags stats
// @Accept json
// @Produce json
// @Param start_time query int false "Start time (Unix timestamp in seconds)" minimum(0)
// @Param end_time query int false "End time (Unix timestamp in seconds)" minimum(0)
// @Success 200 {object} dtos.StatsResponse "Statistics retrieved successfully"
// @Failure 400 {object} map[string]string "Invalid request parameters"
// @Failure 500 {object} map[string]string "Failed to get statistics"
// @Router /api/v1/stats [get]
func (h *StatsHandler) GetPlatformStats(w http.ResponseWriter, r *http.Request) {
	// Parse request parameters
	req := &dtos.StatsRequest{}

	// Parse start_time (Unix timestamp)
	startTimeStr := r.URL.Query().Get("start_time")
	if startTimeStr != "" {
		startTime, err := strconv.ParseInt(startTimeStr, 10, 64)
		if err == nil {
			req.StartTime = startTime
		} else {
			utils.RespondWithError(w, http.StatusBadRequest, "Invalid start_time parameter: must be a Unix timestamp in seconds")
			return
		}
	}

	// Parse end_time (Unix timestamp)
	endTimeStr := r.URL.Query().Get("end_time")
	if endTimeStr != "" {
		endTime, err := strconv.ParseInt(endTimeStr, 10, 64)
		if err == nil {
			req.EndTime = endTime
		} else {
			utils.RespondWithError(w, http.StatusBadRequest, "Invalid end_time parameter: must be a Unix timestamp in seconds")
			return
		}
	}

	// Get statistics data
	stats, err := h.statsService.GetPlatformStats(r.Context(), req)
	if err != nil {
		utils.RespondWithError(w, http.StatusInternalServerError, "Failed to get platform statistics: "+err.Error())
		return
	}

	utils.SetCacheHeaders(w)

	utils.RespondWithJSON(w, http.StatusOK, stats)
}
