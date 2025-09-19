package constants

import "strings"

// New aggregator configuration for sync logic
const (
	AGGREGATOR_ADDRESS = "0x744489Ee3d540777A66f2cf297479745e0852f7A"
	AGGREGATOR_NAME    = "LiquidSwap"
	FEE_RECIPIENT      = "0x490BF4E4425092382612aE7f88D5D98b5029C1aF"
	SYNC_START_BLOCK   = 11100330

	// Token addresses
	WHYPE_ADDRESS = "0x5555555555555555555555555555555555555555" // Wrapped HYPE
	NATIVE_HYPE   = "0x0000000000000000000000000000000000000000" // Native HYPE

	// ERC20 Transfer event signature: Transfer(address,address,uint256)
	ERC20_TRANSFER_TOPIC = "0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef"

	// LiquidSwap API and contract info
	LIQUIDSWAP_API_URL      = "https://api.liqd.ag"
	LIQUIDSWAP_ROUTER       = "0x744489Ee3d540777A66f2cf297479745e0852f7A"
	LIQUIDSWAP_PARTNER_CODE = "PURRO"
)

// DEXRouter represents a DEX router configuration
type DEXRouter struct {
	Name    string
	Address string
	Version string
	DocsURL string
}

// HyperEVMDEXRouters contains all known DEX routers on HyperEVM
var HyperEVMDEXRouters = []DEXRouter{
	// LiquidSwap Aggregator
	{
		Name:    "LiquidSwap",
		Address: LIQUIDSWAP_ROUTER,
		Version: "v1",
		DocsURL: "https://docs.liqd.ag/liquidswap-integration/execution",
	},

	// WOWMAX DEX Aggregator
	{
		Name:    "WOWMAX DEX Aggregator",
		Address: "0xCfC1EF3692F50ea249698e7161043581541ce572",
		Version: "v1",
		DocsURL: "https://docs.wowmax.exchange/product-docs/dex-aggregator/router-smart-contracts",
	},
	{
		Name:    "HyperEVM DEX Router 3",
		Address: "0xf3b57fe4d5d0927c3a5e549cb6af1866687e2d62",
		Version: "v1",
		DocsURL: "https://hyperevmdocs.io",
	},

	// HyperSwap V3
	{
		Name:    "HyperSwap V3 Router 1",
		Address: "0x4E2960a8cd19B467b82d26D83fAcb0fAE26b094D",
		Version: "v3",
		DocsURL: "https://docs.hyperswap.exchange/hyperswap/contracts/or-hyper-evm/v3#amm-v3",
	},
	{
		Name:    "HyperSwap V3 Router 2",
		Address: "0x6D99e7f6747AF2cDbB5164b6DD50e40D4fDe1e77",
		Version: "v3",
		DocsURL: "https://docs.hyperswap.exchange/hyperswap/contracts/or-hyper-evm/v3#amm-v3",
	},

	// HyperSwap V2
	{
		Name:    "HyperSwap V2",
		Address: "0xb4a9C4e6Ea8E2191d2FA5B380452a634Fb21240A",
		Version: "v2",
		DocsURL: "https://docs.hyperswap.exchange/hyperswap/contracts/or-hyper-evm/v2",
	},

	// KittenSwap
	{
		Name:    "KittenSwap",
		Address: "0x4e73E421480a7E0C24fB3c11019254edE194f736",
		Version: "v1",
		DocsURL: "https://docs.kittenswap.finance/tokenomics/deployed-contracts",
	},

	// Laminar
	{
		Name:    "Laminar",
		Address: "0x7d39aE50f97012C5d550240267dbC28355F625A0",
		Version: "v3",
		DocsURL: "https://docs.laminar.xyz/laminar-v3-amm/contract-deployments",
	},

	// Valantis
	{
		Name:    "Valantis",
		Address: "0x5Abe35DDb420703bA6Dd7226ACDCb24be71192e5",
		Version: "v1",
		DocsURL: "https://docs.valantis.xyz/staked-amm/integration",
	},

	// Hybra
	{
		Name:    "Hybra",
		Address: "0x7DB3D09fF3B398A771d0e2cdE8ac612941C9E801",
		Version: "v1",
		DocsURL: "https://hybra-foundation.gitbook.io/hybra-foundation/security/contracts",
	},

	// Gliquid
	{
		Name:    "Gliquid",
		Address: "0x3012E9049d05B4B5369D690114D5A5861EbB85cb",
		Version: "v1",
		DocsURL: "https://gliquids-organization.gitbook.io/gliquid/dev-corner/contracts",
	},

	// Ramses
	{
		Name:    "Ramses",
		Address: "0x2eBd7B85a4E08D5B508b04BA147976C94afE6590",
		Version: "v1",
		DocsURL: "https://docs.ramses.exchange/pages/contract-addresses",
	},

	// HyperCat
	{
		Name:    "HyperCat",
		Address: "0x948d3b3d9e7EaB08cb7ED3452f608E78019f6B53",
		Version: "v1",
		DocsURL: "https://docs.hypercat.exchange/contracts",
	},

	// Project X
	{
		Name:    "Project X",
		Address: "0x1EbDFC75FfE3ba3de61E7138a3E8706aC841Af9B",
		Version: "v1",
		DocsURL: "https://prjxdocs.notion.site/6-Tech-2291a8328ce880debb10e0d2a6b31931#0e099dc368c549f9b1cb8b6bd4d4a60f",
	},

	// Hyper Brick
	{
		Name:    "Hyper Brick",
		Address: "0x4044e34336e41B9653931C4E0717587837993cA2",
		Version: "v1",
		DocsURL: "https://docs.hyperbrick.xyz/resources/contracts",
	},

	// HX Finance
	{
		Name:    "HX Finance",
		Address: "0xCAfDa2b3E5c2B5E30f6d67FEFa5AfFD3f6a93b0a",
		Version: "v1",
		DocsURL: "https://docs.hx.finance/technical/smart-contracts",
	},

	// Upheaval
	{
		Name:    "Upheaval",
		Address: "0xf49A33dF1Bb5DA03B85396a768666523c1b7Eb9e",
		Version: "v1",
		DocsURL: "https://upheaval-1.gitbook.io/upheaval/contracts",
	},

	// WooFi
	{
		Name:    "WooFi",
		Address: "0x4c4AF8DBc524681930a27b2F1Af5bcC8062E6fB7",
		Version: "v1",
		DocsURL: "https://learn.woo.org/woofi-docs/woofi-dev-docs/references/readme/hyperevm",
	},
}

// DEXRouterMap creates a map for quick address lookup
var DEXRouterMap = func() map[string]DEXRouter {
	m := make(map[string]DEXRouter)
	for _, router := range HyperEVMDEXRouters {
		m[strings.ToLower(router.Address)] = router
	}
	return m
}()

// IsDEXRouter checks if an address is a known DEX router
func IsDEXRouter(address string) bool {
	_, exists := DEXRouterMap[strings.ToLower(address)]
	return exists
}

// GetDEXRouter returns DEX router info by address
func GetDEXRouter(address string) (DEXRouter, bool) {
	router, exists := DEXRouterMap[strings.ToLower(address)]
	return router, exists
}

// GetAllDEXRouters returns all DEX routers
func GetAllDEXRouters() []DEXRouter {
	return HyperEVMDEXRouters
}
