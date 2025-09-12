package constants

// ERC20 ABI for token balance queries
const ERC20_ABI = `[
	{
		"constant": true,
		"inputs": [{"name": "_owner", "type": "address"}],
		"name": "balanceOf",
		"outputs": [{"name": "balance", "type": "uint256"}],
		"type": "function"
	},
	{
		"constant": true,
		"inputs": [],
		"name": "decimals",
		"outputs": [{"name": "", "type": "uint8"}],
		"type": "function"
	},
	{
		"constant": true,
		"inputs": [],
		"name": "symbol",
		"outputs": [{"name": "", "type": "string"}],
		"type": "function"
	},
	{
		"constant": true,
		"inputs": [],
		"name": "name",
		"outputs": [{"name": "", "type": "string"}],
		"type": "function"
	}
]`

// Gas estimation constants
const (
	SWAP_GAS_ESTIMATE     = 250000  // Typical gas for swap transactions
	GAS_BUFFER_MULTIPLIER = 1.5     // 50% buffer for gas estimation
	MIN_HYPE_RESERVE      = 0.005   // Minimum HYPE to keep for gas fees
	SWAP_PERCENTAGE_MIN   = 0.5     // Minimum 50% of largest holding
	SWAP_PERCENTAGE_MAX   = 0.9     // Maximum 90% of largest holding
	BALANCE_CACHE_MINUTES = 3       // Cache balance results for 3 minutes
)

// Popular tokens on HyperEVM for balance checking
var POPULAR_TOKENS = []TokenInfo{
	{
		Address: WHYPE_ADDRESS,
		Symbol:  "WHYPE",
		Name:    "Wrapped HYPE",
	},
	{
		Address: "0xf2E6a23B1aA09565FDb3a77AF7772709De3f4F95",
		Symbol:  "LILLY",
		Name:    "Lilly Token",
	},
	{
		Address: "0xB8CE59FC3717ada4C02eaDF9682A9e934F625ebb",
		Symbol:  "USD₮0",
		Name:    "USD Tether Zero",
	},
}

// TokenInfo represents token metadata
type TokenInfo struct {
	Address string `json:"address"`
	Symbol  string `json:"symbol"`
	Name    string `json:"name"`
}