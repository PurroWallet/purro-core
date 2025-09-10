package service

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"math/big"
	"net/http"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/purro-wallet/purro-core/src/constants"
	"github.com/purro-wallet/purro-core/src/models"
)

// LiquidSwapService handles integration with LiquidSwap API
type LiquidSwapService struct {
	baseURL     string
	httpClient  *http.Client
	chainID     *big.Int
	gasPrice    *big.Int
	partnerCode string
}

// NewLiquidSwapService creates a new LiquidSwap service
func NewLiquidSwapService(chainID int64) *LiquidSwapService {
	return &LiquidSwapService{
		baseURL: constants.LIQUIDSWAP_API_URL,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
		chainID:     big.NewInt(chainID),
		gasPrice:    big.NewInt(20 * 1e9),              // 20 Gwei default
		partnerCode: constants.LIQUIDSWAP_PARTNER_CODE, // Partner code for LiquidSwap integration
	}
}

// SwapQuoteRequest represents the request to get a swap quote
type SwapQuoteRequest struct {
	FromToken    string  `json:"fromToken"`
	ToToken      string  `json:"toToken"`
	Amount       string  `json:"amount"` // Amount in wei as string
	SlippageBips int     `json:"slippageBips"`
	TakerAddress string  `json:"takerAddress"`
	FeeRecipient string  `json:"feeRecipient,omitempty"`
	FeeBips      int     `json:"feeBips,omitempty"`
	PartnerCode  string  `json:"partnerCode,omitempty"`
	ChainID      int64   `json:"chainId"`
	GasPrice     *string `json:"gasPrice,omitempty"` // Optional gas price in wei
}

// SwapQuoteResponse represents the response from the swap quote API
type SwapQuoteResponse struct {
	From                string  `json:"from"`
	To                  string  `json:"to"`
	FromToken           Token   `json:"fromToken"`
	ToToken             Token   `json:"toToken"`
	FromAmount          string  `json:"fromAmount"`
	ToAmount            string  `json:"toAmount"`
	EstimatedGas        int     `json:"estimatedGas"`
	Route               []Route `json:"route"`
	Data                string  `json:"data"`
	Value               string  `json:"value"`
	GasPrice            string  `json:"gasPrice"`
	TakerAddress        string  `json:"takerAddress"`
	SpenderAddress      string  `json:"spenderAddress"`
	AggregatorAddress   string  `json:"aggregatorAddress"`
	ProtocolFee         string  `json:"protocolFee"`
	Deadline            int64   `json:"deadline"`
	ChainId             int64   `json:"chainId"`
	EstimatedGasUsd     string  `json:"estimatedGasUsd"`
	AllowanceTarget     string  `json:"allowanceTarget"`
	AdditionalAllowance []any   `json:"additionalAllowance"` // Can be expanded based on API response
	Error               string  `json:"error,omitempty"`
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

// GetSwapQuote gets a quote for a token swap from LiquidSwap
func (s *LiquidSwapService) GetSwapQuote(ctx context.Context, fromToken, toToken string, amount *big.Int, takerAddress string) (*SwapQuoteResponse, error) {
	// Prepare request
	req := SwapQuoteRequest{
		FromToken:    fromToken,
		ToToken:      toToken,
		Amount:       amount.String(),
		SlippageBips: 50, // 0.5% slippage
		TakerAddress: takerAddress,
		FeeRecipient: constants.FEE_RECIPIENT,
		FeeBips:      5, // 0.05% fee
		PartnerCode:  s.partnerCode,
		ChainID:      s.chainID.Int64(),
	}

	// Convert to JSON
	reqBody, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	// Create request
	httpReq, err := http.NewRequestWithContext(ctx, "POST", s.baseURL+"/v1/quote", bytes.NewBuffer(reqBody))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	// Send request
	resp, err := s.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	// Parse response
	var quoteResp SwapQuoteResponse
	if err := json.NewDecoder(resp.Body).Decode(&quoteResp); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	if quoteResp.Error != "" {
		return nil, fmt.Errorf("LiquidSwap API error: %s", quoteResp.Error)
	}

	return &quoteResp, nil
}

// ExecuteSwap executes a swap transaction using the quote
func (s *LiquidSwapService) ExecuteSwap(ctx context.Context, quote *SwapQuoteResponse, wallet *models.TradingWallet, privateKey string) (string, error) {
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

	// Parse aggregator address
	aggregatorAddr := common.HexToAddress(quote.AggregatorAddress)

	// Parse transaction data
	data, err := hex.DecodeString(strings.TrimPrefix(quote.Data, "0x"))
	if err != nil {
		return "", fmt.Errorf("failed to decode transaction data: %w", err)
	}

	// Parse value
	value := new(big.Int)
	value.SetString(quote.Value, 10)

	// Get nonce
	client, err := getEthClient(s.chainID.Int64())
	if err != nil {
		return "", fmt.Errorf("failed to get ETH client: %w", err)
	}

	nonce, err := client.PendingNonceAt(ctx, common.HexToAddress(wallet.Address))
	if err != nil {
		return "", fmt.Errorf("failed to get nonce: %w", err)
	}

	// Get gas price
	gasPrice := s.gasPrice
	if quote.GasPrice != "" {
		quoteGasPrice := new(big.Int)
		quoteGasPrice.SetString(quote.GasPrice, 10)
		if quoteGasPrice.Cmp(big.NewInt(0)) > 0 {
			gasPrice = quoteGasPrice
		}
	}

	// Create transaction
	tx := types.NewTransaction(
		nonce,
		aggregatorAddr,
		value,
		uint64(quote.EstimatedGas),
		gasPrice,
		data,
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
	log.Printf("📤 Swap transaction sent: %s", txHash)

	return txHash, nil
}

// GetEthToTokenQuote is a helper method to get a quote for swapping ETH to a token
func (s *LiquidSwapService) GetEthToTokenQuote(ctx context.Context, tokenAddress string, ethAmount float64, walletAddress string) (*SwapQuoteResponse, error) {
	// Convert ETH amount to wei
	amountInWei := new(big.Int)
	amountFloat := new(big.Float).SetFloat64(ethAmount)
	amountFloat.Mul(amountFloat, new(big.Float).SetFloat64(1e18))
	amountFloat.Int(amountInWei)

	// ETH address is 0x0000...0000
	ethAddress := "0x0000000000000000000000000000000000000000"

	// Get quote
	return s.GetSwapQuote(ctx, ethAddress, tokenAddress, amountInWei, walletAddress)
}

// GetTokenToEthQuote is a helper method to get a quote for swapping a token to ETH
func (s *LiquidSwapService) GetTokenToEthQuote(ctx context.Context, tokenAddress string, tokenAmount float64, decimals int, walletAddress string) (*SwapQuoteResponse, error) {
	// Convert token amount to wei-equivalent based on decimals
	amountInWei := new(big.Int)
	amountFloat := new(big.Float).SetFloat64(tokenAmount)

	// Calculate 10^decimals
	multiplier := new(big.Float)
	multiplier.SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(decimals)), nil))

	// Multiply amount by 10^decimals
	amountFloat.Mul(amountFloat, multiplier)
	amountFloat.Int(amountInWei)

	// ETH address is 0x0000...0000
	ethAddress := "0x0000000000000000000000000000000000000000"

	// Get quote
	return s.GetSwapQuote(ctx, tokenAddress, ethAddress, amountInWei, walletAddress)
}

// getEthClient returns an ETH client for the specified chain ID
// This should be replaced with your actual client implementation
func getEthClient(chainID int64) (*ethClient, error) {
	// Return mock client for now
	return &ethClient{chainID: chainID}, nil
}

// Mock ethClient for testing
type ethClient struct {
	chainID int64
}

func (c *ethClient) PendingNonceAt(ctx context.Context, address common.Address) (uint64, error) {
	// Mock implementation
	return 0, nil
}

func (c *ethClient) SendTransaction(ctx context.Context, tx *types.Transaction) error {
	// Mock implementation
	return nil
}
