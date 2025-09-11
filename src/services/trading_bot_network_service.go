package service

import (
	"context"
	"fmt"
	"log"
	"sync"

	"github.com/purro-wallet/purro-core/src/models"
)

// WalletBalanceUpdateResult represents the result of updating a single wallet's balance
type WalletBalanceUpdateResult struct {
	Address         string `json:"address"`
	PreviousBalance string `json:"previousBalance"`
	CurrentBalance  string `json:"currentBalance"`
	Updated         bool   `json:"updated"`
	Error           string `json:"error,omitempty"`
}

// NetworkMigrationPlan represents a plan for migrating from one network to another
type NetworkMigrationPlan struct {
	CurrentNetwork string   `json:"currentNetwork"`
	TargetNetwork  string   `json:"targetNetwork"`
	WalletCount    int      `json:"walletCount"`
	EstimatedTime  string   `json:"estimatedTime"`
	Steps          []string `json:"steps"`
}

// UpdateAllWalletBalances updates all wallet balances from the blockchain
func (s *TradingBotService) UpdateAllWalletBalances(ctx context.Context) (map[string]interface{}, error) {
	log.Printf("🔄 Starting to sync all wallet balances with the blockchain...")

	// Get all wallets from the database
	wallets, err := s.GetWalletList(ctx, 0)
	if err != nil {
		return nil, fmt.Errorf("failed to retrieve wallets: %w", err)
	}

	if len(wallets) == 0 {
		return map[string]interface{}{
			"message": "No wallets found to update",
			"updated": 0,
			"total":   0,
			"results": []WalletBalanceUpdateResult{},
		}, nil
	}

	log.Printf("Found %d wallets to sync", len(wallets))

	// Create a worker pool to update balances concurrently
	results := make([]WalletBalanceUpdateResult, 0, len(wallets))
	resultsMutex := &sync.Mutex{}

	// Use a worker pool with limited concurrency to avoid rate limits
	const maxWorkers = 10
	sem := make(chan bool, maxWorkers)
	var wg sync.WaitGroup

	for _, wallet := range wallets {
		wg.Add(1)
		sem <- true // Acquire a token

		go func(w models.TradingWallet) {
			defer wg.Done()
			defer func() { <-sem }() // Release the token

			result := WalletBalanceUpdateResult{
				Address:         w.Address,
				PreviousBalance: fmt.Sprintf("%f", w.Balance),
				CurrentBalance:  fmt.Sprintf("%f", w.Balance),
				Updated:         false,
			}

			// Get current balance from blockchain
			balance, err := s.getEthBalance(w.Address)
			if err != nil {
				result.Error = fmt.Sprintf("failed to get balance: %s", err.Error())
				log.Printf("❌ Failed to get balance for wallet %s: %s", w.Address[:10], err.Error())
				resultsMutex.Lock()
				results = append(results, result)
				resultsMutex.Unlock()
				return
			}

			// Only update if balance has changed
			if balance != w.Balance {
				result.CurrentBalance = fmt.Sprintf("%f", balance)
				result.Updated = true

				// Update wallet in database
				w.Balance = balance

				if err := s.db.Model(&models.TradingWallet{}).Where("id = ?", w.ID).
					Updates(map[string]interface{}{
						"balance": balance,
					}).Error; err != nil {
					result.Error = fmt.Sprintf("failed to update wallet: %s", err.Error())
					result.Updated = false
					log.Printf("❌ Failed to update wallet %s in database: %s", w.Address[:10], err.Error())
				} else {
					log.Printf("✅ Updated wallet %s balance from %s to %s",
						w.Address[:10], result.PreviousBalance, result.CurrentBalance)
				}
			} else {
				log.Printf("🟢 Wallet %s balance unchanged: %s", w.Address[:10], result.CurrentBalance)
			}

			resultsMutex.Lock()
			results = append(results, result)
			resultsMutex.Unlock()
		}(wallet)
	}

	wg.Wait() // Wait for all workers to finish

	// Count updated wallets
	updatedCount := 0
	for _, r := range results {
		if r.Updated {
			updatedCount++
		}
	}

	log.Printf("✅ Wallet balance sync completed: %d of %d wallets updated", updatedCount, len(wallets))

	return map[string]interface{}{
		"message": fmt.Sprintf("Updated balances for %d of %d wallets", updatedCount, len(wallets)),
		"updated": updatedCount,
		"total":   len(wallets),
		"results": results,
	}, nil
}

// CreateNetworkMigrationPlan creates a plan for migrating to a new network
func (s *TradingBotService) CreateNetworkMigrationPlan(ctx context.Context) (*NetworkMigrationPlan, error) {
	log.Println("🔍 Creating network migration plan...")

	// Get current network configuration from blockchain service
	var currentNetwork string
	if s.client != nil {
		chainID, err := s.client.ChainID(ctx)
		if err != nil {
			log.Printf("⚠️ Failed to get chain ID: %v", err)
			currentNetwork = "unknown"
		} else {
			// Map chain ID to network name
			switch chainID.Int64() {
			case 1:
				currentNetwork = "ethereum-mainnet"
			case 5:
				currentNetwork = "goerli-testnet"
			case 42161:
				currentNetwork = "arbitrum-one"
			case 421613:
				currentNetwork = "arbitrum-goerli"
			default:
				currentNetwork = fmt.Sprintf("chain-id-%d", chainID.Int64())
			}
			log.Printf("📊 Current network: %s (Chain ID: %d)", currentNetwork, chainID.Int64())
		}
	} else {
		currentNetwork = "not-connected"
		log.Println("⚠️ Not connected to any blockchain")
	}

	// Get wallet count
	wallets, err := s.GetWalletList(ctx, 0)
	if err != nil {
		log.Printf("❌ Failed to retrieve wallets: %v", err)
		return nil, fmt.Errorf("failed to retrieve wallets: %w", err)
	}
	log.Printf("📊 Found %d wallets to migrate", len(wallets))

	// Create migration plan
	plan := &NetworkMigrationPlan{
		CurrentNetwork: currentNetwork,
		TargetNetwork:  "mainnet", // Default to mainnet, can be made configurable
		WalletCount:    len(wallets),
		EstimatedTime:  fmt.Sprintf("%d minutes", len(wallets)/10+1), // Rough estimate
		Steps: []string{
			"1. Update configuration in the database to point to the new network",
			"2. Restart the application with the new configuration",
			"3. Call POST /wallets/sync-balances to update all wallet balances",
			"4. Verify wallet balances match the expected state on the new network",
			"5. Update token and contract configurations if needed",
		},
	}

	log.Println("✅ Network migration plan created successfully")
	return plan, nil
}
