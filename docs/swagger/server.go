package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
)

func main() {
	port := "8082"
	if len(os.Args) > 1 {
		port = os.Args[1]
	}

	// Get the current directory
	dir, err := os.Getwd()
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("Serving files from: %s\n", dir)

	// Create a file server handler for the current directory
	fs := http.FileServer(http.Dir(dir))

	// Create a handler that adds CORS headers
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Add CORS headers
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")

		// Handle OPTIONS requests
		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}

		// Serve the file
		fs.ServeHTTP(w, r)
	})

	// Register the handler
	http.Handle("/", handler)

	// Start the server
	fmt.Printf("Swagger UI server running at http://localhost:%s\n", port)
	fmt.Println("Press Ctrl+C to stop the server")
	log.Fatal(http.ListenAndServe(":"+port, nil))
}
