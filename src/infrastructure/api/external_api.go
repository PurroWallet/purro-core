package api

import (
	"net/http"
	"time"

	"github.com/purro-wallet/purro-core/src/config"
)

// ExternalAPI handles communication with external APIs
type ExternalAPI struct {
	config *config.Config
	client *http.Client
}

// NewExternalAPI creates a new ExternalAPI instance
func NewExternalAPI(cfg *config.Config) *ExternalAPI {
	return &ExternalAPI{
		config: cfg,
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// TODO: FetchTokenPrices - need to create TokenPriceImport model first
