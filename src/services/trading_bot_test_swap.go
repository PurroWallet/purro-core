package service

import (
	"context"
	"fmt"
	"log"
	"math/big"
	"strconv"
	"strings"

	"github.com/purro-wallet/purro-core/src/constants"
	"github.com/purro-wallet/purro-core/src/dtos"
	"github.com/purro-wallet/purro-core/src/models"
)

// TestSwap performs a test swap with the specified parameters
func (s *TradingBotService) TestSwap(ctx context.Context, request dtos.TestSwapRequest) (*dtos.TestSwapResponse, error) {
	// Create response
	response := &dtos.TestSwapResponse{
		Success:      false,
		FromToken:    request.FromToken,
		ToToken:      request.ToToken,
		FeeRecipient: constants.FEE_RECIPIENT,
		FeeBips:      5, // 0.05% fee
	}

	// Validate wallet exists if specified
	if request.WalletID != "" {
		// Use specified wallet
		var wallet models.TradingWallet
		if err := s.db.Where("id = ?", request.WalletID).First(&wallet).Error; err != nil {
			return response, fmt.Errorf("wallet not found: %w", err)
		}
	} else {
		// Use root wallet address
		if s.rootWallet == nil {
			return response, fmt.Errorf("root wallet is not initialized")
		}
	}

	// Check if this is a wrap scenario (native HYPE to WHYPE) early
	isWrapScenario := request.FromToken == constants.NATIVE_HYPE && request.ToToken == constants.WHYPE_ADDRESS

	// Convert amount to big.Int
	amountInWei := new(big.Int)
	amountFloat := new(big.Float).SetFloat64(request.Amount)

	// Determine decimals based on token type
	if request.FromToken == constants.NATIVE_HYPE {
		// If HYPE (native token), multiply by 10^18
		amountFloat.Mul(amountFloat, new(big.Float).SetFloat64(1e18))
	} else {
		// For other tokens, we'd need to get decimals from token info
		// For simplicity, assuming ERC20 tokens with 18 decimals
		amountFloat.Mul(amountFloat, new(big.Float).SetFloat64(1e18))
	}
	amountFloat.Int(amountInWei)

	// Handle wrap scenario without calling API
	if isWrapScenario {
		response.Success = true
		response.FromAmount = amountInWei.String()
		response.ToAmount = amountInWei.String() // 1:1 ratio for wrapping
		response.Message = "Wrap route available (HYPE -> WHYPE)"

		// If execution is requested, execute the wrap
		if request.ExecuteSwap {
			wrapResponse, err := s.WrapHYPE(ctx, request.WalletID, request.Amount)
			if err != nil {
				response.Success = false
				response.Message = fmt.Sprintf("Failed to wrap HYPE: %v", err)
				return response, nil
			}
			return wrapResponse, nil
		}
		return response, nil
	}

	// Use Platform API instead of broken v2/route API (same as successful test script)
	log.Printf("🔄 Using Platform API for swap quote and execution")

	// If executeSwap is true, execute the swap using Platform API
	if request.ExecuteSwap {
		// Get wallet private key
		var privateKey string
		var err error

		if request.WalletID != "" {
			privateKey, err = s.GetWalletPrivateKey(ctx, request.WalletID)
			if err != nil {
				response.Success = false
				response.Message = fmt.Sprintf("Failed to get wallet private key: %v", err)
				return response, nil
			}

			// Get wallet object
			var wallet models.TradingWallet
			if err := s.db.Where("id = ?", request.WalletID).First(&wallet).Error; err != nil {
				response.Success = false
				response.Message = fmt.Sprintf("Failed to get wallet: %v", err)
				return response, nil
			}

			// Execute swap using Platform API (same approach as working test script)
			slippage := 1 // Default slippage
			platformResponse, err := s.liquidSwapSvc.ExecuteSwapFromPlatformQuote(ctx, request.FromToken, request.ToToken, request.Amount, slippage, &wallet, privateKey)
			if err != nil {
				response.Success = false
				response.Message = fmt.Sprintf("Failed to execute Platform API swap: %v", err)
				return response, nil
			}

			// Return the Platform API response directly
			return platformResponse, nil
		} else {
			// Use root wallet
			if s.rootWallet == nil {
				response.Success = false
				response.Message = "Root wallet is not initialized"
				return response, nil
			}

			privateKey, err = s.GetRootWalletPrivateKey(ctx)
			if err != nil {
				response.Success = false
				response.Message = fmt.Sprintf("Failed to get root wallet private key: %v", err)
				return response, nil
			}

			// Get real balance for root wallet
			realBalance, err := s.getRealHypeBalance(ctx, s.rootWallet.Address)
			if err != nil {
				return nil, fmt.Errorf("failed to get real balance for root wallet: %w", err)
			}
			
			// Convert root wallet to trading wallet format with real balance
			tradingWallet := &models.TradingWallet{
				Address: s.rootWallet.Address,
				Balance: realBalance,
			}

			// Execute swap using Platform API (same approach as working test script)
			slippage := 1 // Default slippage
			platformResponse, err := s.liquidSwapSvc.ExecuteSwapFromPlatformQuote(ctx, request.FromToken, request.ToToken, request.Amount, slippage, tradingWallet, privateKey)
			if err != nil {
				response.Success = false
				response.Message = fmt.Sprintf("Failed to execute Platform API swap: %v", err)
				return response, nil
			}

			// Return the Platform API response directly
			return platformResponse, nil
		}
	} else {
		// Get quote only using Platform API
		slippage := 1 // Default slippage
		quote, err := s.liquidSwapSvc.GetPlatformQuote(ctx, request.FromToken, request.ToToken, request.Amount, slippage)
		if err != nil {
			response.Message = fmt.Sprintf("Failed to get platform quote: %v", err)
			return response, nil
		}

		// Populate response with Platform API quote details
		response.Success = true
		response.FromAmount = quote.AmountIn
		response.ToAmount = quote.AmountOut
		response.AggregatorAddress = quote.Execution.To
		response.Message = fmt.Sprintf("Platform API quote - Price Impact: %s", quote.AveragePriceImpact)
		response.FeeRecipient = constants.FEE_RECIPIENT
		response.FeeBips = 50 // From Platform API
	}

	return response, nil
}

// WrapHYPE wraps native HYPE to WHYPE for a specific wallet
func (s *TradingBotService) WrapHYPE(ctx context.Context, walletID string, amount float64) (*dtos.TestSwapResponse, error) {
	response := &dtos.TestSwapResponse{
		Success: false,
		Message: "Failed to wrap HYPE",
	}

	// Convert amount to big.Int (HYPE has 18 decimals)
	amountInWei := new(big.Int)
	amountFloat := new(big.Float).SetFloat64(amount)
	amountFloat.Mul(amountFloat, new(big.Float).SetFloat64(1e18))
	amountFloat.Int(amountInWei)

	// Get wallet private key and object
	var privateKey string
	var err error
	var wallet models.TradingWallet

	if walletID != "" {
		privateKey, err = s.GetWalletPrivateKey(ctx, walletID)
		if err != nil {
			response.Message = fmt.Sprintf("Failed to get wallet private key: %v", err)
			return response, nil
		}

		if err := s.db.Where("id = ?", walletID).First(&wallet).Error; err != nil {
			response.Message = fmt.Sprintf("Failed to get wallet: %v", err)
			return response, nil
		}
	} else {
		// Use root wallet
		if s.rootWallet == nil {
			response.Message = "Root wallet is not initialized"
			return response, nil
		}

		privateKey, err = s.GetRootWalletPrivateKey(ctx)
		if err != nil {
			response.Message = fmt.Sprintf("Failed to get root wallet private key: %v", err)
			return response, nil
		}

		// Get real balance for root wallet
		realBalance, err := s.getRealHypeBalance(ctx, s.rootWallet.Address)
		if err != nil {
			response.Message = fmt.Sprintf("Failed to get real balance for root wallet: %v", err)
			return response, nil
		}

		wallet = models.TradingWallet{
			Address: s.rootWallet.Address,
			Balance: realBalance,
		}
	}

	// Execute wrap
	txHash, err := s.liquidSwapSvc.WrapHYPE(ctx, &wallet, privateKey, amountInWei)
	if err != nil {
		response.Message = fmt.Sprintf("Failed to wrap HYPE: %v", err)
		return response, nil
	}

	response.Success = true
	response.TxHash = txHash
	response.FromToken = constants.NATIVE_HYPE // Native HYPE
	response.ToToken = constants.WHYPE_ADDRESS // WHYPE
	response.FromAmount = amountInWei.String()
	response.ToAmount = amountInWei.String() // 1:1 ratio
	response.Message = "HYPE successfully wrapped to WHYPE. Check explorer for confirmation."

	return response, nil
}

// ExecuteSwapTransaction executes a swap transaction using transaction data from frontend
func (s *TradingBotService) ExecuteSwapTransaction(ctx context.Context, txData dtos.SwapTransactionData, walletID string) (*dtos.TestSwapResponse, error) {
	response := &dtos.TestSwapResponse{
		Success: false,
		Message: "Failed to execute swap transaction",
	}

	// Get wallet to use for the swap
	var privateKey string
	var err error
	var wallet *models.TradingWallet

	if walletID != "" {
		// Use specified wallet
		var tradingWallet models.TradingWallet
		if err := s.db.Where("id = ?", walletID).First(&tradingWallet).Error; err != nil {
			response.Message = fmt.Sprintf("Wallet not found: %v", err)
			return response, nil
		}
		wallet = &tradingWallet

		privateKey, err = s.GetWalletPrivateKey(ctx, walletID)
		if err != nil {
			response.Message = fmt.Sprintf("Failed to get wallet private key: %v", err)
			return response, nil
		}
	} else {
		// Use root wallet
		if s.rootWallet == nil {
			response.Message = "Root wallet is not initialized"
			return response, nil
		}

		privateKey, err = s.GetRootWalletPrivateKey(ctx)
		if err != nil {
			response.Message = fmt.Sprintf("Failed to get root wallet private key: %v", err)
			return response, nil
		}

		// Get real balance for root wallet
		realBalance, err := s.getRealHypeBalance(ctx, s.rootWallet.Address)
		if err != nil {
			response.Message = fmt.Sprintf("Failed to get real balance for root wallet: %v", err)
			return response, nil
		}

		// Convert root wallet to trading wallet format with real balance
		wallet = &models.TradingWallet{
			Address: s.rootWallet.Address,
			Balance: realBalance,
		}
	}

	// Execute swap transaction using the new method
	txHash, err := s.liquidSwapSvc.ExecuteSwapTransaction(ctx, &txData, wallet, privateKey)
	if err != nil {
		response.Message = fmt.Sprintf("Failed to execute swap transaction: %v", err)
		return response, nil
	}

	response.Success = true
	response.TxHash = txHash
	response.Message = "Swap transaction successfully submitted to blockchain. Check explorer for confirmation."

	return response, nil
}

// UnifiedSwap performs automatic wrap + swap for any token pair including native HYPE with comprehensive validation and logging
func (s *TradingBotService) UnifiedSwap(ctx context.Context, request dtos.SwapRequest) (*dtos.TestSwapResponse, error) {
	log.Printf("🔄 UnifiedSwap called:")
	log.Printf("   From: %s", request.FromToken)
	log.Printf("   To: %s", request.ToToken) 
	log.Printf("   Amount: %.6f", request.Amount)
	log.Printf("   WalletID: %s", request.WalletID)
	log.Printf("   Execute: %t", request.ExecuteSwap)
	log.Printf("   AutoWrap: %t", request.AutoWrap)
	response := &dtos.TestSwapResponse{
		Success:      false,
		FromToken:    request.FromToken,
		ToToken:      request.ToToken,
		FeeRecipient: constants.FEE_RECIPIENT,
		FeeBips:      5,
		Message:      "Swap failed",
	}

	// Pre-swap validation
	if err := s.validateSwapRequest(ctx, &request); err != nil {
		response.Message = fmt.Sprintf("Validation failed: %v", err)
		return response, nil
	}

	// Check if direct transaction execution is requested via transaction data
	if request.TransactionData != nil && request.ExecuteSwap {
		// Additional validation for transaction data
		if err := s.validateTransactionData(request.TransactionData); err != nil {
			response.Message = fmt.Sprintf("Transaction data validation failed: %v", err)
			return response, nil
		}

		// Execute direct transaction using transaction data
		txResponse, err := s.executeDirectTransaction(ctx, request.TransactionData, request.WalletID)
		if err != nil {
			response.Message = fmt.Sprintf("Failed to execute transaction: %v", err)
			return response, nil
		}

		response.Success = true
		response.TxHash = txResponse.TxHash
		response.Message = "Transaction executed successfully"
		return response, nil
	}

	// Use constants for token addresses
	const nativeHYPE = constants.NATIVE_HYPE
	const WHYPE = constants.WHYPE_ADDRESS

	// Check if this is native HYPE swap (needs wrap first)
	isNativeHYPESwap := request.FromToken == nativeHYPE && request.ToToken != WHYPE
	isWrapOnly := request.FromToken == nativeHYPE && request.ToToken == WHYPE
	isDirectSwap := request.FromToken != nativeHYPE

	// Handle wrap-only scenario
	if isWrapOnly {
		if request.ExecuteSwap {
			return s.WrapHYPE(ctx, request.WalletID, request.Amount)
		} else {
			// Return quote for wrap (1:1 ratio)
			amountInWei := new(big.Int)
			amountFloat := new(big.Float).SetFloat64(request.Amount)
			amountFloat.Mul(amountFloat, new(big.Float).SetFloat64(1e18))
			amountFloat.Int(amountInWei)

			response.Success = true
			response.FromAmount = amountInWei.String()
			response.ToAmount = amountInWei.String()
			response.Message = "Wrap quote: HYPE → WHYPE (1:1 ratio)"
			return response, nil
		}
	}

	// Handle native HYPE → Token swap (2-step: wrap + swap) when AutoWrap is enabled
	if isNativeHYPESwap && request.ExecuteSwap && request.AutoWrap {
		// Step 1: Wrap HYPE to WHYPE
		wrapResponse, err := s.WrapHYPE(ctx, request.WalletID, request.Amount)
		if err != nil {
			response.Message = fmt.Sprintf("Failed to wrap HYPE: %v", err)
			return response, nil
		}

		if !wrapResponse.Success {
			response.Message = "Failed to wrap HYPE: " + wrapResponse.Message
			return response, nil
		}

		// IMPORTANT: Don't immediately proceed to swap
		// Return success for wrap only, with a message instructing to wait for confirmation
		response.Success = true
		response.TxHash = wrapResponse.TxHash
		response.FromToken = wrapResponse.FromToken
		response.ToToken = wrapResponse.ToToken
		response.FromAmount = wrapResponse.FromAmount
		response.ToAmount = wrapResponse.ToAmount
		response.Message = fmt.Sprintf("HYPE→WHYPE wrap transaction submitted (txHash: %s). Wait for confirmation before swapping. Call the API again with fromToken=%s after confirmation.",
			wrapResponse.TxHash, WHYPE)

		return response, nil
	} else if isNativeHYPESwap && request.ExecuteSwap && !request.AutoWrap {
		// If AutoWrap is disabled but native HYPE is being used, return an error
		response.Message = "Cannot swap native HYPE directly without wrapping. Set autoWrap=true or use WHYPE instead."
		return response, nil
	}

	// Handle native HYPE quote (without execution)
	if isNativeHYPESwap && !request.ExecuteSwap {
		if !request.AutoWrap {
			response.Message = "Cannot get quote for native HYPE without wrapping. Set autoWrap=true or use WHYPE instead."
			return response, nil
		}

		// Get quote for WHYPE → target token
		swapRequest := dtos.TestSwapRequest{
			FromToken:   WHYPE,
			ToToken:     request.ToToken,
			Amount:      request.Amount,
			WalletID:    request.WalletID,
			ExecuteSwap: false,
		}

		quoteResponse, err := s.TestSwap(ctx, swapRequest)
		if err != nil {
			response.Message = fmt.Sprintf("Failed to get swap quote: %v", err)
			return response, nil
		}

		if quoteResponse.Success {
			response.Success = true
			response.FromAmount = quoteResponse.FromAmount
			response.ToAmount = quoteResponse.ToAmount
			response.AggregatorAddress = quoteResponse.AggregatorAddress
			response.Message = fmt.Sprintf("Quote for HYPE→%s (includes auto wrap)", request.ToToken)
		}

		return response, nil
	}

	// Handle direct token swap (WHYPE or other ERC20 → target)
	if isDirectSwap {
		swapRequest := dtos.TestSwapRequest{
			FromToken:   request.FromToken,
			ToToken:     request.ToToken,
			Amount:      request.Amount,
			WalletID:    request.WalletID,
			ExecuteSwap: request.ExecuteSwap,
		}

		return s.TestSwap(ctx, swapRequest)
	}

	// Should never reach here
	response.Message = "Unknown swap scenario"
	return response, nil
}

// validateSwapRequest performs comprehensive validation of swap request parameters
func (s *TradingBotService) validateSwapRequest(ctx context.Context, request *dtos.SwapRequest) error {
	// Basic parameter validation
	if request.FromToken == "" {
		return fmt.Errorf("fromToken is required")
	}
	if request.ToToken == "" {
		return fmt.Errorf("toToken is required")
	}
	if request.Amount <= 0 {
		return fmt.Errorf("amount must be positive, got: %.6f", request.Amount)
	}

	// Prevent self-swaps
	if request.FromToken == request.ToToken {
		return fmt.Errorf("cannot swap token to itself")
	}

	// Validate minimum swap amount to prevent dust transactions
	const minSwapAmount = 0.001
	if request.Amount < minSwapAmount {
		return fmt.Errorf("swap amount too small: %.6f (minimum: %.6f)", request.Amount, minSwapAmount)
	}

	// Validate token addresses format
	if !s.isValidTokenAddress(request.FromToken) {
		return fmt.Errorf("invalid fromToken address format: %s", request.FromToken)
	}
	if !s.isValidTokenAddress(request.ToToken) {
		return fmt.Errorf("invalid toToken address format: %s", request.ToToken)
	}

	// Wallet validation (if specified)
	if request.WalletID != "" {
		if err := s.validateWalletExists(ctx, request.WalletID); err != nil {
			return fmt.Errorf("wallet validation failed: %w", err)
		}

		// Check wallet balance if executing swap
		if request.ExecuteSwap {
			if err := s.validateWalletBalance(ctx, request); err != nil {
				return fmt.Errorf("wallet balance validation failed: %w", err)
			}
		}
	} else if request.ExecuteSwap {
		// If no walletID specified but execution requested, validate root wallet
		if s.rootWallet == nil {
			return fmt.Errorf("no wallet specified and root wallet not initialized")
		}
	}

	return nil
}

// validateTransactionData validates transaction data for direct execution
func (s *TradingBotService) validateTransactionData(txData *dtos.SwapTransactionData) error {
	if txData == nil {
		return fmt.Errorf("transaction data is nil")
	}
	if txData.To == "" {
		return fmt.Errorf("transaction 'to' address is required")
	}
	if txData.Data == "" {
		return fmt.Errorf("transaction data/calldata is required")
	}
	
	// Validate address format
	if !s.isValidTokenAddress(txData.To) {
		return fmt.Errorf("invalid 'to' address format: %s", txData.To)
	}
	
	// Basic calldata validation
	if len(txData.Data) < 10 { // At least 0x + 4 bytes method selector
		return fmt.Errorf("transaction data too short: %s", txData.Data)
	}
	
	return nil
}

// isValidTokenAddress checks if the given address is a valid Ethereum address format
func (s *TradingBotService) isValidTokenAddress(address string) bool {
	// Allow native token representations
	nativeTokenVariants := []string{
		constants.NATIVE_HYPE,
		"0x0000000000000000000000000000000000000000",
		"Native HYPE",
		"HYPE",
		"native",
	}
	
	for _, variant := range nativeTokenVariants {
		if address == variant {
			return true
		}
	}
	
	// Allow WHYPE address
	if address == constants.WHYPE_ADDRESS {
		return true
	}
	
	// Check standard Ethereum address format: 0x followed by 40 hex characters
	if len(address) != 42 {
		return false
	}
	if !strings.HasPrefix(address, "0x") {
		return false
	}
	
	// Check if remaining characters are valid hex
	for _, char := range address[2:] {
		if !((char >= '0' && char <= '9') || (char >= 'a' && char <= 'f') || (char >= 'A' && char <= 'F')) {
			return false
		}
	}
	
	return true
}

// validateWalletExists checks if the specified wallet exists in the database
func (s *TradingBotService) validateWalletExists(ctx context.Context, walletID string) error {
	var wallet models.TradingWallet
	if err := s.db.Where("id = ?", walletID).First(&wallet).Error; err != nil {
		return fmt.Errorf("wallet not found: %s", walletID)
	}
	return nil
}

// validateWalletBalance checks if wallet has sufficient balance for swap using real blockchain data
func (s *TradingBotService) validateWalletBalance(ctx context.Context, request *dtos.SwapRequest) error {
	var wallet models.TradingWallet
	
	if request.WalletID != "" {
		if err := s.db.Where("id = ?", request.WalletID).First(&wallet).Error; err != nil {
			return fmt.Errorf("failed to get wallet: %w", err)
		}
	} else if s.rootWallet != nil {
		wallet.Address = s.rootWallet.Address
	} else {
		return fmt.Errorf("no wallet available for balance check")
	}
	
	// Get real token balances from blockchain
	realBalances, err := s.blockchainSvc.GetRealTokenBalances(wallet.Address)
	if err != nil {
		return fmt.Errorf("failed to get real token balances: %w", err)
	}
	
	log.Printf("💰 Balance Validation for Wallet %s:", wallet.Address[:8]+"...")
	log.Printf("   From token: %s", request.FromToken)
	log.Printf("   Requested amount: %.6f", request.Amount)
	
	// Find real balances for the tokens we need
	var nativeHypeBalance, fromTokenBalance float64
	
	// Parse real balances
	for _, balance := range realBalances {
		if balance.Symbol == "HYPE" || balance.Token == constants.NATIVE_HYPE {
			if parsed, err := strconv.ParseFloat(balance.Balance, 64); err == nil {
				nativeHypeBalance = parsed
			}
		}
		
		// Check if this balance matches the from token
		if balance.Token == request.FromToken || 
		   (request.FromToken == constants.WHYPE_ADDRESS && balance.Token == constants.WHYPE_ADDRESS) ||
		   (request.FromToken == constants.NATIVE_HYPE && balance.Symbol == "HYPE") ||
		   (request.FromToken == "Native HYPE" && balance.Symbol == "HYPE") {
			if parsed, err := strconv.ParseFloat(balance.Balance, 64); err == nil {
				fromTokenBalance = parsed
			}
		}
	}
	
	// Enhanced gas fee calculation based on operation type
	var gasReserve float64
	
	// Check if this involves native HYPE or requires token approval
	isNativeHypeSwap := request.FromToken == constants.NATIVE_HYPE || request.FromToken == "Native HYPE"
	isERC20Swap := !isNativeHypeSwap && request.FromToken != constants.WHYPE_ADDRESS
	
	if isNativeHypeSwap {
		// Native HYPE swaps only need gas for the swap transaction
		gasReserve = 0.002 // ~$0.24 at $0.12 per HYPE, sufficient for 1 transaction
		fromTokenBalance = nativeHypeBalance // For native HYPE, token balance = HYPE balance
	} else if isERC20Swap {
		// ERC20 swaps may need gas for approval + swap
		gasReserve = 0.004 // ~$0.48, sufficient for approval + swap
	} else {
		// WHYPE swaps (already wrapped, typically no approval needed)
		gasReserve = 0.002
	}
	
	log.Printf("   Real HYPE balance: %.6f HYPE", nativeHypeBalance)
	log.Printf("   Real token balance: %.6f %s", fromTokenBalance, getTokenSymbolFromAddress(request.FromToken))
	log.Printf("   Gas reserve: %.6f HYPE (for %s)", gasReserve, getSwapType(isNativeHypeSwap, isERC20Swap))
	
	// Check if wallet has minimum gas reserve (always need HYPE for gas)
	if nativeHypeBalance < gasReserve {
		return fmt.Errorf("insufficient balance for gas fees: have %.6f HYPE, need %.6f HYPE minimum", 
			nativeHypeBalance, gasReserve)
	}
	
	// Check token-specific balance requirements
	if isNativeHypeSwap {
		// For native HYPE swaps, deduct from native balance
		availableBalance := nativeHypeBalance - gasReserve
		log.Printf("   Available for swap: %.6f HYPE (after gas reserve)", availableBalance)
		
		if availableBalance < request.Amount {
			return fmt.Errorf("insufficient HYPE balance: need %.6f, have %.6f available (%.6f reserved for gas)",
				request.Amount, availableBalance, gasReserve)
		}
	} else {
		// For ERC20/WHYPE tokens, check specific token balance
		if fromTokenBalance < request.Amount {
			return fmt.Errorf("insufficient %s balance: need %.6f, have %.6f (%.6f HYPE reserved for gas)",
				getTokenSymbolFromAddress(request.FromToken), request.Amount, fromTokenBalance, gasReserve)
		}
		
		// Also ensure we have enough HYPE for gas
		if nativeHypeBalance < gasReserve {
			return fmt.Errorf("insufficient HYPE for gas fees: need %.6f, have %.6f",
				gasReserve, nativeHypeBalance)
		}
	}
	
	log.Printf("✅ Balance validation passed")
	
	return nil
}

// getSwapType returns a description of the swap type for logging
func getSwapType(isNative, isERC20 bool) string {
	if isNative {
		return "native HYPE swap"
	} else if isERC20 {
		return "ERC20 token swap (may need approval)"
	}
	return "WHYPE swap"
}

// getTokenSymbolFromAddress returns a readable symbol for token address
func getTokenSymbolFromAddress(address string) string {
	switch address {
	case constants.NATIVE_HYPE, "Native HYPE":
		return "HYPE"
	case constants.WHYPE_ADDRESS:
		return "WHYPE"
	case "0xB8CE59FC3717ada4C02eaDF9682A9e934F625ebb":
		return "USD₮0"
	case "0xf2E6a23B1aA09565FDb3a77AF7772709De3f4F95":
		return "LILLY"
	default:
		if len(address) > 10 {
			return fmt.Sprintf("0x%s...%s", address[2:6], address[len(address)-4:])
		}
		return address
	}
}

// getRealHypeBalance gets real HYPE balance from blockchain for a wallet address
func (s *TradingBotService) getRealHypeBalance(ctx context.Context, walletAddress string) (float64, error) {
	realBalances, err := s.blockchainSvc.GetRealTokenBalances(walletAddress)
	if err != nil {
		return 0, fmt.Errorf("failed to get real token balances: %w", err)
	}
	
	for _, balance := range realBalances {
		if balance.Symbol == "HYPE" || balance.Token == constants.NATIVE_HYPE {
			if parsed, err := strconv.ParseFloat(balance.Balance, 64); err == nil {
				return parsed, nil
			}
		}
	}
	
	return 0, nil // Return 0 if no HYPE balance found
}

// executeDirectTransaction executes a transaction with the provided transaction data
func (s *TradingBotService) executeDirectTransaction(ctx context.Context, txData *dtos.SwapTransactionData, walletID string) (*dtos.TestSwapResponse, error) {
	response := &dtos.TestSwapResponse{
		Success: false,
		Message: "Failed to execute transaction",
	}

	// Get wallet private key and object
	var privateKeyHex string
	var err error
	var wallet models.TradingWallet

	if walletID != "" {
		privateKeyHex, err = s.GetWalletPrivateKey(ctx, walletID)
		if err != nil {
			response.Message = fmt.Sprintf("Failed to get wallet private key: %v", err)
			return response, nil
		}

		if err := s.db.Where("id = ?", walletID).First(&wallet).Error; err != nil {
			response.Message = fmt.Sprintf("Failed to get wallet: %v", err)
			return response, nil
		}
	} else {
		// Use root wallet
		if s.rootWallet == nil {
			response.Message = "Root wallet is not initialized"
			return response, nil
		}

		privateKeyHex, err = s.GetRootWalletPrivateKey(ctx)
		if err != nil {
			response.Message = fmt.Sprintf("Failed to get root wallet private key: %v", err)
			return response, nil
		}

		// Get real balance for root wallet
		realBalance, err := s.getRealHypeBalance(ctx, s.rootWallet.Address)
		if err != nil {
			response.Message = fmt.Sprintf("Failed to get real balance for root wallet: %v", err)
			return response, nil
		}

		wallet = models.TradingWallet{
			Address: s.rootWallet.Address,
			Balance: realBalance,
		}
	}

	// Execute transaction
	txHash, err := s.liquidSwapSvc.ExecuteSwapTransaction(ctx, txData, &wallet, privateKeyHex)
	if err != nil {
		response.Message = fmt.Sprintf("Failed to execute transaction: %v", err)
		return response, nil
	}

	response.Success = true
	response.TxHash = txHash
	response.Message = "Transaction executed successfully"
	return response, nil
}
