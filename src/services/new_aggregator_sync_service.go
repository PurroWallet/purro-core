package service

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/purro-wallet/purro-core/src/constants"
	"github.com/purro-wallet/purro-core/src/dtos"
	"github.com/purro-wallet/purro-core/src/infrastructure/api"
	"github.com/purro-wallet/purro-core/src/infrastructure/database"
	"github.com/purro-wallet/purro-core/src/models"
	"gorm.io/gorm"
)

// TokenSwapInfo contains information about tokens in a swap
type TokenSwapInfo struct {
	FromToken  string
	ToToken    string
	FromSymbol string
	ToSymbol   string
	AmountIn   string
	AmountOut  string
}

// NewAggregatorSyncService handles syncing blockchain data using new aggregator logic
type NewAggregatorSyncService struct {
	etherscanAPI     *api.EtherscanAPI
	geckoTerminalAPI *api.GeckoTerminalAPI
	db               *gorm.DB
}

// NewAggregatorSyncService creates a new aggregator sync service
func NewNewAggregatorSyncService(etherscanAPI *api.EtherscanAPI) *NewAggregatorSyncService {
	return &NewAggregatorSyncService{
		etherscanAPI:     etherscanAPI,
		geckoTerminalAPI: api.NewGeckoTerminalAPI(),
		db:               database.GetDB(),
	}
}

// SyncAggregatorData syncs new aggregator data based on internal transactions
func (s *NewAggregatorSyncService) SyncAggregatorData(ctx context.Context) error {
	// Step 1: Check if sync is already in progress
	var syncStatus models.SyncStatus
	result := s.db.First(&syncStatus)
	if result.Error != nil {
		if result.Error == gorm.ErrRecordNotFound {
			// Initialize sync status with new start block
			syncStatus = models.SyncStatus{
				LastSyncedBlock: constants.SYNC_START_BLOCK,
				SyncInProgress:  false,
			}
			s.db.Create(&syncStatus)
		} else {
			return fmt.Errorf("failed to get sync status: %w", result.Error)
		}
	}

	// Prevent concurrent syncs
	if syncStatus.SyncInProgress {
		return nil
	}

	// Step 2: Set sync in progress
	s.db.Model(&syncStatus).Updates(map[string]interface{}{
		"sync_in_progress": true,
		"error_message":    "",
	})

	defer func() {
		// Always reset sync in progress flag
		s.db.Model(&syncStatus).Update("sync_in_progress", false)
	}()

	// Step 3: Get latest block number
	latestBlock, err := s.etherscanAPI.GetLatestBlockNumber()
	if err != nil {
		errorMsg := fmt.Sprintf("Failed to getk latest block: %v", err)
		s.db.Model(&syncStatus).Update("error_message", errorMsg)
		return fmt.Errorf("%s", errorMsg)
	}

	// Update current_block immediately to track chain state
	s.db.Model(&syncStatus).Update("current_block", latestBlock)

	// Step 4: Calculate sync range (limit to max 100 blocks per sync with 10-block overlap)
	const MAX_BLOCKS_PER_SYNC = 100
	const OVERLAP_BLOCKS = 10

	fromBlock := syncStatus.LastSyncedBlock + 1 - OVERLAP_BLOCKS
	// Ensure fromBlock doesn't go below start block
	if fromBlock < constants.SYNC_START_BLOCK {
		fromBlock = constants.SYNC_START_BLOCK
	}

	toBlock := latestBlock
	if toBlock-fromBlock > MAX_BLOCKS_PER_SYNC {
		toBlock = fromBlock + MAX_BLOCKS_PER_SYNC
	}

	if fromBlock > latestBlock {
		return nil // Already up to date
	}

	fmt.Printf("🔍 Syncing aggregator fee payments blocks %d to %d (with %d-block overlap)...\n", fromBlock, toBlock, OVERLAP_BLOCKS)

	// Step 5: Get internal transactions to fee recipient AND token transfers (dual detection)
	fmt.Printf("🔍 Starting dual detection: internal transactions + token transfers...\n")

	var swapsFromInternal, swapsFromTokens int
	var errorMsg string

	// Detection Path A: Internal transactions (existing logic)
	internalTxs, err := s.etherscanAPI.GetInternalTransactions(constants.FEE_RECIPIENT, fromBlock, toBlock)
	if err != nil {
		errorMsg = fmt.Sprintf("Failed to get internal transactions: %v", err)
		fmt.Printf("⚠️ %s - skipping internal detection...\n", errorMsg)
		swapsFromInternal = 0
	} else {
		fmt.Printf("📊 Found %d internal transactions to fee recipient\n", len(internalTxs.Result))
		swapsFromInternal = s.processInternalTransactions(internalTxs.Result)
	}

	// Detection Path B: Token transfers (new logic)
	fmt.Printf("🔍 Starting token transfer detection...\n")
	swapsFromTokens = s.processTokenTransfers(fromBlock, toBlock)

	// Step 6: Calculate total swaps detected (with proper deduplication)
	// Since both methods use FirstOrCreate with tx_hash, duplicates are automatically handled
	// The counts returned are actual new swaps created, so simple addition is correct
	swapsDetected := swapsFromInternal + swapsFromTokens
	fmt.Printf("🎯 Dual Detection Summary: %d (internal) + %d (token transfers) = %d total new swaps\n",
		swapsFromInternal, swapsFromTokens, swapsDetected)

	// Step 7: Update user trading activities
	err = s.updateUserTradingActivities()
	if err != nil {
		if errorMsg != "" {
			errorMsg = fmt.Sprintf("%s; Failed to update user activities: %v", errorMsg, err)
		} else {
			errorMsg = fmt.Sprintf("Failed to update user activities: %v", err)
		}
		fmt.Printf("⚠️ %s - but continuing...\n", errorMsg)
	}

	// Step 8: Update sync status
	// Calculate actual new synced block (subtract overlap to avoid double counting)
	actualSyncedBlock := toBlock
	if syncStatus.LastSyncedBlock > 0 && fromBlock == syncStatus.LastSyncedBlock+1-OVERLAP_BLOCKS {
		actualSyncedBlock = toBlock // Only update if we processed new blocks beyond overlap
	}

	transfersFound := 0
	if internalTxs != nil {
		transfersFound = len(internalTxs.Result)
	}

	s.db.Model(&syncStatus).Updates(map[string]interface{}{
		"last_synced_block": actualSyncedBlock,
		"transfers_found":   transfersFound,
		"swaps_detected":    swapsDetected,
		"error_message":     errorMsg,
	})

	return nil
}

// processInternalTransactions processes internal transactions to find fee payments
func (s *NewAggregatorSyncService) processInternalTransactions(internalTxs []dtos.InternalTransaction) int {
	swapsDetected := 0
	validPayments := 0

	fmt.Printf("🔍 Processing %d internal transactions...\n", len(internalTxs))

	for _, internalTx := range internalTxs {
		// Check if this is a valid fee payment from aggregator to fee recipient
		if !s.isValidFeePayment(internalTx) {
			continue
		}

		validPayments++

		// Get parent transaction details to find actual user
		parentTxDetails, err := s.etherscanAPI.GetTransactionDetails(internalTx.Hash)
		if err != nil {
			fmt.Printf("❌ Failed to get parent transaction details for %s: %v - SKIPPING\n", internalTx.Hash, err)
			continue
		}

		// Extract user address from parent transaction
		userAddress := parentTxDetails.Result.From
		if userAddress == "" {
			continue
		}

		// Detect actual tokens swapped from transaction
		tokenInfo, err := s.detectSwappedTokens(internalTx.Hash, userAddress)
		if err != nil {
			fmt.Printf("⚠️ Failed to detect tokens for %s: %v, using defaults\n", internalTx.Hash, err)
			// Continue with default token info instead of failing completely
		}

		// Create swap transaction record
		swap := s.createSwapFromFeePayment(internalTx, userAddress, tokenInfo)
		if swap != nil {
			// Save to database using tokenInfo instead of hardcoded values
			dbSwap := s.createDatabaseSwap(swap, tokenInfo)
			if dbSwap != nil {
				// Use GORM's FirstOrCreate to handle duplicates
				result := s.db.Where("tx_hash = ?", dbSwap.TxHash).FirstOrCreate(&dbSwap)
				if result.Error == nil && result.RowsAffected > 0 {
					swapsDetected++
				}
			}
		}
	}

	fmt.Printf("📊 Summary: %d valid payments → %d new swaps\n", validPayments, swapsDetected)

	return swapsDetected
}

// processTokenTransfers processes token transfers to detect swaps involving aggregator addresses
func (s *NewAggregatorSyncService) processTokenTransfers(fromBlock, toBlock int64) int {
	// Get all token transfers in the block range
	tokenTransfers, err := s.etherscanAPI.GetAllTokenTransfersInRange(fromBlock, toBlock)
	if err != nil {
		fmt.Printf("⚠️ Failed to get token transfers: %v - continuing with internal transactions only\n", err)
		return 0
	}

	fmt.Printf("📊 Found %d token transfers in block range %d-%d\n", len(tokenTransfers.Result), fromBlock, toBlock)

	// Group transfers by transaction hash
	txGroups := s.groupTransfersByTransaction(tokenTransfers.Result)

	swapsDetected := 0
	validSwaps := 0

	fmt.Printf("🔍 Processing %d unique transactions with token transfers...\n", len(txGroups))

	// Step 1: Filter transactions involving aggregator and collect txHashes
	var candidateTxHashes []string
	candidateTransfers := make(map[string][]dtos.TokenTransferEvent)

	for txHash, transfers := range txGroups {
		// Check if this transaction involves aggregator
		if s.isAggregatorTransaction(transfers) {
			candidateTxHashes = append(candidateTxHashes, txHash)
			candidateTransfers[txHash] = transfers
		}
	}

	fmt.Printf("🔍 Found %d candidate aggregator transactions, batch validating fees...\n", len(candidateTxHashes))

	// Step 2: Batch validate all candidate transactions for fee payments
	feeValidationResults := s.batchValidateFeesInRange(fromBlock, toBlock, candidateTxHashes)

	// Step 3: Process only transactions with valid fee payments
	for txHash, transfers := range candidateTransfers {
		// Skip transactions without valid fee payments
		if !feeValidationResults[txHash] {
			fmt.Printf("⚠️ Transaction %s has token transfers but no fee payment - SKIPPING (not a real aggregator swap)\n", txHash)
			continue
		}

		validSwaps++

		// Get parent transaction details to extract user address
		parentTxDetails, err := s.etherscanAPI.GetTransactionDetails(txHash)
		if err != nil {
			fmt.Printf("❌ Failed to get transaction details for %s: %v - SKIPPING\n", txHash, err)
			continue
		}

		// Extract user address from parent transaction
		userAddress := parentTxDetails.Result.From
		if userAddress == "" {
			continue
		}

		// Detect actual tokens swapped from transfers
		tokenInfo, err := s.detectSwappedTokensFromTransfers(transfers, userAddress)
		if err != nil {
			fmt.Printf("⚠️ Failed to detect tokens for %s: %v, using defaults\n", txHash, err)
			// Continue with default token info instead of failing completely
		}

		// Create swap transaction record
		swap := s.createSwapFromTokenTransfers(txHash, userAddress, tokenInfo, transfers)
		if swap != nil {
			// Save to database using tokenInfo
			dbSwap := s.createDatabaseSwap(swap, tokenInfo)
			if dbSwap != nil {
				// Use GORM's FirstOrCreate to handle duplicates
				result := s.db.Where("tx_hash = ?", dbSwap.TxHash).FirstOrCreate(&dbSwap)
				if result.Error == nil && result.RowsAffected > 0 {
					swapsDetected++
				}
			}
		}
	}

	fmt.Printf("📊 Token Transfer Summary: %d aggregator transactions → %d new swaps\n", validSwaps, swapsDetected)
	return swapsDetected
}

// groupTransfersByTransaction groups token transfers by transaction hash
func (s *NewAggregatorSyncService) groupTransfersByTransaction(transfers []dtos.TokenTransferEvent) map[string][]dtos.TokenTransferEvent {
	groups := make(map[string][]dtos.TokenTransferEvent)

	for _, transfer := range transfers {
		txHash := transfer.Hash
		groups[txHash] = append(groups[txHash], transfer)
	}

	return groups
}

// isAggregatorTransaction checks if transfers represent a valid aggregator swap
// Since we already filter by aggregator address in GetAllTokenTransfersInRange,
// all transfers should involve the aggregator. This validates it's a real swap.
func (s *NewAggregatorSyncService) isAggregatorTransaction(transfers []dtos.TokenTransferEvent) bool {
	aggregatorAddr := strings.ToLower(constants.AGGREGATOR_ADDRESS)

	// Since we're getting transfers FOR the aggregator address,
	// we should always have aggregator involvement.
	// But let's be extra safe and verify.
	for _, transfer := range transfers {
		fromAddr := strings.ToLower(transfer.From)
		toAddr := strings.ToLower(transfer.To)

		// Check if aggregator is involved (sending or receiving)
		if fromAddr == aggregatorAddr || toAddr == aggregatorAddr {
			return true
		}
	}

	// This should rarely happen now since we filter by aggregator
	return false
}

// detectSwappedTokensFromTransfers analyzes token transfers to detect swap details
func (s *NewAggregatorSyncService) detectSwappedTokensFromTransfers(transfers []dtos.TokenTransferEvent, userAddress string) (*TokenSwapInfo, error) {
	userAddr := strings.ToLower(userAddress)
	aggregatorAddr := strings.ToLower(constants.AGGREGATOR_ADDRESS)

	var fromToken, toToken, fromSymbol, toSymbol, amountIn, amountOut string

	// FIRST: Check if user sent native HYPE to aggregator (via transaction value)
	// Get the transaction hash from first transfer to check transaction details
	if len(transfers) > 0 {
		txHash := transfers[0].Hash
		txDetails, err := s.etherscanAPI.GetTransactionDetails(txHash)
		if err == nil && strings.EqualFold(txDetails.Result.From, userAddress) &&
			strings.EqualFold(txDetails.Result.To, constants.AGGREGATOR_ADDRESS) &&
			txDetails.Result.Value != "0" && txDetails.Result.Value != "" {
			// User sent native HYPE to aggregator - store as WHYPE for consistency
			fromToken = constants.WHYPE_ADDRESS // Store WHYPE address in database
			fromSymbol = "WHYPE"                // Use WHYPE symbol for consistency
			amountIn = txDetails.Result.Value
			fmt.Printf("🟢 FROM token detected: Native HYPE input → storing as WHYPE (%s), amount: %s\n", constants.WHYPE_ADDRESS, amountIn)
		}
	}

	// Extract token addresses involved in transfers
	tokenAddresses := make(map[string]bool)
	for _, transfer := range transfers {
		tokenAddresses[strings.ToLower(transfer.ContractAddress)] = true
	}

	// Get token information for all involved tokens
	var tokenAddressList []string
	for addr := range tokenAddresses {
		if addr != "0x0000000000000000000000000000000000000000" {
			tokenAddressList = append(tokenAddressList, addr)
		}
	}

	tokensInfo := make(map[string]*api.TokenInfo)
	if len(tokenAddressList) > 0 {
		apiTokensInfo, err := s.geckoTerminalAPI.GetTokensInfo(tokenAddressList)
		if err == nil {
			tokensInfo = apiTokensInfo
		}
	}

	// Cache token info to database
	s.cacheTokensInfo(tokensInfo)

	// Enhanced swap pattern analysis for aggregator-specific detection
	// Pattern 1: Direct user → aggregator → user swaps
	// Pattern 2: Multi-hop swaps where aggregator is intermediary
	for _, transfer := range transfers {
		transferFromAddr := strings.ToLower(transfer.From)
		transferToAddr := strings.ToLower(transfer.To)
		contractAddr := strings.ToLower(transfer.ContractAddress)

		// FROM token: User sends to aggregator (input of swap) - only if not already detected as native HYPE
		if transferFromAddr == userAddr && transferToAddr == aggregatorAddr && fromToken == "" {
			fromToken = contractAddr
			amountIn = transfer.Value
			if tokenInfo, exists := tokensInfo[contractAddr]; exists {
				fromSymbol = tokenInfo.Symbol
			} else {
				fromSymbol = "Unknown"
			}
			fmt.Printf("🟢 FROM token detected: User → Aggregator, %s (%s), amount: %s\n",
				fromSymbol, contractAddr, amountIn)
		}

		// TO token: Aggregator sends to user (output of swap)
		if transferFromAddr == aggregatorAddr && transferToAddr == userAddr {
			toToken = contractAddr
			amountOut = transfer.Value
			if tokenInfo, exists := tokensInfo[contractAddr]; exists {
				toSymbol = tokenInfo.Symbol
			} else {
				toSymbol = "Unknown"
			}
			fmt.Printf("🟡 TO token detected: Aggregator → User, %s (%s), amount: %s\n",
				toSymbol, contractAddr, amountOut)
		}

		// Additional pattern: Aggregator receives tokens (could be FROM token via intermediate)
		if transferToAddr == aggregatorAddr && transferFromAddr != userAddr && fromToken == "" {
			// This might be a multi-hop where token comes to aggregator from somewhere else
			// but originates from user. We'll use this as fallback FROM token.
			fmt.Printf("🔵 Potential FROM token: %s → Aggregator, %s (%s), amount: %s\n",
				transferFromAddr, contractAddr, contractAddr, transfer.Value)
		}

		// Additional pattern: Aggregator sends tokens (could be TO token via intermediate)
		if transferFromAddr == aggregatorAddr && transferToAddr != userAddr && toToken == "" {
			// This might be aggregator sending to an intermediate before reaching user
			fmt.Printf("🟠 Potential TO token: Aggregator → %s, %s (%s), amount: %s\n",
				transferToAddr, contractAddr, contractAddr, transfer.Value)
		}
	}

	// Set defaults if not found
	if fromToken == "" {
		fromToken = constants.WHYPE_ADDRESS // Use WHYPE instead of native HYPE for consistency
		fromSymbol = "WHYPE"
		amountIn = "0"
	}
	if toToken == "" {
		toToken = "unknown"
		toSymbol = "Unknown"
		amountOut = "0"
	}

	// CONSISTENCY FIX: Convert native HYPE TO token to WHYPE
	if toToken == "0x0000000000000000000000000000000000000000" || toToken == constants.NATIVE_HYPE {
		toToken = constants.WHYPE_ADDRESS // Convert native HYPE to WHYPE for consistency
		toSymbol = "WHYPE"
		fmt.Printf("🔄 TO token converted: Native HYPE → WHYPE (%s), amount: %s\n", constants.WHYPE_ADDRESS, amountOut)
	}

	return &TokenSwapInfo{
		FromToken:  fromToken,
		ToToken:    toToken,
		FromSymbol: fromSymbol,
		ToSymbol:   toSymbol,
		AmountIn:   amountIn,
		AmountOut:  amountOut,
	}, nil
}

// createSwapFromTokenTransfers creates swap DTO from token transfers
func (s *NewAggregatorSyncService) createSwapFromTokenTransfers(txHash, userAddress string, tokenInfo *TokenSwapInfo, transfers []dtos.TokenTransferEvent) *dtos.SwapTransactionDTO {
	// Use first transfer for block number and timestamp (all transfers in same tx have same values)
	if len(transfers) == 0 {
		return nil
	}

	firstTransfer := transfers[0]
	blockNum, _ := strconv.ParseInt(firstTransfer.BlockNumber, 10, 64)
	timestamp, _ := strconv.ParseInt(firstTransfer.TimeStamp, 10, 64)

	return &dtos.SwapTransactionDTO{
		Hash:             txHash,
		BlockNumber:      blockNum,
		UserAddress:      userAddress,
		DEXAddress:       constants.AGGREGATOR_ADDRESS,
		DEXName:          constants.AGGREGATOR_NAME,
		TokenInAddress:   tokenInfo.FromToken,
		TokenOutAddress:  tokenInfo.ToToken,
		TokenInSymbol:    tokenInfo.FromSymbol,
		TokenOutSymbol:   tokenInfo.ToSymbol,
		AmountIn:         tokenInfo.AmountIn,
		AmountOut:        tokenInfo.AmountOut,
		AmountInDecimal:  0, // Not used in sync service
		AmountOutDecimal: 0, // Not used in sync service
		TokenInPriceUSD:  0, // Not used in sync service
		TokenOutPriceUSD: 0, // Not used in sync service
		VolumeUSD:        s.calculateVolumeUSD(tokenInfo),
		Timestamp:        timestamp,
	}
}

// detectSwappedTokens analyzes transaction to detect actual tokens being swapped
func (s *NewAggregatorSyncService) detectSwappedTokens(txHash, userAddress string) (*TokenSwapInfo, error) {
	// Get transaction receipt to analyze logs
	receipt, err := s.etherscanAPI.GetTransactionReceipt(txHash)
	if err != nil {
		return s.getDefaultTokenInfo(), fmt.Errorf("failed to get transaction receipt: %w", err)
	}

	// Extract unique token addresses from Transfer events
	tokenAddresses := s.extractTokenAddressesFromLogs(receipt.Result.Logs, userAddress)

	if len(tokenAddresses) == 0 {
		return s.getDefaultTokenInfo(), nil
	}

	// Get token information from GeckoTerminal (up to 30 addresses)
	tokensInfo, err := s.geckoTerminalAPI.GetTokensInfo(tokenAddresses)
	if err != nil {
		return s.getDefaultTokenInfo(), fmt.Errorf("failed to get tokens info: %w", err)
	}

	// Cache token info to database for future use
	s.cacheTokensInfo(tokensInfo)

	// Determine From and To tokens based on transfer patterns
	fromToken, toToken := s.determineSwapTokens(receipt.Result.Logs, userAddress, tokensInfo)

	// Extract amounts from transfer logs and internal transactions (for native HYPE)
	amountIn, amountOut := s.extractSwapAmounts(receipt.Result.Logs, userAddress, fromToken.Address, toToken.Address, txHash)

	return &TokenSwapInfo{
		FromToken:  fromToken.Address,
		ToToken:    toToken.Address,
		FromSymbol: fromToken.Symbol,
		ToSymbol:   toToken.Symbol,
		AmountIn:   amountIn,
		AmountOut:  amountOut,
	}, nil
}

// tokenTransferredByAggregator checks if aggregator sends out this token
func (s *NewAggregatorSyncService) tokenTransferredByAggregator(logs []dtos.TransactionReceiptLog, tokenAddr, aggregatorAddr string) bool {
	for _, log := range logs {
		if strings.ToLower(log.Topics[0]) == constants.ERC20_TRANSFER_TOPIC &&
			strings.ToLower(log.Address) == strings.ToLower(tokenAddr) &&
			len(log.Topics) >= 3 {

			from := s.decodeAddressFromTopic(log.Topics[1])
			if strings.ToLower(from) == aggregatorAddr {
				return true // Aggregator is sending this token
			}
		}
	}
	return false
}

// getDefaultTokenInfo returns default token info when detection fails
func (s *NewAggregatorSyncService) getDefaultTokenInfo() *TokenSwapInfo {
	return &TokenSwapInfo{
		FromToken:  constants.WHYPE_ADDRESS, // Use WHYPE for consistency
		ToToken:    "unknown",
		FromSymbol: "WHYPE",
		ToSymbol:   "Unknown",
		AmountIn:   "0",
		AmountOut:  "0",
	}
}

// extractTokenAddressesFromLogs extracts unique token addresses from transaction logs
func (s *NewAggregatorSyncService) extractTokenAddressesFromLogs(logs []dtos.TransactionReceiptLog, userAddress string) []string {
	addressSet := make(map[string]bool)
	var addresses []string

	for _, log := range logs {
		// Check if this is a Transfer event
		if len(log.Topics) > 0 && log.Topics[0] == constants.ERC20_TRANSFER_TOPIC {
			tokenAddress := strings.ToLower(log.Address)

			// Skip ETH (0x0000...)
			if tokenAddress != "0x0000000000000000000000000000000000000000" {
				if !addressSet[tokenAddress] {
					addressSet[tokenAddress] = true
					addresses = append(addresses, tokenAddress)
				}
			}
		}
	}

	return addresses
}

// extractSwapAmounts extracts swap amounts from transfer logs and internal transactions
func (s *NewAggregatorSyncService) extractSwapAmounts(logs []dtos.TransactionReceiptLog, userAddress, fromTokenAddress, toTokenAddress, txHash string) (string, string) {
	var amountIn, amountOut string = "0", "0"
	userAddr := strings.ToLower(userAddress)
	fromToken := strings.ToLower(fromTokenAddress)
	toToken := strings.ToLower(toTokenAddress)

	fmt.Printf("🔍 Extracting amounts for user=%s, from=%s, to=%s\n", userAddr, fromToken, toToken)

	for _, log := range logs {
		// Check if this is a Transfer event
		if len(log.Topics) < 3 || log.Topics[0] != constants.ERC20_TRANSFER_TOPIC {
			continue
		}

		tokenAddress := strings.ToLower(log.Address)
		fromAddr := s.decodeAddressFromTopic(log.Topics[1])
		toAddr := s.decodeAddressFromTopic(log.Topics[2])
		amount := s.decodeAmountFromData(log.Data)

		// AmountIn: User sends FROM token
		if tokenAddress == fromToken && fromAddr == userAddr {
			amountIn = amount
			fmt.Printf("✅ AmountIn found: %s %s\n", amount, fromToken)
		}

		// AmountOut: Multiple strategies to find output amount
		if tokenAddress == toToken {
			// Strategy 1: User receives TO token directly
			if toAddr == userAddr {
				amountOut = amount
				fmt.Printf("✅ AmountOut (direct): %s %s\n", amount, toToken)
			}
			// Strategy 2: Aggregator sends TO token to anyone (final output)
			// Look for the largest transfer of TO token from aggregator
			if fromAddr == strings.ToLower(constants.AGGREGATOR_ADDRESS) && amountOut == "0" {
				amountOut = amount
				fmt.Printf("✅ AmountOut (via aggregator): %s %s\n", amount, toToken)
			}
		}
	}

	// Special case: If TO token is native HYPE (0x0000...) or WHYPE, extract amount from internal transactions
	if (toToken == "0x0000000000000000000000000000000000000000" || toToken == constants.NATIVE_HYPE ||
		toToken == constants.WHYPE_ADDRESS) && amountOut == "0" {
		fmt.Printf("🔍 Extracting HYPE/WHYPE amount from internal transactions...\n")
		hyeAmount, err := s.extractHYPEAmountFromInternalTx(txHash, userAddr)
		if err == nil && hyeAmount != "0" {
			amountOut = hyeAmount
			fmt.Printf("✅ AmountOut (HYPE from internal tx): %s HYPE/WHYPE\n", amountOut)
		}
	}

	fmt.Printf("🎯 Final amounts: AmountIn=%s, AmountOut=%s\n", amountIn, amountOut)
	return amountIn, amountOut
}

// extractHYPEAmountFromInternalTx extracts HYPE amount user receives from internal transactions
func (s *NewAggregatorSyncService) extractHYPEAmountFromInternalTx(txHash, userAddress string) (string, error) {
	userAddr := strings.ToLower(userAddress)

	// Get transaction details first
	txDetails, err := s.etherscanAPI.GetTransactionDetails(txHash)
	if err != nil {
		return "0", fmt.Errorf("failed to get transaction details: %w", err)
	}

	// Check if transaction has direct value transfer (native HYPE transfer)
	if txDetails.Result.Value != "" && txDetails.Result.Value != "0" {
		// Check if user is the recipient
		if strings.ToLower(txDetails.Result.To) == userAddr {
			fmt.Printf("✅ User receives HYPE directly: %s\n", txDetails.Result.Value)
			return txDetails.Result.Value, nil
		}
	}

	// Get the block number for internal transaction lookup
	blockNumber, err := strconv.ParseInt(txDetails.Result.BlockNumber, 0, 64)
	if err != nil {
		return "0", fmt.Errorf("failed to parse block number: %w", err)
	}

	// Get internal transactions for the same block to find transfers to user
	fmt.Printf("🔍 Checking internal transactions in block %d for HYPE transfers to user...\n", blockNumber)
	internalTxs, err := s.etherscanAPI.GetInternalTransactions(constants.AGGREGATOR_ADDRESS, blockNumber, blockNumber)
	if err != nil {
		fmt.Printf("⚠️ Failed to get internal transactions: %v - trying with aggregator address\n", err)

		// Alternative: Try to get all internal transactions by querying with user address
		// This is a fallback approach since we need to find HYPE sent TO the user
		return "0", nil
	}

	// Look for internal transactions in the same txHash that send HYPE to user
	for _, internalTx := range internalTxs.Result {
		if strings.EqualFold(internalTx.Hash, txHash) &&
			strings.ToLower(internalTx.To) == userAddr &&
			internalTx.Value != "" && internalTx.Value != "0" &&
			internalTx.IsError == "0" {

			fmt.Printf("✅ Found internal HYPE transfer to user: %s HYPE (from %s)\n",
				internalTx.Value, s.maskAddress(internalTx.From))
			return internalTx.Value, nil
		}
	}

	fmt.Printf("ℹ️ No internal HYPE transfers found to user in tx %s\n", txHash)
	return "0", nil
}

// maskAddress masks address for logging (shows first 4 and last 4 chars)
func (s *NewAggregatorSyncService) maskAddress(addr string) string {
	if len(addr) <= 8 {
		return "****"
	}
	return addr[:6] + "****" + addr[len(addr)-4:]
}

// decodeAddressFromTopic decodes address from 32-byte topic
func (s *NewAggregatorSyncService) decodeAddressFromTopic(topic string) string {
	if len(topic) < 42 {
		return ""
	}
	// Remove 0x prefix and take last 40 characters (20 bytes = 40 hex chars)
	topic = strings.TrimPrefix(topic, "0x")
	if len(topic) >= 40 {
		return "0x" + strings.ToLower(topic[len(topic)-40:])
	}
	return ""
}

// decodeAmountFromData decodes amount from hex data
func (s *NewAggregatorSyncService) decodeAmountFromData(data string) string {
	if len(data) < 2 {
		return "0"
	}

	// Remove 0x prefix
	data = strings.TrimPrefix(data, "0x")

	// Convert hex to decimal string
	if amount, err := strconv.ParseUint(data, 16, 64); err == nil {
		return fmt.Sprintf("%d", amount)
	}

	return "0"
}

// determineSwapTokens determines which tokens are FROM and TO based on transfer patterns
func (s *NewAggregatorSyncService) determineSwapTokens(logs []dtos.TransactionReceiptLog, userAddress string, tokensInfo map[string]*api.TokenInfo) (*api.TokenInfo, *api.TokenInfo) {
	// Default tokens for HyperEVM chain
	unknownToken := &api.TokenInfo{
		Address: "unknown",
		Symbol:  "Unknown",
		Name:    "Unknown Token",
	}

	// Find tokens involved in transfers with the user
	userTransfers := s.findUserTransfers(logs, userAddress)

	// Calculate net transfers for all tokens in transaction
	netTransfers := s.calculateNetTransfers(logs)

	// Debug: log transfer patterns
	for tokenAddr, transfers := range userTransfers {
		fmt.Printf("🔍 Token %s: Sends=%d, Receives=%d\n", tokenAddr, transfers.UserSends, transfers.UserReceives)
	}

	// Debug: log net transfers for all tokens
	fmt.Printf("📊 Net transfers in transaction:\n")
	for tokenAddr, netAmount := range netTransfers {
		if tokenInfo, exists := tokensInfo[tokenAddr]; exists {
			fmt.Printf("  %s (%s): %s\n", tokenInfo.Symbol, tokenAddr, netAmount)
		} else {
			fmt.Printf("  Unknown (%s): %s\n", tokenAddr, netAmount)
		}
	}

	var fromToken, toToken *api.TokenInfo

	// Analyze transfer patterns to determine swap direction
	for tokenAddr, transfers := range userTransfers {
		tokenInfo := tokensInfo[tokenAddr]
		if tokenInfo == nil {
			continue
		}

		// FROM token: user sends this token (UserSends > 0)
		if transfers.UserSends > 0 && fromToken == nil {
			fromToken = tokenInfo
			fmt.Printf("🟢 FROM token detected: %s (%s)\n", tokenInfo.Symbol, tokenAddr)
		}
	}

	// TO token: Priority 1 - find token that USER RECEIVES (most accurate)
	for tokenAddr, transfers := range userTransfers {
		tokenInfo := tokensInfo[tokenAddr]
		if tokenInfo == nil {
			continue
		}

		if fromToken != nil && tokenAddr == fromToken.Address {
			continue // Skip FROM token
		}

		// TO token: user receives this token (UserReceives > 0)
		if transfers.UserReceives > 0 {
			toToken = tokenInfo
			fmt.Printf("🟡 TO token detected: %s (%s) - user receives directly\n", tokenInfo.Symbol, tokenAddr)
			break
		}
	}

	// Priority 2: If user doesn't receive directly, check aggregator sends
	if toToken == nil {
		aggregatorAddr := strings.ToLower(constants.AGGREGATOR_ADDRESS)

		for tokenAddr, tokenInfo := range tokensInfo {
			if fromToken != nil && tokenAddr == fromToken.Address {
				continue // Skip FROM token
			}

			// Check if aggregator sends this token (indicates TO token)
			if s.tokenTransferredByAggregator(logs, tokenAddr, aggregatorAddr) {
				toToken = tokenInfo
				fmt.Printf("🟡 TO token detected: %s (%s) - sent by aggregator\n", tokenInfo.Symbol, tokenAddr)
				break
			}
		}
	}

	// Priority 4: Check if this is a native HYPE swap (no ERC-20 TO token found)
	if toToken == nil && fromToken != nil {
		// If user sends ERC-20 but no ERC-20 TO token detected, likely native HYPE swap
		fmt.Printf("🟡 No ERC-20 TO token found, checking for native HYPE swap...\n")

		// Return WHYPE as TO token for consistency (instead of native HYPE)
		toToken = &api.TokenInfo{
			Address: constants.WHYPE_ADDRESS,
			Symbol:  "WHYPE",
			Name:    "Wrapped HYPE",
		}
		fmt.Printf("🟡 TO token detected: %s (%s) - native token swap (stored as WHYPE)\n", toToken.Symbol, toToken.Address)
	}

	// If still not found, use fallback logic
	if fromToken == nil || toToken == nil {
		var availableTokens []*api.TokenInfo
		for _, tokenInfo := range tokensInfo {
			availableTokens = append(availableTokens, tokenInfo)
		}

		if len(availableTokens) >= 2 {
			if fromToken == nil {
				fromToken = availableTokens[0]
			}
			if toToken == nil {
				toToken = availableTokens[1]
			}
		}
	}

	// Set defaults if still not found
	if fromToken == nil {
		// Use WHYPE instead of native HYPE for consistency
		fromToken = &api.TokenInfo{
			Address: constants.WHYPE_ADDRESS,
			Symbol:  "WHYPE",
			Name:    "Wrapped HYPE",
		}
	}
	if toToken == nil {
		if len(tokensInfo) > 0 {
			// Use first available token that's not fromToken
			for _, tokenInfo := range tokensInfo {
				if tokenInfo.Address != fromToken.Address {
					toToken = tokenInfo
					break
				}
			}
		}
		if toToken == nil {
			toToken = unknownToken
		}
	}

	// FINAL CONSISTENCY CHECK: Convert any remaining native HYPE to WHYPE
	if fromToken.Address == "0x0000000000000000000000000000000000000000" || fromToken.Address == constants.NATIVE_HYPE {
		fromToken = &api.TokenInfo{
			Address: constants.WHYPE_ADDRESS,
			Symbol:  "WHYPE",
			Name:    "Wrapped HYPE",
		}
	}
	if toToken.Address == "0x0000000000000000000000000000000000000000" || toToken.Address == constants.NATIVE_HYPE {
		toToken = &api.TokenInfo{
			Address: constants.WHYPE_ADDRESS,
			Symbol:  "WHYPE",
			Name:    "Wrapped HYPE",
		}
	}

	return fromToken, toToken
}

// TokenTransferPattern represents transfer patterns for a token
type TokenTransferPattern struct {
	UserSends    int
	UserReceives int
}

// findUserTransfers analyzes transfer logs to find user's transfer patterns
func (s *NewAggregatorSyncService) findUserTransfers(logs []dtos.TransactionReceiptLog, userAddress string) map[string]*TokenTransferPattern {
	userAddr := strings.ToLower(userAddress)
	patterns := make(map[string]*TokenTransferPattern)

	fmt.Printf("🔎 Looking for transfers involving user: %s\n", userAddr)

	for _, log := range logs {
		if len(log.Topics) < 3 || log.Topics[0] != constants.ERC20_TRANSFER_TOPIC {
			continue
		}

		tokenAddress := strings.ToLower(log.Address)
		fromAddr := s.decodeAddressFromTopic(log.Topics[1])
		toAddr := s.decodeAddressFromTopic(log.Topics[2])

		fmt.Printf("📝 Transfer: Token=%s, From=%s, To=%s\n", tokenAddress, fromAddr, toAddr)

		if patterns[tokenAddress] == nil {
			patterns[tokenAddress] = &TokenTransferPattern{}
		}

		// Check if user is involved in this transfer
		if fromAddr == userAddr {
			patterns[tokenAddress].UserSends++
			fmt.Printf("✅ User SENDS %s\n", tokenAddress)
		}
		if toAddr == userAddr {
			patterns[tokenAddress].UserReceives++
			fmt.Printf("✅ User RECEIVES %s\n", tokenAddress)
		}
	}

	return patterns
}

// calculateNetTransfers calculates net transfer amounts for all tokens in transaction
func (s *NewAggregatorSyncService) calculateNetTransfers(logs []dtos.TransactionReceiptLog) map[string]string {
	transfers := make(map[string]map[string]int64) // token -> address -> amount

	for _, log := range logs {
		if len(log.Topics) < 3 || log.Topics[0] != constants.ERC20_TRANSFER_TOPIC {
			continue
		}

		tokenAddress := strings.ToLower(log.Address)
		fromAddr := s.decodeAddressFromTopic(log.Topics[1])
		toAddr := s.decodeAddressFromTopic(log.Topics[2])
		amountStr := s.decodeAmountFromData(log.Data)

		// Parse amount
		amount, err := strconv.ParseInt(amountStr, 10, 64)
		if err != nil {
			continue
		}

		// Initialize maps if needed
		if transfers[tokenAddress] == nil {
			transfers[tokenAddress] = make(map[string]int64)
		}

		// Update balances: subtract from sender, add to receiver
		if fromAddr != "0x0000000000000000000000000000000000000000" {
			transfers[tokenAddress][fromAddr] -= amount
		}
		if toAddr != "0x0000000000000000000000000000000000000000" {
			transfers[tokenAddress][toAddr] += amount
		}
	}

	// Calculate net transfers (sum of all balance changes for each token)
	netTransfers := make(map[string]string)
	for tokenAddr, balances := range transfers {
		var netAmount int64 = 0
		for _, balance := range balances {
			netAmount += balance
		}
		netTransfers[tokenAddr] = fmt.Sprintf("%d", netAmount)
	}

	return netTransfers
}

// cacheTokensInfo saves token information to database for future use
func (s *NewAggregatorSyncService) cacheTokensInfo(tokensInfo map[string]*api.TokenInfo) {
	for _, tokenInfo := range tokensInfo {
		// Check if token already exists in database
		var existingToken models.TokenInfo
		result := s.db.Where("address = ?", tokenInfo.Address).First(&existingToken)

		if result.Error == nil {
			// Update existing token info (fields except price)
			s.db.Model(&existingToken).Updates(map[string]interface{}{
				"symbol":   tokenInfo.Symbol,
				"name":     tokenInfo.Name,
				"decimals": tokenInfo.Decimals,
			})

			// Update price separately (column name mismatch with struct field)
			s.db.Model(&existingToken).UpdateColumn("price_usd", tokenInfo.PriceUSD)
		} else {
			// Create new token info
			newToken := models.TokenInfo{
				Address:  tokenInfo.Address,
				Symbol:   tokenInfo.Symbol,
				Name:     tokenInfo.Name,
				Decimals: tokenInfo.Decimals,
			}
			s.db.Create(&newToken)

			// Update price separately after creation
			s.db.Model(&newToken).UpdateColumn("price_usd", tokenInfo.PriceUSD)
		}
	}
}

// isValidFeePayment checks if internal transaction is a valid fee payment
func (s *NewAggregatorSyncService) isValidFeePayment(internalTx dtos.InternalTransaction) bool {
	// Check conditions:
	// 1. From aggregator address
	// 2. To fee recipient
	// 3. Status success (isError = "0")

	isFromAggregator := strings.EqualFold(internalTx.From, constants.AGGREGATOR_ADDRESS)
	isToFeeRecipient := strings.EqualFold(internalTx.To, constants.FEE_RECIPIENT)
	isSuccess := internalTx.IsError == "0"

	return isFromAggregator && isToFeeRecipient && isSuccess
}

// createSwapFromFeePayment creates swap transaction DTO from fee payment
func (s *NewAggregatorSyncService) createSwapFromFeePayment(internalTx dtos.InternalTransaction, userAddress string, tokenInfo *TokenSwapInfo) *dtos.SwapTransactionDTO {
	blockNum, _ := strconv.ParseInt(internalTx.BlockNumber, 10, 64)
	timestamp, _ := strconv.ParseInt(internalTx.TimeStamp, 10, 64)

	return &dtos.SwapTransactionDTO{
		Hash:             internalTx.Hash,
		BlockNumber:      blockNum,
		UserAddress:      userAddress,
		DEXAddress:       constants.AGGREGATOR_ADDRESS,
		DEXName:          constants.AGGREGATOR_NAME,
		TokenInAddress:   tokenInfo.FromToken,
		TokenOutAddress:  tokenInfo.ToToken,
		TokenInSymbol:    tokenInfo.FromSymbol,
		TokenOutSymbol:   tokenInfo.ToSymbol,
		AmountIn:         tokenInfo.AmountIn,
		AmountOut:        tokenInfo.AmountOut,
		AmountInDecimal:  0, // Not used in sync service
		AmountOutDecimal: 0, // Not used in sync service
		TokenInPriceUSD:  0, // Not used in sync service
		TokenOutPriceUSD: 0, // Not used in sync service
		VolumeUSD:        s.calculateVolumeUSD(tokenInfo),
		Timestamp:        timestamp, // Use Unix timestamp directly
	}
}

// calculateVolumeUSD calculates volume in USD using token prices or stablecoin assumption
func (s *NewAggregatorSyncService) calculateVolumeUSD(tokenInfo *TokenSwapInfo) float64 {
	// Try FROM token first
	if tokenInfo.AmountIn != "0" && tokenInfo.FromToken != "" {
		if volume := s.calculateTokenVolume(tokenInfo.FromToken, tokenInfo.FromSymbol, tokenInfo.AmountIn, "FROM"); volume > 0 {
			return volume
		}
	}

	// Try TO token if FROM failed
	if tokenInfo.AmountOut != "0" && tokenInfo.ToToken != "" {
		if volume := s.calculateTokenVolume(tokenInfo.ToToken, tokenInfo.ToSymbol, tokenInfo.AmountOut, "TO"); volume > 0 {
			return volume
		}
	}

	return 0.0
}

// calculateTokenVolume calculates volume for a single token using fresh price data
func (s *NewAggregatorSyncService) calculateTokenVolume(tokenAddress, symbol, amountStr, direction string) float64 {
	decimals := s.getTokenDecimalsWithFallback(tokenAddress, symbol)
	amount := s.parseTokenAmountWithDecimals(amountStr, decimals)

	// Priority 1: Use fresh price from cache/API
	price := s.getTokenPrice(tokenAddress)
	if price > 0 {
		volume := amount * price
		fmt.Printf("💰 Volume from %s token %s: $%.6f (amount=%.6f × price=$%.6f)\n",
			direction, symbol, volume, amount, price)
		return volume
	}

	// Priority 2: Stablecoin assumption
	if strings.Contains(strings.ToUpper(symbol), "USD") {
		fmt.Printf("💰 Volume from %s stablecoin %s: $%.6f\n", direction, symbol, amount)
		return amount
	}

	return 0.0
}

// getTokenDecimalsWithFallback gets decimals with cache refresh if needed
func (s *NewAggregatorSyncService) getTokenDecimalsWithFallback(tokenAddress, symbol string) int {
	// Special case: Native HYPE or WHYPE - normalize to WHYPE for consistency
	actualTokenAddress := tokenAddress
	if tokenAddress == constants.NATIVE_HYPE || tokenAddress == "0x0000000000000000000000000000000000000000" ||
		strings.ToUpper(symbol) == "HYPE" {
		actualTokenAddress = constants.WHYPE_ADDRESS
		fmt.Printf("🔢 Native HYPE detected, using WHYPE decimals (18)\n")
		return 18
	}
	if actualTokenAddress == constants.WHYPE_ADDRESS || strings.ToUpper(symbol) == "WHYPE" {
		fmt.Printf("🔢 WHYPE detected (%s), using 18 decimals\n", symbol)
		return 18
	}

	// First try database using actual token address
	var tokenInfo models.TokenInfo
	result := s.db.Where("address = ?", strings.ToLower(actualTokenAddress)).First(&tokenInfo)

	if result.Error == nil && tokenInfo.Decimals > 0 {
		// Check if cache is fresh (within 1 minute)
		now := time.Now().UnixMilli()
		timeSinceUpdate := time.Duration(now-tokenInfo.LastUpdated) * time.Millisecond

		if timeSinceUpdate <= 1*time.Minute {
			return tokenInfo.Decimals
		}

		// Cache is stale, refresh from GeckoTerminal
		s.refreshTokenPrice(actualTokenAddress) // This also updates decimals in DB

		// Use old decimals as fallback if refresh didn't update decimals
		if tokenInfo.Decimals > 0 {
			return tokenInfo.Decimals
		}
	}

	// Symbol-based fallback for common stablecoins
	symbolUpper := strings.ToUpper(symbol)
	if strings.Contains(symbolUpper, "USDT") || strings.Contains(symbolUpper, "USD₮") {
		return 6
	}
	if strings.Contains(symbolUpper, "USDC") || strings.Contains(symbolUpper, "USDHL") {
		return 6
	}

	// Default to 18 for others
	return 18
}

// parseTokenAmountWithDecimals converts token amount string to float with specific decimals
func (s *NewAggregatorSyncService) parseTokenAmountWithDecimals(value string, decimals int) float64 {
	var amount float64
	var err error

	// Handle hex values (like 0x38d7ea4c68000)
	if strings.HasPrefix(value, "0x") {
		// Parse hex to uint64 first
		if hexVal, hexErr := strconv.ParseUint(value, 0, 64); hexErr == nil {
			amount = float64(hexVal)
		} else {
			fmt.Printf("⚠️ Failed to parse hex value %s: %v\n", value, hexErr)
			return 0.0
		}
	} else {
		// Parse decimal string
		if amount, err = strconv.ParseFloat(value, 64); err != nil {
			fmt.Printf("⚠️ Failed to parse decimal value %s: %v\n", value, err)
			return 0.0
		}
	}

	divisor := math.Pow(10, float64(decimals))
	result := amount / divisor
	fmt.Printf("🔢 Parsed amount: %s → %.18f (decimals: %d)\n", value, result, decimals)
	return result
}

// updateUserTradingActivities aggregates swap data into hourly user activities
func (s *NewAggregatorSyncService) updateUserTradingActivities() error {
	// TODO: PERFORMANCE OPTIMIZATION
	// Current implementation processes ALL hours with data on each sync.
	// This works correctly but may not be efficient for large datasets.
	//
	// Future optimization strategies to consider:
	// 1. Incremental sync: Only process hours with new transactions since last sync
	//    - Track last_processed_timestamp in sync_status table
	//    - Query: WHERE created_at > last_processed_timestamp
	// 2. TxHash-based detection: Track processed transaction hashes
	//    - Add processed_tx_hashes field to UserTradingActivity model
	//    - Only process missing transactions
	// 3. Checkpoint-based processing: Track last_processed_tx_id
	//    - Simple incremental approach using auto-increment ID
	//
	// Current trade-off: Correctness over efficiency (safe approach)

	// Find all hours with swap transaction data
	type HourData struct {
		Hour int64 `gorm:"column:hour"`
	}
	var hoursWithData []HourData
	err := s.db.Raw(`
		SELECT DISTINCT (timestamp - timestamp % 3600) as hour
		FROM swap_transactions
		ORDER BY hour
	`).Scan(&hoursWithData).Error

	if err != nil {
		return fmt.Errorf("failed to find hours with data: %w", err)
	}

	if len(hoursWithData) == 0 {
		return nil
	}

	// Process each hour with data (recalculate aggregated data)
	for _, hourData := range hoursWithData {
		err := s.processHourlyData(hourData.Hour)
		if err != nil {
			t := time.Unix(hourData.Hour, 0)
			return fmt.Errorf("failed to process hour %s: %w", t.Format("2006-01-02 15:04"), err)
		}
	}

	return nil
}

// processHourlyData processes trading data for a specific hour
func (s *NewAggregatorSyncService) processHourlyData(hourTimestamp int64) error {
	// Query this hour's swaps grouped by user
	type UserHourlyStats struct {
		UserAddress      string  `gorm:"column:user_address"`
		TransactionCount int     `gorm:"column:transaction_count"`
		TotalVolumeUSD   float64 `gorm:"column:total_volume_usd"`
		UniqueTokens     int     `gorm:"column:unique_tokens"`
	}

	var userStats []UserHourlyStats
	err := s.db.Raw(`
		SELECT
			user_address,
			COUNT(*) as transaction_count,
			COALESCE(SUM(volume_usd), 0) as total_volume_usd,
			(
				SELECT COUNT(DISTINCT token) FROM (
					SELECT from_token as token FROM swap_transactions st2
					WHERE st2.user_address = st.user_address
					  AND st2.timestamp >= ? AND st2.timestamp < ?
					UNION
					SELECT to_token as token FROM swap_transactions st3
					WHERE st3.user_address = st.user_address
					  AND st3.timestamp >= ? AND st3.timestamp < ?
				) unique_tokens_subquery
			) as unique_tokens
		FROM swap_transactions st
		WHERE timestamp >= ? AND timestamp < ?
		GROUP BY user_address
	`, hourTimestamp, hourTimestamp+3600, hourTimestamp, hourTimestamp+3600, hourTimestamp, hourTimestamp+3600).Scan(&userStats).Error

	if err != nil {
		t := time.Unix(hourTimestamp, 0)
		return fmt.Errorf("failed to query user stats for hour %s: %w", t.Format("2006-01-02 15:04"), err)
	}

	// Collect all activities for bulk upsert
	var activities []models.UserTradingActivity
	for _, stat := range userStats {
		// Calculate points
		volumePoints := int(stat.TotalVolumeUSD * 0.1)   // 0.1 pts per $1
		transactionPoints := stat.TransactionCount * 100 // 100 pts per tx
		tokenPoints := stat.UniqueTokens * 25            // 25 pts per unique token
		totalPoints := volumePoints + transactionPoints + tokenPoints

		activity := models.UserTradingActivity{
			Address:           stat.UserAddress,
			Hour:              hourTimestamp,
			TotalVolumeUSD:    stat.TotalVolumeUSD,
			TransactionCount:  stat.TransactionCount,
			UniqueTokens:      stat.UniqueTokens,
			Points:            totalPoints,
			VolumePoints:      volumePoints,
			TransactionPoints: transactionPoints,
			TokenPoints:       tokenPoints,
		}

		activities = append(activities, activity)
	}

	// Bulk upsert using raw SQL with ON CONFLICT for better performance
	if len(activities) > 0 {
		err := s.bulkUpsertActivities(activities)
		if err != nil {
			t := time.Unix(hourTimestamp, 0)
			return fmt.Errorf("failed to bulk upsert activities for hour %s: %w", t.Format("2006-01-02 15:04"), err)
		}
	}

	return nil
}

// bulkUpsertActivities performs bulk upsert of user trading activities using ON CONFLICT
// This optimizes from N individual FirstOrCreate calls to 1 bulk operation per hour.
// PERFORMANCE: Uses PostgreSQL's ON CONFLICT for atomic upserts with conditional updates
func (s *NewAggregatorSyncService) bulkUpsertActivities(activities []models.UserTradingActivity) error {
	if len(activities) == 0 {
		return nil
	}

	// Build the bulk insert query with ON CONFLICT
	query := `
		INSERT INTO user_trading_activities
		(address, hour, total_volume_usd, transaction_count, unique_tokens, points,
		 volume_points, transaction_points, token_points, last_updated, created_at)
		VALUES %s
		ON CONFLICT (address, hour)
		DO UPDATE SET
			total_volume_usd = EXCLUDED.total_volume_usd,
			transaction_count = EXCLUDED.transaction_count,
			unique_tokens = EXCLUDED.unique_tokens,
			points = EXCLUDED.points,
			volume_points = EXCLUDED.volume_points,
			transaction_points = EXCLUDED.transaction_points,
			token_points = EXCLUDED.token_points,
			last_updated = EXCLUDED.last_updated
		WHERE
			user_trading_activities.total_volume_usd != EXCLUDED.total_volume_usd OR
			user_trading_activities.transaction_count != EXCLUDED.transaction_count OR
			user_trading_activities.unique_tokens != EXCLUDED.unique_tokens OR
			user_trading_activities.points != EXCLUDED.points`

	// Build values placeholders and collect arguments
	var valuePlaceholders []string
	var args []interface{}
	currentTime := time.Now().UnixMilli()

	for i, activity := range activities {
		placeholder := fmt.Sprintf("($%d, $%d, $%d, $%d, $%d, $%d, $%d, $%d, $%d, $%d, $%d)",
			i*11+1, i*11+2, i*11+3, i*11+4, i*11+5, i*11+6, i*11+7, i*11+8, i*11+9, i*11+10, i*11+11)
		valuePlaceholders = append(valuePlaceholders, placeholder)

		args = append(args,
			activity.Address,
			activity.Hour,
			activity.TotalVolumeUSD,
			activity.TransactionCount,
			activity.UniqueTokens,
			activity.Points,
			activity.VolumePoints,
			activity.TransactionPoints,
			activity.TokenPoints,
			currentTime, // last_updated
			currentTime, // created_at
		)
	}

	// Execute the bulk upsert
	finalQuery := fmt.Sprintf(query, strings.Join(valuePlaceholders, ", "))
	result := s.db.Exec(finalQuery, args...)

	return result.Error
}

// createDatabaseSwap creates database swap record with decimal amounts and token prices
func (s *NewAggregatorSyncService) createDatabaseSwap(swap *dtos.SwapTransactionDTO, tokenInfo *TokenSwapInfo) *models.SwapTransaction {
	// Calculate decimal amounts
	fromDecimals := s.getTokenDecimalsWithFallback(tokenInfo.FromToken, tokenInfo.FromSymbol)
	toDecimals := s.getTokenDecimalsWithFallback(tokenInfo.ToToken, tokenInfo.ToSymbol)

	amountInDecimal := s.parseTokenAmountWithDecimals(tokenInfo.AmountIn, fromDecimals)
	amountOutDecimal := s.parseTokenAmountWithDecimals(tokenInfo.AmountOut, toDecimals)

	// Get token prices (with cache refresh logic)
	fromTokenPrice := s.getTokenPrice(tokenInfo.FromToken)
	toTokenPrice := s.getTokenPrice(tokenInfo.ToToken)

	// Calculate volume using the same price data to avoid redundant calls
	var volumeUSD float64
	if fromTokenPrice > 0 {
		volumeUSD = amountInDecimal * fromTokenPrice
	} else if toTokenPrice > 0 {
		volumeUSD = amountOutDecimal * toTokenPrice
	} else if strings.Contains(strings.ToUpper(tokenInfo.FromSymbol), "USD") {
		volumeUSD = amountInDecimal
	} else if strings.Contains(strings.ToUpper(tokenInfo.ToSymbol), "USD") {
		volumeUSD = amountOutDecimal
	}

	fmt.Printf("💾 Saving swap: %s %.6f → %s %.6f (FROM price=$%.6f, TO price=$%.6f, Volume=$%.6f)\n",
		tokenInfo.FromSymbol, amountInDecimal, tokenInfo.ToSymbol, amountOutDecimal,
		fromTokenPrice, toTokenPrice, volumeUSD)

	return &models.SwapTransaction{
		UserAddress:      swap.UserAddress,
		TxHash:           swap.Hash,
		BlockNumber:      swap.BlockNumber,
		Timestamp:        swap.Timestamp, // Already a Unix timestamp
		FromToken:        tokenInfo.FromToken,
		ToToken:          tokenInfo.ToToken,
		FromSymbol:       tokenInfo.FromSymbol,
		ToSymbol:         tokenInfo.ToSymbol,
		AmountIn:         tokenInfo.AmountIn,
		AmountOut:        tokenInfo.AmountOut,
		AmountInDecimal:  amountInDecimal,
		AmountOutDecimal: amountOutDecimal,
		FromTokenPrice:   fromTokenPrice,
		ToTokenPrice:     toTokenPrice,
		VolumeUSD:        volumeUSD,
		DEXRouter:        constants.AGGREGATOR_ADDRESS,
		DEXName:          constants.AGGREGATOR_NAME,
	}
}

// getTokenPrice gets token price with 1-minute cache refresh
func (s *NewAggregatorSyncService) getTokenPrice(tokenAddress string) float64 {
	// CONSISTENCY FIX: Map native HYPE to WHYPE price
	actualTokenAddress := tokenAddress
	if strings.ToLower(tokenAddress) == strings.ToLower(constants.NATIVE_HYPE) ||
		tokenAddress == "0x0000000000000000000000000000000000000000" {
		actualTokenAddress = constants.WHYPE_ADDRESS
		fmt.Printf("🔄 Price lookup: Native HYPE (%s) → WHYPE (%s)\n", tokenAddress, actualTokenAddress)
	}

	var tokenInfo models.TokenInfo
	result := s.db.Where("address = ?", strings.ToLower(actualTokenAddress)).First(&tokenInfo)

	// Check if token exists and is fresh (updated within 1 minute)
	if result.Error == nil {
		// Get price from the database field (need to use the column name due to struct field name mismatch)
		var price float64
		s.db.Model(&tokenInfo).Select("price_usd").Scan(&price)

		// Convert Unix timestamp (milliseconds) to time.Duration for freshness check
		now := time.Now().UnixMilli()
		timeSinceUpdate := time.Duration(now-tokenInfo.LastUpdated) * time.Millisecond

		if timeSinceUpdate <= 1*time.Minute && price > 0 {
			// Cache is fresh, use cached price
			return price
		}

		// Cache is stale, refresh from GeckoTerminal
		fmt.Printf("🔄 Token %s cache stale (%v old), refreshing from GeckoTerminal...\n",
			tokenAddress, timeSinceUpdate.Truncate(time.Second))

		updatedPrice := s.refreshTokenPrice(actualTokenAddress)
		if updatedPrice > 0 {
			return updatedPrice
		}

		// If refresh failed, use cached price as fallback
		return price
	}

	// Token not in database, fetch from GeckoTerminal
	fmt.Printf("🆕 Token %s not in cache, fetching from GeckoTerminal...\n", actualTokenAddress)
	return s.refreshTokenPrice(actualTokenAddress)
}

// refreshTokenPrice refreshes single token price from GeckoTerminal
func (s *NewAggregatorSyncService) refreshTokenPrice(tokenAddress string) float64 {
	// Use existing GetTokensInfo method (can handle single token)
	tokensInfo, err := s.geckoTerminalAPI.GetTokensInfo([]string{tokenAddress})
	if err != nil {
		fmt.Printf("❌ Failed to refresh token %s: %v\n", tokenAddress, err)
		return 0.0
	}

	// Update cache
	s.cacheTokensInfo(tokensInfo)

	// Return price
	if tokenInfo, exists := tokensInfo[strings.ToLower(tokenAddress)]; exists {
		fmt.Printf("✅ Refreshed token %s price: $%.6f\n", tokenAddress, tokenInfo.PriceUSD)
		return tokenInfo.PriceUSD
	}

	return 0.0
}

// batchValidateFeesInRange validates fee payments for multiple transactions in a block range
// This is much more efficient than validating each transaction individually
func (s *NewAggregatorSyncService) batchValidateFeesInRange(fromBlock, toBlock int64, txHashes []string) map[string]bool {
	results := make(map[string]bool)

	// Initialize all transactions as invalid
	for _, txHash := range txHashes {
		results[txHash] = false
	}

	fmt.Printf("🔍 Batch validating %d transactions for fee payments in blocks %d-%d...\n", len(txHashes), fromBlock, toBlock)

	// Build lookup sets for faster validation
	validTxHashes := make(map[string]bool)

	// Method 1: Check internal transactions (native HYPE fees) - Single API call
	fmt.Printf("📊 Checking internal transactions...\n")
	internalTxs, err := s.etherscanAPI.GetInternalTransactions(constants.FEE_RECIPIENT, fromBlock, toBlock)
	if err == nil {
		for _, internalTx := range internalTxs.Result {
			// Check if this internal tx is a valid fee payment
			if strings.EqualFold(internalTx.From, constants.AGGREGATOR_ADDRESS) &&
				strings.EqualFold(internalTx.To, constants.FEE_RECIPIENT) &&
				internalTx.IsError == "0" {
				validTxHashes[strings.ToLower(internalTx.Hash)] = true
			}
		}
		fmt.Printf("📊 Found %d valid internal fee transactions\n", len(validTxHashes))
	} else {
		fmt.Printf("⚠️ Failed to get internal transactions: %v\n", err)
	}

	// Method 2: Check token transfers (token fees) - Single API call
	fmt.Printf("📊 Checking token transfers...\n")
	tokenTransfers, err := s.etherscanAPI.GetTokenTransferEvents(constants.AGGREGATOR_ADDRESS, fromBlock, toBlock)
	if err == nil {
		tokenFeeCount := 0
		for _, transfer := range tokenTransfers.Result {
			// Check if this token transfer is a fee payment to fee recipient
			if strings.EqualFold(transfer.From, constants.AGGREGATOR_ADDRESS) &&
				strings.EqualFold(transfer.To, constants.FEE_RECIPIENT) {
				validTxHashes[strings.ToLower(transfer.Hash)] = true
				tokenFeeCount++
			}
		}
		fmt.Printf("📊 Found %d valid token fee transactions\n", tokenFeeCount)
	} else {
		fmt.Printf("⚠️ Failed to get token transfers: %v\n", err)
	}

	// Method 3: Check direct transactions to fee recipient
	// Note: This still requires individual API calls, but is much less frequent
	// Most fee payments are internal transactions or token transfers
	fmt.Printf("📊 Checking for remaining direct fee transactions...\n")
	directTxCount := 0
	for _, txHash := range txHashes {
		// Skip if already validated by previous methods
		if validTxHashes[strings.ToLower(txHash)] {
			continue
		}

		// Get transaction details to check if it's direct to fee recipient
		txDetails, err := s.etherscanAPI.GetTransactionDetails(txHash)
		if err == nil && strings.EqualFold(txDetails.Result.To, constants.FEE_RECIPIENT) {
			validTxHashes[strings.ToLower(txHash)] = true
			directTxCount++
		}
	}
	fmt.Printf("📊 Found %d direct fee transactions\n", directTxCount)

	// Update results based on validation
	validCount := 0
	for _, txHash := range txHashes {
		if validTxHashes[strings.ToLower(txHash)] {
			results[txHash] = true
			validCount++
		}
	}

	fmt.Printf("✅ Batch validation complete: %d/%d transactions have valid fee payments\n", validCount, len(txHashes))
	return results
}

// GetSyncStatus returns current sync status
func (s *NewAggregatorSyncService) GetSyncStatus(ctx context.Context) (*models.SyncStatus, error) {
	var syncStatus models.SyncStatus
	result := s.db.First(&syncStatus)
	if result.Error != nil {
		return nil, result.Error
	}
	return &syncStatus, nil
}
