#!/bin/bash

# Run script for Purro Token Price API
# This script runs both the price updater and API server

# Default values
INTERVAL=${1:-1h}
PORT=${2:-8080}
LOG_DIR="logs"

# Create log directory if it doesn't exist
mkdir -p $LOG_DIR

# Kill any existing processes
echo "Stopping any existing processes..."
pkill -f "price_updater.go" || true
pkill -f "api_server.go" || true
sleep 1

# Start price updater in background
echo "Starting price updater with interval: $INTERVAL"
go run price_updater.go $INTERVAL > $LOG_DIR/price_updater.log 2>&1 &
UPDATER_PID=$!
echo "Price updater started with PID: $UPDATER_PID"

# Start API server
echo "Starting API server on port: $PORT"
PORT=$PORT go run api_server.go

# This part will only execute when the API server is stopped
echo "API server stopped, killing price updater..."
kill $UPDATER_PID || true
