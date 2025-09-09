package service

import (
	"context"
	"crypto/ecdsa"
	"fmt"
	"log"
	"math/big"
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

// Close closes the blockchain client
func (s *BlockchainService) Close() {
	if s.client != nil {
		s.client.Close()
	}
}
