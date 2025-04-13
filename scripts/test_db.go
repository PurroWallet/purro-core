package main

import (
	"database/sql"
	"fmt"
	"log"

	_ "github.com/lib/pq"
)

func main() {
	// Try different connection strings
	connectionStrings := []string{
		"user=postgres dbname=purro_token_prices sslmode=disable",
		"user=postgres password=postgres dbname=purro_token_prices sslmode=disable",
		"user=postgres host=localhost dbname=purro_token_prices sslmode=disable",
		"user=postgres host=127.0.0.1 dbname=purro_token_prices sslmode=disable",
	}

	for _, connStr := range connectionStrings {
		fmt.Printf("Trying connection string: %s\n", connStr)
		
		// Connect to database
		db, err := sql.Open("postgres", connStr)
		if err != nil {
			log.Printf("Failed to connect: %v\n", err)
			continue
		}
		
		// Test connection
		err = db.Ping()
		if err != nil {
			log.Printf("Failed to ping: %v\n", err)
			db.Close()
			continue
		}
		
		fmt.Printf("Successfully connected with: %s\n", connStr)
		
		// Test query
		var count int
		err = db.QueryRow("SELECT COUNT(*) FROM tokens").Scan(&count)
		if err != nil {
			log.Printf("Failed to query: %v\n", err)
		} else {
			fmt.Printf("Number of tokens in database: %d\n", count)
		}
		
		db.Close()
		return
	}
	
	fmt.Println("All connection attempts failed")
}
