package service

import (
	"github.com/purro-wallet/purro-core/src/models"
)

// getFundingAmount calculates how much ETH to send to a wallet based on its current balance
func (s *TradingBotService) getFundingAmount(currentBalance float64) float64 {
	// Get trading config
	var config models.TradingConfig
	s.db.First(&config)

	// If balance is above threshold, no funding needed
	if currentBalance >= config.MinBalanceThreshold {
		return 0
	}

	// Calculate funding amount based on threshold
	fundAmount := config.MinBalanceThreshold * 1.5 // Fund with 1.5x threshold for buffer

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
