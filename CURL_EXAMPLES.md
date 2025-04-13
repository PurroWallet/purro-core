# Hyperliquid Token Price API - cURL Examples

This document provides examples of how to interact with the Hyperliquid Token Price API using cURL. These examples can be used as a reference for integrating with the API using any HTTP client.

## Table of Contents

- [Token Endpoints](#token-endpoints)
  - [Get All Tokens](#get-all-tokens)
  - [Get Token by ID](#get-token-by-id)
- [Price Change Endpoints](#price-change-endpoints)
  - [Get Price Change for a Token (POST)](#get-price-change-for-a-token-post)
  - [Get Price Changes for All Tokens (POST)](#get-price-changes-for-all-tokens-post)
  - [Get Price Change for a Token (GET)](#get-price-change-for-a-token-get)
  - [Get Price Changes for All Tokens (GET)](#get-price-changes-for-all-tokens-get)

## Token Endpoints

### Get All Tokens

Retrieve a list of all tokens with their current prices.

**Request:**

```bash
curl -X GET "http://localhost:8080/api/v1/tokens"
```

**With Sorting:**

```bash
curl -X GET "http://localhost:8080/api/v1/tokens?sort_by=price&sort_order=desc"
```

**With Active Filter:**

```bash
curl -X GET "http://localhost:8080/api/v1/tokens?active=true"
```

**Response:**

```json
{
  "success": true,
  "data": [
    {
      "id": 94,
      "blockchain": "hyperliquid_dex",
      "address": "BTC",
      "symbol": "BTC",
      "name": "BTC",
      "price_usd": 84476.5,
      "updated_at": "2025-04-13T19:36:30.434671+07:00"
    },
    ...
  ]
}
```

### Get Token by ID

Retrieve a specific token by its ID.

**Request:**

```bash
curl -X GET "http://localhost:8080/api/v1/tokens/94"
```

**Response:**

```json
{
  "success": true,
  "data": {
    "id": 94,
    "blockchain": "hyperliquid_dex",
    "address": "BTC",
    "symbol": "BTC",
    "name": "BTC",
    "price_usd": 84476.5,
    "updated_at": "2025-04-13T19:36:30.434671+07:00"
  }
}
```

## Price Change Endpoints

### Get Price Change for a Token (POST)

Retrieve price change information for a specific token using POST.

**Request:**

```bash
curl -X POST \
  -H "Content-Type: application/json" \
  -d '{"token_id": 94, "interval": "1h"}' \
  "http://localhost:8080/api/v1/token-price-change"
```

**Response:**

```json
{
  "success": true,
  "data": {
    "token_id": 94,
    "blockchain": "hyperliquid_dex",
    "address": "BTC",
    "symbol": "BTC",
    "name": "BTC",
    "current_price": 84476.5,
    "previous_price": 80252.675,
    "change_percent": 5.263157894736838,
    "time_interval": "1h"
  }
}
```

### Get Price Changes for All Tokens (POST)

Retrieve price change information for all tokens using POST.

**Request:**

```bash
curl -X POST \
  -H "Content-Type: application/json" \
  -d '{"interval": "1h", "sort_by": "change_percent", "sort_order": "desc"}' \
  "http://localhost:8080/api/v1/price-changes"
```

**Response:**

```json
{
  "success": true,
  "data": [
    {
      "token_id": 94,
      "blockchain": "hyperliquid_dex",
      "address": "BTC",
      "symbol": "BTC",
      "name": "BTC",
      "current_price": 84476.5,
      "previous_price": 80252.675,
      "change_percent": 5.263157894736838,
      "time_interval": "1h"
    },
    ...
  ]
}
```

### Get Price Change for a Token (GET)

Retrieve price change information for a specific token using GET.

**Request:**

```bash
curl -X GET "http://localhost:8080/api/v1/tokens/94/price-changes/1h"
```

**Response:**

```json
{
  "success": true,
  "data": {
    "token_id": 94,
    "blockchain": "hyperliquid_dex",
    "address": "BTC",
    "symbol": "BTC",
    "name": "BTC",
    "current_price": 84476.5,
    "previous_price": 80252.675,
    "change_percent": 5.263157894736838,
    "time_interval": "1h"
  }
}
```

### Get Price Changes for All Tokens (GET)

Retrieve price change information for all tokens using GET.

**Request:**

```bash
curl -X GET "http://localhost:8080/api/v1/price-changes/1h?sort_by=change_percent&sort_order=desc"
```

**Response:**

```json
{
  "success": true,
  "data": [
    {
      "token_id": 94,
      "blockchain": "hyperliquid_dex",
      "address": "BTC",
      "symbol": "BTC",
      "name": "BTC",
      "current_price": 84476.5,
      "previous_price": 80252.675,
      "change_percent": 5.263157894736838,
      "time_interval": "1h"
    },
    ...
  ]
}
```

## Common Parameters

### Time Intervals

The following time intervals are supported for price change endpoints:

- `1h`: 1 hour
- `4h`: 4 hours
- `12h`: 12 hours
- `1d`: 1 day
- `7d`: 7 days

### Sorting Parameters

The following sorting parameters are available:

For token endpoints:
- `sort_by`: id, blockchain, address, symbol, name, price, updated
- `sort_order`: asc, desc

For price change endpoints:
- `sort_by`: token_id, blockchain, address, symbol, name, current_price, previous_price, change_percent
- `sort_order`: asc, desc

## Error Responses

### Rate Limit Exceeded

```json
{
  "success": false,
  "error": "Rate limit exceeded. Try again in X seconds"
}
```

### Invalid Parameters

```json
{
  "success": false,
  "error": "Invalid interval. Must be one of: 1h, 4h, 12h, 1d, 7d"
}
```

### Resource Not Found

```json
{
  "success": false,
  "error": "Token not found"
}
```

### No Price Data

```json
{
  "success": false,
  "error": "No previous price data found for token"
}
```

## Rate Limiting

The API implements rate limiting by IP address:

- 10 requests per minute per IP address
- When the limit is exceeded, the API returns a 429 Too Many Requests response

## Notes

- The POST endpoints are recommended for more complex queries and better parameter handling
- The GET endpoints are maintained for backward compatibility
- Both approaches return the same results, ensuring a consistent API experience
