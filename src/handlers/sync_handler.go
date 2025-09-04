package handler

import (
	"net/http"

	"github.com/gorilla/mux"
	service "github.com/purro-wallet/purro-core/src/services"
	"github.com/purro-wallet/purro-core/src/utils"
)

// SyncHandler handles blockchain sync-related HTTP requests
type SyncHandler struct {
	syncService *service.NewAggregatorSyncService
}

// NewSyncHandler creates a new SyncHandler
func NewSyncHandler(syncService *service.NewAggregatorSyncService) *SyncHandler {
	return &SyncHandler{
		syncService: syncService,
	}
}

// RegisterRoutes registers the sync routes
func (h *SyncHandler) RegisterRoutes(router *mux.Router) {
	// Sync API (for cronjob)
	router.HandleFunc("/sync", h.SyncBlockchainData).Methods("POST")

	// Sync status API (for monitoring)
	router.HandleFunc("/sync/status", h.GetSyncStatus).Methods("GET")
}

// SyncBlockchainData handles POST /sync
// @Summary Sync blockchain data
// @Description Triggers blockchain data synchronization (used by cronjob)
// @Tags sync
// @Accept json
// @Produce json
// @Success 200 {object} map[string]interface{} "Sync completed successfully"
// @Failure 500 {object} map[string]string "Sync failed"
// @Router /api/v1/sync [post]
func (h *SyncHandler) SyncBlockchainData(w http.ResponseWriter, r *http.Request) {
	// Execute aggregator sync
	err := h.syncService.SyncAggregatorData(r.Context())
	if err != nil {
		utils.RespondWithError(w, http.StatusInternalServerError, "Aggregator sync failed: "+err.Error())
		return
	}

	utils.RespondWithJSON(w, http.StatusOK, map[string]interface{}{
		"message": "Aggregator sync completed successfully",
		"status":  "success",
	})
}

// GetSyncStatus handles GET /sync/status
// @Summary Get sync status
// @Description Returns current blockchain synchronization status for monitoring
// @Tags sync
// @Accept json
// @Produce json
// @Success 200 {object} map[string]interface{} "Sync status retrieved successfully"
// @Failure 500 {object} map[string]string "Failed to get sync status"
// @Router /api/v1/sync/status [get]
func (h *SyncHandler) GetSyncStatus(w http.ResponseWriter, r *http.Request) {
	status, err := h.syncService.GetSyncStatus(r.Context())
	if err != nil {
		utils.RespondWithError(w, http.StatusInternalServerError, "Failed to get sync status: "+err.Error())
		return
	}

	utils.RespondWithJSON(w, http.StatusOK, status)
}
