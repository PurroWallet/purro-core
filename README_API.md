# Hyperliquid Token Price API

A RESTful API for tracking token prices from Hyperliquid DEX with rate limiting and sorting capabilities.

## Features

- Fetch token prices from Hyperliquid DEX
- Calculate price changes over different time intervals (1h, 4h, 12h, 1d, 7d)
- Rate limiting by IP address (10 requests per minute)
- Sorting by any field in ascending or descending order
- Automatic price updates every hour
- Automatic cleanup of old price data

## API Endpoints

### Token Endpoints

#### Get All Tokens

```
GET /api/v1/tokens
```

Query parameters:
- `active`: Whether to return only active tokens (default: true)
- `sort_by`: Field to sort by (id, blockchain, address, symbol, name, price, updated)
- `sort_order`: Sort order (asc, desc)

Example:
```
GET /api/v1/tokens?sort_by=price&sort_order=desc
```

#### Get Token by ID

```
GET /api/v1/tokens/{id}
```

Example:
```
GET /api/v1/tokens/1
```

### Price Change Endpoints

#### Get Price Change for a Token (POST)

```
POST /api/v1/token-price-change
```

Request body:
```json
{
  "token_id": 94,
  "interval": "1h"
}
```

Parameters:
- `token_id`: Token ID
- `interval`: Time interval (1h, 4h, 12h, 1d, 7d)

#### Get Price Changes for All Tokens (POST)

```
POST /api/v1/price-changes
```

Request body:
```json
{
  "interval": "1h",
  "sort_by": "change_percent",
  "sort_order": "desc"
}
```

Parameters:
- `interval`: Time interval (1h, 4h, 12h, 1d, 7d)
- `sort_by`: Field to sort by (token_id, blockchain, address, symbol, name, current_price, previous_price, change_percent)
- `sort_order`: Sort order (asc, desc)

#### Get Price Change for a Token (GET - Legacy)

```
GET /api/v1/tokens/{id}/price-changes/{interval}
```

Parameters:
- `id`: Token ID
- `interval`: Time interval (1h, 4h, 12h, 1d, 7d)

Example:
```
GET /api/v1/tokens/1/price-changes/1h
```

#### Get Price Changes for All Tokens (GET - Legacy)

```
GET /api/v1/price-changes/{interval}
```

Parameters:
- `interval`: Time interval (1h, 4h, 12h, 1d, 7d)

Query parameters:
- `sort_by`: Field to sort by (token_id, blockchain, address, symbol, name, current_price, previous_price, change_percent)
- `sort_order`: Sort order (asc, desc)

Example:
```
GET /api/v1/price-changes/1h?sort_by=change_percent&sort_order=desc
```

## Running the System

### API Server

```bash
go run api_server.go
```

The API server will start on port 8080.

### Price Updater

```bash
go run price_updater.go [interval]
```

Parameters:
- `interval`: Time interval between updates (default: 1h)

Example:
```bash
go run price_updater.go 1h
```

The price updater will fetch new prices from Hyperliquid at the specified interval and update the database.

### Cleanup Script

```bash
go run cleanup_prices.go [days]
```

Parameters:
- `days`: Number of days of price data to keep (default: 90)

Example:
```bash
go run cleanup_prices.go 30
```

The cleanup script will delete price data older than the specified number of days.

## Rate Limiting

The API implements rate limiting by IP address to prevent abuse:

- 10 requests per minute per IP address
- When the limit is exceeded, the API returns a 429 Too Many Requests response

## Sorting

The API supports sorting by any field in ascending or descending order:

### Sorting Tokens

Available sort_by values:
- id
- blockchain
- address
- symbol
- name
- price
- updated

### Sorting Price Changes

Available sort_by values:
- token_id
- blockchain
- address
- symbol
- name
- current_price
- previous_price
- change_percent

## Example Queries

### Get top 10 highest-priced tokens

```http
GET /api/v1/tokens?sort_by=price&sort_order=desc
```

### Get top 10 gainers in the last hour (GET)

```http
GET /api/v1/price-changes/1h?sort_by=change_percent&sort_order=desc
```

### Get top 10 gainers in the last hour (POST)

```http
POST /api/v1/price-changes
Content-Type: application/json

{
  "interval": "1h",
  "sort_by": "change_percent",
  "sort_order": "desc"
}
```

### Get BTC price change (POST)

```http
POST /api/v1/token-price-change
Content-Type: application/json

{
  "token_id": 94,
  "interval": "1h"
}
```

### Get top 10 losers in the last day

```http
GET /api/v1/price-changes/1d?sort_by=change_percent&sort_order=asc
```

## Setting Up as a Service

### Using systemd (Linux)

Create systemd service files for the API server and price updater:

```bash
sudo nano /etc/systemd/system/hyperliquid-api.service
sudo nano /etc/systemd/system/hyperliquid-updater.service
```

Example service file for the API server:

```
[Unit]
Description=Hyperliquid Token Price API
After=network.target

[Service]
Type=simple
User=your_username
WorkingDirectory=/path/to/project
ExecStart=/usr/local/go/bin/go run api_server.go
Restart=always
RestartSec=10

[Install]
WantedBy=multi-user.target
```

Example service file for the price updater:

```
[Unit]
Description=Hyperliquid Token Price Updater
After=network.target

[Service]
Type=simple
User=your_username
WorkingDirectory=/path/to/project
ExecStart=/usr/local/go/bin/go run price_updater.go 1h
Restart=always
RestartSec=10

[Install]
WantedBy=multi-user.target
```

Enable and start the services:

```bash
sudo systemctl daemon-reload
sudo systemctl enable hyperliquid-api
sudo systemctl enable hyperliquid-updater
sudo systemctl start hyperliquid-api
sudo systemctl start hyperliquid-updater
```

### Using cron for the cleanup script

Add a cron job to run the cleanup script once a day:

```bash
crontab -e
```

Add the following line:

```
0 0 * * * cd /path/to/project && /usr/local/go/bin/go run cleanup_prices.go 90
```

## License

MIT
