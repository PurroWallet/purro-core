package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/purro-wallet/purro-core/config"
	"github.com/purro-wallet/purro-core/handler"
	"github.com/purro-wallet/purro-core/infrastructure/database"
	"github.com/purro-wallet/purro-core/repository/postgres"
	"github.com/purro-wallet/purro-core/router"
	"github.com/purro-wallet/purro-core/service"
)

func main() {
	// Load configuration
	cfg, err := config.LoadConfig("config/app.ini")
	if err != nil {
		log.Fatalf("Failed to load configuration: %v", err)
	}

	// Connect to database
	db, err := database.NewPostgresConnection(cfg)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	// Initialize database
	if err := database.InitializeDatabase(db); err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}

	// Create repository
	tokenRepo := postgres.NewTokenRepository(db)

	// Create service
	tokenService := service.NewTokenService(tokenRepo, cfg)

	// Create handler
	tokenHandler := handler.NewTokenHandler(tokenService)

	// Create router
	r := router.NewRouter(tokenHandler)

	// Create server
	server := &http.Server{
		Addr:         ":" + cfg.App.Port,
		Handler:      r.WithMiddleware(),
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Start server in a goroutine
	go func() {
		log.Printf("Server starting on port %s", cfg.App.Port)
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

// setupScheduledTasks sets up scheduled tasks
func setupScheduledTasks(tokenService service.TokenService, cfg *config.Config) {
	// Import prices from external API periodically
	go func() {
		ticker := time.NewTicker(cfg.TokenPrice.ImportInterval)
		defer ticker.Stop()

		for {
			select {
			case <-ticker.C:
				ctx := context.Background()
				if err := tokenService.ImportPricesFromExternalAPI(ctx); err != nil {
					log.Printf("Failed to import prices from external API: %v", err)
				} else {
					log.Println("Successfully imported prices from external API")
				}
			}
		}
	}()

	// Cleanup old prices periodically
	go func() {
		// Run once a day
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()

		for {
			select {
			case <-ticker.C:
				ctx := context.Background()
				count, err := tokenService.CleanupOldPrices(ctx, cfg.TokenPrice.CleanupDays)
				if err != nil {
					log.Printf("Failed to cleanup old prices: %v", err)
				} else {
					log.Printf("Successfully cleaned up %d old price records", count)
				}
			}
		}
	}()
}
