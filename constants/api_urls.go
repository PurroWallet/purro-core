package constants

// Hyperliquid API URLs
const (
	// HyperliquidAPIBaseURL is the base URL for Hyperliquid API
	HyperliquidAPIBaseURL = "https://api.hyperliquid.xyz"

	// HyperliquidInfoURL is the URL for Hyperliquid info API
	HyperliquidInfoURL = HyperliquidAPIBaseURL + "/info"

	// HyperliquidCandlesURL is the URL for Hyperliquid candles API
	HyperliquidCandlesURL = HyperliquidAPIBaseURL + "/candles"
)

// API response constants
const (
	// DefaultSuccessMessage is the default success message for API responses
	DefaultSuccessMessage = "Success"

	// DefaultErrorMessage is the default error message for API responses
	DefaultErrorMessage = "An error occurred"
)

// Time interval constants
const (
	// OneHourInterval represents a 1-hour time interval
	OneHourInterval = "1h"

	// FourHourInterval represents a 4-hour time interval
	FourHourInterval = "4h"

	// TwelveHourInterval represents a 12-hour time interval
	TwelveHourInterval = "12h"

	// OneDayInterval represents a 1-day time interval
	OneDayInterval = "1d"

	// SevenDayInterval represents a 7-day time interval
	SevenDayInterval = "7d"
)

// Database constants
const (
	// DefaultDatabaseName is the default database name
	DefaultDatabaseName = "purro_token_prices"

	// DefaultDatabaseUser is the default database user
	DefaultDatabaseUser = "postgres"

	// DefaultDatabasePassword is the default database password
	DefaultDatabasePassword = "123123"

	// DefaultDatabaseHost is the default database host
	DefaultDatabaseHost = "localhost"

	// DefaultDatabasePort is the default database port
	DefaultDatabasePort = "5432"
)

// API constants
const (
	// DefaultAPIPort is the default API port
	DefaultAPIPort = "8080"

	// DefaultRateLimit is the default rate limit for API requests
	DefaultRateLimit = 10.0 // requests per second
)
