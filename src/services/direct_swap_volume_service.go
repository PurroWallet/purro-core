package service

import (
	"context"
	"fmt"
	"math/big"
	"strconv"
	"strings"

	"github.com/purro-wallet/purro-core/src/constants"
	"github.com/purro-wallet/purro-core/src/dtos"
	"github.com/purro-wallet/purro-core/src/infrastructure/api"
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
func (s *DirectSwapVolumeService) GetSwapVolumeDirect(ctx context.Context, req *dtos.SwapVolumeRequest) (*dtos.SwapVolumeResponse, error) {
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

	// Get token transfer events
	transfers, err := s.etherscanAPI.GetTokenTransferEvents(req.Address, fromBlock, currentBlock)
	if err != nil {
		return nil, fmt.Errorf("failed to get token transfers: %w", err)
	}

	// Analyze transfers for swap patterns
	swapGroups := s.analyzeTransfersForSwaps(transfers.Result)

	// Convert groups to swap transactions
	var allSwaps []dtos.SwapTransactionDTO
	for txHash, txTransfers := range swapGroups {
		if swap := s.detectSwapFromTransfers(txTransfers, req.Address, txHash); swap != nil {
			allSwaps = append(allSwaps, *swap)
		}
	}
	// Apply pagination
	totalRecords := len(allSwaps)
	startIdx := (req.Page - 1) * req.Limit
	endIdx := startIdx + req.Limit

	if startIdx >= totalRecords {
		allSwaps = []dtos.SwapTransactionDTO{}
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
	pagination := dtos.PaginationInfo{
		Page:       req.Page,
		Limit:      req.Limit,
		TotalPages: totalPages,
		HasNext:    req.Page < totalPages,
		HasPrev:    req.Page > 1,
	}

	return &dtos.SwapVolumeResponse{
		Address:      req.Address,
		Timeframe:    req.Timeframe,
		Summary:      summary,
		Breakdown:    breakdown,
		Transactions: allSwaps,
		Pagination: dtos.SwapVolumePagination{
			Page:         pagination.Page,
			Limit:        pagination.Limit,
			TotalRecords: totalRecords,
			TotalPages:   pagination.TotalPages,
			HasNext:      pagination.HasNext,
			HasPrev:      pagination.HasPrev,
		},
	}, nil
}

// GetSwapVolumeDetailDirect gets detailed swap volume without pagination
func (s *DirectSwapVolumeService) GetSwapVolumeDetailDirect(ctx context.Context, address string, timeframe string) (*dtos.SwapVolumeResponse, error) {
	// Create request for full data
	req := &dtos.SwapVolumeRequest{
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
	return &dtos.SwapVolumeResponse{
		Address:      result.Address,
		Timeframe:    result.Timeframe,
		Summary:      result.Summary,
		Breakdown:    result.Breakdown,
		Transactions: []dtos.SwapTransactionDTO{}, // No transactions in detail view
		Pagination:   dtos.SwapVolumePagination{},
	}, nil
}

// analyzeTransfersForSwaps detects swap transactions from token transfer patterns
func (s *DirectSwapVolumeService) analyzeTransfersForSwaps(transfers []dtos.TokenTransferEvent) map[string][]dtos.TokenTransferEvent {
	var swapTransfers []dtos.TokenTransferEvent
	for _, transfer := range transfers {
		// Filter for DEX-related transfers
		if constants.IsDEXRouter(transfer.From) || constants.IsDEXRouter(transfer.To) {
			swapTransfers = append(swapTransfers, transfer)
		}
	}

	// Group by transaction hash to identify swap patterns
	groupedByTxHash := make(map[string][]dtos.TokenTransferEvent)
	for _, transfer := range swapTransfers {
		groupedByTxHash[transfer.Hash] = append(groupedByTxHash[transfer.Hash], transfer)
	}

	return groupedByTxHash
}

func (s *DirectSwapVolumeService) detectSwapFromTransfers(transfers []dtos.TokenTransferEvent, userAddress string, txHash string) *dtos.SwapTransactionDTO {
	var tokenOut, tokenIn *dtos.TokenTransferEvent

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

		return &dtos.SwapTransactionDTO{
			Hash:             txHash,
			BlockNumber:      blockNum,
			UserAddress:      userAddress,
			DEXAddress:       tokenIn.To,
			DEXName:          dexRouter.Name,
			TokenInAddress:   tokenIn.ContractAddress,
			TokenOutAddress:  tokenOut.ContractAddress,
			TokenInSymbol:    tokenIn.TokenSymbol,
			TokenOutSymbol:   tokenOut.TokenSymbol,
			AmountIn:         tokenIn.Value,
			AmountOut:        tokenOut.Value,
			AmountInDecimal:  0,  // Not used in direct swap service
			AmountOutDecimal: 0,  // Not used in direct swap service
			TokenInPriceUSD:  0,  // Not used in direct swap service
			TokenOutPriceUSD: 0,  // Not used in direct swap service
			VolumeUSD:        s.estimateVolumeUSD(tokenIn, tokenOut),
			Timestamp:        timestamp, // Use Unix timestamp directly
		}
	}

	return nil
}

// estimateVolumeUSD estimates USD volume (simplified calculation)
func (s *DirectSwapVolumeService) estimateVolumeUSD(tokenIn, tokenOut *dtos.TokenTransferEvent) float64 {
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
func (s *DirectSwapVolumeService) calculateSummary(swaps []dtos.SwapTransactionDTO) dtos.SwapVolumeSummary {
	uniqueTokens := make(map[string]bool)
	uniqueDEXes := make(map[string]bool)
	totalVolumeUSD := 0.0

	for _, swap := range swaps {
		uniqueTokens[swap.TokenInAddress] = true
		uniqueTokens[swap.TokenOutAddress] = true
		uniqueDEXes[swap.DEXAddress] = true
		totalVolumeUSD += swap.VolumeUSD
	}

	return dtos.SwapVolumeSummary{
		TotalVolumeUSD:   totalVolumeUSD,
		TransactionCount: len(swaps),
		UniqueTokens:     len(uniqueTokens),
		UniqueDEXes:      len(uniqueDEXes),
	}
}

// calculateBreakdown calculates volume breakdown by DEX and token
func (s *DirectSwapVolumeService) calculateBreakdown(swaps []dtos.SwapTransactionDTO) dtos.SwapVolumeBreakdown {
	dexVolumes := make(map[string]*dtos.DEXVolume)
	tokenVolumes := make(map[string]*dtos.TokenVolume)
	totalVolume := 0.0

	// Calculate totals first
	for _, swap := range swaps {
		totalVolume += swap.VolumeUSD
	}

	// Calculate DEX breakdown
	for _, swap := range swaps {
		if dexVolumes[swap.DEXAddress] == nil {
			dexVolumes[swap.DEXAddress] = &dtos.DEXVolume{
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
			tokenVolumes[swap.TokenInAddress] = &dtos.TokenVolume{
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
			tokenVolumes[swap.TokenOutAddress] = &dtos.TokenVolume{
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
	var dexBreakdown []dtos.DEXVolume
	for _, dex := range dexVolumes {
		if totalVolume > 0 {
			dex.Percentage = (dex.VolumeUSD / totalVolume) * 100
		}
		dexBreakdown = append(dexBreakdown, *dex)
	}

	var tokenBreakdown []dtos.TokenVolume
	for _, token := range tokenVolumes {
		if totalVolume > 0 {
			token.Percentage = (token.VolumeUSD / totalVolume) * 100
		}
		tokenBreakdown = append(tokenBreakdown, *token)
	}

	return dtos.SwapVolumeBreakdown{
		ByDEX:   dexBreakdown,
		ByToken: tokenBreakdown,
	}
}
