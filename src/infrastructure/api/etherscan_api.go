package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/purro-wallet/purro-core/src/constants"
	"github.com/purro-wallet/purro-core/src/dtos"
)

type EtherscanAPI struct {
	baseURL string
	chainID string
	apiKey  string
	client  *http.Client
}

func NewEtherscanAPI(apiKey string) *EtherscanAPI {
	return &EtherscanAPI{
		baseURL: "https://api.etherscan.io/v2/api", // Etherscan V2 API
		chainID: "999",                             // HyperEVM chain ID
		apiKey:  apiKey,
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// GetLatestBlockNumber gets the latest block number from Etherscan
func (e *EtherscanAPI) GetLatestBlockNumber() (int64, error) {
	url := fmt.Sprintf("%s?chainid=%s&module=proxy&action=eth_blockNumber&apikey=%s",
		e.baseURL, e.chainID, e.apiKey)

	resp, err := e.client.Get(url)
	if err != nil {
		return 0, fmt.Errorf("failed to get latest block: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, fmt.Errorf("failed to read response: %w", err)
	}

	var response struct {
		Result string `json:"result"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return 0, fmt.Errorf("failed to parse response: %w", err)
	}

	// Convert hex to decimal
	var blockNumber int64
	if _, err := fmt.Sscanf(response.Result, "0x%x", &blockNumber); err != nil {
		return 0, fmt.Errorf("failed to parse block number: %w", err)
	}

	return blockNumber, nil
}

// GetAllTokenTransfersInRange gets all token transfers in a block range (no specific address)
// Note: This is a workaround since Etherscan requires an address. We'll scan all known DEX addresses.
func (e *EtherscanAPI) GetAllTokenTransfersInRange(fromBlock, toBlock int64) (*dtos.TokenTransferResponse, error) {
	// Get all DEX router addresses from constants
	allDEXRouters := constants.GetAllDEXRouters()
	var dexAddresses []string
	for _, router := range allDEXRouters {
		dexAddresses = append(dexAddresses, router.Address)
	}

	var allTransfers []dtos.TokenTransferEvent

	fmt.Printf("🔍 Scanning %d DEX routers for token transfers (blocks %d-%d)...\n", len(dexAddresses), fromBlock, toBlock)

	// Get transfers for each DEX address to discover active traders
	for i, dexAddress := range dexAddresses {
		transfers, err := e.GetTokenTransferEvents(dexAddress, fromBlock, toBlock)
		if err != nil {
			fmt.Printf("❌ Failed to get transfers for DEX %s: %v\n", dexAddress, err)
			continue
		}

		// Add all transfers from this DEX
		allTransfers = append(allTransfers, transfers.Result...)

		fmt.Printf("✅ DEX %d/%d: %s - Found %d transfers\n", i+1, len(dexAddresses), dexAddress[:10]+"...", len(transfers.Result))
	}

	fmt.Printf("📊 Collected %d total transfers from %d DEX routers\n", len(allTransfers), len(dexAddresses))

	return &dtos.TokenTransferResponse{
		Status:  "1",
		Message: "OK",
		Result:  allTransfers,
	}, nil
}

// GetNormalTransactions gets normal transactions for an address
func (e *EtherscanAPI) GetNormalTransactions(address string, startBlock, endBlock int64, page, offset int) (*dtos.ExternalAPIResponse, error) {
	url := fmt.Sprintf("%s?chainid=%s&module=account&action=txlist&address=%s&startblock=%d&endblock=%d&page=%d&offset=%d&sort=desc&apikey=%s",
		e.baseURL, e.chainID, address, startBlock, endBlock, page, offset, e.apiKey)

	resp, err := e.client.Get(url)
	if err != nil {
		return nil, fmt.Errorf("failed to make request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	// Log response for debugging
	fmt.Printf("API Response: %s\n", string(body))

	// First parse into a flexible structure
	var rawResponse struct {
		Status  string          `json:"status"`
		Message string          `json:"message"`
		Result  json.RawMessage `json:"result"`
	}

	err = json.Unmarshal(body, &rawResponse)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal raw response: %w", err)
	}

	if rawResponse.Status != "1" {
		return nil, fmt.Errorf("API error: %s", rawResponse.Message)
	}

	// Try to parse result as array of transactions
	var transactions []dtos.ExternalTransaction
	err = json.Unmarshal(rawResponse.Result, &transactions)
	if err != nil {
		// If it fails, result might be a string (error case)
		var resultString string
		if json.Unmarshal(rawResponse.Result, &resultString) == nil {
			return nil, fmt.Errorf("API returned error: %s", resultString)
		}
		return nil, fmt.Errorf("failed to parse transactions: %w", err)
	}

	return &dtos.ExternalAPIResponse{
		Status:  rawResponse.Status,
		Message: rawResponse.Message,
		Result:  transactions,
	}, nil
}

// GetRecentTransactions gets recent transactions (last 24h)
func (e *EtherscanAPI) GetRecentTransactions(address string) (*dtos.ExternalAPIResponse, error) {
	// Get latest 20 transactions for debugging
	return e.GetNormalTransactions(address, 0, 99999999, 1, 20)
}

// GetEventLogs gets event logs for swap volume calculation
func (e *EtherscanAPI) GetEventLogs(address string, fromBlock, toBlock int64) (*dtos.EventLogsResponse, error) {
	// Transfer event signature: Transfer(address,address,uint256)
	transferTopic := "0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef"

	// Get logs without specific address filter to see all Transfer events in the block range
	url := fmt.Sprintf("%s?chainid=%s&module=logs&action=getLogs&fromBlock=%d&toBlock=%d&topic0=%s&page=1&offset=100&apikey=%s",
		e.baseURL, e.chainID, fromBlock, toBlock, transferTopic, e.apiKey)

	resp, err := e.client.Get(url)
	if err != nil {
		return nil, fmt.Errorf("failed to make request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	// Log response for debugging
	fmt.Printf("Event Logs Response: %s\n", string(body))

	var response dtos.EventLogsResponse
	err = json.Unmarshal(body, &response)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal logs response: %w", err)
	}

	if response.Status != "1" {
		return nil, fmt.Errorf("API error: %s", response.Message)
	}

	return &response, nil
}

// GetTokenTransferEvents gets ERC20 token transfer events for an address
func (e *EtherscanAPI) GetTokenTransferEvents(address string, fromBlock, toBlock int64) (*dtos.TokenTransferResponse, error) {
	url := fmt.Sprintf("%s?chainid=%s&module=account&action=tokentx&address=%s&startblock=%d&endblock=%d&page=1&offset=100&sort=desc&apikey=%s",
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

	// Log response for debugging
	fmt.Printf("Token Transfer Response: %s\n", string(body))

	var response dtos.TokenTransferResponse
	err = json.Unmarshal(body, &response)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal token transfer response: %w", err)
	}

	if response.Status != "1" {
		return nil, fmt.Errorf("API error: %s", response.Message)
	}

	return &response, nil
}
