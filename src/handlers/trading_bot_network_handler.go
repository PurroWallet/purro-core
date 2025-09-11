package handler

import (
	"net/http"

	"github.com/purro-wallet/purro-core/src/utils"
)

// SyncWalletBalances handles POST /wallets/sync-balances for synchronizing all wallet balances with the blockchain
func (h *TradingBotHandler) SyncWalletBalances(w http.ResponseWriter, r *http.Request) {
	results, err := h.tradingBotService.UpdateAllWalletBalances(r.Context())
	if err != nil {
		utils.RespondWithError(w, http.StatusInternalServerError, "Failed to sync wallet balances: "+err.Error())
		return
	}

	utils.RespondWithJSON(w, http.StatusOK, results)
}

// GetNetworkMigrationPlan handles GET /network/migration-plan for getting a plan to migrate to a new network
func (h *TradingBotHandler) GetNetworkMigrationPlan(w http.ResponseWriter, r *http.Request) {
	plan, err := h.tradingBotService.CreateNetworkMigrationPlan(r.Context())
	if err != nil {
		utils.RespondWithError(w, http.StatusInternalServerError, "Failed to create migration plan: "+err.Error())
		return
	}

	utils.RespondWithJSON(w, http.StatusOK, plan)
}
