package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/purro-wallet/purro-core/src/config"
	"github.com/purro-wallet/purro-core/src/infrastructure/database"
)

func main() {
	// Load configuration from file
	cfg, err := config.LoadConfig("src/config/app.ini")
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	// Initialize database with config
	if err := database.InitDatabase(cfg.Database); err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}
	defer database.CloseDatabase()

	log.Println("✅ GORM database initialized successfully!")
	log.Println("✅ Server will start after fixing service imports...")

	// TODO: Fix service imports to use new src/ structure
	// Create external APIs
	// etherscanAPI := api.NewEtherscanAPI("Z5WQGAAF4NZVUNPVVRKJ5IJHFDYP6S1ZB3")

	// Create services
	// directService := services.NewDirectSwapVolumeService(etherscanAPI)
	// leaderboardService := services.NewLeaderboardService(etherscanAPI, directService)

	// Create handlers
	// leaderboardHandler := handlers.NewLeaderboardHandler(leaderboardService)

	// Create router
	// r := routers.NewRouter(leaderboardHandler)

	// Create server
	server := &http.Server{
		Addr:         ":8080",
		Handler:      nil, // TODO: Add router after fixing imports
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	log.Printf("GORM Models ready. Database tables created successfully!")

	// Start server in a goroutine
	go func() {
		log.Printf("Server ready on port 8080 (temporarily disabled until import fixes)")
		// if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		// 	log.Fatalf("Failed to start server: %v", err)
		// }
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
