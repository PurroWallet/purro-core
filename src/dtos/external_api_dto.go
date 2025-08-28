package dtos

// ====================
// External API DTOs (for Etherscan responses)
// ====================

// TokenTransferEvent represents a token transfer event from Etherscan
type TokenTransferEvent struct {
	BlockNumber     string `json:"blockNumber"`
	TimeStamp       string `json:"timeStamp"`
	Hash            string `json:"hash"`
	From            string `json:"from"`
	To              string `json:"to"`
	Value           string `json:"value"`
	ContractAddress string `json:"contractAddress"`
	TokenName       string `json:"tokenName"`
	TokenSymbol     string `json:"tokenSymbol"`
	TokenDecimal    string `json:"tokenDecimal"`
	Gas             string `json:"gas"`
	GasPrice        string `json:"gasPrice"`
	GasUsed         string `json:"gasUsed"`
}

// TokenTransferResponse represents the response from Etherscan token transfer API
type TokenTransferResponse struct {
	Status  string               `json:"status"`
	Message string               `json:"message"`
	Result  []TokenTransferEvent `json:"result"`
}

// ExternalTransaction represents a transaction from external API
type ExternalTransaction struct {
	Hash        string `json:"hash"`
	BlockNumber string `json:"blockNumber"`
	TimeStamp   string `json:"timeStamp"`
	From        string `json:"from"`
	To          string `json:"to"`
	Value       string `json:"value"`
	Gas         string `json:"gas"`
	GasPrice    string `json:"gasPrice"`
	GasUsed     string `json:"gasUsed"`
}

// ExternalAPIResponse represents a generic external API response
type ExternalAPIResponse struct {
	Status  string      `json:"status"`
	Message string      `json:"message"`
	Result  interface{} `json:"result"`
}

// EventLog represents a log entry from smart contract events
type EventLog struct {
	Address         string   `json:"address"`
	Topics          []string `json:"topics"`
	Data            string   `json:"data"`
	BlockNumber     string   `json:"blockNumber"`
	TimeStamp       string   `json:"timeStamp"`
	TransactionHash string   `json:"transactionHash"`
}

// EventLogsResponse represents the response from event logs API
type EventLogsResponse struct {
	Status  string     `json:"status"`
	Message string     `json:"message"`
	Result  []EventLog `json:"result"`
}
