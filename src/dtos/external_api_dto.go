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

// InternalTransaction represents an internal transaction from Etherscan
type InternalTransaction struct {
	BlockNumber     string `json:"blockNumber"`
	TimeStamp       string `json:"timeStamp"`
	Hash            string `json:"hash"`
	From            string `json:"from"`
	To              string `json:"to"`
	Value           string `json:"value"`
	ContractAddress string `json:"contractAddress"`
	Type            string `json:"type"`
	TraceId         string `json:"traceId"`
	IsError         string `json:"isError"`
	ErrCode         string `json:"errCode"`
	Gas             string `json:"gas"`
	GasUsed         string `json:"gasUsed"`
}

// InternalTransactionResponse represents the response from internal transactions API
type InternalTransactionResponse struct {
	Status  string                `json:"status"`
	Message string                `json:"message"`
	Result  []InternalTransaction `json:"result"`
}

// TransactionDetails represents transaction details from Etherscan
type TransactionDetails struct {
	Hash             string `json:"hash"`
	BlockNumber      string `json:"blockNumber"`
	From             string `json:"from"`
	To               string `json:"to"`
	Value            string `json:"value"`
	Gas              string `json:"gas"`
	GasPrice         string `json:"gasPrice"`
	Input            string `json:"input"`
	TransactionIndex string `json:"transactionIndex"`
}

// TransactionDetailsResponse represents transaction details response
type TransactionDetailsResponse struct {
	Result TransactionDetails `json:"result"`
}

// TransactionReceiptLog represents a log entry in transaction receipt
type TransactionReceiptLog struct {
	Address          string   `json:"address"`
	Topics           []string `json:"topics"`
	Data             string   `json:"data"`
	BlockNumber      string   `json:"blockNumber"`
	TransactionHash  string   `json:"transactionHash"`
	TransactionIndex string   `json:"transactionIndex"`
	BlockHash        string   `json:"blockHash"`
	LogIndex         string   `json:"logIndex"`
	Removed          bool     `json:"removed"`
}

// TransactionReceipt represents transaction receipt from Etherscan
type TransactionReceipt struct {
	TransactionHash   string                  `json:"transactionHash"`
	TransactionIndex  string                  `json:"transactionIndex"`
	BlockHash         string                  `json:"blockHash"`
	BlockNumber       string                  `json:"blockNumber"`
	From              string                  `json:"from"`
	To                string                  `json:"to"`
	CumulativeGasUsed string                  `json:"cumulativeGasUsed"`
	GasUsed           string                  `json:"gasUsed"`
	ContractAddress   string                  `json:"contractAddress"`
	Logs              []TransactionReceiptLog `json:"logs"`
	Status            string                  `json:"status"`
}

// TransactionReceiptResponse represents transaction receipt response
type TransactionReceiptResponse struct {
	Result TransactionReceipt `json:"result"`
}
