package service

import (
	"context"
	"crypto/ecdsa"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/big"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/purro-wallet/purro-core/src/constants"
	"github.com/purro-wallet/purro-core/src/dtos"
	"github.com/purro-wallet/purro-core/src/models"
	"gorm.io/gorm"
)

// LiquidSwapService handles integration with LiquidSwap API
type LiquidSwapService struct {
	baseURL       string
	httpClient    *http.Client
	chainID       *big.Int
	gasPrice      *big.Int
	partnerCode   string
	wsService     *WebSocketService // Added WebSocket service for real-time updates
	configService *ConfigService    // Added config service for dynamic settings
}

// getDynamicGasPrice intelligently calculates optimal gas price based on network conditions and wallet balance
func (s *LiquidSwapService) getDynamicGasPrice(ctx context.Context, client *ethclient.Client, wallet *models.TradingWallet) *big.Int {

	// Step 1: Get wallet balance to determine strategy
	walletAddr := common.HexToAddress(wallet.Address)
	balance, err := client.BalanceAt(ctx, walletAddr, nil)
	if err != nil {
		log.Printf("⚠️ Failed to get wallet balance for gas calculation: %v", err)
		return s.gasPrice // fallback
	}

	balanceETH := new(big.Float).Quo(new(big.Float).SetInt(balance), new(big.Float).SetInt(big.NewInt(1e18)))
	balanceFloat, _ := balanceETH.Float64()

	// Step 2: Fetch network gas price from multiple sources
	var baseGasPrice *big.Int
	var gasMultiplier float64

	// Try hypergas.io first
	if networkGas := s.fetchHypergasIO(); networkGas != nil {
		baseGasPrice = networkGas
	} else {
		// Fallback to network suggested price
		if suggested, err := client.SuggestGasPrice(ctx); err == nil {
			baseGasPrice = suggested
		} else {
			baseGasPrice = s.gasPrice
		}
	}

	// Step 3: Dynamic multiplier based on balance and network conditions
	if balanceFloat >= 0.05 { // Rich wallet
		gasMultiplier = 1.3 // 130% - prioritize success over cost
	} else if balanceFloat >= 0.02 { // Medium wallet
		gasMultiplier = 1.15 // 115% - balanced approach
	} else if balanceFloat >= 0.01 { // Low balance
		gasMultiplier = 1.05 // 105% - conservative but safe
	} else { // Very low balance
		gasMultiplier = 0.95 // 95% - try to save gas but risky
	}

	// Step 4: Network congestion adjustment (check recent blocks)
	if s.isNetworkCongested(ctx, client) {
		gasMultiplier += 0.1 // Add 10% for congested network
	}

	// Step 5: Calculate final gas price
	finalGasPrice := big.NewInt(int64(float64(baseGasPrice.Int64()) * gasMultiplier))

	// Step 6: Ensure minimum viable gas price
	minGasPrice := big.NewInt(50 * 1e6) // 0.05 Gwei minimum
	if finalGasPrice.Cmp(minGasPrice) < 0 {
		finalGasPrice = minGasPrice
	}

	// Step 7: Ensure we don't exceed wallet balance for gas
	maxGasPrice := s.calculateMaxAffordableGas(balanceFloat)
	if finalGasPrice.Cmp(maxGasPrice) > 0 {
		finalGasPrice = maxGasPrice
	}

	return finalGasPrice
}

// isNativeHypeToken checks if the token is any variant of native HYPE
func (s *LiquidSwapService) isNativeHypeToken(token string) bool {
	nativeTokenVariants := []string{
		constants.NATIVE_HYPE,
		"0x0000000000000000000000000000000000000000",
		"NATIVE_HYPE",
		"Native HYPE",
		"native hype",
		"hype",
		"HYPE",
	}

	for _, variant := range nativeTokenVariants {
		if strings.EqualFold(token, variant) {
			return true
		}
	}
	return false
}

// normalizeTokenAddress converts a token identifier to a standardized address for comparison
func (s *LiquidSwapService) normalizeTokenAddress(token string) string {
	// Handle HYPE variants
	if s.isNativeHypeToken(token) {
		return constants.NATIVE_HYPE
	}

	// Handle WHYPE variants
	if strings.EqualFold(token, constants.WHYPE_ADDRESS) || strings.EqualFold(token, "WHYPE") {
		return strings.ToLower(constants.WHYPE_ADDRESS)
	}

	// Handle regular token addresses - normalize to lowercase
	if len(token) == 42 && strings.HasPrefix(strings.ToLower(token), "0x") {
		return strings.ToLower(token)
	}

	// Return as-is for other cases (token symbols, etc.)
	return strings.ToLower(strings.TrimSpace(token))
}

// isSameToken checks if two tokens are essentially the same
func (s *LiquidSwapService) isSameToken(tokenA, tokenB string) bool {
	normalizedA := s.normalizeTokenAddress(tokenA)
	normalizedB := s.normalizeTokenAddress(tokenB)
	return normalizedA == normalizedB
}

// fetchHypergasIO fetches gas price from hypergas.io API
func (s *LiquidSwapService) fetchHypergasIO() *big.Int {
	resp, err := http.Get("https://hypergas.io/api/gas")
	if err != nil {
		return nil
	}
	defer resp.Body.Close()

	var gasData map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&gasData); err != nil {
		return nil
	}

	if normal, ok := gasData["normal"].(string); ok {
		if normalFloat, err := strconv.ParseFloat(normal, 64); err == nil {
			return big.NewInt(int64(normalFloat * 1e9))
		}
	}
	return nil
}

// isNetworkCongested checks if network is congested by examining recent blocks
func (s *LiquidSwapService) isNetworkCongested(ctx context.Context, client *ethclient.Client) bool {
	// Simple congestion check: if we can't get latest block quickly, assume congested
	ctxShort, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	_, err := client.BlockByNumber(ctxShort, nil)
	if err != nil {
		return true
	}
	return false
}

// calculateMaxAffordableGas calculates maximum gas price wallet can afford
func (s *LiquidSwapService) calculateMaxAffordableGas(balanceETH float64) *big.Int {
	// Reserve some ETH for the transaction itself, assume 50k gas limit
	gasLimit := 50000.0
	maxGasPriceETH := (balanceETH * 0.8) / gasLimit // Use 80% of balance, leave 20% buffer
	maxGasPriceWei := maxGasPriceETH * 1e18

	if maxGasPriceWei <= 0 {
		return big.NewInt(1e6) // 0.001 Gwei minimum
	}

	return big.NewInt(int64(maxGasPriceWei))
}

// NewLiquidSwapService creates a new LiquidSwap service
func NewLiquidSwapService(chainID int64, wsService *WebSocketService, db *gorm.DB) *LiquidSwapService {
	// Set appropriate default gas price based on chain
	var defaultGasPrice *big.Int
	if chainID == 999 {
		// HyperEVM - use 0.5 Gwei as default (increased to avoid "transaction underpriced")
		defaultGasPrice = big.NewInt(500 * 1e6) // 0.5 Gwei = 500,000,000 wei
	} else {
		// Other chains - use 20 Gwei as default
		defaultGasPrice = big.NewInt(20 * 1e9)
	}

	// Create config service
	configService := NewConfigService(db)

	return &LiquidSwapService{
		baseURL: constants.LIQUIDSWAP_API_URL,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
		chainID:       big.NewInt(chainID),
		gasPrice:      defaultGasPrice,
		partnerCode:   constants.LIQUIDSWAP_PARTNER_CODE, // Partner code for LiquidSwap integration
		wsService:     wsService,
		configService: configService,
	}
}

// SwapRouteRequest represents parameters for the swap route API
type SwapRouteRequest struct {
	TokenIn      string `json:"tokenIn"`
	TokenOut     string `json:"tokenOut"`
	AmountIn     string `json:"amountIn,omitempty"`     // Either amountIn or amountOut must be provided
	AmountOut    string `json:"amountOut,omitempty"`    // Either amountIn or amountOut must be provided
	Slippage     string `json:"slippage,omitempty"`     // Slippage tolerance in percentage (e.g., "0.5" for 0.5%)
	TakerAddress string `json:"takerAddress,omitempty"` // Address of the user executing the swap
	FeeRecipient string `json:"feeRecipient,omitempty"` // Address to receive fee revenue
	FeeBips      int    `json:"feeBips,omitempty"`      // Fee in basis points (1 = 0.01%)
	MultiHop     bool   `json:"multiHop,omitempty"`     // Whether to use multi-hop routing
	PartnerCode  string `json:"partnerCode,omitempty"`  // Partner code for attribution
}

// TokenInfo represents token information in the route response
type TokenInfo struct {
	Address  string `json:"address"`
	Symbol   string `json:"symbol"`
	Name     string `json:"name"`
	Decimals int    `json:"decimals"`
}

// ExecutionDetails represents execution details in the route response
type ExecutionDetails struct {
	To       string `json:"to"`       // Contract address to send the transaction to
	Calldata string `json:"calldata"` // Ready-to-use transaction data for your swap
	Details  struct {
		Path         []string `json:"path"`         // Token addresses in the swap path
		AmountIn     string   `json:"amountIn"`     // Input amount in smallest units
		AmountOut    string   `json:"amountOut"`    // Expected output amount in smallest units
		MinAmountOut string   `json:"minAmountOut"` // Minimum output amount with slippage
		FeeBips      *int     `json:"feeBips,omitempty"`
		FeeRecipient *string  `json:"feeRecipient,omitempty"`
	} `json:"details"`
}

// SwapRouteResponse represents the response from the swap route API
type SwapRouteResponse struct {
	Success bool `json:"success"`
	Tokens  struct {
		TokenIn       TokenInfo   `json:"tokenIn"`
		TokenOut      TokenInfo   `json:"tokenOut"`
		Intermediates []TokenInfo `json:"intermediates,omitempty"`
	} `json:"tokens"`
	AmountIn           string            `json:"amountIn"`
	AmountOut          string            `json:"amountOut"`
	AveragePriceImpact string            `json:"averagePriceImpact"`
	Execution          *ExecutionDetails `json:"execution"`
	Error              string            `json:"error,omitempty"`
}

// Platform API Response Types (Working Implementation)
// Based on successful test: 0x3183e0529b7959f71c9969f8f18a87f7653784e939e15b8027336909ef9d97a7
type PlatformQuoteResponse struct {
	Success              bool              `json:"success"`
	IsAmountOut          bool              `json:"isAmountOut"`
	InputToken           string            `json:"inputToken"`
	OutputToken          string            `json:"outputToken"`
	TotalAmountIn        string            `json:"totalAmountIn"`
	EstimatedTotalOutput string            `json:"estimatedTotalOutput"`
	AmountIn             string            `json:"amountIn"`
	AmountOut            string            `json:"amountOut"`
	AveragePriceImpact   string            `json:"averagePriceImpact"`
	Execution            PlatformExecution `json:"execution"`
}

type PlatformExecution struct {
	To       string                   `json:"to"`
	CallData string                   `json:"calldata"`
	Details  PlatformExecutionDetails `json:"details"`
}

type PlatformExecutionDetails struct {
	AmountIn     string `json:"amountIn"`
	AmountOut    string `json:"amountOut"`
	MinAmountOut string `json:"minAmountOut"`
}

// Token represents a token in the LiquidSwap API
type Token struct {
	Symbol    string `json:"symbol"`
	Name      string `json:"name"`
	Address   string `json:"address"`
	Decimals  int    `json:"decimals"`
	LogoURI   string `json:"logoURI,omitempty"`
	IsNative  bool   `json:"isNative,omitempty"`
	IsPopular bool   `json:"isPopular,omitempty"`
}

// Route represents a step in the swap route
type Route struct {
	From        string `json:"from"`
	To          string `json:"to"`
	FromToken   Token  `json:"fromToken"`
	ToToken     Token  `json:"toToken"`
	FromAmount  string `json:"fromAmount"`
	ToAmount    string `json:"toAmount"`
	Protocol    string `json:"protocol"`
	PoolAddress string `json:"poolAddress"`
	PoolFee     int    `json:"poolFee"`
}

// GetSwapRoute gets a route for a token swap using LiquidSwap Platform API (UPDATED TO WORKING VERSION)
// Replaced buggy v2/route with working Platform API
// Based on successful test: 0x3183e0529b7959f71c9969f8f18a87f7653784e939e15b8027336909ef9d97a7
func (s *LiquidSwapService) GetSwapRoute(ctx context.Context, fromToken, toToken string, amount *big.Int, takerAddress string) (*SwapRouteResponse, error) {
	// Convert Wei amount to human-readable format
	amountFloat := new(big.Float).SetInt(amount)
	// Assume 18 decimals for most tokens
	amountFloat.Quo(amountFloat, new(big.Float).SetFloat64(1e18))
	humanAmount, _ := amountFloat.Float64()

	// Use Platform API with higher slippage for better success rate
	platformResp, err := s.GetPlatformQuote(ctx, fromToken, toToken, humanAmount, 15) // 15% slippage
	if err != nil {
		return nil, fmt.Errorf("platform API failed: %w", err)
	}

	// Convert Platform API response to existing SwapRouteResponse format
	// This maintains backward compatibility
	routeResp := &SwapRouteResponse{
		Success: platformResp.Success,
		Tokens: struct {
			TokenIn       TokenInfo   `json:"tokenIn"`
			TokenOut      TokenInfo   `json:"tokenOut"`
			Intermediates []TokenInfo `json:"intermediates,omitempty"`
		}{
			TokenIn: TokenInfo{
				Address: platformResp.InputToken,
				Symbol:  "TOKEN_IN",
			},
			TokenOut: TokenInfo{
				Address: platformResp.OutputToken,
				Symbol:  "TOKEN_OUT",
			},
		},
		AmountIn:           platformResp.AmountIn,
		AmountOut:          platformResp.AmountOut,
		AveragePriceImpact: platformResp.AveragePriceImpact,
		Execution: &ExecutionDetails{
			To:       platformResp.Execution.To,
			Calldata: platformResp.Execution.CallData,
			Details: struct {
				Path         []string `json:"path"`
				AmountIn     string   `json:"amountIn"`
				AmountOut    string   `json:"amountOut"`
				MinAmountOut string   `json:"minAmountOut"`
				FeeBips      *int     `json:"feeBips,omitempty"`
				FeeRecipient *string  `json:"feeRecipient,omitempty"`
			}{
				Path:         []string{platformResp.InputToken, platformResp.OutputToken},
				AmountIn:     platformResp.Execution.Details.AmountIn,
				AmountOut:    platformResp.Execution.Details.AmountOut,
				MinAmountOut: platformResp.Execution.Details.MinAmountOut,
			},
		},
	}

	return routeResp, nil
}

// GetPlatformQuote gets quote from LiquidSwap Platform API (WORKING VERSION)
// Based on successful test: 0x3183e0529b7959f71c9969f8f18a87f7653784e939e15b8027336909ef9d97a7
func (s *LiquidSwapService) GetPlatformQuote(ctx context.Context, inputToken, outputToken string, amount float64, slippage int) (*PlatformQuoteResponse, error) {
	// Build Platform API URL (NOT v2/route - that's buggy!)
	params := url.Values{}
	params.Add("inputToken", inputToken)
	params.Add("outputToken", outputToken)
	params.Add("amount", fmt.Sprintf("%.6f", amount)) // Human-readable format
	params.Add("slippage", strconv.Itoa(slippage))
	params.Add("multiHop", "true")

	// Add fee collection parameters for Purro platform revenue
	params.Add("feeRecipient", constants.FEE_RECIPIENT)
	params.Add("partnerCode", constants.LIQUIDSWAP_PARTNER_CODE)
	params.Add("feeBps", "50") // 0.5% fee (50 basis points)

	// Use Platform API URL (proven working)
	reqURL := fmt.Sprintf("https://liqd.ag/api/swap/quote?%s", params.Encode())


	// Create request with timeout
	httpReq, err := http.NewRequestWithContext(ctx, "GET", reqURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create platform request: %w", err)
	}

	// Send request with retry logic for 500 errors
	var resp *http.Response
	maxRetries := s.configService.GetApiRetryAttempts()

	for attempt := 1; attempt <= maxRetries; attempt++ {
		var reqErr error
		resp, reqErr = s.httpClient.Do(httpReq)
		if reqErr != nil {
			return nil, fmt.Errorf("failed to send platform request: %w", reqErr)
		}

		// Check if we need to retry
		if resp.StatusCode == 500 && attempt < maxRetries {
			// Read response body for debugging before closing
			respBody, _ := io.ReadAll(resp.Body)
			resp.Body.Close()

			backoffDelay := time.Duration(attempt) * time.Second
			log.Printf("⚠️ Platform API server error (status 500), retrying in %v... (attempt %d/%d)", backoffDelay, attempt, maxRetries)
			log.Printf("   Response Headers: %+v", resp.Header)
			log.Printf("   Response Body: %s", string(respBody))
			log.Printf("   Request Method: %s", httpReq.Method)
			log.Printf("   Request Headers: %+v", httpReq.Header)

			time.Sleep(backoffDelay)
			continue
		}

		// Exit retry loop for non-500 errors or successful responses or final attempt
		break
	}
	defer resp.Body.Close()

	// Read response body first (needed for both success and error cases)
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	// Check final HTTP status
	if resp.StatusCode != 200 {
		if resp.StatusCode == 500 {
			log.Printf("⚠️ Platform API server error (status 500) after %d retries, this may indicate persistent API issues", maxRetries)
			log.Printf("🔍 Final 500 Error Debug Info:")
			log.Printf("   Status: %d %s", resp.StatusCode, resp.Status)
			log.Printf("   Response Headers: %+v", resp.Header)
			log.Printf("   Response Body: %s", string(respBody))
			log.Printf("   Content-Length: %d", resp.ContentLength)
		} else {
			log.Printf("⚠️ Platform API error (status %d): %s", resp.StatusCode, string(respBody))
		}

		return nil, fmt.Errorf("platform API error: status %d - %s", resp.StatusCode, string(respBody))
	}

	// Parse Platform API response
	var platformResp PlatformQuoteResponse
	if err := json.Unmarshal(respBody, &platformResp); err != nil {
		return nil, fmt.Errorf("failed to parse platform response: %w", err)
	}

	if !platformResp.Success {
		return nil, fmt.Errorf("platform API returned success=false")
	}

	return &platformResp, nil
}

// ExecuteSwapFromPlatformQuote executes a swap using Platform API quote - same approach as successful test script
func (s *LiquidSwapService) ExecuteSwapFromPlatformQuote(ctx context.Context, inputToken, outputToken string, amount float64, slippage int, wallet *models.TradingWallet, privateKey string) (*dtos.TestSwapResponse, error) {

	// Step -1: Handle self-swap cases (token to same token)
	if s.isSameToken(inputToken, outputToken) {
		return &dtos.TestSwapResponse{
			Success:    true,
			Message:    "No swap needed - same token",
			TxHash:     "", // No transaction needed
			FromToken:  inputToken,
			ToToken:    outputToken,
			FromAmount: fmt.Sprintf("%.6f", amount),
			ToAmount:   fmt.Sprintf("%.6f", amount), // Same amount for self-swap
		}, nil
	}

	// Step 0: Handle special HYPE/WHYPE cases
	isInputHype := s.isNativeHypeToken(inputToken)
	isOutputHype := s.isNativeHypeToken(outputToken)
	isInputWhype := strings.EqualFold(inputToken, constants.WHYPE_ADDRESS)
	isOutputWhype := strings.EqualFold(outputToken, constants.WHYPE_ADDRESS)

	// Case 1: HYPE -> WHYPE (just wrap, no swap needed)
	if isInputHype && isOutputWhype {

		// Convert amount to wei
		amountWei := new(big.Int)
		amountFloat := new(big.Float).SetFloat64(amount)
		amountFloat.Mul(amountFloat, new(big.Float).SetFloat64(1e18))
		amountFloat.Int(amountWei)

		wrapTxHash, err := s.WrapHYPE(ctx, wallet, privateKey, amountWei)
		if err != nil {
			return &dtos.TestSwapResponse{
				Success: false,
				Message: fmt.Sprintf("Failed to wrap HYPE: %v", err),
			}, nil
		}

		return &dtos.TestSwapResponse{
			Success:      true,
			Message:      "HYPE wrapped to WHYPE successfully",
			TxHash:       wrapTxHash,
			FromToken:    inputToken,
			ToToken:      outputToken,
			FromAmount:   fmt.Sprintf("%.6f", amount),
			ToAmount:     fmt.Sprintf("%.6f", amount), // 1:1 ratio for wrap
		}, nil
	}

	// Case 2: WHYPE -> HYPE (just unwrap, no swap needed)
	if isInputWhype && isOutputHype {

		// Convert amount to wei
		amountWei := new(big.Int)
		amountFloat := new(big.Float).SetFloat64(amount)
		amountFloat.Mul(amountFloat, new(big.Float).SetFloat64(1e18))
		amountFloat.Int(amountWei)

		unwrapTxHash, err := s.UnwrapWHYPE(ctx, wallet, privateKey, amountWei)
		if err != nil {
			return &dtos.TestSwapResponse{
				Success: false,
				Message: fmt.Sprintf("Failed to unwrap WHYPE: %v", err),
			}, nil
		}

		return &dtos.TestSwapResponse{
			Success:      true,
			Message:      "WHYPE unwrapped to HYPE successfully",
			TxHash:       unwrapTxHash,
			FromToken:    inputToken,
			ToToken:      outputToken,
			FromAmount:   fmt.Sprintf("%.6f", amount),
			ToAmount:     fmt.Sprintf("%.6f", amount), // 1:1 ratio for unwrap
		}, nil
	}

	// Step 0.5: Auto-wrap HYPE to WHYPE if needed before swap (wrap only exact amount needed)
	actualInputToken := inputToken
	actualOutputToken := outputToken

	if isInputHype && !isOutputWhype {
		// Convert exact swap amount to wei (no need to wrap more than needed)
		amountWei := new(big.Int)
		amountFloat := new(big.Float).SetFloat64(amount)
		amountFloat.Mul(amountFloat, new(big.Float).SetFloat64(1e18))
		amountFloat.Int(amountWei)

		// Wrap only the exact amount needed for this swap
		log.Printf("🔄 Wrapping exact amount needed: %.6f HYPE → WHYPE", amount)
		_, err := s.WrapHYPE(ctx, wallet, privateKey, amountWei)
		if err != nil {
			return &dtos.TestSwapResponse{
				Success: false,
				Message: fmt.Sprintf("Failed to wrap HYPE: %v", err),
			}, nil
		}

		// Update input token to WHYPE for API call
		actualInputToken = constants.WHYPE_ADDRESS

		// Wait for wrap transaction to confirm
		time.Sleep(3 * time.Second)
	}

	// If output should be HYPE, we'll swap to WHYPE first then unwrap
	needsUnwrapAtEnd := isOutputHype && !isInputWhype
	if needsUnwrapAtEnd {
		actualOutputToken = constants.WHYPE_ADDRESS
	}

	// Step 1: Get Platform API quote using the correct token addresses
	quote, err := s.GetPlatformQuote(ctx, actualInputToken, actualOutputToken, amount, slippage)
	if err != nil {
		return &dtos.TestSwapResponse{
			Success: false,
			Message: fmt.Sprintf("Failed to get platform quote: %v", err),
		}, nil
	}

	// Step 2: Parse private key and verify wallet
	ecdsaPrivKey, err := crypto.HexToECDSA(privateKey)
	if err != nil {
		return &dtos.TestSwapResponse{
			Success: false,
			Message: fmt.Sprintf("Invalid private key: %v", err),
		}, nil
	}

	address := crypto.PubkeyToAddress(ecdsaPrivKey.PublicKey).Hex()
	if !strings.EqualFold(address, wallet.Address) {
		return &dtos.TestSwapResponse{
			Success: false,
			Message: "Private key does not match wallet address",
		}, nil
	}

	// Step 3: Get ethereum client
	client, err := getEthClient(s.chainID.Int64())
	if err != nil {
		return &dtos.TestSwapResponse{
			Success: false,
			Message: fmt.Sprintf("Failed to get ETH client: %v", err),
		}, nil
	}

	fromAddress := common.HexToAddress(wallet.Address)
	routerAddr := common.HexToAddress(quote.Execution.To)

	// Step 4: Check and approve token allowance BEFORE simulation (critical for ERC20 swaps)
	if actualInputToken != constants.NATIVE_HYPE && actualInputToken != "0x0000000000000000000000000000000000000000" {

		// Check current allowance
		allowanceOK, err := s.checkTokenAllowance(ctx, client, actualInputToken, wallet.Address, quote.Execution.To, amount)
		if err != nil {
			log.Printf("⚠️ Failed to check allowance: %v", err)
		}

		if !allowanceOK {

			// Approve infinite allowance to avoid future approval transactions
			maxUint256, _ := new(big.Int).SetString("115792089237316195423570985008687907853269984665640564039457584007913129639935", 10)

			approveErr := s.approveTokenIfNeeded(ctx, client, actualInputToken, wallet.Address, quote.Execution.To, maxUint256, ecdsaPrivKey)
			if approveErr != nil {
				return &dtos.TestSwapResponse{
					Success: false,
					Message: fmt.Sprintf("Failed to approve token: %v", approveErr),
				}, nil
			}
		} else {
		}
	}

	// Step 5: Decode calldata (same as working script)
	callDataHex := quote.Execution.CallData
	if strings.HasPrefix(callDataHex, "0x") {
		callDataHex = callDataHex[2:]
	}

	callData, err := hex.DecodeString(callDataHex)
	if err != nil {
		return &dtos.TestSwapResponse{
			Success: false,
			Message: fmt.Sprintf("Failed to decode calldata: %v", err),
		}, nil
	}

	// Step 6: Simulate transaction after approval (same as working script)
	callMsg := ethereum.CallMsg{
		From: fromAddress,
		To:   &routerAddr,
		Data: callData,
	}

	_, err = client.CallContract(ctx, callMsg, nil)
	if err != nil {
		return &dtos.TestSwapResponse{
			Success: false,
			Message: fmt.Sprintf("Simulation failed: %v", err),
		}, nil
	}

	// Step 7: Estimate gas
	gasLimit, err := client.EstimateGas(ctx, callMsg)
	if err != nil {
		return &dtos.TestSwapResponse{
			Success: false,
			Message: fmt.Sprintf("Gas estimation failed: %v", err),
		}, nil
	}

	// Step 7: Get gas price (same as working script - use full suggested price)
	gasPrice, err := client.SuggestGasPrice(ctx)
	if err != nil {
		log.Printf("⚠️ Failed to get suggested gas price: %v, using fallback", err)
		gasPrice = s.gasPrice // fallback to default
	}

	// Step 8: Create and send transaction (same as working script)
	nonce, err := client.PendingNonceAt(ctx, fromAddress)
	if err != nil {
		return &dtos.TestSwapResponse{
			Success: false,
			Message: fmt.Sprintf("Failed to get nonce: %v", err),
		}, nil
	}

	tx := &types.LegacyTx{
		Nonce:    nonce,
		To:       &routerAddr,
		Value:    big.NewInt(0),
		Gas:      gasLimit + 50000, // Add buffer like working script
		GasPrice: gasPrice,
		Data:     callData,
	}

	signer := types.NewEIP155Signer(s.chainID)
	signedTx, err := types.SignTx(types.NewTx(tx), signer, ecdsaPrivKey)
	if err != nil {
		return &dtos.TestSwapResponse{
			Success: false,
			Message: fmt.Sprintf("Failed to sign transaction: %v", err),
		}, nil
	}

	// Step 9: Send transaction
	err = client.SendTransaction(ctx, signedTx)
	if err != nil {
		return &dtos.TestSwapResponse{
			Success: false,
			Message: fmt.Sprintf("Failed to send transaction: %v", err),
		}, nil
	}

	txHash := signedTx.Hash().Hex()
	finalTxHash := txHash
	finalToAmount := quote.AmountOut

	// Step 9.5: Post-swap unwrap if needed (for token → HYPE conversions)
	if needsUnwrapAtEnd {
		log.Printf("🔄 Post-swap unwrap needed: WHYPE → HYPE")

		// Wait a bit for swap transaction to confirm before unwrapping
		time.Sleep(5 * time.Second)

		// Parse the amount to unwrap from the quote response (exact amount received)
		whypeAmountToUnwrap, success := new(big.Int).SetString(quote.AmountOut, 10)
		if !success {
			// Try to parse as float and convert to wei
			amountFloat, err := strconv.ParseFloat(quote.AmountOut, 64)
			if err != nil {
				return &dtos.TestSwapResponse{
					Success: false,
					Message: fmt.Sprintf("Failed to parse swap output amount for unwrap: %v", err),
				}, nil
			}

			whypeAmountToUnwrap = new(big.Int)
			whypeFloat := new(big.Float).SetFloat64(amountFloat)
			whypeFloat.Mul(whypeFloat, new(big.Float).SetFloat64(1e18))
			whypeFloat.Int(whypeAmountToUnwrap)
		}

		// Unwrap all received WHYPE to HYPE (1:1 ratio)
		whypeAmountFloat := new(big.Float).Quo(new(big.Float).SetInt(whypeAmountToUnwrap), new(big.Float).SetFloat64(1e18))
		log.Printf("🔄 Unwrapping received WHYPE: %.6f WHYPE → HYPE", whypeAmountFloat)

		unwrapTxHash, err := s.UnwrapWHYPE(ctx, wallet, privateKey, whypeAmountToUnwrap)
		if err != nil {
			return &dtos.TestSwapResponse{
				Success: false,
				Message: fmt.Sprintf("Swap successful but failed to unwrap WHYPE to HYPE: %v", err),
				TxHash:  txHash, // Return the successful swap tx even if unwrap failed
			}, nil
		}

		finalTxHash = unwrapTxHash // Use unwrap tx as the final transaction
		log.Printf("✅ Unwrap completed: %s", unwrapTxHash)
		// finalToAmount stays the same since it's 1:1 ratio
	}

	// Step 10: Wait for confirmation and return success
	return &dtos.TestSwapResponse{
		Success:      true,
		TxHash:       finalTxHash,
		FromToken:    inputToken,
		ToToken:      outputToken,
		FromAmount:   quote.AmountIn,
		ToAmount:     finalToAmount,
		Message:      fmt.Sprintf("Platform API swap executed successfully"),
		FeeRecipient: constants.FEE_RECIPIENT,
		FeeBips:      5,
	}, nil
}

// ExecuteSwapTransaction executes a swap transaction using transaction data from frontend
func (s *LiquidSwapService) ExecuteSwapTransaction(ctx context.Context, txData *dtos.SwapTransactionData, wallet *models.TradingWallet, privateKey string) (string, error) {
	// Parse private key
	ecdsaPrivKey, err := crypto.HexToECDSA(privateKey)
	if err != nil {
		return "", fmt.Errorf("invalid private key: %w", err)
	}

	// Verify the private key matches the wallet address
	address := crypto.PubkeyToAddress(ecdsaPrivKey.PublicKey).Hex()
	if !strings.EqualFold(address, wallet.Address) {
		return "", fmt.Errorf("private key does not match wallet address")
	}

	// Get ethereum client
	client, err := getEthClient(s.chainID.Int64())
	if err != nil {
		return "", fmt.Errorf("failed to get ETH client: %w", err)
	}

	// Get current nonce for wallet
	nonce, err := client.PendingNonceAt(ctx, common.HexToAddress(wallet.Address))
	if err != nil {
		return "", fmt.Errorf("failed to get nonce: %w", err)
	}

	// Parse transaction data
	contractAddr := common.HexToAddress(txData.To)

	// Parse calldata
	callData, err := hex.DecodeString(strings.TrimPrefix(txData.Data, "0x"))
	if err != nil {
		return "", fmt.Errorf("failed to decode transaction calldata: %w", err)
	}

	// Parse value
	value := new(big.Int)
	if txData.Value != "" && txData.Value != "0x0" {
		// Handle hex format value from frontend
		if strings.HasPrefix(txData.Value, "0x") {
			value.SetString(txData.Value[2:], 16)
		} else {
			value.SetString(txData.Value, 10)
		}
	}

	// Use default gas price for HyperEVM instead of SuggestGasPrice (which can be unreliable)
	gasPrice := s.gasPrice
	log.Printf("ℹ️ Using default gas price: %s wei (%s Gwei)", gasPrice.String(), new(big.Int).Div(gasPrice, big.NewInt(1e9)).String())

	// Estimate gas for the transaction
	gasLimit := uint64(300000) // More reasonable default for token swaps

	// Create message call to estimate gas
	msg := ethereum.CallMsg{
		From:     common.HexToAddress(wallet.Address),
		To:       &contractAddr,
		Gas:      0,
		GasPrice: gasPrice,
		Value:    value,
		Data:     callData,
	}

	// Try to estimate gas
	estimatedGas, err := client.EstimateGas(ctx, msg)
	if err != nil {
		// If gas estimation fails, use a reasonable default for swaps
		log.Printf("⚠️ Failed to estimate gas: %v. Using default gas limit: %d", err, gasLimit)
	} else {
		// Add 20% buffer to estimated gas
		gasLimit = estimatedGas + (estimatedGas / 5)
	}

	// Check wallet balance
	balance, err := client.BalanceAt(ctx, common.HexToAddress(wallet.Address), nil)
	if err != nil {
		return "", fmt.Errorf("failed to get wallet balance: %w", err)
	}

	// Calculate total needed (value + gas)
	totalNeeded := new(big.Int).Add(value, new(big.Int).Mul(gasPrice, big.NewInt(int64(gasLimit))))

	// Check if wallet has enough balance
	if balance.Cmp(totalNeeded) < 0 {
		return "", fmt.Errorf("insufficient balance: have %s, need %s (including gas)",
			balance.String(), totalNeeded.String())
	}

	// Create transaction
	tx := types.NewTransaction(
		nonce,
		contractAddr,
		value,
		gasLimit,
		gasPrice,
		callData,
	)

	// Sign transaction
	signedTx, err := types.SignTx(tx, types.NewEIP155Signer(s.chainID), ecdsaPrivKey)
	if err != nil {
		return "", fmt.Errorf("failed to sign transaction: %w", err)
	}

	// Send transaction
	err = client.SendTransaction(ctx, signedTx)
	if err != nil {
		return "", fmt.Errorf("failed to send transaction: %w", err)
	}

	txHash := signedTx.Hash().Hex()

	// Wait for transaction receipt to confirm it was mined
	for i := 0; i < 30; i++ { // Wait up to 30 seconds
		receipt, err := client.TransactionReceipt(ctx, signedTx.Hash())
		if err == nil && receipt != nil {
			if receipt.Status == 1 {
			} else {
				log.Printf("❌ Transaction failed - status: %d", receipt.Status)
				log.Printf("🔗 Failed tx: https://hyperevmscan.io/tx/%s", txHash)

				// Enhanced failure debugging
				log.Printf("🔍 Transaction Failure Analysis:")
				log.Printf("   Gas Limit: %d", gasLimit)
				log.Printf("   Gas Price: %s wei", gasPrice.String())
				log.Printf("   Gas Used: %d", receipt.GasUsed)
				log.Printf("   Block Number: %d", receipt.BlockNumber.Uint64())
				log.Printf("   Contract Address: %s", contractAddr.Hex())

				// Check if transaction ran out of gas
				if receipt.GasUsed >= gasLimit {
					log.Printf("💥 Likely cause: Transaction ran out of gas (used all %d gas)", gasLimit)
				}

				// Provide more specific error messages
				errorMsg := fmt.Sprintf("transaction failed on blockchain - status: %d, gas used: %d/%d",
					receipt.Status, receipt.GasUsed, gasLimit)

				return txHash, fmt.Errorf(errorMsg)
			}
			break
		}
		time.Sleep(1 * time.Second)
	}


	return txHash, nil
}

// ExecuteSwap executes a swap transaction using the route from the v2 API
// This implementation follows the recommended approach from LiquidSwap docs
// https://docs.liqd.ag/liquidswap-integration/execution#id-3.-using-calldata-directly-from-v2-route
func (s *LiquidSwapService) ExecuteSwap(ctx context.Context, route *SwapRouteResponse, wallet *models.TradingWallet, privateKey string) (string, error) {
	// Check if route has execution details
	if route.Execution == nil {
		return "", fmt.Errorf("route has no execution details")
	}

	// Parse private key
	ecdsaPrivKey, err := crypto.HexToECDSA(privateKey)
	if err != nil {
		return "", fmt.Errorf("invalid private key: %w", err)
	}

	// Verify the private key matches the wallet address
	address := crypto.PubkeyToAddress(ecdsaPrivKey.PublicKey).Hex()
	if !strings.EqualFold(address, wallet.Address) {
		return "", fmt.Errorf("private key does not match wallet address")
	}

	// Get ethereum client
	client, err := getEthClient(s.chainID.Int64())
	if err != nil {
		return "", fmt.Errorf("failed to get ETH client: %w", err)
	}

	// Get current nonce for wallet
	nonce, err := client.PendingNonceAt(ctx, common.HexToAddress(wallet.Address))
	if err != nil {
		return "", fmt.Errorf("failed to get nonce: %w", err)
	}

	// Parse the contract address and calldata directly from the API response
	contractAddr := common.HexToAddress(route.Execution.To)

	callData, err := hex.DecodeString(strings.TrimPrefix(route.Execution.Calldata, "0x"))
	if err != nil {
		return "", fmt.Errorf("failed to decode transaction calldata: %w", err)
	}

	// Calculate value (if swapping from HYPE/native token)
	value := new(big.Int)
	if strings.EqualFold(route.Tokens.TokenIn.Address, constants.NATIVE_HYPE) {
		// If swapping from HYPE, set value to amountIn
		value.SetString(route.AmountIn, 10)
	}

	// Dynamic Gas Price Management System
	gasPrice := s.getDynamicGasPrice(ctx, client, wallet)
	// Use gas price as-is without reduction to avoid "transaction underpriced"
	log.Printf("ℹ️ Final gas price: %s wei (%s Gwei)", gasPrice.String(), new(big.Int).Div(gasPrice, big.NewInt(1e9)).String())

	// Try to estimate gas for the transaction with adequate limit for LiquidSwap
	gasLimit := uint64(400000) // Adequate gas limit based on successful platform swaps (~384k gas)

	// Create message call to estimate gas
	msg := ethereum.CallMsg{
		From:     common.HexToAddress(wallet.Address),
		To:       &contractAddr,
		Gas:      0,
		GasPrice: gasPrice,
		Value:    value,
		Data:     callData,
	}

	// Try to estimate gas
	estimatedGas, err := client.EstimateGas(ctx, msg)
	if err != nil {
		// FIXME: LiquidSwap contract returns "Insufficient token balance" even when balance is sufficient
		// This appears to be a contract-side bug or hidden business logic requirement
		// Current workaround: log error and proceed with transaction attempt
		log.Printf("⚠️ Failed to estimate gas: %v. Using default gas limit: %d", err, gasLimit)
	} else {
		// Add reasonable buffer for successful execution
		gasLimit = estimatedGas + (estimatedGas / 10) // 10% buffer for safety
		if gasLimit > 500000 {
			gasLimit = 500000 // Cap at 500k gas for complex swaps
		}
		if gasLimit < 400000 {
			gasLimit = 400000 // Minimum 400k gas for LiquidSwap operations
		}
	}

	// Handle ERC20 token approval and balance check
	if !strings.EqualFold(route.Tokens.TokenIn.Address, "0x0000000000000000000000000000000000000000") {
		// ERC20 token swap - check and approve if needed
		tokenAddress := common.HexToAddress(route.Tokens.TokenIn.Address)
		spenderAddress := contractAddr // Aggregator contract address
		walletAddr := common.HexToAddress(wallet.Address)

		// Parse amount needed for approval
		amountIn := new(big.Int)
		amountIn.SetString(route.AmountIn, 10)

		// Check ERC20 token balance before proceeding
		balanceCallData := make([]byte, 36)                       // 4 bytes method + 32 bytes owner
		copy(balanceCallData[:4], []byte{0x70, 0xa0, 0x82, 0x31}) // balanceOf(address) method selector
		ownerBalancePadded := make([]byte, 32)
		copy(ownerBalancePadded[12:], walletAddr.Bytes()) // Address goes in last 20 bytes
		copy(balanceCallData[4:36], ownerBalancePadded)   // owner address (32 bytes)

		balanceMsg := ethereum.CallMsg{
			To:   &tokenAddress,
			Data: balanceCallData,
		}

		balanceResult, err := client.CallContract(ctx, balanceMsg, nil)
		if err != nil {
			return "", fmt.Errorf("failed to check token balance: %w", err)
		}

		tokenBalance := new(big.Int).SetBytes(balanceResult)

		// Check if wallet has enough tokens
		if tokenBalance.Cmp(amountIn) < 0 {
			return "", fmt.Errorf("insufficient token balance: have %s %s, need %s",
				tokenBalance.String(), route.Tokens.TokenIn.Address, amountIn.String())
		}

		// Check current allowance
		allowanceCallData := make([]byte, 68)                       // 4 bytes method + 32 bytes owner + 32 bytes spender
		copy(allowanceCallData[:4], []byte{0xdd, 0x62, 0xed, 0x3e}) // allowance(address,address) method selector
		// Properly pad addresses to 32 bytes
		ownerPadded := make([]byte, 32)
		spenderPadded := make([]byte, 32)
		copy(ownerPadded[12:], walletAddr.Bytes())       // Address goes in last 20 bytes
		copy(spenderPadded[12:], spenderAddress.Bytes()) // Address goes in last 20 bytes
		copy(allowanceCallData[4:36], ownerPadded)       // owner address (32 bytes)
		copy(allowanceCallData[36:68], spenderPadded)    // spender address (32 bytes)

		allowanceMsg := ethereum.CallMsg{
			To:   &tokenAddress,
			Data: allowanceCallData,
		}

		needsApproval := true
		allowanceResult, err := client.CallContract(ctx, allowanceMsg, nil)
		if err != nil {
			log.Printf("⚠️ Failed to check allowance, proceeding with approval: %v", err)
		} else {
			currentAllowance := new(big.Int).SetBytes(allowanceResult)
			log.Printf("ℹ️ Current allowance: %s, needed: %s", currentAllowance.String(), amountIn.String())

			// If allowance is sufficient, skip approval
			if currentAllowance.Cmp(amountIn) >= 0 {
					needsApproval = false
			}
		}

		if needsApproval {
			// Need to approve - create approval transaction

			// Create approval calldata: approve(spender, amount)
			approveCallData := make([]byte, 68)                       // 4 bytes method + 32 bytes spender + 32 bytes amount
			copy(approveCallData[:4], []byte{0x09, 0x5e, 0xa7, 0xb3}) // approve(address,uint256) method selector

			// Properly pad spender address to 32 bytes
			spenderApprovalPadded := make([]byte, 32)
			copy(spenderApprovalPadded[12:], spenderAddress.Bytes()) // Address goes in last 20 bytes
			copy(approveCallData[4:36], spenderApprovalPadded)       // spender address (32 bytes)

			// Use a reasonable approval amount instead of max uint256
			// Approve 10x the needed amount to avoid frequent approvals
			approvalAmount := new(big.Int).Mul(amountIn, big.NewInt(10))
			amountBytes := approvalAmount.FillBytes(make([]byte, 32)) // Ensure 32 bytes
			copy(approveCallData[36:68], amountBytes)                 // amount (32 bytes, big-endian)

			// Use fixed gas price optimized for HYPE chain
			approveGasPrice := big.NewInt(8000000000) // 8 Gwei, optimized for HYPE

			// Create approval transaction with lower gas limit
			approveNonce := nonce // Use same nonce, will increment for swap tx
			approveTx := types.NewTransaction(
				approveNonce,
				tokenAddress,
				big.NewInt(0), // No HYPE value for approval
				60000,         // Reduced gas limit for ERC20 approval
				approveGasPrice,
				approveCallData,
			)

			// Sign approval transaction
			signedApproveTx, err := types.SignTx(approveTx, types.NewEIP155Signer(s.chainID), ecdsaPrivKey)
			if err != nil {
				return "", fmt.Errorf("failed to sign approval transaction: %w", err)
			}

			// Send approval transaction
			err = client.SendTransaction(ctx, signedApproveTx)
			if err != nil {
				return "", fmt.Errorf("failed to send approval transaction: %w", err)
			}


			// Wait for approval confirmation (simple wait - in production, should poll for receipt)
			time.Sleep(3 * time.Second)

			// Increment nonce for swap transaction
			nonce++
		}
	} else {
		// HYPE swap - check balance
		balance, err := client.BalanceAt(ctx, common.HexToAddress(wallet.Address), nil)
		if err != nil {
			return "", fmt.Errorf("failed to get wallet balance: %w", err)
		}

		// Calculate total needed (value + gas)
		totalNeeded := new(big.Int).Add(value, new(big.Int).Mul(gasPrice, big.NewInt(int64(gasLimit))))

		// Check if wallet has enough balance
		if balance.Cmp(totalNeeded) < 0 {
			return "", fmt.Errorf("insufficient HYPE balance: have %s, need %s (including gas)",
				balance.String(), totalNeeded.String())
		}

	}

	// Create transaction using the data directly from the API response
	tx := types.NewTransaction(
		nonce,
		contractAddr,
		value,
		gasLimit,
		gasPrice,
		callData,
	)

	// Sign transaction
	signedTx, err := types.SignTx(tx, types.NewEIP155Signer(s.chainID), ecdsaPrivKey)
	if err != nil {
		return "", fmt.Errorf("failed to sign transaction: %w", err)
	}

	// Send transaction
	err = client.SendTransaction(ctx, signedTx)
	if err != nil {
		return "", fmt.Errorf("failed to send transaction: %w", err)
	}

	txHash := signedTx.Hash().Hex()

	// Wait for transaction receipt to confirm it was mined
	for i := 0; i < 30; i++ { // Wait up to 30 seconds
		receipt, err := client.TransactionReceipt(ctx, signedTx.Hash())
		if err == nil && receipt != nil {
			if receipt.Status == 1 {
			} else {
				log.Printf("❌ Transaction failed - status: %d", receipt.Status)
				log.Printf("🔗 Failed tx: https://hyperevmscan.io/tx/%s", txHash)

				// Enhanced failure debugging
				log.Printf("🔍 Transaction Failure Analysis:")
				log.Printf("   Gas Limit: %d", gasLimit)
				log.Printf("   Gas Price: %s wei", gasPrice.String())
				log.Printf("   Gas Used: %d", receipt.GasUsed)
				log.Printf("   Block Number: %d", receipt.BlockNumber.Uint64())
				log.Printf("   Contract Address: %s", contractAddr.Hex())

				// Check if transaction ran out of gas
				if receipt.GasUsed >= gasLimit {
					log.Printf("💥 Likely cause: Transaction ran out of gas (used all %d gas)", gasLimit)
				}

				// Provide more specific error messages
				errorMsg := fmt.Sprintf("transaction failed on blockchain - status: %d, gas used: %d/%d",
					receipt.Status, receipt.GasUsed, gasLimit)

				return txHash, fmt.Errorf(errorMsg)
			}
			break
		}
		time.Sleep(1 * time.Second)
	}


	return txHash, nil
}

// GetHypeToTokenRoute is a helper method to get a route for swapping HYPE to a token
func (s *LiquidSwapService) GetHypeToTokenRoute(ctx context.Context, tokenAddress string, hypeAmount float64, walletAddress string) (*SwapRouteResponse, error) {
	// Convert HYPE amount to wei
	amountInWei := new(big.Int)
	amountFloat := new(big.Float).SetFloat64(hypeAmount)
	amountFloat.Mul(amountFloat, new(big.Float).SetFloat64(1e18))
	amountFloat.Int(amountInWei)

	// HYPE native token address is 0x0000...0000
	hypeAddress := constants.NATIVE_HYPE

	// Get route
	return s.GetSwapRoute(ctx, hypeAddress, tokenAddress, amountInWei, walletAddress)
}

// GetEthToTokenRoute is a helper method for backward compatibility
func (s *LiquidSwapService) GetEthToTokenRoute(ctx context.Context, tokenAddress string, ethAmount float64, walletAddress string) (*SwapRouteResponse, error) {
	// This is just an alias for GetHypeToTokenRoute for backward compatibility
	return s.GetHypeToTokenRoute(ctx, tokenAddress, ethAmount, walletAddress)
}

// WrapHYPE wraps native HYPE to WHYPE tokens
func (s *LiquidSwapService) WrapHYPE(ctx context.Context, wallet *models.TradingWallet, privateKey string, amount *big.Int) (string, error) {
	// Parse private key
	ecdsaPrivKey, err := crypto.HexToECDSA(privateKey)
	if err != nil {
		return "", fmt.Errorf("invalid private key: %w", err)
	}

	// Verify the private key matches the wallet address
	address := crypto.PubkeyToAddress(ecdsaPrivKey.PublicKey).Hex()
	if !strings.EqualFold(address, wallet.Address) {
		return "", fmt.Errorf("private key does not match wallet address")
	}

	// Get ethereum client
	client, err := getEthClient(s.chainID.Int64())
	if err != nil {
		return "", fmt.Errorf("failed to get ETH client: %w", err)
	}

	// Get current nonce for wallet
	nonce, err := client.PendingNonceAt(ctx, common.HexToAddress(wallet.Address))
	if err != nil {
		return "", fmt.Errorf("failed to get nonce: %w", err)
	}

	// WHYPE contract address from constants
	whypeAddr := common.HexToAddress(constants.WHYPE_ADDRESS)

	// deposit() function signature: 0xd0e30db0
	callData := []byte{0xd0, 0xe3, 0x0d, 0xb0}

	// Use default gas price for HyperEVM instead of SuggestGasPrice (which can be unreliable)
	gasPrice := s.gasPrice
	log.Printf("ℹ️ Using default gas price: %s wei (%s Gwei)", gasPrice.String(), new(big.Int).Div(gasPrice, big.NewInt(1e9)).String())

	// Estimate gas
	gasLimit := uint64(50000) // Standard for WETH deposit

	// Check wallet balance
	balance, err := client.BalanceAt(ctx, common.HexToAddress(wallet.Address), nil)
	if err != nil {
		return "", fmt.Errorf("failed to get wallet balance: %w", err)
	}

	// Calculate total needed (amount + gas)
	totalNeeded := new(big.Int).Add(amount, new(big.Int).Mul(gasPrice, big.NewInt(int64(gasLimit))))

	if balance.Cmp(totalNeeded) < 0 {
		return "", fmt.Errorf("insufficient balance: have %s, need %s (including gas)",
			balance.String(), totalNeeded.String())
	}

	// Create transaction
	tx := types.NewTransaction(
		nonce,
		whypeAddr,
		amount, // Send HYPE as value
		gasLimit,
		gasPrice,
		callData, // deposit() call
	)

	// Sign transaction
	signedTx, err := types.SignTx(tx, types.NewEIP155Signer(s.chainID), ecdsaPrivKey)
	if err != nil {
		return "", fmt.Errorf("failed to sign transaction: %w", err)
	}

	// Send transaction
	err = client.SendTransaction(ctx, signedTx)
	if err != nil {
		return "", fmt.Errorf("failed to send transaction: %w", err)
	}

	txHash := signedTx.Hash().Hex()

	return txHash, nil
}

// UnwrapWHYPE unwraps WHYPE tokens back to native HYPE
func (s *LiquidSwapService) UnwrapWHYPE(ctx context.Context, wallet *models.TradingWallet, privateKey string, amount *big.Int) (string, error) {
	// Parse private key
	ecdsaPrivKey, err := crypto.HexToECDSA(privateKey)
	if err != nil {
		return "", fmt.Errorf("invalid private key: %w", err)
	}

	// Verify the private key matches the wallet address
	address := crypto.PubkeyToAddress(ecdsaPrivKey.PublicKey).Hex()
	if !strings.EqualFold(address, wallet.Address) {
		return "", fmt.Errorf("private key does not match wallet address")
	}

	// Get ethereum client
	client, err := getEthClient(s.chainID.Int64())
	if err != nil {
		return "", fmt.Errorf("failed to get ETH client: %w", err)
	}

	// Get current nonce for wallet
	nonce, err := client.PendingNonceAt(ctx, common.HexToAddress(wallet.Address))
	if err != nil {
		return "", fmt.Errorf("failed to get nonce: %w", err)
	}

	// WHYPE contract address from constants
	whypeAddr := common.HexToAddress(constants.WHYPE_ADDRESS)

	// withdraw(uint256) function signature: 0x2e1a7d4d + amount (32 bytes)
	callData := make([]byte, 36) // 4 bytes method + 32 bytes amount
	callData[0] = 0x2e // withdraw function signature
	callData[1] = 0x1a
	callData[2] = 0x7d
	callData[3] = 0x4d

	// Add amount (padded to 32 bytes, big-endian)
	copy(callData[4:36], common.LeftPadBytes(amount.Bytes(), 32))

	// Use default gas price for HyperEVM
	gasPrice := s.gasPrice

	// Estimate gas (withdraw typically needs more gas than deposit)
	gasLimit := uint64(60000) // Slightly higher than wrap for safety

	// Get wallet balance for gas calculation
	balance, err := client.BalanceAt(ctx, common.HexToAddress(wallet.Address), nil)
	if err != nil {
		return "", fmt.Errorf("failed to get wallet balance: %w", err)
	}

	// Calculate gas needed
	gasNeeded := new(big.Int).Mul(gasPrice, big.NewInt(int64(gasLimit)))

	if balance.Cmp(gasNeeded) < 0 {
		return "", fmt.Errorf("insufficient balance for gas: have %s HYPE, need %s for gas",
			balance.String(), gasNeeded.String())
	}

	// Create transaction (no value sent, as we're unwrapping existing WHYPE)
	tx := types.NewTransaction(
		nonce,
		whypeAddr,
		big.NewInt(0), // No HYPE value sent
		gasLimit,
		gasPrice,
		callData, // withdraw(amount) call
	)

	// Sign transaction
	signedTx, err := types.SignTx(tx, types.NewEIP155Signer(s.chainID), ecdsaPrivKey)
	if err != nil {
		return "", fmt.Errorf("failed to sign transaction: %w", err)
	}

	// Send transaction
	err = client.SendTransaction(ctx, signedTx)
	if err != nil {
		return "", fmt.Errorf("failed to send transaction: %w", err)
	}

	txHash := signedTx.Hash().Hex()

	// Wait a bit for transaction to propagate
	time.Sleep(2 * time.Second)

	return txHash, nil
}

// GetTokenToHypeRoute is a helper method to get a route for swapping a token to HYPE
func (s *LiquidSwapService) GetTokenToHypeRoute(ctx context.Context, tokenAddress string, tokenAmount float64, decimals int, walletAddress string) (*SwapRouteResponse, error) {
	// Convert token amount to wei-equivalent based on decimals
	amountInWei := new(big.Int)
	amountFloat := new(big.Float).SetFloat64(tokenAmount)

	// Calculate 10^decimals
	multiplier := new(big.Float)
	multiplier.SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(decimals)), nil))

	// Multiply amount by 10^decimals
	amountFloat.Mul(amountFloat, multiplier)
	amountFloat.Int(amountInWei)

	// HYPE native token address
	hypeAddress := constants.NATIVE_HYPE

	// Get quote
	return s.GetSwapRoute(ctx, tokenAddress, hypeAddress, amountInWei, walletAddress)
}

// GetTokenToEthRoute is a helper method for backward compatibility
func (s *LiquidSwapService) GetTokenToEthRoute(ctx context.Context, tokenAddress string, tokenAmount float64, decimals int, walletAddress string) (*SwapRouteResponse, error) {
	// This is just an alias for GetTokenToHypeRoute for backward compatibility
	return s.GetTokenToHypeRoute(ctx, tokenAddress, tokenAmount, decimals, walletAddress)
}

// getEthClient returns an ETH client for the specified chain ID
func getEthClient(chainID int64) (*ethclient.Client, error) {
	var rpcURL string

	// Select RPC URL based on chain ID
	switch chainID {
	case 1:
		// Ethereum Mainnet
		rpcURL = "https://eth.llamarpc.com"
	case 5:
		// Goerli Testnet
		rpcURL = "https://goerli.infura.io/v3/9aa3d95b3bc440fa88ea12eaa4456161"
	case 11155111:
		// Sepolia Testnet
		rpcURL = "https://sepolia.infura.io/v3/9aa3d95b3bc440fa88ea12eaa4456161"
	case 137:
		// Polygon Mainnet
		rpcURL = "https://polygon-rpc.com"
	case 80001:
		// Mumbai Testnet
		rpcURL = "https://rpc-mumbai.maticvigil.com"
	case 56:
		// BSC Mainnet
		rpcURL = "https://bsc-dataseed.binance.org"
	case 42161:
		// Arbitrum One
		rpcURL = "https://arb1.arbitrum.io/rpc"
	case 10:
		// Optimism
		rpcURL = "https://mainnet.optimism.io"
	case 999:
		// Hyperliquid
		rpcURL = "https://rpc.hyperliquid.xyz/evm"
	case 1337:
		// HyperEVM
		rpcURL = "https://rpc.hyperevm.xyz"
	default:
		return nil, fmt.Errorf("unsupported chain ID: %d", chainID)
	}

	// Connect to the Ethereum client
	client, err := ethclient.Dial(rpcURL)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to the Ethereum client: %w", err)
	}

	return client, nil
}

// ApproveToken approves a token for a spender (router) contract
func (s *LiquidSwapService) ApproveToken(ctx context.Context, wallet *models.Wallet, tokenAddress string, spenderAddress string, amount *big.Int) (string, error) {

	// ABI for ERC20 approve function
	// Function signature: approve(address spender, uint256 amount)
	methodID := "0x095ea7b3" // approve(address,uint256)

	// Get the chain ID as int64
	chainIDInt64 := s.chainID.Int64()

	// Connect to the Ethereum client
	client, err := getEthClient(chainIDInt64)
	if err != nil {
		return "", fmt.Errorf("failed to connect to the Ethereum client: %w", err)
	}
	defer client.Close()

	// Convert private key string to ECDSA private key
	privateKeyECDSA, err := crypto.HexToECDSA(wallet.PrivateKey)
	if err != nil {
		return "", fmt.Errorf("failed to parse private key: %w", err)
	}

	// Get the next nonce for the sender address
	nonce, err := client.PendingNonceAt(ctx, common.HexToAddress(wallet.Address))
	if err != nil {
		return "", fmt.Errorf("failed to get nonce: %w", err)
	}

	// Create the approval data
	// Format: methodID + padded spender address + padded amount
	spenderAddr := common.HexToAddress(spenderAddress)
	paddedSpender := common.LeftPadBytes(spenderAddr.Bytes(), 32)

	// Pad the amount to 32 bytes
	paddedAmount := common.LeftPadBytes(amount.Bytes(), 32)

	// Combine the data
	var data []byte
	data = append(data, common.FromHex(methodID)...)
	data = append(data, paddedSpender...)
	data = append(data, paddedAmount...)

	// Use default gas price for HyperEVM instead of SuggestGasPrice (which can be unreliable)
	gasPrice := s.gasPrice
	log.Printf("ℹ️ Using default gas price: %s wei (%s Gwei)", gasPrice.String(), new(big.Int).Div(gasPrice, big.NewInt(1e9)).String())

	// Create the transaction
	tokenAddr := common.HexToAddress(tokenAddress)
	tx := types.NewTransaction(
		nonce,
		tokenAddr,     // To: token contract address
		big.NewInt(0), // Value: 0 as we're just calling approve
		100000,        // Gas limit for approve
		gasPrice,
		data,
	)

	// Sign the transaction
	signedTx, err := types.SignTx(tx, types.NewEIP155Signer(s.chainID), privateKeyECDSA)
	if err != nil {
		return "", fmt.Errorf("failed to sign transaction: %w", err)
	}

	// Send the transaction
	err = client.SendTransaction(ctx, signedTx)
	if err != nil {
		return "", fmt.Errorf("failed to send approve transaction: %w", err)
	}

	return signedTx.Hash().Hex(), nil
}

// checkTokenAllowance checks if the token has sufficient allowance for the spender
func (s *LiquidSwapService) checkTokenAllowance(ctx context.Context, client *ethclient.Client, tokenAddress, ownerAddress, spenderAddress string, requiredAmount float64) (bool, error) {
	// Convert amount to Wei for comparison
	requiredAmountWei := new(big.Int)
	requiredAmountFloat := new(big.Float).SetFloat64(requiredAmount)
	requiredAmountFloat.Mul(requiredAmountFloat, new(big.Float).SetFloat64(1e18))
	requiredAmountFloat.Int(requiredAmountWei)

	// ERC20 allowance function signature: allowance(address owner, address spender) returns (uint256)
	methodID := []byte{0xdd, 0x62, 0xed, 0x3e} // allowance(address,address) selector

	// Prepare call data
	callData := make([]byte, 68) // 4 bytes method + 32 bytes owner + 32 bytes spender
	copy(callData[:4], methodID)

	// Add owner address (padded to 32 bytes)
	ownerAddr := common.HexToAddress(ownerAddress)
	copy(callData[4:36], common.LeftPadBytes(ownerAddr.Bytes(), 32))

	// Add spender address (padded to 32 bytes)
	spenderAddr := common.HexToAddress(spenderAddress)
	copy(callData[36:68], common.LeftPadBytes(spenderAddr.Bytes(), 32))

	// Call the allowance function
	tokenAddr := common.HexToAddress(tokenAddress)
	result, err := client.CallContract(ctx, ethereum.CallMsg{
		To:   &tokenAddr,
		Data: callData,
	}, nil)

	if err != nil {
		return false, fmt.Errorf("failed to call allowance function: %w", err)
	}

	// Parse the returned allowance value
	if len(result) < 32 {
		return false, fmt.Errorf("invalid allowance response length: %d", len(result))
	}

	currentAllowance := new(big.Int).SetBytes(result[:32])


	// Check if current allowance is sufficient
	return currentAllowance.Cmp(requiredAmountWei) >= 0, nil
}

// approveTokenIfNeeded approves token allowance for the spender with retry logic
func (s *LiquidSwapService) approveTokenIfNeeded(ctx context.Context, client *ethclient.Client, tokenAddress, ownerAddress, spenderAddress string, amount *big.Int, privateKey *ecdsa.PrivateKey) error {
	// Get nonce
	nonce, err := client.PendingNonceAt(ctx, common.HexToAddress(ownerAddress))
	if err != nil {
		return fmt.Errorf("failed to get nonce: %w", err)
	}

	// ERC20 approve function signature: approve(address spender, uint256 amount)
	methodID := []byte{0x09, 0x5e, 0xa7, 0xb3} // approve(address,uint256) selector

	// Prepare call data
	callData := make([]byte, 68) // 4 bytes method + 32 bytes spender + 32 bytes amount
	copy(callData[:4], methodID)

	// Add spender address (padded to 32 bytes)
	spenderAddr := common.HexToAddress(spenderAddress)
	copy(callData[4:36], common.LeftPadBytes(spenderAddr.Bytes(), 32))

	// Add amount (padded to 32 bytes)
	copy(callData[36:68], common.LeftPadBytes(amount.Bytes(), 32))

	// Get gas price
	gasPrice, err := client.SuggestGasPrice(ctx)
	if err != nil {
		gasPrice = s.gasPrice // fallback to default
	}

	// Create approval transaction
	tokenAddr := common.HexToAddress(tokenAddress)
	tx := types.NewTransaction(
		nonce,
		tokenAddr,
		big.NewInt(0), // No ETH value for ERC20 approve
		100000,        // Gas limit for approve
		gasPrice,
		callData,
	)

	// Sign transaction
	signedTx, err := types.SignTx(tx, types.NewEIP155Signer(s.chainID), privateKey)
	if err != nil {
		return fmt.Errorf("failed to sign approval transaction: %w", err)
	}

	// Send transaction
	err = client.SendTransaction(ctx, signedTx)
	if err != nil {
		return fmt.Errorf("failed to send approval transaction: %w", err)
	}


	// Wait a bit for transaction to propagate (important for subsequent swap)
	time.Sleep(2 * time.Second)

	return nil
}
