package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/purro-wallet/purro-core/handler"
	"github.com/purro-wallet/purro-core/infrastructure/api"
	"github.com/purro-wallet/purro-core/router"
	"github.com/purro-wallet/purro-core/service"
)

func main() {
	// Create external APIs
	etherscanAPI := api.NewEtherscanAPI("Z5WQGAAF4NZVUNPVVRKJ5IJHFDYP6S1ZB3")

	// Create services
	directService := service.NewDirectSwapVolumeService(etherscanAPI)
	leaderboardService := service.NewLeaderboardService(etherscanAPI, directService)

	// Create handlers
	leaderboardHandler := handler.NewLeaderboardHandler(leaderboardService)

	// Create router
	r := router.NewRouter(leaderboardHandler)

	// Create server
	server := &http.Server{
		Addr:         ":8080",
		Handler:      r.WithMiddleware(),
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Start server in a goroutine
	go func() {
		log.Printf("Server starting on port 8080")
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
