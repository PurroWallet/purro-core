package main

import (
	"context"
	"fmt"
	"log"
	"math/big"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/joho/godotenv"
	"github.com/purro-wallet/purro-core/src/config"
)

func main() {
	fmt.Println("======= WHYPE Token Approval Utility =======")

	// Load environment
	err := godotenv.Load()
	if err != nil {
		log.Fatal("Error loading .env file: ", err)
	}

	cfg, err := config.LoadConfig("")
	if err != nil {
		log.Fatal("Failed to load configuration: ", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// Connect to blockchain
	client, err := ethclient.Dial(cfg.Blockchain.RPCURL)
	if err != nil {
		log.Fatalf("Failed to connect to blockchain: %v", err)
	}

	// Parameters
	privateKeyHex := "0e1cd777e0b2160fec326d465a83d510df9f5c5d665255d0dd3f5766032695ab"
	walletAddr := "0x560D330D323F4FAD25d2FA60cD9ADf3D93101EF4"
	whypeAddr := "0x5555555555555555555555555555555555555555"
	liquidSwapAddr := "0x744489Ee3d540777A66f2cf297479745e0852f7A"

	fmt.Printf("👛 Wallet: %s\n", walletAddr)
	fmt.Printf("🪙 WHYPE Token: %s\n", whypeAddr)
	fmt.Printf("🔗 LiquidSwap Contract: %s\n", liquidSwapAddr)

	// Parse private key
	privateKey, err := crypto.HexToECDSA(privateKeyHex)
	if err != nil {
		log.Fatalf("Failed to parse private key: %v", err)
	}

	// Create approve calldata for max uint256 approval
	// approve(address spender, uint256 amount)
	// Method selector: 0x095ea7b3
	callData := make([]byte, 68)
	copy(callData[:4], []byte{0x09, 0x5e, 0xa7, 0xb3}) // approve method selector

	// Spender address (LiquidSwap) - pad to 32 bytes
	spenderBytes := common.HexToAddress(liquidSwapAddr).Bytes()
	copy(callData[16:36], spenderBytes)

	// Max uint256 approval amount  
	maxAmount := new(big.Int)
	maxAmount.SetString("115792089237316195423570985008687907853269984665640564039457584007913129639935", 10)
	maxAmountBytes := maxAmount.Bytes()
	copy(callData[68-len(maxAmountBytes):68], maxAmountBytes)

	fmt.Printf("📄 Approving max amount: %s\n", maxAmount.String())

	// Get nonce
	nonce, err := client.PendingNonceAt(ctx, common.HexToAddress(walletAddr))
	if err != nil {
		log.Fatalf("Failed to get nonce: %v", err)
	}

	// Get gas price
	gasPrice, err := client.SuggestGasPrice(ctx)
	if err != nil {
		log.Fatalf("Failed to get gas price: %v", err)
	}

	// Use 110% of suggested gas price
	gasPrice = new(big.Int).Mul(gasPrice, big.NewInt(110))
	gasPrice = gasPrice.Div(gasPrice, big.NewInt(100))

	fmt.Printf("⛽ Gas price: %s wei\n", gasPrice.String())

	// Create approve transaction
	tx := types.NewTransaction(
		nonce,
		common.HexToAddress(whypeAddr), // WHYPE contract
		big.NewInt(0),                  // value = 0 for token approval
		100000,                         // gas limit for approve
		gasPrice,
		callData,
	)

	// Get chain ID and sign
	chainID, err := client.NetworkID(ctx)
	if err != nil {
		log.Fatalf("Failed to get chain ID: %v", err)
	}

	signedTx, err := types.SignTx(tx, types.NewEIP155Signer(chainID), privateKey)
	if err != nil {
		log.Fatalf("Failed to sign transaction: %v", err)
	}

	fmt.Printf("🚀 Sending approval transaction...\n")

	// Send transaction
	err = client.SendTransaction(ctx, signedTx)
	if err != nil {
		log.Fatalf("Failed to send transaction: %v", err)
	}

	txHash := signedTx.Hash().Hex()
	fmt.Printf("✅ Approval transaction sent!\n")
	fmt.Printf("📝 Hash: %s\n", txHash)
	fmt.Printf("🔗 Explorer: https://hyperevmscan.io/tx/%s\n", txHash)

	// Wait for confirmation
	fmt.Printf("⏳ Waiting for confirmation...\n")
	time.Sleep(15 * time.Second)

	receipt, err := client.TransactionReceipt(ctx, signedTx.Hash())
	if err != nil {
		fmt.Printf("⚠️  Failed to get receipt: %v\n", err)
		return
	}

	if receipt.Status == 1 {
		fmt.Printf("🎉 SUCCESS! WHYPE approved for LiquidSwap!\n")
		fmt.Printf("⛽ Gas used: %d\n", receipt.GasUsed)
		fmt.Printf("✅ Now you can perform swaps without allowance issues\n")
	} else {
		fmt.Printf("❌ FAILED! Approval transaction reverted.\n")
		fmt.Printf("⛽ Gas used: %d\n", receipt.GasUsed)
	}
}