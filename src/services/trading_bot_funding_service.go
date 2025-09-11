package service

import (
	"context"
	"fmt"

	"github.com/purro-wallet/purro-core/src/models"
)

// SendFundsToWallet sends funds from the root wallet to a specific wallet address
// It's a public wrapper around the private sendEthFromRoot method
func (s *TradingBotService) SendFundsToWallet(ctx context.Context, toAddress string, amountEth float64) (string, error) {
	if s.rootWallet == nil {
		return "", fmt.Errorf("root wallet not initialized")
	}

	// Call the private method to send funds
	return s.sendEthFromRoot(ctx, toAddress, amountEth)
}

// getFundingAmount calculates how much ETH to send to a wallet based on its current balance
func (s *TradingBotService) getFundingAmount(currentBalance float64) float64 {
	// Get trading config
	var config models.TradingConfig
	s.db.First(&config)

	// If balance is above threshold, no funding needed
	if currentBalance >= config.MinBalanceThreshold {
		return 0
	}

	// Calculate funding amount to bring balance to target level
	fundAmount := config.InitialWalletBalance * 0.1 // Default to 10% of initial balance

	// If wallet already has some balance, adjust funding amount
	if currentBalance > 0 {
		fundAmount = config.MinBalanceThreshold - currentBalance
	}

	// Ensure minimum fund amount
	if fundAmount < 0.01 {
		fundAmount = 0.01
	}

	return fundAmount
}
