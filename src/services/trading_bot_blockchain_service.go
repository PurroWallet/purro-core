package service

import (
	"context"
	"encoding/hex"
	"fmt"
	"log"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

// GetWalletBalance gets the ETH balance of an address from the blockchain
func (s *TradingBotService) GetWalletBalance(ctx context.Context, address string) (float64, error) {
	return s.getEthBalance(address)
}

// getEthBalance gets the ETH balance of an address
func (s *TradingBotService) getEthBalance(address string) (float64, error) {
	return s.blockchainSvc.GetEthBalance(address)
}

// sendEthFromRoot sends ETH from the root wallet to a trading wallet
func (s *TradingBotService) sendEthFromRoot(ctx context.Context, toAddress string, amountEth float64) (string, error) {
	if s.rootWallet == nil {
		return "", fmt.Errorf("root wallet not initialized")
	}

	// Decrypt the root wallet private key
	encryptedPrivKey := s.rootWallet.EncryptedPrivateKey
	encryptedBytes, err := hex.DecodeString(encryptedPrivKey)
	if err != nil {
		return "", fmt.Errorf("invalid encrypted key format: %w", err)
	}

	privateKeyBytes, err := s.decryptAES(encryptedBytes)
	if err != nil {
		return "", fmt.Errorf("failed to decrypt root wallet private key: %w", err)
	}

	// Convert the private key bytes to a private key
	privateKeyHex := string(privateKeyBytes)
	privateKey, err := crypto.HexToECDSA(privateKeyHex)
	if err != nil {
		return "", fmt.Errorf("failed to parse private key: %w", err)
	}

	// Get the from address
	fromAddress := crypto.PubkeyToAddress(privateKey.PublicKey).Hex()
	if fromAddress != s.rootWallet.Address {
		return "", fmt.Errorf("decrypted private key does not match root wallet address")
	}

	// Create transaction
	nonce, err := s.client.PendingNonceAt(ctx, common.HexToAddress(fromAddress))
	if err != nil {
		return "", fmt.Errorf("failed to get nonce: %w", err)
	}

	// Convert ETH to wei
	amountWei := new(big.Int)
	amountWei.SetString(fmt.Sprintf("%.0f", amountEth*1e18), 10)

	// Get gas price
	gasPrice, err := s.client.SuggestGasPrice(ctx)
	if err != nil {
		return "", fmt.Errorf("failed to get gas price: %w", err)
	}

	// Create transaction
	tx := types.NewTransaction(
		nonce,
		common.HexToAddress(toAddress),
		amountWei,
		21000, // standard gas limit for ETH transfer
		gasPrice,
		nil, // no data
	)

	// Sign transaction
	signedTx, err := types.SignTx(tx, types.NewEIP155Signer(s.chainID), privateKey)
	if err != nil {
		return "", fmt.Errorf("failed to sign transaction: %w", err)
	}

	// Send transaction
	err = s.client.SendTransaction(ctx, signedTx)
	if err != nil {
		return "", fmt.Errorf("failed to send transaction: %w", err)
	}

	txHash := signedTx.Hash().Hex()
	log.Printf("📤 Sent %.6f ETH from root wallet to %s: %s", amountEth, toAddress, txHash)

	// Update root wallet balance (optimistically)
	gasInEth := new(big.Float).Quo(
		new(big.Float).SetInt(new(big.Int).Mul(gasPrice, big.NewInt(21000))),
		new(big.Float).SetInt(big.NewInt(1e18)),
	)
	gasInEthFloat, _ := gasInEth.Float64()

	s.rootWallet.Balance -= (amountEth + gasInEthFloat)
	s.rootWallet.TotalFunded += amountEth
	s.db.Save(s.rootWallet)

	return txHash, nil
}

// waitForTransaction waits for a transaction to be mined
func (s *TradingBotService) waitForTransaction(ctx context.Context, txHash string) (*types.Receipt, error) {
	return s.blockchainSvc.WaitForTransaction(ctx, txHash)
}
