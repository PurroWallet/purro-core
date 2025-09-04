package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/purro-wallet/purro-core/src/constants"
	"github.com/purro-wallet/purro-core/src/dtos"
)

type EtherscanAPI struct {
	baseURL       string
	chainID       string
	apiKeys       []string  // Multiple API keys
	currentKeyIdx int       // Current key index
	keyMutex      sync.Mutex // Mutex for key rotation
	client        *http.Client
}

// NewEtherscanAPI creates a new EtherscanAPI with multiple keys for rotation
func NewEtherscanAPI(apiKeys string) *EtherscanAPI {
	// Parse comma-separated keys
	keys := strings.Split(apiKeys, ",")
	
	// Trim whitespace from each key
	for i, key := range keys {
		keys[i] = strings.TrimSpace(key)
	}
	
	fmt.Printf("🔑 Initialized Etherscan API with %d keys for rotation and failover\n", len(keys))
	
	return &EtherscanAPI{
		baseURL:       "https://api.etherscan.io/v2/api", // Etherscan V2 API
		chainID:       "999",                             // HyperEVM chain ID
		apiKeys:       keys,
		currentKeyIdx: 0,
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// getCurrentAPIKey gets the current API key in a thread-safe manner
func (e *EtherscanAPI) getCurrentAPIKey() string {
	e.keyMutex.Lock()
	defer e.keyMutex.Unlock()
	
	if len(e.apiKeys) == 0 {
		return ""
	}
	
	return e.apiKeys[e.currentKeyIdx]
}

// rotateToNextKey rotates to the next available API key
func (e *EtherscanAPI) rotateToNextKey() {
	e.keyMutex.Lock()
	defer e.keyMutex.Unlock()
	
	if len(e.apiKeys) <= 1 {
		return // No other keys to rotate to
	}
	
	oldIdx := e.currentKeyIdx
	e.currentKeyIdx = (e.currentKeyIdx + 1) % len(e.apiKeys)
	
	fmt.Printf("🔄 API Key rotated: [%d] → [%d] (%s → %s)\n", 
		oldIdx, e.currentKeyIdx, 
		e.maskAPIKey(e.apiKeys[oldIdx]), 
		e.maskAPIKey(e.apiKeys[e.currentKeyIdx]))
}

// maskAPIKey masks API key for logging (shows first 4 and last 4 chars)
func (e *EtherscanAPI) maskAPIKey(key string) string {
	if len(key) <= 8 {
		return "****"
	}
	return key[:4] + "****" + key[len(key)-4:]
}

// makeRequestWithKeyRotation makes HTTP request with automatic key rotation on rate limits
func (e *EtherscanAPI) makeRequestWithKeyRotation(endpoint string, maxRetries int) ([]byte, error) {
	keysAttempted := make(map[string]bool)
	
	for attempt := 0; attempt <= maxRetries; attempt++ {
		currentKey := e.getCurrentAPIKey()
		if currentKey == "" {
			return nil, fmt.Errorf("no API keys available")
		}
		
		url := fmt.Sprintf("%s%s&apikey=%s", e.baseURL, endpoint, currentKey)
		
		resp, err := e.client.Get(url)
		if err != nil {
			fmt.Printf("⚠️ Request failed (attempt %d): %v\n", attempt+1, err)
			if attempt < maxRetries {
				time.Sleep(time.Duration(attempt+1) * time.Second)
				continue
			}
			return nil, fmt.Errorf("failed to make request after %d attempts: %w", maxRetries+1, err)
		}
		defer resp.Body.Close()

		body, err := io.ReadAll(resp.Body)
		if err != nil {
			fmt.Printf("⚠️ Failed to read response (attempt %d): %v\n", attempt+1, err)
			if attempt < maxRetries {
				time.Sleep(time.Duration(attempt+1) * time.Second)
				continue
			}
			return nil, fmt.Errorf("failed to read response after %d attempts: %w", maxRetries+1, err)
		}

		// Check if response contains rate limit error
		bodyStr := string(body)
		if strings.Contains(bodyStr, "Max calls per sec rate limit reached") || 
		   strings.Contains(bodyStr, "rate limit") {
			
			keysAttempted[currentKey] = true
			
			// If we've tried all keys, wait and retry with first key
			if len(keysAttempted) >= len(e.apiKeys) {
				if attempt == maxRetries {
					return nil, fmt.Errorf("rate limit exceeded on all API keys after %d attempts", maxRetries+1)
				}
				waitTime := time.Duration(attempt+2) * time.Second
				fmt.Printf("⚠️ All %d API keys rate limited, waiting %v before retry...\n", len(e.apiKeys), waitTime)
				time.Sleep(waitTime)
				keysAttempted = make(map[string]bool) // Reset attempted keys
				continue
			}
			
			// Rotate to next key
			fmt.Printf("⚠️ Rate limit hit with key %s, rotating to next key...\n", e.maskAPIKey(currentKey))
			e.rotateToNextKey()
			continue
		}

		// Success
		return body, nil
	}
	
	return nil, fmt.Errorf("unexpected end of retry loop")
}

// GetLatestBlockNumber gets the latest block number from Etherscan
func (e *EtherscanAPI) GetLatestBlockNumber() (int64, error) {
	endpoint := fmt.Sprintf("?chainid=%s&module=proxy&action=eth_blockNumber", e.chainID)
	
	body, err := e.makeRequestWithKeyRotation(endpoint, 3)
	if err != nil {
		return 0, fmt.Errorf("failed to get latest block: %w", err)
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

// GetAllTokenTransfersInRange gets token transfers for the specific aggregator contract
// Focus on transfers involving the aggregator contract: 0x744489Ee3d540777A66f2cf297479745e0852f7A
func (e *EtherscanAPI) GetAllTokenTransfersInRange(fromBlock, toBlock int64) (*dtos.TokenTransferResponse, error) {
	// Only scan transfers for the specific aggregator contract
	aggregatorAddress := constants.AGGREGATOR_ADDRESS
	
	transfers, err := e.GetTokenTransferEvents(aggregatorAddress, fromBlock, toBlock)
	if err != nil {
		return nil, fmt.Errorf("failed to get token transfers for aggregator %s: %w", aggregatorAddress, err)
	}

	return transfers, nil
}

// GetNormalTransactions gets normal transactions for an address
func (e *EtherscanAPI) GetNormalTransactions(address string, startBlock, endBlock int64, page, offset int) (*dtos.ExternalAPIResponse, error) {
	endpoint := fmt.Sprintf("?chainid=%s&module=account&action=txlist&address=%s&startblock=%d&endblock=%d&page=%d&offset=%d&sort=desc",
		e.chainID, address, startBlock, endBlock, page, offset)
	
	body, err := e.makeRequestWithKeyRotation(endpoint, 3)
	if err != nil {
		return nil, fmt.Errorf("failed to make request: %w", err)
	}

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
	endpoint := fmt.Sprintf("?chainid=%s&module=logs&action=getLogs&fromBlock=%d&toBlock=%d&topic0=%s&page=1&offset=100",
		e.chainID, fromBlock, toBlock, transferTopic)
	
	body, err := e.makeRequestWithKeyRotation(endpoint, 3)
	if err != nil {
		return nil, fmt.Errorf("failed to make request: %w", err)
	}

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
	endpoint := fmt.Sprintf("?chainid=%s&module=account&action=tokentx&address=%s&startblock=%d&endblock=%d&page=1&offset=100&sort=desc",
		e.chainID, address, fromBlock, toBlock)
	
	body, err := e.makeRequestWithKeyRotation(endpoint, 3)
	if err != nil {
		return nil, fmt.Errorf("failed to make request: %w", err)
	}

	// First parse into a flexible structure to handle both array and string results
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

	// Try to parse result as array of token transfers
	var transfers []dtos.TokenTransferEvent
	err = json.Unmarshal(rawResponse.Result, &transfers)
	if err != nil {
		// If it fails, result might be a string (error case)
		var resultString string
		if json.Unmarshal(rawResponse.Result, &resultString) == nil {
			return nil, fmt.Errorf("API returned error for address %s: %s", address, resultString)
		}
		return nil, fmt.Errorf("failed to parse token transfers for address %s: %w", address, err)
	}

	return &dtos.TokenTransferResponse{
		Status:  rawResponse.Status,
		Message: rawResponse.Message,
		Result:  transfers,
	}, nil
}
