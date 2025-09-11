package handler

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/gorilla/mux"
	"github.com/purro-wallet/purro-core/src/dtos"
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

	// Bot Trading Session API
	router.HandleFunc("/execute-random-session", h.ExecuteRandomTradingSession).Methods("POST") // Automated bot trading session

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
		SessionDurationMinutes: 60,  // Default values
		MinSwapsPerBot:         3,
		MaxSwapsPerBot:         8,
		MinBalanceThreshold:    0.01,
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

// handleIndividualSwap handles single swap requests (legacy - not used since UnifiedSwap exists)
func (h *TradingBotHandler) handleIndividualSwap(w http.ResponseWriter, r *http.Request, requestBody map[string]interface{}) {
	// Parse individual swap request
	swapRequest := dtos.SwapRequest{
		ExecuteSwap: true, // Default to execute
		AutoWrap:    true, // Enable auto-wrap by default
	}

	// Parse required fields
	fromToken, ok := requestBody["fromToken"].(string)
	if !ok {
		utils.RespondWithError(w, http.StatusBadRequest, "fromToken is required")
		return
	}
	swapRequest.FromToken = fromToken

	toToken, ok := requestBody["toToken"].(string)
	if !ok {
		utils.RespondWithError(w, http.StatusBadRequest, "toToken is required")
		return
	}
	swapRequest.ToToken = toToken

	amount, ok := requestBody["amount"].(float64)
	if !ok {
		utils.RespondWithError(w, http.StatusBadRequest, "amount is required and must be a number")
		return
	}
	swapRequest.Amount = amount

	// Parse optional fields
	if val, ok := requestBody["walletId"].(string); ok {
		swapRequest.WalletID = val
	}
	if val, ok := requestBody["executeSwap"].(bool); ok {
		swapRequest.ExecuteSwap = val
	}
	if val, ok := requestBody["autoWrap"].(bool); ok {
		swapRequest.AutoWrap = val
	}

	// Validate amount
	if swapRequest.Amount <= 0 {
		utils.RespondWithError(w, http.StatusBadRequest, "Amount must be positive")
		return
	}

	// Execute the swap using UnifiedSwap
	result, err := h.tradingBotService.UnifiedSwap(r.Context(), swapRequest)
	if err != nil {
		utils.RespondWithError(w, http.StatusInternalServerError, "Failed to execute swap: "+err.Error())
		return
	}

	// Return swap result
	utils.RespondWithJSON(w, http.StatusOK, map[string]interface{}{
		"success":       result.Success,
		"message":       result.Message,
		"txHash":        result.TxHash,
		"fromToken":     result.FromToken,
		"toToken":       result.ToToken,
		"fromAmount":    result.FromAmount,
		"toAmount":      result.ToAmount,
		"feeRecipient":  result.FeeRecipient,
		"feeBips":       result.FeeBips,
		"explorerUrl":   "",
		"swapType":      "individual",
	})

	// Add explorer URL if transaction hash is available
	if result.TxHash != "" {
		response := map[string]interface{}{
			"success":       result.Success,
			"message":       result.Message,
			"txHash":        result.TxHash,
			"fromToken":     result.FromToken,
			"toToken":       result.ToToken,
			"fromAmount":    result.FromAmount,
			"toAmount":      result.ToAmount,
			"feeRecipient":  result.FeeRecipient,
			"feeBips":       result.FeeBips,
			"explorerUrl":   "https://hyperevmscan.io/tx/" + result.TxHash,
			"swapType":      "individual",
		}
		
		// Send socket notification for individual swaps if WebSocket service is available
		if h.wsService != nil && result.Success {
			socketUpdate := map[string]interface{}{
				"type":        "individual_swap_executed",
				"message":     result.Message,
				"txHash":      result.TxHash,
				"explorerUrl": "https://hyperevmscan.io/tx/" + result.TxHash,
				"fromToken":   result.FromToken,
				"toToken":     result.ToToken,
				"fromAmount":  result.FromAmount,
				"toAmount":    result.ToAmount,
				"timestamp":   time.Now().Unix(),
			}
			
			h.wsService.Broadcast("individual_swap_updates", socketUpdate)
		}
		
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(response)
	}
}

// ApproveTokenLegacy handles POST /tokens/approve - token approval for swaps (legacy - duplicate removed)
func (h *TradingBotHandler) ApproveTokenLegacy(w http.ResponseWriter, r *http.Request) {
	var request struct {
		TokenAddress    string  `json:"tokenAddress" binding:"required"`
		SpenderAddress  string  `json:"spenderAddress" binding:"required"`
		Amount          *string `json:"amount,omitempty"` // Optional, defaults to unlimited
		WalletID        string  `json:"walletId,omitempty"`
	}

	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		utils.RespondWithError(w, http.StatusBadRequest, "Invalid request body: "+err.Error())
		return
	}

	// Validate required fields
	if request.TokenAddress == "" {
		utils.RespondWithError(w, http.StatusBadRequest, "tokenAddress is required")
		return
	}
	if request.SpenderAddress == "" {
		utils.RespondWithError(w, http.StatusBadRequest, "spenderAddress is required")
		return
	}

	// For now, return a placeholder response
	// In a full implementation, this would call an approval service
	utils.RespondWithJSON(w, http.StatusOK, map[string]interface{}{
		"success": true,
		"message": "Token approval functionality will be implemented",
		"tokenAddress": request.TokenAddress,
		"spenderAddress": request.SpenderAddress,
		"amount": request.Amount,
		"walletId": request.WalletID,
	})
}
