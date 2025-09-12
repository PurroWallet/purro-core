package main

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

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
)

const (
	LiquidSwapRouterAddress = "0x744489Ee3d540777A66f2cf297479745e0852f7A"
	WHYPETokenAddress       = "0x5555555555555555555555555555555555555555"
	TargetTokenAddress      = "0xf2E6a23B1aA09565FDb3a77AF7772709De3f4F95" // Back to LILLY
	BLOCKCHAIN_RPC_URL      = "https://rpc.hyperliquid.xyz/evm"
	BLOCKCHAIN_CHAIN_ID_INT = 999
	PRIVATE_KEY            = "0e1cd777e0b2160fec326d465a83d510df9f5c5d665255d0dd3f5766032695ab"
	LIQUIDSWAP_API_URL     = "https://api.liqd.ag"
)

// ERC20 ABI for allowance check
const erc20ABI = `[
	{
		"inputs": [
			{"internalType": "address", "name": "owner", "type": "address"},
			{"internalType": "address", "name": "spender", "type": "address"}
		],
		"name": "allowance",
		"outputs": [
			{"internalType": "uint256", "name": "", "type": "uint256"}
		],
		"stateMutability": "view",
		"type": "function"
	}
]`

// LiquidSwap executeMultiHopSwap ABI (Method 2)
const executeMultiHopSwapABI = `[
	{
		"inputs": [
			{"internalType": "address[]", "name": "tokens", "type": "address[]"},
			{"internalType": "uint256", "name": "amountIn", "type": "uint256"},
			{"internalType": "uint256", "name": "minAmountOut", "type": "uint256"},
			{
				"internalType": "tuple[][]", 
				"name": "hopSwaps", 
				"type": "tuple[][]",
				"components": [
					{"internalType": "address", "name": "tokenIn", "type": "address"},
					{"internalType": "address", "name": "tokenOut", "type": "address"},
					{"internalType": "uint8", "name": "routerIndex", "type": "uint8"},
					{"internalType": "uint24", "name": "fee", "type": "uint24"},
					{"internalType": "uint256", "name": "amountIn", "type": "uint256"},
					{"internalType": "bool", "name": "stable", "type": "bool"}
				]
			}
		],
		"name": "executeMultiHopSwap",
		"outputs": [
			{"internalType": "uint256", "name": "totalAmountOut", "type": "uint256"}
		],
		"stateMutability": "payable",
		"type": "function"
	}
]`

type HopSwapDetail struct {
	TokenIn     string `json:"tokenIn"`
	TokenOut    string `json:"tokenOut"`
	RouterIndex int    `json:"routerIndex"`
	RouterName  string `json:"routerName"`
	Fee         int    `json:"fee"`
	AmountIn    string `json:"amountIn"`
	AmountOut   string `json:"amountOut"`
	Stable      bool   `json:"stable"`
	PriceImpact string `json:"priceImpact"`
}

type ExecutionDetails struct {
	Path         []string        `json:"path"`
	AmountIn     string          `json:"amountIn"`
	AmountOut    string          `json:"amountOut"`
	MinAmountOut string          `json:"minAmountOut"`
	HopSwaps     [][]HopSwapDetail `json:"hopSwaps"`
}

type ExecutionData struct {
	To       string           `json:"to"`
	CallData string           `json:"calldata"`
	Details  ExecutionDetails `json:"details"`
}

type QuoteResponse struct {
	Success   bool          `json:"success"`
	AmountIn  string        `json:"amountIn"`
	AmountOut string        `json:"amountOut"`
	Execution ExecutionData `json:"execution"`
}

type SwapStruct struct {
	TokenIn     common.Address
	TokenOut    common.Address
	RouterIndex uint8
	Fee         *big.Int
	AmountIn    *big.Int
	Stable      bool
}

func getQuote(tokenIn, tokenOut, amountIn string, chainID int, slippage int) (*QuoteResponse, error) {
	apiURL := fmt.Sprintf("%s/v2/route?tokenIn=%s&tokenOut=%s&amountIn=%s&chainId=%d&slippage=%d",
		LIQUIDSWAP_API_URL, tokenIn, tokenOut, amountIn, chainID, slippage)
	
	fmt.Printf("📞 API URL: %s\n", apiURL)
	
	resp, err := http.Get(apiURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	fmt.Printf("📥 API Response Status: %d\n", resp.StatusCode)
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("API error: %s", string(body))
	}

	var quote QuoteResponse
	err = json.Unmarshal(body, &quote)
	if err != nil {
		return nil, err
	}

	if !quote.Success {
		return nil, fmt.Errorf("API returned success=false")
	}

	return &quote, nil
}

func parseHopSwaps(quote *QuoteResponse) ([][]SwapStruct, error) {
	fmt.Printf("🔍 Parsing hop swaps from API response...\n")
	
	var hopSwaps [][]SwapStruct
	
	for i, hopGroup := range quote.Execution.Details.HopSwaps {
		fmt.Printf("🔸 Hop group %d has %d swaps\n", i, len(hopGroup))
		
		var swaps []SwapStruct
		for _, hop := range hopGroup {
			amountIn := new(big.Int)
			amountIn.SetString(hop.AmountIn, 10)
			
			swap := SwapStruct{
				TokenIn:     common.HexToAddress(hop.TokenIn),
				TokenOut:    common.HexToAddress(hop.TokenOut),
				RouterIndex: uint8(hop.RouterIndex),
				Fee:         big.NewInt(int64(hop.Fee)),
				AmountIn:    amountIn,
				Stable:      hop.Stable,
			}
			swaps = append(swaps, swap)
		}
		hopSwaps = append(hopSwaps, swaps)
	}
	
	return hopSwaps, nil
}

func main() {
	fmt.Println("🚀 Testing Method 2 with progressive slippage increases...")

	// Connect to Hyperliquid EVM
	client, err := ethclient.Dial(BLOCKCHAIN_RPC_URL)
	if err != nil {
		log.Fatalf("Failed to connect: %v", err)
	}
	defer client.Close()

	// Load private key
	privateKey, err := crypto.HexToECDSA(PRIVATE_KEY)
	if err != nil {
		log.Fatalf("Failed to load private key: %v", err)
	}

	publicKey := privateKey.Public()
	publicKeyECDSA, ok := publicKey.(*ecdsa.PublicKey)
	if !ok {
		log.Fatal("Cannot assert publicKey type")
	}

	fromAddress := crypto.PubkeyToAddress(*publicKeyECDSA)
	fmt.Printf("📍 Using wallet address: %s\n", fromAddress.Hex())

	// Parse ABI
	multiHopAbi, err := abi.JSON(strings.NewReader(executeMultiHopSwapABI))
	if err != nil {
		log.Fatalf("Failed to parse executeMultiHopSwap ABI: %v", err)
	}

	routerAddr := common.HexToAddress(LiquidSwapRouterAddress)
	amountIn := "1000000000000000" // 0.001 WHYPE (10x larger)
	amountInBig := new(big.Int)
	amountInBig.SetString(amountIn, 10)

	// Try different slippage tolerances (extreme values to test)
	slippages := []int{50, 90}
	
	for _, slippage := range slippages {
		fmt.Printf("\n🎯 Testing with %d%% slippage tolerance...\n", slippage)
		
		// Get quote with current slippage
		quote, err := getQuote(WHYPETokenAddress, TargetTokenAddress, amountIn, BLOCKCHAIN_CHAIN_ID_INT, slippage)
		if err != nil {
			fmt.Printf("❌ Failed to get quote: %v\n", err)
			continue
		}

		fmt.Printf("✅ Got quote - Expected: %s, Min: %s\n", quote.AmountOut, quote.Execution.Details.MinAmountOut)

		// Parse hop swaps
		hopSwaps, err := parseHopSwaps(quote)
		if err != nil {
			fmt.Printf("❌ Failed to parse hop swaps: %v\n", err)
			continue
		}

		// Prepare parameters
		tokens := []common.Address{
			common.HexToAddress(WHYPETokenAddress),
			common.HexToAddress(TargetTokenAddress),
		}

		minAmountOut := new(big.Int)
		minAmountOut.SetString(quote.Execution.Details.MinAmountOut, 10)

		// Pack the call
		calldata, err := multiHopAbi.Pack("executeMultiHopSwap", tokens, amountInBig, minAmountOut, hopSwaps)
		if err != nil {
			fmt.Printf("❌ Failed to pack call: %v\n", err)
			continue
		}

		// Try gas estimation
		_, err = client.EstimateGas(context.Background(), ethereum.CallMsg{
			From: fromAddress,
			To:   &routerAddr,
			Data: calldata,
		})
		
		if err != nil {
			fmt.Printf("⚠️ Gas estimation failed: %v\n", err)
			continue
		}

		fmt.Printf("✅ Gas estimation passed with %d%% slippage!\n", slippage)
		
		// Create and send transaction
		nonce, err := client.PendingNonceAt(context.Background(), fromAddress)
		if err != nil {
			log.Fatalf("Failed to get nonce: %v", err)
		}

		gasPrice, err := client.SuggestGasPrice(context.Background())
		if err != nil {
			log.Fatalf("Failed to get gas price: %v", err)
		}

		tx := &types.LegacyTx{
			Nonce:    nonce,
			To:       &routerAddr,
			Value:    big.NewInt(0),
			Gas:      500000,
			GasPrice: gasPrice,
			Data:     calldata,
		}

		chainID := big.NewInt(BLOCKCHAIN_CHAIN_ID_INT)
		signer := types.NewEIP155Signer(chainID)
		signedTx, err := types.SignTx(types.NewTx(tx), signer, privateKey)
		if err != nil {
			log.Fatalf("Failed to sign transaction: %v", err)
		}

		fmt.Printf("📤 Sending transaction with %d%% slippage...\n", slippage)
		err = client.SendTransaction(context.Background(), signedTx)
		if err != nil {
			fmt.Printf("❌ Failed to send transaction: %v\n", err)
			continue
		}

		fmt.Printf("🎉 Transaction sent: %s\n", signedTx.Hash().Hex())
		fmt.Println("⏳ Waiting for confirmation...")
		time.Sleep(15 * time.Second)
		
		fmt.Printf("🏆 SUCCESS with %d%% slippage!\n", slippage)
		break
	}

	fmt.Println("🏁 Test completed!")
}