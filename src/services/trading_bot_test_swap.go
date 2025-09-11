package service

import (
	"context"
	"fmt"
	"math/big"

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

	// Get wallet to use for the swap
	var walletAddress string
	if request.WalletID != "" {
		// Use specified wallet
		var wallet models.TradingWallet
		if err := s.db.Where("id = ?", request.WalletID).First(&wallet).Error; err != nil {
			return response, fmt.Errorf("wallet not found: %w", err)
		}
		walletAddress = wallet.Address
	} else {
		// Use root wallet address
		if s.rootWallet == nil {
			return response, fmt.Errorf("root wallet is not initialized")
		}
		walletAddress = s.rootWallet.Address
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

	// Get route from LiquidSwap V2 API for non-wrap scenarios
	route, err := s.liquidSwapSvc.GetSwapRoute(ctx, request.FromToken, request.ToToken, amountInWei, walletAddress)
	if err != nil {
		// Special case for WHYPE to Token swap
		if request.FromToken == constants.WHYPE_ADDRESS {
			response.Message = fmt.Sprintf("Error getting route for WHYPE to token swap: %v. Make sure WHYPE is approved for the router contract.", err)
		} else {
			response.Message = fmt.Sprintf("Failed to get swap route: %v", err)
		}
		return response, nil
	}

	// Populate response with route details
	response.Success = true
	response.FromAmount = route.AmountIn
	response.ToAmount = route.AmountOut

	// Extract additional details if available
	if route.Execution != nil {
		response.AggregatorAddress = route.Execution.To

		// Get fee details from execution.details
		if route.Execution.Details.FeeBips != nil {
			response.FeeBips = *route.Execution.Details.FeeBips
		}

		if route.Execution.Details.FeeRecipient != nil {
			response.FeeRecipient = *route.Execution.Details.FeeRecipient
		}
	}

	// If executeSwap is true, execute the swap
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

			// Execute swap
			txHash, err := s.liquidSwapSvc.ExecuteSwap(ctx, route, &wallet, privateKey)
			if err != nil {
				response.Success = false
				response.Message = fmt.Sprintf("Failed to execute swap: %v", err)
				return response, nil
			}

			response.TxHash = txHash
			response.Message = "Swap transaction successfully submitted to blockchain. Check explorer for confirmation."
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

			// Convert root wallet to trading wallet format for the ExecuteSwap method
			tradingWallet := &models.TradingWallet{
				Address: s.rootWallet.Address,
				Balance: s.rootWallet.Balance,
			}

			// Execute swap
			txHash, err := s.liquidSwapSvc.ExecuteSwap(ctx, route, tradingWallet, privateKey)
			if err != nil {
				response.Success = false
				response.Message = fmt.Sprintf("Failed to execute swap: %v", err)
				return response, nil
			}

			response.TxHash = txHash
			response.Message = "Swap transaction successfully submitted to blockchain. Check explorer for confirmation."
		}
	} else {
		response.Message = "Swap route retrieved successfully (swap not executed)"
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

		wallet = models.TradingWallet{
			Address: s.rootWallet.Address,
			Balance: s.rootWallet.Balance,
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

		// Convert root wallet to trading wallet format
		wallet = &models.TradingWallet{
			Address: s.rootWallet.Address,
			Balance: s.rootWallet.Balance,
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

// UnifiedSwap performs automatic wrap + swap for any token pair including native HYPE
func (s *TradingBotService) UnifiedSwap(ctx context.Context, request dtos.SwapRequest) (*dtos.TestSwapResponse, error) {
	response := &dtos.TestSwapResponse{
		Success:      false,
		FromToken:    request.FromToken,
		ToToken:      request.ToToken,
		FeeRecipient: constants.FEE_RECIPIENT,
		FeeBips:      5,
		Message:      "Swap failed",
	}

	// Check if direct transaction execution is requested via transaction data
	if request.TransactionData != nil && request.ExecuteSwap {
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

		wallet = models.TradingWallet{
			Address: s.rootWallet.Address,
			Balance: s.rootWallet.Balance,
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
