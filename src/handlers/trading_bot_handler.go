package handler

import (
	"encoding/json"
	"net/http"

	"github.com/gorilla/mux"
	service "github.com/purro-wallet/purro-core/src/services"
	"github.com/purro-wallet/purro-core/src/utils"
)

// TradingBotHandler handles trading bot HTTP requests
type TradingBotHandler struct {
	tradingBotService *service.TradingBotService
	wsService         *service.WebSocketService
	botSwapService    *service.BotSwapService
}

// NewTradingBotHandler creates a new TradingBotHandler
func NewTradingBotHandler(tradingBotService *service.TradingBotService, wsService *service.WebSocketService, botSwapService *service.BotSwapService) *TradingBotHandler {
	return &TradingBotHandler{
		tradingBotService: tradingBotService,
		wsService:         wsService,
		botSwapService:    botSwapService,
	}
}

// RegisterRoutes registers the trading bot routes
func (h *TradingBotHandler) RegisterRoutes(router *mux.Router) {
	// WebSocket endpoint
	router.HandleFunc("/ws", h.HandleWebSocket).Methods("GET")

	// Wallet management API
	router.HandleFunc("/wallets", h.GetWallets).Methods("GET")
	router.HandleFunc("/wallets/generate", h.GenerateWallet).Methods("POST")
	router.HandleFunc("/wallets/{id}/private-key", h.GetWalletPrivateKey).Methods("GET")
	router.HandleFunc("/wallets/root/private-key", h.GetRootWalletPrivateKey).Methods("GET")
	router.HandleFunc("/wallets/fund", h.FundWallets).Methods("POST")

	// Bot Trading Session API
	router.HandleFunc("/execute-random-session", h.ExecuteRandomTradingSession).Methods("POST") // Automated bot trading session
}

// HandleWebSocket handles websocket connections
func (h *TradingBotHandler) HandleWebSocket(w http.ResponseWriter, r *http.Request) {
	if h.wsService != nil {
		h.wsService.HandleWebSocket(w, r)
	} else {
		http.Error(w, "WebSocket service not available", http.StatusServiceUnavailable)
	}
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

// FundWallets handles POST /wallets/fund
func (h *TradingBotHandler) FundWallets(w http.ResponseWriter, r *http.Request) {
	result, err := h.tradingBotService.FundAllTradingWallets(r.Context())
	if err != nil {
		utils.RespondWithError(w, http.StatusInternalServerError, "Failed to fund wallets: "+err.Error())
		return
	}

	utils.RespondWithJSON(w, http.StatusOK, result)
}

// ExecuteRandomTradingSession handles POST /execute-random-session - automated bot trading sessions
func (h *TradingBotHandler) ExecuteRandomTradingSession(w http.ResponseWriter, r *http.Request) {
	var requestBody map[string]interface{}

	if err := json.NewDecoder(r.Body).Decode(&requestBody); err != nil {
		utils.RespondWithError(w, http.StatusBadRequest, "Invalid request body: "+err.Error())
		return
	}

	h.handleRandomTradingSession(w, r, requestBody)
}

// handleRandomTradingSession handles automated bot trading sessions
func (h *TradingBotHandler) handleRandomTradingSession(w http.ResponseWriter, r *http.Request, requestBody map[string]interface{}) {
	// Parse random trading session request
	sessionRequest := &service.RandomTradingSessionRequest{
		SessionDurationMinutes: 60, // Default values
		MinSwapsPerBot:         3,
		MaxSwapsPerBot:         8,
		MinBalanceThreshold:    0.01, // Default, will use config if available
		EnableSocketUpdates:    true,
		MaxBotsPerSession:      20,
	}

	// Parse request parameters
	if val, ok := requestBody["sessionDurationMinutes"].(float64); ok {
		sessionRequest.SessionDurationMinutes = int(val)
	}
	if val, ok := requestBody["minSwapsPerBot"].(float64); ok {
		sessionRequest.MinSwapsPerBot = int(val)
	}
	if val, ok := requestBody["maxSwapsPerBot"].(float64); ok {
		sessionRequest.MaxSwapsPerBot = int(val)
	}
	if val, ok := requestBody["minBalanceThreshold"].(float64); ok {
		sessionRequest.MinBalanceThreshold = val
	}
	if val, ok := requestBody["enableSocketUpdates"].(bool); ok {
		sessionRequest.EnableSocketUpdates = val
	}
	if val, ok := requestBody["maxBotsPerSession"].(float64); ok {
		sessionRequest.MaxBotsPerSession = int(val)
	}

	// Validate request
	if sessionRequest.SessionDurationMinutes <= 0 {
		utils.RespondWithError(w, http.StatusBadRequest, "Session duration must be positive")
		return
	}
	if sessionRequest.MinSwapsPerBot <= 0 || sessionRequest.MaxSwapsPerBot <= 0 {
		utils.RespondWithError(w, http.StatusBadRequest, "Min and max swaps per bot must be positive")
		return
	}
	if sessionRequest.MinSwapsPerBot > sessionRequest.MaxSwapsPerBot {
		utils.RespondWithError(w, http.StatusBadRequest, "Min swaps cannot be greater than max swaps")
		return
	}

	// Check if botSwapService is available
	if h.botSwapService == nil {
		utils.RespondWithError(w, http.StatusServiceUnavailable, "Bot swap service is not available")
		return
	}

	// Execute random trading session
	result, err := h.botSwapService.ExecuteRandomTradingSession(r.Context(), sessionRequest)
	if err != nil {
		utils.RespondWithError(w, http.StatusInternalServerError, "Failed to execute trading session: "+err.Error())
		return
	}

	// Return success response with session details
	utils.RespondWithJSON(w, http.StatusOK, map[string]interface{}{
		"success":     result.Success,
		"message":     result.Message,
		"sessionType": "randomTradingSession",
		"parameters": map[string]interface{}{
			"sessionDurationMinutes": sessionRequest.SessionDurationMinutes,
			"minSwapsPerBot":         sessionRequest.MinSwapsPerBot,
			"maxSwapsPerBot":         sessionRequest.MaxSwapsPerBot,
			"minBalanceThreshold":    sessionRequest.MinBalanceThreshold,
			"enableSocketUpdates":    sessionRequest.EnableSocketUpdates,
			"maxBotsPerSession":      sessionRequest.MaxBotsPerSession,
		},
		"timestamp": requestBody, // Include original request for reference
	})
}
