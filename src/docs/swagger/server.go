package main

import (
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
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

	// Create a handler that adds CORS headers and proxies API requests
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Add CORS headers
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS, PUT, DELETE")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, Accept")

		// Handle OPTIONS requests
		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}

		// Proxy API requests to the API server
		if strings.HasPrefix(r.URL.Path, "/api/") {
			// Create a new request to the API server
			apiURL := "http://localhost:8080" + r.URL.Path
			fmt.Printf("Proxying request to %s\n", apiURL)

			// Create a new request
			apiReq, err := http.NewRequest(r.Method, apiURL, r.Body)
			if err != nil {
				http.Error(w, "Error creating API request: "+err.Error(), http.StatusInternalServerError)
				return
			}

			// Copy headers
			for name, values := range r.Header {
				for _, value := range values {
					apiReq.Header.Add(name, value)
				}
			}

			// Send the request
			client := &http.Client{}
			apiResp, err := client.Do(apiReq)
			if err != nil {
				http.Error(w, "Error sending API request: "+err.Error(), http.StatusInternalServerError)
				return
			}
			defer apiResp.Body.Close()

			// Copy response headers
			for name, values := range apiResp.Header {
				for _, value := range values {
					w.Header().Add(name, value)
				}
			}

			// Copy response status code
			w.WriteHeader(apiResp.StatusCode)

			// Copy response body
			io.Copy(w, apiResp.Body)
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
