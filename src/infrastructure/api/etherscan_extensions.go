package api

import (
	"encoding/json"
	"fmt"

	"github.com/purro-wallet/purro-core/src/dtos"
)

// GetInternalTransactions gets internal transactions for fee recipient address
func (e *EtherscanAPI) GetInternalTransactions(address string, fromBlock, toBlock int64) (*dtos.InternalTransactionResponse, error) {
	endpoint := fmt.Sprintf("?chainid=%s&module=account&action=txlistinternal&address=%s&startblock=%d&endblock=%d&page=1&offset=100&sort=desc",
		e.chainID, address, fromBlock, toBlock)
	
	body, err := e.makeRequestWithKeyRotation(endpoint, 3)
	if err != nil {
		return nil, fmt.Errorf("failed to make request: %w", err)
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
	endpoint := fmt.Sprintf("?chainid=%s&module=proxy&action=eth_getTransactionByHash&txhash=%s", e.chainID, txHash)
	
	body, err := e.makeRequestWithKeyRotation(endpoint, 3)
	if err != nil {
		return nil, fmt.Errorf("failed to make request: %w", err)
	}

	// First parse into a flexible structure to handle both object and string results
	var rawResponse struct {
		Status  string          `json:"status"`
		Message string          `json:"message"`
		Result  json.RawMessage `json:"result"`
	}

	err = json.Unmarshal(body, &rawResponse)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal raw response: %w", err)
	}

	// Check if result is null (transaction not found)
	if string(rawResponse.Result) == "null" {
		return nil, fmt.Errorf("transaction not found: %s", txHash)
	}

	// Try to parse result as TransactionDetails object
	var transactionDetails dtos.TransactionDetails
	err = json.Unmarshal(rawResponse.Result, &transactionDetails)
	if err != nil {
		// If it fails, result might be a string (error case)
		var resultString string
		if json.Unmarshal(rawResponse.Result, &resultString) == nil {
			return nil, fmt.Errorf("API returned error for transaction %s: %s", txHash, resultString)
		}
		return nil, fmt.Errorf("failed to parse transaction details for %s: %w", txHash, err)
	}

	return &dtos.TransactionDetailsResponse{
		Result: transactionDetails,
	}, nil
}

// GetTransactionReceipt gets transaction receipt by hash to analyze logs
func (e *EtherscanAPI) GetTransactionReceipt(txHash string) (*dtos.TransactionReceiptResponse, error) {
	endpoint := fmt.Sprintf("?chainid=%s&module=proxy&action=eth_getTransactionReceipt&txhash=%s", e.chainID, txHash)
	
	body, err := e.makeRequestWithKeyRotation(endpoint, 3)
	if err != nil {
		return nil, fmt.Errorf("failed to make request: %w", err)
	}

	var response dtos.TransactionReceiptResponse
	err = json.Unmarshal(body, &response)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal transaction receipt response: %w", err)
	}

	return &response, nil
}
