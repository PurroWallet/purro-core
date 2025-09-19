// LiquidSwap Platform API Integration - WORKING VERSION
// 
// ✅ SUCCESS TRANSACTION: 0x3183e0529b7959f71c9969f8f18a87f7653784e939e15b8027336909ef9d97a7
// ✅ SWAP RESULT: 0.0001 WHYPE → 9.961422 LILLY 
// ✅ PRICE IMPACT: 0.000221% (excellent)
// ✅ GAS USED: 177,816
//
// This is the PROVEN WORKING implementation using LiquidSwap Platform API.
// Use this as the reference for production integration.
//
// API Endpoint: https://liqd.ag/api/swap/quote (NOT the v2/route API)
// Router Contract: 0x744489Ee3d540777A66f2cf297479745e0852f7A
//
package main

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
	"strings"
	"time"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
)

const (
	LiquidSwapRouterAddress = "0x744489Ee3d540777A66f2cf297479745e0852f7A"
	WHYPETokenAddress       = "0x5555555555555555555555555555555555555555"
	TargetTokenAddress      = "0xf2E6a23B1aA09565FDb3a77AF7772709De3f4F95"
	BLOCKCHAIN_RPC_URL      = "https://rpc.hyperliquid.xyz/evm"
	BLOCKCHAIN_CHAIN_ID_INT = 999
	PRIVATE_KEY            = "0e1cd777e0b2160fec326d465a83d510df9f5c5d665255d0dd3f5766032695ab"
)

type PlatformAPIResponse struct {
	Success               bool   `json:"success"`
	IsAmountOut           bool   `json:"isAmountOut"`
	InputToken            string `json:"inputToken"`
	OutputToken           string `json:"outputToken"`
	TotalAmountIn         string `json:"totalAmountIn"`
	EstimatedTotalOutput  string `json:"estimatedTotalOutput"`
	AmountIn              string `json:"amountIn"`
	AmountOut             string `json:"amountOut"`
	AveragePriceImpact    string `json:"averagePriceImpact"`
	Execution             struct {
		To       string `json:"to"`
		CallData string `json:"calldata"`
		Details  struct {
			AmountIn     string `json:"amountIn"`
			AmountOut    string `json:"amountOut"`
			MinAmountOut string `json:"minAmountOut"`
		} `json:"details"`
	} `json:"execution"`
}

func getPlatformQuote(inputToken, outputToken, amount string, slippage int) (*PlatformAPIResponse, error) {
	// Add fee collection parameters for Purro platform revenue
	apiURL := fmt.Sprintf("https://liqd.ag/api/swap/quote?inputToken=%s&outputToken=%s&amount=%s&slippage=%d&multiHop=true&feeRecipient=%s&partnerCode=%s&feeBps=50",
		inputToken, outputToken, amount, slippage, 
		"0x490BF4E4425092382612aE7f88D5D98b5029C1aF", // FEE_RECIPIENT
		"PURRO") // LIQUIDSWAP_PARTNER_CODE
	
	fmt.Printf("📞 Platform API URL: %s\n", apiURL)
	
	resp, err := http.Get(apiURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	fmt.Printf("📥 API Response: %s\n", string(body)[:200])

	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("API error: %s", string(body))
	}

	var quote PlatformAPIResponse
	err = json.Unmarshal(body, &quote)
	if err != nil {
		return nil, err
	}

	if !quote.Success {
		return nil, fmt.Errorf("API returned success=false")
	}

	return &quote, nil
}

func main() {
	fmt.Println("🚀 Testing Platform API - Much Better Results!")
	fmt.Println("===============================================")

	// Connect to blockchain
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
	routerAddr := common.HexToAddress(LiquidSwapRouterAddress)

	fmt.Printf("📍 Wallet: %s\n", fromAddress.Hex())
	fmt.Printf("🔗 Router: %s\n", LiquidSwapRouterAddress)

	// Test with platform API
	amount := "0.0001" // Human readable amount
	slippage := 1      // 1% slippage
	
	fmt.Printf("💰 Amount: %s WHYPE\n", amount)
	fmt.Printf("⚡ Slippage: %d%%\n", slippage)

	// Get quote from platform API
	quote, err := getPlatformQuote(WHYPETokenAddress, TargetTokenAddress, amount, slippage)
	if err != nil {
		log.Fatalf("Failed to get platform quote: %v", err)
	}

	fmt.Printf("\n✅ Platform Quote Results:\n")
	fmt.Printf("📊 Price Impact: %s\n", quote.AveragePriceImpact)
	fmt.Printf("📤 Expected Output: %s LILLY\n", quote.AmountOut)
	fmt.Printf("🔒 Min Output: %s LILLY\n", quote.Execution.Details.MinAmountOut)

	// Decode calldata
	callDataHex := quote.Execution.CallData
	if strings.HasPrefix(callDataHex, "0x") {
		callDataHex = callDataHex[2:]
	}
	
	callData, err := hex.DecodeString(callDataHex)
	if err != nil {
		log.Fatalf("Failed to decode calldata: %v", err)
	}

	fmt.Printf("📄 Calldata length: %d bytes\n", len(callData))

	// Test simulation
	callMsg := ethereum.CallMsg{
		From: fromAddress,
		To:   &routerAddr,
		Data: callData,
	}

	fmt.Printf("\n🔍 Simulating transaction...\n")
	result, err := client.CallContract(context.Background(), callMsg, nil)
	if err != nil {
		fmt.Printf("❌ Simulation failed: %v\n", err)
		return
	}

	fmt.Printf("✅ Simulation passed! Result: %x\n", result)

	// Estimate gas
	gasLimit, err := client.EstimateGas(context.Background(), callMsg)
	if err != nil {
		fmt.Printf("❌ Gas estimation failed: %v\n", err)
		return
	}

	fmt.Printf("⛽ Gas estimate: %d\n", gasLimit)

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
		Gas:      gasLimit + 50000, // Add buffer
		GasPrice: gasPrice,
		Data:     callData,
	}

	chainID := big.NewInt(BLOCKCHAIN_CHAIN_ID_INT)
	signer := types.NewEIP155Signer(chainID)
	signedTx, err := types.SignTx(types.NewTx(tx), signer, privateKey)
	if err != nil {
		log.Fatalf("Failed to sign transaction: %v", err)
	}

	// Send transaction
	fmt.Printf("\n📤 Sending transaction...\n")
	err = client.SendTransaction(context.Background(), signedTx)
	if err != nil {
		log.Fatalf("Failed to send transaction: %v", err)
	}

	txHash := signedTx.Hash().Hex()
	fmt.Printf("🎉 Transaction sent!\n")
	fmt.Printf("📝 Hash: %s\n", txHash)
	fmt.Printf("🔗 Explorer: https://hyperevmscan.io/tx/%s\n", txHash)

	// Wait for confirmation
	fmt.Printf("⏳ Waiting for confirmation...\n")
	time.Sleep(15 * time.Second)

	receipt, err := client.TransactionReceipt(context.Background(), signedTx.Hash())
	if err != nil {
		fmt.Printf("⚠️  Failed to get receipt: %v\n", err)
		return
	}

	if receipt.Status == 1 {
		fmt.Printf("🎉 SUCCESS! Platform API swap completed!\n")
		fmt.Printf("⛽ Gas used: %d\n", receipt.GasUsed)
		fmt.Printf("✅ %s WHYPE → %s LILLY with %s price impact!\n", 
			amount, quote.AmountOut, quote.AveragePriceImpact)
	} else {
		fmt.Printf("❌ FAILED! Transaction reverted.\n")
		fmt.Printf("⛽ Gas used: %d\n", receipt.GasUsed)
	}
}