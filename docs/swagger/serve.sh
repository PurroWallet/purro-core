#!/bin/bash

# Simple script to serve the Swagger UI documentation
# This requires Python to be installed

echo "Starting Swagger UI server on http://localhost:8000"
echo "Press Ctrl+C to stop the server"

# Check if Python 3 is available
if command -v python3 &>/dev/null; then
    python3 -m http.server 8000
# Fall back to Python 2 if Python 3 is not available
elif command -v python &>/dev/null; then
    python -m SimpleHTTPServer 8000
else
    echo "Error: Python is not installed. Please install Python to use this script."
    exit 1
fi
