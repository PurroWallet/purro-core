package service

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/purro-wallet/purro-core/constants"
	"github.com/purro-wallet/purro-core/infrastructure/api"
	"github.com/purro-wallet/purro-core/src/dtos"
)

// LeaderboardService handles leaderboard calculations
type LeaderboardService struct {
	etherscanAPI      *api.EtherscanAPI
	directSwapService *DirectSwapVolumeService
	pointSystem       dtos.PointSystem
}

// NewLeaderboardService creates a new LeaderboardService
func NewLeaderboardService(etherscanAPI *api.EtherscanAPI, directSwapService *DirectSwapVolumeService) *LeaderboardService {
	return &LeaderboardService{
		etherscanAPI:      etherscanAPI,
		directSwapService: directSwapService,
		pointSystem: dtos.PointSystem{
			VolumeMultiplier:  0.1, // 0.1 pts per $1 volume
			TransactionPoints: 100, // 100 pts per transaction
			UniqueTokenPoints: 25,  // 25 pts per unique token
		},
	}
}

// GetLeaderboard gets trader leaderboard with ranking
func (s *LeaderboardService) GetLeaderboard(ctx context.Context, req *dtos.LeaderboardRequest) (*dtos.LeaderboardResponse, error) {
	// Validate inputs
	if req.Timeframe != "24h" && req.Timeframe != "7d" {
		req.Timeframe = "24h"
	}
	if req.Page < 1 {
		req.Page = 1
	}
	if req.Limit < 1 || req.Limit > 50 {
		req.Limit = 10
	}

	// Step 1: Discover active traders from token transfers
	activeAddresses, err := s.discoverActiveTraders(ctx, req.Timeframe)
	if err != nil {
		return nil, fmt.Errorf("failed to discover active traders: %w", err)
	}

	fmt.Printf("Discovered %d active addresses\n", len(activeAddresses))

	// Step 2: Calculate swap volume and points for each address
	var rankings []dtos.TraderRanking
	for _, address := range activeAddresses {
		ranking, err := s.calculateTraderRanking(ctx, address, req.Timeframe)
		if err != nil {
			fmt.Printf("Failed to calculate ranking for %s: %v\n", address, err)
			continue
		}

		// Apply filters
		if req.MinVolume > 0 && ranking.VolumeUSD < req.MinVolume {
			continue
		}
		if req.MinTransactions > 0 && ranking.Transactions < req.MinTransactions {
			continue
		}

		rankings = append(rankings, *ranking)
	}

	// Step 3: Sort by points and assign ranks
	sort.Slice(rankings, func(i, j int) bool {
		return rankings[i].Points > rankings[j].Points
	})

	for i := range rankings {
		rankings[i].Rank = i + 1
	}

	// Step 4: Apply pagination
	totalRecords := len(rankings)
	startIdx := (req.Page - 1) * req.Limit
	endIdx := startIdx + req.Limit

	if startIdx >= totalRecords {
		rankings = []dtos.TraderRanking{}
	} else if endIdx > totalRecords {
		rankings = rankings[startIdx:]
	} else {
		rankings = rankings[startIdx:endIdx]
	}

	// Step 5: Build pagination info
	totalPages := (totalRecords + req.Limit - 1) / req.Limit
	pagination := dtos.PaginationInfo{
		Page:       req.Page,
		Limit:      req.Limit,
		TotalPages: totalPages,
		HasNext:    req.Page < totalPages,
		HasPrev:    req.Page > 1,
	}

	return &dtos.LeaderboardResponse{
		Timeframe:  req.Timeframe,
		Rankings:   rankings,
		Pagination: pagination,
	}, nil
}

// discoverActiveTraders finds addresses with trading activity in the last hour
func (s *LeaderboardService) discoverActiveTraders(ctx context.Context, timeframe string) ([]string, error) {
	// Calculate block range - always scan last 1 hour for active discovery
	currentBlock, err := s.etherscanAPI.GetLatestBlockNumber()
	if err != nil {
		currentBlock = int64(12292030) // Fallback
	}

	// Scan only last 1 hour (~100 blocks) to avoid too much data
	fromBlock := currentBlock - 100 // Last 1 hour worth of blocks

	fmt.Printf("Scanning for active traders from block %d to %d (last 1 hour)\n", fromBlock, currentBlock)

	// Get all token transfers in the range
	allTransfers, err := s.etherscanAPI.GetAllTokenTransfersInRange(fromBlock, currentBlock)
	if err != nil {
		return nil, fmt.Errorf("failed to get all token transfers: %w", err)
	}

	fmt.Printf("Found %d total token transfers\n", len(allTransfers.Result))

	// Track activity for each address
	addressActivity := make(map[string]*dtos.AddressActivity)

	for _, transfer := range allTransfers.Result {
		// Track 'from' address
		fromAddr := strings.ToLower(transfer.From)
		if addressActivity[fromAddr] == nil {
			addressActivity[fromAddr] = &dtos.AddressActivity{
				Address: fromAddr,
			}
		}
		addressActivity[fromAddr].TransferCount++

		// Track 'to' address
		toAddr := strings.ToLower(transfer.To)
		if addressActivity[toAddr] == nil {
			addressActivity[toAddr] = &dtos.AddressActivity{
				Address: toAddr,
			}
		}
		addressActivity[toAddr].TransferCount++
	}

	// Filter for addresses with significant activity and exclude DEX routers
	var activeAddresses []string
	for address, activity := range addressActivity {
		// Skip if it's a DEX router (we want users, not DEXes)
		if constants.IsDEXRouter(address) {
			continue
		}

		// For 1-hour scan, accept addresses with at least 1 transfer
		if activity.TransferCount < 1 {
			continue
		}

		activeAddresses = append(activeAddresses, address)
	}

	// Limit to top 20 addresses to avoid too many API calls
	if len(activeAddresses) > 20 {
		// Sort by activity and take top 20
		sort.Slice(activeAddresses, func(i, j int) bool {
			return addressActivity[activeAddresses[i]].TransferCount >
				addressActivity[activeAddresses[j]].TransferCount
		})
		activeAddresses = activeAddresses[:20]
	}

	return activeAddresses, nil
}

// calculateTraderRanking calculates points and ranking for a trader
func (s *LeaderboardService) calculateTraderRanking(ctx context.Context, address string, timeframe string) (*dtos.TraderRanking, error) {
	// TODO: Update DirectSwapService to use DTOs
	// Get swap volume data for this address
	// req := &dtos.SwapVolumeRequest{
	//	Address:   address,
	//	Timeframe: timeframe,
	//	Page:      1,
	//	Limit:     1000, // Get all transactions for point calculation
	// }

	// TODO: Update DirectSwapService to use DTOs
	// swapVolume, err := s.directSwapService.GetSwapVolumeDirect(ctx, req)
	// if err != nil {
	//	return nil, fmt.Errorf("failed to get swap volume for %s: %w", address, err)
	// }

	// Temporary mock data for compilation
	pointsFromVolume := 0       // int(swapVolume.Summary.TotalVolumeUSD * s.pointSystem.VolumeMultiplier)
	pointsFromTransactions := 0 // swapVolume.Summary.TransactionCount * s.pointSystem.TransactionPoints
	pointsFromTokens := 0       // swapVolume.Summary.UniqueTokens * s.pointSystem.UniqueTokenPoints
	totalPoints := pointsFromVolume + pointsFromTransactions + pointsFromTokens

	// Format address for display (show first 6 and last 4 characters)
	displayAddress := formatAddress(address)

	return &dtos.TraderRanking{
		User:         displayAddress,
		Points:       totalPoints,
		VolumeUSD:    0, // swapVolume.Summary.TotalVolumeUSD,
		Transactions: 0, // swapVolume.Summary.TransactionCount,
		Tokens:       0, // swapVolume.Summary.UniqueTokens,
	}, nil
}

// GetTraderDetail gets detailed information for a specific trader
func (s *LeaderboardService) GetTraderDetail(ctx context.Context, address string, timeframe string) (*dtos.TraderDetailResponse, error) {
	// TODO: Update DirectSwapService to use DTOs
	// Get swap volume data
	// req := &dtos.SwapVolumeRequest{
	//	Address:   address,
	//	Timeframe: timeframe,
	//	Page:      1,
	//	Limit:     10, // Recent transactions for detail view
	// }

	// swapVolume, err := s.directSwapService.GetSwapVolumeDirect(ctx, req)
	// if err != nil {
	//	return nil, fmt.Errorf("failed to get trader detail: %w", err)
	// }

	// Calculate points breakdown (temporary mock)
	pointsFromVolume := 0       // int(swapVolume.Summary.TotalVolumeUSD * s.pointSystem.VolumeMultiplier)
	pointsFromTransactions := 0 // swapVolume.Summary.TransactionCount * s.pointSystem.TransactionPoints
	pointsFromTokens := 0       // swapVolume.Summary.UniqueTokens * s.pointSystem.UniqueTokenPoints
	totalPoints := pointsFromVolume + pointsFromTransactions + pointsFromTokens

	breakdown := dtos.PointBreakdown{
		FromVolume:       pointsFromVolume,
		FromTransactions: pointsFromTransactions,
		FromUniqueTokens: pointsFromTokens,
		Total:            totalPoints,
	}

	return &dtos.TraderDetailResponse{
		User:           formatAddress(address),
		Points:         totalPoints,
		VolumeUSD:      0, // swapVolume.Summary.TotalVolumeUSD,
		Transactions:   0, // swapVolume.Summary.TransactionCount,
		Tokens:         0, // swapVolume.Summary.UniqueTokens,
		PointBreakdown: breakdown,
		// RecentActivity: swapVolume.Transactions, // TODO: Convert entity to DTO
	}, nil
}

// formatAddress formats address for display (0x3m4n...56p format)
func formatAddress(address string) string {
	if len(address) < 10 {
		return address
	}
	return fmt.Sprintf("%s...%s", address[:6], address[len(address)-4:])
}
