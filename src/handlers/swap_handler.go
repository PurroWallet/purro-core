package handler

import (
	"encoding/json"
	"math/big"
	"net/http"

	"github.com/purro-wallet/purro-core/src/dtos"
	"github.com/purro-wallet/purro-core/src/models"
	"github.com/purro-wallet/purro-core/src/utils"
)

// UnifiedSwap handles POST /swap for unified swap functionality with auto wrap
func (h *TradingBotHandler) UnifiedSwap(w http.ResponseWriter, r *http.Request) {
	// Parse request body
	var request dtos.SwapRequest
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(&request); err != nil {
		utils.RespondWithError(w, http.StatusBadRequest, "Invalid request payload: "+err.Error())
		return
	}
	defer r.Body.Close()

	// Validate request
	if request.FromToken == "" || request.ToToken == "" {
		utils.RespondWithError(w, http.StatusBadRequest, "FromToken and ToToken are required")
		return
	}

	if request.Amount <= 0 {
		utils.RespondWithError(w, http.StatusBadRequest, "Amount must be greater than zero")
		return
	}

	// Default autoWrap to true if not specified when using native HYPE
	if request.FromToken == "0x0000000000000000000000000000000000000000" && !request.AutoWrap {
		// Set autoWrap to true by default for native HYPE
		request.AutoWrap = true
	}

	// Handle specific transaction data if provided (for direct swap execution)
	if r.Header.Get("X-Transaction-Data") == "true" {
		// Check if transaction data is included in the request
		if request.TransactionData == nil {
			utils.RespondWithError(w, http.StatusBadRequest, "Transaction data expected but not provided")
			return
		}
	}

	// Execute unified swap with all functionalities
	response, err := h.tradingBotService.UnifiedSwap(r.Context(), request)
	if err != nil {
		utils.RespondWithError(w, http.StatusInternalServerError, "Failed to process swap: "+err.Error())
		return
	}

	// Return response
	utils.RespondWithJSON(w, http.StatusOK, response)
}

// ApproveToken handles POST /tokens/approve for approving tokens for router contracts
func (h *TradingBotHandler) ApproveToken(w http.ResponseWriter, r *http.Request) {
	// Parse request body
	var request struct {
		TokenAddress   string `json:"tokenAddress"`   // Token to approve
		SpenderAddress string `json:"spenderAddress"` // Router/spender address
		Amount         string `json:"amount"`         // Amount to approve (in wei string)
		WalletID       string `json:"walletId"`       // Wallet to use for approval
	}

	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(&request); err != nil {
		utils.RespondWithError(w, http.StatusBadRequest, "Invalid request payload: "+err.Error())
		return
	}
	defer r.Body.Close()

	// Validate request
	if request.TokenAddress == "" {
		utils.RespondWithError(w, http.StatusBadRequest, "TokenAddress is required")
		return
	}

	if request.SpenderAddress == "" {
		utils.RespondWithError(w, http.StatusBadRequest, "SpenderAddress is required")
		return
	}

	if request.WalletID == "" {
		utils.RespondWithError(w, http.StatusBadRequest, "WalletID is required")
		return
	}

	// Get the wallet private key
	privateKeyHex, err := h.tradingBotService.GetWalletPrivateKey(r.Context(), request.WalletID)
	if err != nil {
		utils.RespondWithError(w, http.StatusInternalServerError, "Failed to get wallet private key: "+err.Error())
		return
	}

	// Get the wallet address
	walletAddress, err := h.tradingBotService.GetWalletAddress(r.Context(), request.WalletID)
	if err != nil {
		utils.RespondWithError(w, http.StatusInternalServerError, "Failed to get wallet address: "+err.Error())
		return
	}

	// Create a wallet model for the approval operation
	wallet := &models.Wallet{
		Address:    walletAddress,
		PrivateKey: privateKeyHex,
	}

	// Default to max approval amount if not specified
	approvalAmount := new(big.Int)
	if request.Amount == "" {
		// Max uint256 value (2^256 - 1)
		approvalAmount.SetString("115792089237316195423570985008687907853269984665640564039457584007913129639935", 10)
	} else {
		// Use the specified amount
		approvalAmount.SetString(request.Amount, 10)
	}

	// Get the liquidswap service
	liquidSwapSvc := h.tradingBotService.GetLiquidSwapService()

	// Call the ApproveToken method
	txHash, err := liquidSwapSvc.ApproveToken(r.Context(), wallet, request.TokenAddress, request.SpenderAddress, approvalAmount)
	if err != nil {
		utils.RespondWithError(w, http.StatusInternalServerError, "Token approval failed: "+err.Error())
		return
	}

	utils.RespondWithJSON(w, http.StatusOK, map[string]interface{}{
		"success":        true,
		"message":        "Token approval transaction sent",
		"tokenAddress":   request.TokenAddress,
		"spenderAddress": request.SpenderAddress,
		"walletId":       request.WalletID,
		"amount":         approvalAmount.String(),
		"txHash":         txHash,
	})
}
