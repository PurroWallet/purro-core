package handler

import (
	"net/http"

	"github.com/gorilla/mux"
	service "github.com/purro-wallet/purro-core/src/services"
	"github.com/purro-wallet/purro-core/src/utils"
)

// TradingBotHandler handles trading bot HTTP requests
type TradingBotHandler struct {
	tradingBotService *service.TradingBotService
	wsService         *service.WebSocketService
}

// NewTradingBotHandler creates a new TradingBotHandler
func NewTradingBotHandler(tradingBotService *service.TradingBotService, wsService *service.WebSocketService) *TradingBotHandler {
	return &TradingBotHandler{
		tradingBotService: tradingBotService,
		wsService:         wsService,
	}
}

// RegisterRoutes registers the trading bot routes
func (h *TradingBotHandler) RegisterRoutes(router *mux.Router) {
	// WebSocket endpoint
	router.HandleFunc("/ws", h.HandleWebSocket).Methods("GET")

	// Trading bot control API
	router.HandleFunc("/trading/start", h.StartTradingBot).Methods("POST")
	router.HandleFunc("/trading/stop", h.StopTradingBot).Methods("POST")
	router.HandleFunc("/trading/status", h.GetTradingStatus).Methods("GET")

	// Wallet management API  
	router.HandleFunc("/wallets", h.GetWallets).Methods("GET")
	router.HandleFunc("/wallets/generate", h.GenerateWallet).Methods("POST")

	// Trading overview API
	router.HandleFunc("/trading/overview", h.GetTradingOverview).Methods("GET")
}

// HandleWebSocket handles websocket connections
// @Summary WebSocket endpoint for real-time updates
// @Description Establishes websocket connection for real-time trading updates
// @Tags websocket
// @Success 101 "Switching Protocols - WebSocket connection established"
// @Router /api/v1/ws [get]
func (h *TradingBotHandler) HandleWebSocket(w http.ResponseWriter, r *http.Request) {
	if h.wsService != nil {
		h.wsService.HandleWebSocket(w, r)
	} else {
		http.Error(w, "WebSocket service not available", http.StatusServiceUnavailable)
	}
}

// StartTradingBot handles POST /trading/start
// @Summary Start the trading bot
// @Description Starts the automated trading bot system
// @Tags trading
// @Accept json
// @Produce json
// @Success 200 {object} map[string]interface{} "Trading bot started successfully"
// @Failure 400 {object} map[string]string "Bot already running or invalid request"
// @Failure 500 {object} map[string]string "Failed to start trading bot"
// @Router /api/v1/trading/start [post]
func (h *TradingBotHandler) StartTradingBot(w http.ResponseWriter, r *http.Request) {
	err := h.tradingBotService.StartTradingBot(r.Context())
	if err != nil {
		if err.Error() == "trading bot is already running" {
			utils.RespondWithError(w, http.StatusBadRequest, err.Error())
			return
		}
		utils.RespondWithError(w, http.StatusInternalServerError, "Failed to start trading bot: "+err.Error())
		return
	}

	utils.RespondWithJSON(w, http.StatusOK, map[string]interface{}{
		"message": "Trading bot started successfully",
		"status":  "running",
	})
}

// StopTradingBot handles POST /trading/stop
// @Summary Stop the trading bot
// @Description Stops the automated trading bot system
// @Tags trading
// @Accept json
// @Produce json
// @Success 200 {object} map[string]interface{} "Trading bot stopped successfully"
// @Failure 400 {object} map[string]string "Bot not running or invalid request"
// @Failure 500 {object} map[string]string "Failed to stop trading bot"
// @Router /api/v1/trading/stop [post]
func (h *TradingBotHandler) StopTradingBot(w http.ResponseWriter, r *http.Request) {
	err := h.tradingBotService.StopTradingBot()
	if err != nil {
		if err.Error() == "trading bot is not running" {
			utils.RespondWithError(w, http.StatusBadRequest, err.Error())
			return
		}
		utils.RespondWithError(w, http.StatusInternalServerError, "Failed to stop trading bot: "+err.Error())
		return
	}

	utils.RespondWithJSON(w, http.StatusOK, map[string]interface{}{
		"message": "Trading bot stopped successfully",
		"status":  "stopped",
	})
}

// GetTradingStatus handles GET /trading/status
// @Summary Get trading bot status
// @Description Returns current trading bot status and statistics
// @Tags trading
// @Accept json
// @Produce json
// @Success 200 {object} map[string]interface{} "Trading bot status retrieved successfully"
// @Failure 500 {object} map[string]string "Failed to get trading bot status"
// @Router /api/v1/trading/status [get]
func (h *TradingBotHandler) GetTradingStatus(w http.ResponseWriter, r *http.Request) {
	status, err := h.tradingBotService.GetTradingStatus(r.Context())
	if err != nil {
		utils.RespondWithError(w, http.StatusInternalServerError, "Failed to get trading status: "+err.Error())
		return
	}

	// Add websocket connection info
	if h.wsService != nil {
		status["connected_clients"] = h.wsService.GetConnectedClients()
	}

	utils.RespondWithJSON(w, http.StatusOK, status)
}

// GetWallets handles GET /wallets
// @Summary Get trading wallets
// @Description Returns list of trading wallets with statistics
// @Tags wallets
// @Accept json
// @Produce json
// @Param limit query int false "Limit number of wallets returned"
// @Success 200 {object} map[string]interface{} "Wallets retrieved successfully"
// @Failure 500 {object} map[string]string "Failed to get wallets"
// @Router /api/v1/wallets [get]
func (h *TradingBotHandler) GetWallets(w http.ResponseWriter, r *http.Request) {
	// Get limit parameter (default 50, max 200)
	limit := 50
	if limitStr := r.URL.Query().Get("limit"); limitStr != "" {
		if l, err := utils.ParsePositiveInt(limitStr); err == nil && l <= 200 {
			limit = l
		}
	}

	wallets, err := h.tradingBotService.GetWalletList(r.Context(), limit)
	if err != nil {
		utils.RespondWithError(w, http.StatusInternalServerError, "Failed to get wallets: "+err.Error())
		return
	}

	utils.RespondWithJSON(w, http.StatusOK, map[string]interface{}{
		"wallets": wallets,
		"count":   len(wallets),
	})
}

// GenerateWallet handles POST /wallets/generate
// @Summary Generate a new trading wallet
// @Description Creates a new trading wallet for the bot system
// @Tags wallets
// @Accept json
// @Produce json
// @Success 200 {object} map[string]interface{} "Wallet generated successfully"
// @Failure 500 {object} map[string]string "Failed to generate wallet"
// @Router /api/v1/wallets/generate [post]
func (h *TradingBotHandler) GenerateWallet(w http.ResponseWriter, r *http.Request) {
	err := h.tradingBotService.GenerateWallet(r.Context())
	if err != nil {
		utils.RespondWithError(w, http.StatusInternalServerError, "Failed to generate wallet: "+err.Error())
		return
	}

	utils.RespondWithJSON(w, http.StatusOK, map[string]interface{}{
		"message": "Wallet generated successfully",
		"status":  "success",
	})
}

// GetTradingOverview handles GET /trading/overview
// @Summary Get trading overview
// @Description Returns comprehensive trading statistics and overview
// @Tags trading
// @Accept json
// @Produce json
// @Success 200 {object} map[string]interface{} "Trading overview retrieved successfully"
// @Failure 500 {object} map[string]string "Failed to get trading overview"
// @Router /api/v1/trading/overview [get]
func (h *TradingBotHandler) GetTradingOverview(w http.ResponseWriter, r *http.Request) {
	// Get trading status (this includes most statistics we need)
	overview, err := h.tradingBotService.GetTradingStatus(r.Context())
	if err != nil {
		utils.RespondWithError(w, http.StatusInternalServerError, "Failed to get trading overview: "+err.Error())
		return
	}

	// Add additional websocket info
	if h.wsService != nil {
		overview["websocket_clients"] = h.wsService.GetConnectedClients()
	}

	utils.RespondWithJSON(w, http.StatusOK, overview)
}