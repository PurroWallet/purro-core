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
	router.HandleFunc("/wallets/{id}/privatekey", h.GetWalletPrivateKey).Methods("GET")
	router.HandleFunc("/wallets/root/privatekey", h.GetRootWalletPrivateKey).Methods("GET")
	router.HandleFunc("/wallets/root", h.GetRootWalletInfo).Methods("GET")
	router.HandleFunc("/wallets/fund", h.FundWallets).Methods("POST")
	router.HandleFunc("/wallets/sync-balances", h.SyncWalletBalances).Methods("POST")

	// Network management API
	router.HandleFunc("/network/migration-plan", h.GetNetworkMigrationPlan).Methods("GET")

	// Trading overview API
	router.HandleFunc("/trading/overview", h.GetTradingOverview).Methods("GET")

	// Unified Swap API - single endpoint that handles all swap functionality
	router.HandleFunc("/swap", h.UnifiedSwap).Methods("POST") // Unified endpoint handling all swap operations

	// Token API
	router.HandleFunc("/tokens/approve", h.ApproveToken).Methods("POST") // Token approval for swap
}

// HandleWebSocket handles websocket connections
func (h *TradingBotHandler) HandleWebSocket(w http.ResponseWriter, r *http.Request) {
	if h.wsService != nil {
		h.wsService.HandleWebSocket(w, r)
	} else {
		http.Error(w, "WebSocket service not available", http.StatusServiceUnavailable)
	}
}

// StartTradingBot handles POST /trading/start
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
func (h *TradingBotHandler) GetTradingStatus(w http.ResponseWriter, r *http.Request) {
	status, err := h.tradingBotService.GetTradingStatus(r.Context())
	if err != nil {
		utils.RespondWithError(w, http.StatusInternalServerError, "Failed to get trading status: "+err.Error())
		return
	}

	// Add websocket connection info
	if h.wsService != nil {
		status["connected_clients"] = h.wsService.GetConnectedClientCount()
	}

	utils.RespondWithJSON(w, http.StatusOK, status)
}

// GetWallets handles GET /wallets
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

// GetWalletPrivateKey handles GET /wallets/{id}/privatekey
func (h *TradingBotHandler) GetWalletPrivateKey(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	walletID := vars["id"]

	if walletID == "" {
		utils.RespondWithError(w, http.StatusBadRequest, "Wallet ID is required")
		return
	}

	privateKey, err := h.tradingBotService.GetWalletPrivateKey(r.Context(), walletID)
	if err != nil {
		utils.RespondWithError(w, http.StatusInternalServerError, "Failed to get wallet private key: "+err.Error())
		return
	}

	// Get the wallet address
	walletAddress, err := h.tradingBotService.GetWalletAddress(r.Context(), walletID)
	if err != nil {
		utils.RespondWithError(w, http.StatusInternalServerError, "Failed to get wallet address: "+err.Error())
		return
	}

	utils.RespondWithJSON(w, http.StatusOK, map[string]interface{}{
		"wallet_id":   walletID,
		"address":     walletAddress,
		"private_key": privateKey,
		"warning":     "CAUTION: Private key exposure is a security risk. This is for testing only.",
	})
}

// GetRootWalletPrivateKey handles GET /wallets/root/privatekey
func (h *TradingBotHandler) GetRootWalletPrivateKey(w http.ResponseWriter, r *http.Request) {
	privateKey, err := h.tradingBotService.GetRootWalletPrivateKey(r.Context())
	if err != nil {
		utils.RespondWithError(w, http.StatusInternalServerError, "Failed to get root wallet private key: "+err.Error())
		return
	}

	utils.RespondWithJSON(w, http.StatusOK, map[string]interface{}{
		"address":     h.tradingBotService.GetRootWalletAddress(),
		"private_key": privateKey,
		"warning":     "CAUTION: Root wallet private key exposure is a serious security risk. This is for testing only.",
	})
}

// GetRootWalletInfo handles GET /wallets/root
func (h *TradingBotHandler) GetRootWalletInfo(w http.ResponseWriter, r *http.Request) {
	address := h.tradingBotService.GetRootWalletAddress()
	if address == "" {
		utils.RespondWithError(w, http.StatusInternalServerError, "Root wallet is not initialized")
		return
	}

	balance, err := h.tradingBotService.GetRootWalletBalance(r.Context())
	if err != nil {
		utils.RespondWithError(w, http.StatusInternalServerError, "Failed to get root wallet balance: "+err.Error())
		return
	}

	utils.RespondWithJSON(w, http.StatusOK, map[string]interface{}{
		"address": address,
		"balance": balance,
	})
}

// FundWallets handles POST /wallets/fund
func (h *TradingBotHandler) FundWallets(w http.ResponseWriter, r *http.Request) {
	result, err := h.tradingBotService.FundAllTradingWallets(r.Context())
	if err != nil {
		utils.RespondWithError(w, http.StatusInternalServerError, "Failed to fund wallets: "+err.Error())
		return
	}

	utils.RespondWithJSON(w, http.StatusOK, result)
}

// GetTradingOverview handles GET /trading/overview
func (h *TradingBotHandler) GetTradingOverview(w http.ResponseWriter, r *http.Request) {
	// Get trading status (this includes most statistics we need)
	overview, err := h.tradingBotService.GetTradingStatus(r.Context())
	if err != nil {
		utils.RespondWithError(w, http.StatusInternalServerError, "Failed to get trading overview: "+err.Error())
		return
	}

	// Add additional websocket info
	if h.wsService != nil {
		overview["websocket_clients"] = h.wsService.GetConnectedClientCount()
	}

	utils.RespondWithJSON(w, http.StatusOK, overview)
}
