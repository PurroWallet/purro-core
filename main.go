package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gorilla/mux"
	_ "github.com/purro-wallet/purro-core/docs"
	"github.com/purro-wallet/purro-core/src/config"
	handler "github.com/purro-wallet/purro-core/src/handlers"
	"github.com/purro-wallet/purro-core/src/infrastructure/api"
	"github.com/purro-wallet/purro-core/src/infrastructure/database"
	service "github.com/purro-wallet/purro-core/src/services"
	httpSwagger "github.com/swaggo/http-swagger"
)

// @title Purro Trading Aggregator API
// @version 1.0
// @description API for trading leaderboard, blockchain synchronization, and trader analytics
// @termsOfService http://swagger.io/terms/

// @contact.name Purro Wallet Team

// @host
// @BasePath /

func main() {
	// Load configuration from file
	cfg, err := config.LoadConfig("")
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	// Initialize database with config
	if err := database.InitDatabase(cfg.Database); err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}
	defer database.CloseDatabase()

	log.Println("✅ GORM database initialized successfully!")
	log.Println("✅ Setting up services and handlers...")

	// Create external APIs
	etherscanAPIKeys := os.Getenv("ETHERSCAN_API_KEYS")
	if etherscanAPIKeys == "" {
		log.Fatalf("ETHERSCAN_API_KEYS environment variable is required")
	}
	etherscanAPI := api.NewEtherscanAPI(etherscanAPIKeys)

	// Create services
	newAggregatorSyncService := service.NewNewAggregatorSyncService(etherscanAPI)
	databaseLeaderboardService := service.NewDatabaseLeaderboardService()
	statsService := service.NewStatsService()

	// Create WebSocket service
	wsService := service.NewWebSocketService()

	// Create trading bot service
	encryptionKey := os.Getenv("TRADING_BOT_ENCRYPTION_KEY")
	if encryptionKey == "" {
		encryptionKey = "default-encryption-key-change-in-production"
	}
	tradingBotService := service.NewTradingBotService(encryptionKey, wsService, cfg)

	// Create bot swap service
	botSwapService := service.NewBotSwapService(tradingBotService, wsService, cfg, database.DB)

	// Create handlers
	syncHandler := handler.NewSyncHandler(newAggregatorSyncService)
	leaderboardHandler := handler.NewLeaderboardHandler(databaseLeaderboardService)
	statsHandler := handler.NewStatsHandler(statsService)
	tradingBotHandler := handler.NewTradingBotHandler(tradingBotService, wsService, botSwapService)

	// Create router
	r := mux.NewRouter()

	// Create API v1 subrouter with /api/v1 prefix
	apiV1 := r.PathPrefix("/api/v1").Subrouter()

	// Register routes to API v1 subrouter
	syncHandler.RegisterRoutes(apiV1)
	leaderboardHandler.RegisterRoutes(apiV1)
	statsHandler.RegisterRoutes(apiV1)
	tradingBotHandler.RegisterRoutes(apiV1)

	// Also register routes to root for backward compatibility
	syncHandler.RegisterRoutes(r)

	// Add swagger endpoint
	r.PathPrefix("/swagger/").Handler(httpSwagger.WrapHandler)

	// Health check
	r.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	// Create a router with middleware
	routerWithMiddleware := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		// Add CORS headers
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

		// Handle preflight requests
		if req.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}

		// Continue with the request
		r.ServeHTTP(w, req)
	})

	// Create server
	server := &http.Server{
		Addr:         ":8080",
		Handler:      routerWithMiddleware, // Use the router with middleware
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	log.Printf("GORM Models ready. Database tables created successfully!")

	// Initialize trading bot system
	log.Println("🤖 Initializing trading bot system...")
	if err := tradingBotService.InitializeTradingSystem(context.Background()); err != nil {
		log.Printf("⚠️ Failed to initialize trading bot system: %v", err)
	}

	// Start server in a goroutine
	go func() {
		log.Printf("🚀 Server starting on port 8080...")
		log.Printf("📊 Available endpoints:")
		log.Printf("   POST /sync - Blockchain sync API")
		log.Printf("   GET  /sync/status - Sync status")
		log.Printf("   GET  /leaderboard - Trading leaderboard")
		log.Printf("   GET  /leaderboard/trader/{address} - Trader details")
		log.Printf("   GET  /stats - Platform statistics")
		log.Printf("   🤖 Trading Bot API:")
		log.Printf("   GET  /ws - WebSocket for real-time updates")
		log.Printf("   POST /trading/start - Start trading bot")
		log.Printf("   POST /trading/stop - Stop trading bot")
		log.Printf("   GET  /trading/status - Trading bot status")
		log.Printf("   GET  /wallets - Get trading wallets")
		log.Printf("   GET  /trading/overview - Trading overview")
		log.Printf("   POST /swap - Individual token swap")
		log.Printf("   POST /execute-random-session - Automated bot trading session")
		log.Printf("   POST /tokens/approve - Token approval for swaps")

		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Failed to start server: %v", err)
		}
	}()

	// Set up channel to listen for signals
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	// Block until signal is received
	<-stop

	// Create a deadline for server shutdown
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	// Shutdown server gracefully
	log.Println("Shutting down server...")
	if err := server.Shutdown(ctx); err != nil {
		log.Fatalf("Server shutdown failed: %v", err)
	}

	log.Println("Server stopped")
}
