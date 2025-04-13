#!/bin/bash

# Start the API server
go run main.go &
API_PID=$!

# Start the price importer daemon
go run scripts/hyperliquid_importer.go daemon &
IMPORTER_PID=$!

# Handle shutdown
function cleanup {
    echo "Shutting down..."
    kill $API_PID
    kill $IMPORTER_PID
    exit 0
}

# Register the cleanup function for SIGINT and SIGTERM
trap cleanup SIGINT SIGTERM

# Wait for both processes
wait $API_PID $IMPORTER_PID
