package service

import (
	"context"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"

	"github.com/purro-wallet/purro-core/constants"
	"github.com/purro-wallet/purro-core/domain/entity"
	"github.com/purro-wallet/purro-core/infrastructure/api"
)

// DirectSwapVolumeService calculates swap volume directly from Etherscan without database
type DirectSwapVolumeService struct {
	etherscanAPI *api.EtherscanAPI
}

// NewDirectSwapVolumeService creates a new DirectSwapVolumeService
func NewDirectSwapVolumeService(etherscanAPI *api.EtherscanAPI) *DirectSwapVolumeService {
	return &DirectSwapVolumeService{
		etherscanAPI: etherscanAPI,
	}
}

// GetSwapVolumeDirect gets swap volume directly from Etherscan with pagination
func (s *DirectSwapVolumeService) GetSwapVolumeDirect(ctx context.Context, req *entity.SwapVolumeRequest) (*entity.SwapVolume, error) {
	// Validate inputs
	if req.Address == "" {
		return nil, fmt.Errorf("address is required")
	}
	if req.Timeframe != "24h" && req.Timeframe != "7d" {
		return nil, fmt.Errorf("timeframe must be '24h' or '7d'")
	}

	// Calculate block range dynamically
	currentBlock, err := s.etherscanAPI.GetLatestBlockNumber()
	if err != nil {
		// Fallback to hardcoded latest known block
		fmt.Printf("Failed to get latest block, using fallback: %v\n", err)
		currentBlock = int64(12292030) // Latest known block as fallback
	}

	var fromBlock int64
	if req.Timeframe == "24h" {
		fromBlock = currentBlock - 2000 // ~24h worth of blocks
	} else {
		fromBlock = currentBlock - 14000 // ~7d worth of blocks
	}

	fmt.Printf("Getting token transfers from block %d to %d\n", fromBlock, currentBlock)

	// Get token transfer events
	transfers, err := s.etherscanAPI.GetTokenTransferEvents(req.Address, fromBlock, currentBlock)
	if err != nil {
		return nil, fmt.Errorf("failed to get token transfers: %w", err)
	}

	fmt.Printf("Retrieved %d token transfers\n", len(transfers.Result))

	// Analyze transfers to detect swaps
	allSwaps := s.analyzeTransfersForSwaps(transfers.Result, req.Address)
	fmt.Printf("Detected %d total swaps\n", len(allSwaps))

	// Apply pagination
	totalRecords := len(allSwaps)
	startIdx := (req.Page - 1) * req.Limit
	endIdx := startIdx + req.Limit

	if startIdx >= totalRecords {
		allSwaps = []entity.SwapTransaction{}
	} else if endIdx > totalRecords {
		allSwaps = allSwaps[startIdx:]
	} else {
		allSwaps = allSwaps[startIdx:endIdx]
	}

	// Calculate summary
	summary := s.calculateSummary(allSwaps)

	// Calculate breakdown
	breakdown := s.calculateBreakdown(allSwaps)

	// Calculate pagination
	totalPages := (totalRecords + req.Limit - 1) / req.Limit
	pagination := entity.SwapVolumePagination{
		Page:         req.Page,
		Limit:        req.Limit,
		TotalRecords: totalRecords,
		TotalPages:   totalPages,
		HasNext:      req.Page < totalPages,
		HasPrev:      req.Page > 1,
	}

	return &entity.SwapVolume{
		Address:      req.Address,
		Timeframe:    req.Timeframe,
		Summary:      summary,
		Breakdown:    breakdown,
		Transactions: allSwaps,
		Pagination:   pagination,
	}, nil
}

// GetSwapVolumeDetailDirect gets detailed swap volume without pagination
func (s *DirectSwapVolumeService) GetSwapVolumeDetailDirect(ctx context.Context, address string, timeframe string) (*entity.SwapVolume, error) {
	// Create request for full data
	req := &entity.SwapVolumeRequest{
		Address:   address,
		Timeframe: timeframe,
		Page:      1,
		Limit:     10000, // Get all data
	}

	result, err := s.GetSwapVolumeDirect(ctx, req)
	if err != nil {
		return nil, err
	}

	// Return only summary and breakdown for detail view
	return &entity.SwapVolume{
		Address:      result.Address,
		Timeframe:    result.Timeframe,
		Summary:      result.Summary,
		Breakdown:    result.Breakdown,
		Transactions: []entity.SwapTransaction{}, // No transactions in detail view
		Pagination:   entity.SwapVolumePagination{},
	}, nil
}

// analyzeTransfersForSwaps detects swap transactions from token transfer patterns
func (s *DirectSwapVolumeService) analyzeTransfersForSwaps(transfers []entity.TokenTransferEvent, userAddress string) []entity.SwapTransaction {
	var swaps []entity.SwapTransaction

	// Group transfers by transaction hash
	transfersByTx := make(map[string][]entity.TokenTransferEvent)
	for _, transfer := range transfers {
		transfersByTx[transfer.Hash] = append(transfersByTx[transfer.Hash], transfer)
	}

	// Analyze each transaction for swap pattern
	for txHash, txTransfers := range transfersByTx {
		if len(txTransfers) >= 2 {
			swap := s.detectSwapFromTransfers(txTransfers, userAddress, txHash)
			if swap != nil {
				swaps = append(swaps, *swap)
			}
		}
	}

	return swaps
}

// detectSwapFromTransfers detects if transfers in a transaction form a swap pattern
func (s *DirectSwapVolumeService) detectSwapFromTransfers(transfers []entity.TokenTransferEvent, userAddress string, txHash string) *entity.SwapTransaction {
	var tokenOut, tokenIn *entity.TokenTransferEvent

	// Look for pattern: User sends Token A, User receives Token B
	for i := range transfers {
		transfer := &transfers[i]

		// User sending token (Token In)
		if strings.EqualFold(transfer.From, userAddress) && constants.IsDEXRouter(transfer.To) {
			tokenIn = transfer
		}

		// User receiving token (Token Out)
		if strings.EqualFold(transfer.To, userAddress) && constants.IsDEXRouter(transfer.From) {
			tokenOut = transfer
		}
	}

	// If we found both patterns and they're different tokens, it's a swap
	if tokenIn != nil && tokenOut != nil &&
		!strings.EqualFold(tokenIn.ContractAddress, tokenOut.ContractAddress) {

		blockNum, _ := strconv.ParseInt(tokenIn.BlockNumber, 10, 64)
		timestamp, _ := strconv.ParseInt(tokenIn.TimeStamp, 10, 64)

		// Get DEX info
		dexRouter, _ := constants.GetDEXRouter(tokenIn.To)

		return &entity.SwapTransaction{
			Hash:            txHash,
			BlockNumber:     blockNum,
			UserAddress:     userAddress,
			DEXAddress:      tokenIn.To,
			DEXName:         dexRouter.Name,
			TokenInAddress:  tokenIn.ContractAddress,
			TokenOutAddress: tokenOut.ContractAddress,
			TokenInSymbol:   tokenIn.TokenSymbol,
			TokenOutSymbol:  tokenOut.TokenSymbol,
			AmountIn:        tokenIn.Value,
			AmountOut:       tokenOut.Value,
			VolumeUSD:       s.estimateVolumeUSD(tokenIn, tokenOut),
			Timestamp:       time.Unix(timestamp, 0),
		}
	}

	return nil
}

// estimateVolumeUSD estimates USD volume (simplified calculation)
func (s *DirectSwapVolumeService) estimateVolumeUSD(tokenIn, tokenOut *entity.TokenTransferEvent) float64 {
	// Simple estimation - in real scenario you'd get token prices
	// For now, assume stablecoins are $1 and others are estimated

	amountIn, _ := new(big.Int).SetString(tokenIn.Value, 10)
	decimals, _ := strconv.Atoi(tokenIn.TokenDecimal)

	if amountIn == nil || decimals == 0 {
		return 0
	}

	// Convert to float with decimals
	divisor := new(big.Float).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(decimals)), nil))
	amount := new(big.Float).SetInt(amountIn)
	amount.Quo(amount, divisor)

	floatAmount, _ := amount.Float64()

	// Simple price estimation
	symbol := strings.ToUpper(tokenIn.TokenSymbol)
	switch symbol {
	case "USDC", "USDT", "DAI":
		return floatAmount * 1.0 // $1 for stablecoins
	case "ETH", "WETH":
		return floatAmount * 2500.0 // Estimate $2500 for ETH
	case "BTC", "WBTC":
		return floatAmount * 45000.0 // Estimate $45000 for BTC
	default:
		return floatAmount * 10.0 // Default estimate for unknown tokens
	}
}

// calculateSummary calculates volume summary from swaps
func (s *DirectSwapVolumeService) calculateSummary(swaps []entity.SwapTransaction) entity.SwapVolumeSummary {
	uniqueTokens := make(map[string]bool)
	uniqueDEXes := make(map[string]bool)
	totalVolumeUSD := 0.0

	for _, swap := range swaps {
		uniqueTokens[swap.TokenInAddress] = true
		uniqueTokens[swap.TokenOutAddress] = true
		uniqueDEXes[swap.DEXAddress] = true
		totalVolumeUSD += swap.VolumeUSD
	}

	return entity.SwapVolumeSummary{
		TotalVolumeUSD:   totalVolumeUSD,
		TransactionCount: len(swaps),
		UniqueTokens:     len(uniqueTokens),
		UniqueDEXes:      len(uniqueDEXes),
	}
}

// calculateBreakdown calculates volume breakdown by DEX and token
func (s *DirectSwapVolumeService) calculateBreakdown(swaps []entity.SwapTransaction) entity.SwapVolumeBreakdown {
	dexVolumes := make(map[string]*entity.DEXVolume)
	tokenVolumes := make(map[string]*entity.TokenVolume)
	totalVolume := 0.0

	// Calculate totals first
	for _, swap := range swaps {
		totalVolume += swap.VolumeUSD
	}

	// Calculate DEX breakdown
	for _, swap := range swaps {
		if dexVolumes[swap.DEXAddress] == nil {
			dexVolumes[swap.DEXAddress] = &entity.DEXVolume{
				Name:      swap.DEXName,
				Address:   swap.DEXAddress,
				VolumeUSD: 0,
				TxCount:   0,
			}
		}
		dexVolumes[swap.DEXAddress].VolumeUSD += swap.VolumeUSD
		dexVolumes[swap.DEXAddress].TxCount++
	}

	// Calculate token breakdown
	for _, swap := range swaps {
		// Count input token
		if tokenVolumes[swap.TokenInAddress] == nil {
			tokenVolumes[swap.TokenInAddress] = &entity.TokenVolume{
				Symbol:    swap.TokenInSymbol,
				Address:   swap.TokenInAddress,
				VolumeUSD: 0,
				TxCount:   0,
			}
		}
		tokenVolumes[swap.TokenInAddress].VolumeUSD += swap.VolumeUSD
		tokenVolumes[swap.TokenInAddress].TxCount++

		// Count output token
		if tokenVolumes[swap.TokenOutAddress] == nil {
			tokenVolumes[swap.TokenOutAddress] = &entity.TokenVolume{
				Symbol:    swap.TokenOutSymbol,
				Address:   swap.TokenOutAddress,
				VolumeUSD: 0,
				TxCount:   0,
			}
		}
		tokenVolumes[swap.TokenOutAddress].VolumeUSD += swap.VolumeUSD
		tokenVolumes[swap.TokenOutAddress].TxCount++
	}

	// Convert maps to slices and calculate percentages
	var dexBreakdown []entity.DEXVolume
	for _, dex := range dexVolumes {
		if totalVolume > 0 {
			dex.Percentage = (dex.VolumeUSD / totalVolume) * 100
		}
		dexBreakdown = append(dexBreakdown, *dex)
	}

	var tokenBreakdown []entity.TokenVolume
	for _, token := range tokenVolumes {
		if totalVolume > 0 {
			token.Percentage = (token.VolumeUSD / totalVolume) * 100
		}
		tokenBreakdown = append(tokenBreakdown, *token)
	}

	return entity.SwapVolumeBreakdown{
		ByDEX:   dexBreakdown,
		ByToken: tokenBreakdown,
	}
}
