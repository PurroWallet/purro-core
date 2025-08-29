package api

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/purro-wallet/purro-core/src/dtos"
)

// GetInternalTransactions gets internal transactions for fee recipient address
func (e *EtherscanAPI) GetInternalTransactions(address string, fromBlock, toBlock int64) (*dtos.InternalTransactionResponse, error) {
	url := fmt.Sprintf("%s?chainid=%s&module=account&action=txlistinternal&address=%s&startblock=%d&endblock=%d&page=1&offset=100&sort=desc&apikey=%s",
		e.baseURL, e.chainID, address, fromBlock, toBlock, e.apiKey)

	resp, err := e.client.Get(url)
	if err != nil {
		return nil, fmt.Errorf("failed to make request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	var response dtos.InternalTransactionResponse
	err = json.Unmarshal(body, &response)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal internal transactions response: %w", err)
	}

	if response.Status != "1" {
		return nil, fmt.Errorf("API error: %s", response.Message)
	}

	return &response, nil
}

// GetTransactionDetails gets transaction details by hash
func (e *EtherscanAPI) GetTransactionDetails(txHash string) (*dtos.TransactionDetailsResponse, error) {
	url := fmt.Sprintf("%s?chainid=%s&module=proxy&action=eth_getTransactionByHash&txhash=%s&apikey=%s",
		e.baseURL, e.chainID, txHash, e.apiKey)

	resp, err := e.client.Get(url)
	if err != nil {
		return nil, fmt.Errorf("failed to make request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	var response dtos.TransactionDetailsResponse
	err = json.Unmarshal(body, &response)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal transaction details response: %w", err)
	}

	return &response, nil
}

// GetTransactionReceipt gets transaction receipt by hash to analyze logs
func (e *EtherscanAPI) GetTransactionReceipt(txHash string) (*dtos.TransactionReceiptResponse, error) {
	url := fmt.Sprintf("%s?chainid=%s&module=proxy&action=eth_getTransactionReceipt&txhash=%s&apikey=%s",
		e.baseURL, e.chainID, txHash, e.apiKey)

	resp, err := e.client.Get(url)
	if err != nil {
		return nil, fmt.Errorf("failed to make request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	var response dtos.TransactionReceiptResponse
	err = json.Unmarshal(body, &response)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal transaction receipt response: %w", err)
	}

	return &response, nil
}
