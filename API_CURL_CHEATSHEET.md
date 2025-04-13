# Hyperliquid Token Price API - cURL Cheatsheet

A quick reference guide for interacting with the Hyperliquid Token Price API using cURL.

## Token Endpoints

### Get All Tokens

```bash
# Basic
curl "http://localhost:8080/api/v1/tokens"

# Sort by price (descending)
curl "http://localhost:8080/api/v1/tokens?sort_by=price&sort_order=desc"

# Sort by symbol (ascending)
curl "http://localhost:8080/api/v1/tokens?sort_by=symbol&sort_order=asc"

# Only active tokens
curl "http://localhost:8080/api/v1/tokens?active=true"
```

### Get Token by ID

```bash
# Get BTC (ID: 94)
curl "http://localhost:8080/api/v1/tokens/94"
```

## Price Change Endpoints

### POST Endpoints (Recommended)

```bash
# Get BTC price change (1 hour)
curl -X POST \
  -H "Content-Type: application/json" \
  -d '{"token_id": 94, "interval": "1h"}' \
  "http://localhost:8080/api/v1/token-price-change"

# Get all price changes (1 hour), sorted by change percent (descending)
curl -X POST \
  -H "Content-Type: application/json" \
  -d '{"interval": "1h", "sort_by": "change_percent", "sort_order": "desc"}' \
  "http://localhost:8080/api/v1/price-changes"

# Get all price changes (1 day), sorted by current price (descending)
curl -X POST \
  -H "Content-Type: application/json" \
  -d '{"interval": "1d", "sort_by": "current_price", "sort_order": "desc"}' \
  "http://localhost:8080/api/v1/price-changes"
```

### GET Endpoints (Legacy)

```bash
# Get BTC price change (1 hour)
curl "http://localhost:8080/api/v1/tokens/94/price-changes/1h"

# Get all price changes (1 hour), sorted by change percent (descending)
curl "http://localhost:8080/api/v1/price-changes/1h?sort_by=change_percent&sort_order=desc"

# Get all price changes (1 day), sorted by current price (descending)
curl "http://localhost:8080/api/v1/price-changes/1d?sort_by=current_price&sort_order=desc"
```

## Common Parameters

### Time Intervals
- `1h`: 1 hour
- `4h`: 4 hours
- `12h`: 12 hours
- `1d`: 1 day
- `7d`: 7 days

### Sorting Parameters (Tokens)
- `sort_by`: id, blockchain, address, symbol, name, price, updated
- `sort_order`: asc, desc

### Sorting Parameters (Price Changes)
- `sort_by`: token_id, blockchain, address, symbol, name, current_price, previous_price, change_percent
- `sort_order`: asc, desc

## Common Use Cases

### Top 10 Highest-Priced Tokens

```bash
curl "http://localhost:8080/api/v1/tokens?sort_by=price&sort_order=desc" | head -n 20
```

### Top 10 Gainers in the Last Hour

```bash
curl "http://localhost:8080/api/v1/price-changes/1h?sort_by=change_percent&sort_order=desc" | head -n 20
```

### Top 10 Losers in the Last Day

```bash
curl "http://localhost:8080/api/v1/price-changes/1d?sort_by=change_percent&sort_order=asc" | head -n 20
```

### Get BTC Price Change

```bash
# POST (recommended)
curl -X POST \
  -H "Content-Type: application/json" \
  -d '{"token_id": 94, "interval": "1h"}' \
  "http://localhost:8080/api/v1/token-price-change"

# GET (legacy)
curl "http://localhost:8080/api/v1/tokens/94/price-changes/1h"
```

## Rate Limiting

The API implements rate limiting by IP address:
- 10 requests per minute per IP address
- When the limit is exceeded, the API returns a 429 Too Many Requests response
