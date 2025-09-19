package router

import (
	"net/http"

	"github.com/gorilla/mux"
	handler "github.com/purro-wallet/purro-core/src/handlers"
)

// Router handles HTTP routing
type Router struct {
	*mux.Router
	leaderboardHandler *handler.LeaderboardHandler
	tradingBotHandler  *handler.TradingBotHandler
}

// NewRouter creates a new Router
func NewRouter(leaderboardHandler *handler.LeaderboardHandler, tradingBotHandler *handler.TradingBotHandler) *Router {
	r := &Router{
		Router:             mux.NewRouter(),
		leaderboardHandler: leaderboardHandler,
		tradingBotHandler:  tradingBotHandler,
	}

	r.setupRoutes()
	return r
}

// setupRoutes sets up the routes
func (r *Router) setupRoutes() {
	// API routes
	api := r.PathPrefix("/api/v1").Subrouter()

	// Register leaderboard routes (main feature)
	if r.leaderboardHandler != nil {
		r.leaderboardHandler.RegisterRoutes(api)
	}

	// Register trading bot routes
	if r.tradingBotHandler != nil {
		r.tradingBotHandler.RegisterRoutes(api)
	}

	// Health check
	r.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})
}

// WithMiddleware adds middleware to the router
func (r *Router) WithMiddleware() http.Handler {
	return r.loggerMiddleware(r.corsMiddleware(r.Router))
}

// loggerMiddleware logs HTTP requests
func (r *Router) loggerMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		// start := time.Now()

		next.ServeHTTP(w, req)

		// Log request details

		// In a real application, use a proper logger
		// log.Printf("%s %s %s %s", req.Method, req.RequestURI, req.RemoteAddr, duration)
	})
}

// corsMiddleware adds CORS headers
func (r *Router) corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

		if req.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}

		next.ServeHTTP(w, req)
	})
}
