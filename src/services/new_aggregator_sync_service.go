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

	// Step 4: Calculate sync range (limit to max 500 blocks per sync)
	fromBlock := syncStatus.LastSyncedBlock + 1
	toBlock := latestBlock
	if toBlock-fromBlock > 500 {
		toBlock = fromBlock + 500
	}

	if fromBlock > latestBlock {
		return nil // Already up to date
	}

	fmt.Printf("🔍 Syncing aggregator fee payments blocks %d to %d...\n", fromBlock, toBlock)

	// Step 5: Get internal transactions to fee recipient
	internalTxs, err := s.etherscanAPI.GetInternalTransactions(constants.FEE_RECIPIENT, fromBlock, toBlock)
	var swapsDetected int
	var errorMsg string

	if err != nil {
		// Skip processing but continue to update sync status
		errorMsg = fmt.Sprintf("Failed to get internal transactions: %v", err)
		fmt.Printf("⚠️ %s - skipping this range and continuing...\n", errorMsg)
		swapsDetected = 0
	} else {
		fmt.Printf("📊 Found %d internal transactions to fee recipient\n", len(internalTxs.Result))

		// Step 6: Process internal transactions to find valid fee payments
		swapsDetected = s.processInternalTransactions(internalTxs.Result)

		// Step 7: Update user trading activities
		err = s.updateUserTradingActivities()
		if err != nil {
			errorMsg = fmt.Sprintf("Failed to update user activities: %v", err)
			fmt.Printf("⚠️ %s - but continuing...\n", errorMsg)
		}
	}

	// Step 8: Update sync status
	transfersFound := 0
	if internalTxs != nil {
		transfersFound = len(internalTxs.Result)
	}

	s.db.Model(&syncStatus).Updates(map[string]interface{}{
		"last_synced_block": toBlock,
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
			fmt.Printf("❌ Failed to get parent transaction details for %s: %v\n", internalTx.Hash, err)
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
		FromToken:  "0x0000000000000000000000000000000000000000", // HYPE
		ToToken:    "unknown",
		FromSymbol: "HYPE",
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

	// Special case: If TO token is native HYPE (0x0000...), extract amount from internal transactions
	if toToken == "0x0000000000000000000000000000000000000000" && amountOut == "0" {
		fmt.Printf("🔍 Extracting HYPE amount from internal transactions...\n")
		hyeAmount, err := s.extractHYPEAmountFromInternalTx(txHash, userAddr)
		if err == nil && hyeAmount != "0" {
			amountOut = hyeAmount
			fmt.Printf("✅ AmountOut (HYPE from internal tx): %s HYPE\n", amountOut)
		}
	}

	fmt.Printf("🎯 Final amounts: AmountIn=%s, AmountOut=%s\n", amountIn, amountOut)
	return amountIn, amountOut
}

// extractHYPEAmountFromInternalTx extracts HYPE amount user receives from internal transactions
func (s *NewAggregatorSyncService) extractHYPEAmountFromInternalTx(txHash, userAddress string) (string, error) {
	// Get transaction details to access internal transactions
	txDetails, err := s.etherscanAPI.GetTransactionDetails(txHash)
	if err != nil {
		return "0", fmt.Errorf("failed to get transaction details: %w", err)
	}

	// Check if transaction has value (native HYPE transfer)
	if txDetails.Result.Value != "" && txDetails.Result.Value != "0" {
		// Check if user is the recipient
		if strings.ToLower(txDetails.Result.To) == strings.ToLower(userAddress) {
			fmt.Printf("✅ User receives HYPE directly: %s\n", txDetails.Result.Value)
			return txDetails.Result.Value, nil
		}
	}

	// TODO: Get internal transactions for this txHash to find HYPE transfers to user
	// For now, return 0 as we don't have internal tx API for specific transaction
	return "0", nil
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
	hypeToken := &api.TokenInfo{
		Address: "0x0000000000000000000000000000000000000000",
		Symbol:  "HYPE",
		Name:    "HyperEVM Native Token",
	}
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

		// Return HYPE as TO token
		toToken = &api.TokenInfo{
			Address: "0x0000000000000000000000000000000000000000",
			Symbol:  "HYPE",
			Name:    "HyperEVM Native Token",
		}
		fmt.Printf("🟡 TO token detected: %s (%s) - native token swap\n", toToken.Symbol, toToken.Address)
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
		fromToken = hypeToken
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
			// Update existing token info
			s.db.Model(&existingToken).Updates(models.TokenInfo{
				Symbol:   tokenInfo.Symbol,
				Name:     tokenInfo.Name,
				Decimals: tokenInfo.Decimals,
				PriceUSD: tokenInfo.PriceUSD,
			})
		} else {
			// Create new token info
			newToken := models.TokenInfo{
				Address:  tokenInfo.Address,
				Symbol:   tokenInfo.Symbol,
				Name:     tokenInfo.Name,
				Decimals: tokenInfo.Decimals,
				PriceUSD: tokenInfo.PriceUSD,
			}
			s.db.Create(&newToken)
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
		Hash:            internalTx.Hash,
		BlockNumber:     blockNum,
		UserAddress:     userAddress,
		DEXAddress:      constants.AGGREGATOR_ADDRESS,
		DEXName:         constants.AGGREGATOR_NAME,
		TokenInAddress:  tokenInfo.FromToken,
		TokenOutAddress: tokenInfo.ToToken,
		TokenInSymbol:   tokenInfo.FromSymbol,
		TokenOutSymbol:  tokenInfo.ToSymbol,
		AmountIn:        tokenInfo.AmountIn,
		AmountOut:       tokenInfo.AmountOut,
		VolumeUSD:       s.calculateVolumeUSD(tokenInfo),
		Timestamp:       timestamp, // Use Unix timestamp directly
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
	// First try database
	var tokenInfo models.TokenInfo
	result := s.db.Where("address = ?", strings.ToLower(tokenAddress)).First(&tokenInfo)

	if result.Error == nil && tokenInfo.Decimals > 0 {
		// Check if cache is fresh (within 1 minute)
		now := time.Now().UnixMilli()
		timeSinceUpdate := time.Duration(now-tokenInfo.LastUpdated) * time.Millisecond

		if timeSinceUpdate <= 1*time.Minute {
			return tokenInfo.Decimals
		}

		// Cache is stale, refresh from GeckoTerminal
		s.refreshTokenPrice(tokenAddress) // This also updates decimals in DB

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
	if amount, err := strconv.ParseFloat(value, 64); err == nil {
		divisor := math.Pow(10, float64(decimals))
		return amount / divisor
	}
	return 0.0
}

// updateUserTradingActivities aggregates swap data into hourly user activities
func (s *NewAggregatorSyncService) updateUserTradingActivities() error {
	// Find all unprocessed hours from swap_transactions
	type HourData struct {
		Hour int64 `gorm:"column:hour"`
	}
	var unprocessedHours []HourData
	err := s.db.Raw(`
		SELECT DISTINCT (timestamp - timestamp % 3600) as hour
		FROM swap_transactions 
		WHERE (timestamp - timestamp % 3600) NOT IN (
			SELECT DISTINCT hour FROM user_trading_activities
		)
		ORDER BY hour
	`).Scan(&unprocessedHours).Error

	if err != nil {
		return fmt.Errorf("failed to find unprocessed hours: %w", err)
	}

	if len(unprocessedHours) == 0 {
		return nil
	}

	// Process each unprocessed hour
	for _, hourData := range unprocessedHours {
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
			COUNT(DISTINCT from_token) + COUNT(DISTINCT to_token) as unique_tokens
		FROM swap_transactions 
		WHERE timestamp >= ? AND timestamp < ?
		GROUP BY user_address
	`, hourTimestamp, hourTimestamp+3600).Scan(&userStats).Error

	if err != nil {
		t := time.Unix(hourTimestamp, 0)
		return fmt.Errorf("failed to query user stats for hour %s: %w", t.Format("2006-01-02 15:04"), err)
	}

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

		// Use GORM's FirstOrCreate to handle duplicates
		s.db.Where("address = ? AND hour = ?", activity.Address, activity.Hour).
			Assign(map[string]interface{}{
				"total_volume_usd":   activity.TotalVolumeUSD,
				"transaction_count":  activity.TransactionCount,
				"unique_tokens":      activity.UniqueTokens,
				"points":             activity.Points,
				"volume_points":      activity.VolumePoints,
				"transaction_points": activity.TransactionPoints,
				"token_points":       activity.TokenPoints,
			}).FirstOrCreate(&activity)
	}

	return nil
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
	var tokenInfo models.TokenInfo
	result := s.db.Where("address = ?", strings.ToLower(tokenAddress)).First(&tokenInfo)

	// Check if token exists and is fresh (updated within 1 minute)
	if result.Error == nil {
		// Convert Unix timestamp (milliseconds) to time.Duration for freshness check
		now := time.Now().UnixMilli()
		timeSinceUpdate := time.Duration(now-tokenInfo.LastUpdated) * time.Millisecond

		if timeSinceUpdate <= 1*time.Minute {
			// Cache is fresh, use cached price
			return tokenInfo.PriceUSD
		}

		// Cache is stale, refresh from GeckoTerminal
		fmt.Printf("🔄 Token %s cache stale (%v old), refreshing from GeckoTerminal...\n",
			tokenAddress, timeSinceUpdate.Truncate(time.Second))

		updatedPrice := s.refreshTokenPrice(tokenAddress)
		if updatedPrice > 0 {
			return updatedPrice
		}

		// If refresh failed, use cached price as fallback
		return tokenInfo.PriceUSD
	}

	// Token not in database, fetch from GeckoTerminal
	fmt.Printf("🆕 Token %s not in cache, fetching from GeckoTerminal...\n", tokenAddress)
	return s.refreshTokenPrice(tokenAddress)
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

// GetSyncStatus returns current sync status
func (s *NewAggregatorSyncService) GetSyncStatus(ctx context.Context) (*models.SyncStatus, error) {
	var syncStatus models.SyncStatus
	result := s.db.First(&syncStatus)
	if result.Error != nil {
		return nil, result.Error
	}
	return &syncStatus, nil
}
