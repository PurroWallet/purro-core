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

// @host localhost:8080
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
	etherscanAPI := api.NewEtherscanAPI("Z5WQGAAF4NZVUNPVVRKJ5IJHFDYP6S1ZB3")

	// Create services
	newAggregatorSyncService := service.NewNewAggregatorSyncService(etherscanAPI)
	databaseLeaderboardService := service.NewDatabaseLeaderboardService()

	// Create handlers
	syncHandler := handler.NewSyncHandler(newAggregatorSyncService)
	leaderboardHandler := handler.NewLeaderboardHandler(databaseLeaderboardService)

	// Create router
	r := mux.NewRouter()

	// Register routes
	syncHandler.RegisterRoutes(r)
	leaderboardHandler.RegisterRoutes(r)

	// Add swagger endpoint
	r.PathPrefix("/swagger/").Handler(httpSwagger.WrapHandler)

	// Health check
	r.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	// Create server
	server := &http.Server{
		Addr:         ":8080",
		Handler:      r, // Use the router we just created
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	log.Printf("GORM Models ready. Database tables created successfully!")

	// Start server in a goroutine
	go func() {
		log.Printf("🚀 Server starting on port 8080...")
		log.Printf("📊 Available endpoints:")
		log.Printf("   POST /sync - Blockchain sync API")
		log.Printf("   GET  /sync/status - Sync status")
		log.Printf("   GET  /leaderboard - Trading leaderboard")
		log.Printf("   GET  /leaderboard/trader/{address} - Trader details")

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
