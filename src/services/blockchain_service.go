package service

import (
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/big"
	"net/http"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"

	"github.com/purro-wallet/purro-core/src/config"
)

// BlockchainService provides methods for interacting with the blockchain
type BlockchainService struct {
	client *ethclient.Client
	config *config.BlockchainConfig
}

// TokenBalance represents a token balance from LiquidSwap API
type TokenBalance struct {
	Token    string  `json:"token"`
	Balance  string  `json:"balance"`
	Name     string  `json:"name"`
	Symbol   string  `json:"symbol"`
	Decimals int     `json:"decimals"`
	ValueUSD float64 `json:"valueUsd,omitempty"` // Calculated locally
}

// LiquidSwapBalanceResponse represents the API response structure
type LiquidSwapBalanceResponse struct {
	Success bool `json:"success"`
	Data    struct {
		Wallet             string         `json:"wallet"`
		Tokens             []TokenBalance `json:"tokens"`
		Count              int            `json:"count"`
		LimitedCount       int            `json:"limitedCount"`
		LimitApplied       bool           `json:"limitApplied"`
		ExecutionTimeMs    int            `json:"executionTimeMs"`
		ServiceStatus      string         `json:"serviceStatus"`
	} `json:"data"`
}

// NewBlockchainService creates a new blockchain service
func NewBlockchainService(cfg *config.BlockchainConfig) (*BlockchainService, error) {
	client, err := ethclient.Dial(cfg.RPCURL)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to blockchain node: %w", err)
	}

	// Check connection
	_, err = client.ChainID(context.Background())
	if err != nil {
		return nil, fmt.Errorf("failed to get chain ID: %w", err)
	}

	return &BlockchainService{
		client: client,
		config: cfg,
	}, nil
}

// GetEthBalance gets the ETH balance of an address
func (s *BlockchainService) GetEthBalance(address string) (float64, error) {
	if !strings.HasPrefix(address, "0x") {
		address = "0x" + address
	}

	account := common.HexToAddress(address)
	balance, err := s.client.BalanceAt(context.Background(), account, nil)
	if err != nil {
		return 0, fmt.Errorf("failed to get balance: %w", err)
	}

	// Convert from wei to ether
	weiPerEth := big.NewInt(10)
	weiPerEth.Exp(weiPerEth, big.NewInt(18), nil)

	fbalance := new(big.Float).SetInt(balance)
	ethValue := new(big.Float).Quo(fbalance, new(big.Float).SetInt(weiPerEth))

	result, _ := ethValue.Float64()
	return result, nil
}

// SendEth sends ETH from one address to another
func (s *BlockchainService) SendEth(ctx context.Context, fromPrivateKey string, toAddress string, amountEth float64) (string, error) {
	if !strings.HasPrefix(toAddress, "0x") {
		toAddress = "0x" + toAddress
	}

	// Parse private key
	privateKey, err := crypto.HexToECDSA(fromPrivateKey)
	if err != nil {
		return "", fmt.Errorf("invalid private key: %w", err)
	}

	// Get public key and from address
	publicKey := privateKey.Public()
	publicKeyECDSA, ok := publicKey.(*ecdsa.PublicKey)
	if !ok {
		return "", fmt.Errorf("error casting public key to ECDSA")
	}
	fromAddress := crypto.PubkeyToAddress(*publicKeyECDSA)

	// Get nonce for from address
	nonce, err := s.client.PendingNonceAt(ctx, fromAddress)
	if err != nil {
		return "", fmt.Errorf("failed to get nonce: %w", err)
	}

	// Get gas price
	gasPrice, err := s.client.SuggestGasPrice(ctx)
	if err != nil {
		return "", fmt.Errorf("failed to get gas price: %w", err)
	}

	// Convert ETH to wei
	valueWei := new(big.Int)
	valueWei.SetString(fmt.Sprintf("%.0f", amountEth*1e18), 10)

	// Create transaction data
	toAddr := common.HexToAddress(toAddress)
	gasLimit := uint64(21000) // Standard gas limit for ETH transfer

	// Get chain ID
	chainID, err := s.client.ChainID(ctx)
	if err != nil {
		return "", fmt.Errorf("failed to get chain ID: %w", err)
	}

	// Create transaction
	tx := types.NewTransaction(nonce, toAddr, valueWei, gasLimit, gasPrice, nil)

	// Sign transaction
	signedTx, err := types.SignTx(tx, types.NewEIP155Signer(chainID), privateKey)
	if err != nil {
		return "", fmt.Errorf("failed to sign transaction: %w", err)
	}

	// Send transaction
	err = s.client.SendTransaction(ctx, signedTx)
	if err != nil {
		return "", fmt.Errorf("failed to send transaction: %w", err)
	}

	txHash := signedTx.Hash().Hex()
	log.Printf("Transaction sent: %s", txHash)

	return txHash, nil
}

// WaitForTransaction waits for a transaction to be mined
func (s *BlockchainService) WaitForTransaction(ctx context.Context, txHash string) (*types.Receipt, error) {
	if !strings.HasPrefix(txHash, "0x") {
		txHash = "0x" + txHash
	}

	hash := common.HexToHash(txHash)

	for {
		receipt, err := s.client.TransactionReceipt(ctx, hash)
		if err == nil {
			return receipt, nil
		}

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
			log.Printf("Waiting for transaction %s to be mined...", txHash[:10])
		}
	}
}

// GetRealTokenBalances fetches real token balances from LiquidSwap API
func (s *BlockchainService) GetRealTokenBalances(walletAddress string) ([]TokenBalance, error) {
	// Ensure wallet address has 0x prefix
	if !strings.HasPrefix(walletAddress, "0x") {
		walletAddress = "0x" + walletAddress
	}

	// Make API request to LiquidSwap
	apiURL := fmt.Sprintf("https://api.liqd.ag/tokens/balances?wallet=%s", walletAddress)
	
	resp, err := http.Get(apiURL)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch balances from LiquidSwap API: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("LiquidSwap API returned status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	var apiResponse LiquidSwapBalanceResponse
	err = json.Unmarshal(body, &apiResponse)
	if err != nil {
		return nil, fmt.Errorf("failed to parse API response: %w", err)
	}

	if !apiResponse.Success {
		return nil, fmt.Errorf("LiquidSwap API returned success=false")
	}

	// Convert balances to readable format and calculate USD values
	var processedBalances []TokenBalance
	for _, token := range apiResponse.Data.Tokens {
		// Convert balance from string to float64
		balanceFloat, err := s.convertTokenBalance(token.Balance, token.Decimals)
		if err != nil {
			log.Printf("⚠️ Failed to convert balance for token %s: %v", token.Symbol, err)
			continue
		}

		// Skip tokens with zero balance
		if balanceFloat == 0 {
			continue
		}

		// Calculate mock USD value (in production, you'd get this from a price API)
		valueUSD := s.calculateMockUSDValue(token.Symbol, balanceFloat)

		processedToken := TokenBalance{
			Token:    token.Token,
			Balance:  fmt.Sprintf("%.6f", balanceFloat), // Store as readable string
			Name:     token.Name,
			Symbol:   token.Symbol,
			Decimals: token.Decimals,
			ValueUSD: valueUSD,
		}

		processedBalances = append(processedBalances, processedToken)
	}

	log.Printf("📊 Fetched %d token balances for wallet %s", len(processedBalances), walletAddress[:8]+"...")
	return processedBalances, nil
}

// convertTokenBalance converts raw balance string to human-readable float64
func (s *BlockchainService) convertTokenBalance(balanceStr string, decimals int) (float64, error) {
	if balanceStr == "" || balanceStr == "0" {
		return 0, nil
	}

	// Parse balance as big int
	balanceBig, success := new(big.Int).SetString(balanceStr, 10)
	if !success {
		return 0, fmt.Errorf("invalid balance string: %s", balanceStr)
	}

	// Convert from wei/token units to human readable
	divisor := new(big.Float).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(decimals)), nil))
	balanceFloat := new(big.Float).SetInt(balanceBig)
	result := new(big.Float).Quo(balanceFloat, divisor)

	resultFloat, _ := result.Float64()
	return resultFloat, nil
}

// calculateMockUSDValue calculates a mock USD value for tokens (for demo purposes)
func (s *BlockchainService) calculateMockUSDValue(symbol string, balance float64) float64 {
	// Mock price data - in production, use real price feeds
	mockPrices := map[string]float64{
		"HYPE":  0.12,   // Mock HYPE price
		"WHYPE": 0.12,   // Same as HYPE
		"LILLY": 0.85,   // Mock LILLY price
		"USD₮0": 1.0,    // Mock stablecoin
	}

	price, exists := mockPrices[symbol]
	if !exists {
		price = 0.01 // Default mock price for unknown tokens
	}

	return balance * price
}

// Close closes the blockchain client
func (s *BlockchainService) Close() {
	if s.client != nil {
		s.client.Close()
	}
}
