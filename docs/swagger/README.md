# Purro Token Price API Documentation

This directory contains the Swagger/OpenAPI documentation for the Purro Token Price API.

## Files

- `swagger.yaml`: The OpenAPI specification file that describes all API endpoints, request/response formats, and data models.
- `index.html`: A standalone HTML file that serves the Swagger UI for interactive API documentation.

## Viewing the Documentation

You can view the API documentation in several ways:

### 1. Using the Swagger UI

You can view the Swagger UI documentation by running:

```bash
make serve-docs
```

This will start a local web server on port 8081. Open your browser to [http://localhost:8081](http://localhost:8081) to view the interactive Swagger UI. This provides a user-friendly interface to explore the API, see example requests and responses, and even try out API calls.

### 2. Using the Swagger Editor

You can also use the online Swagger Editor to view and edit the documentation:

1. Go to [https://editor.swagger.io/](https://editor.swagger.io/)
2. Import the `swagger.yaml` file

### 3. Using Swagger UI Docker

If you have Docker installed, you can run the Swagger UI using:

```bash
docker run -p 8080:8080 -e SWAGGER_JSON=/swagger.yaml -v $(pwd)/swagger.yaml:/swagger.yaml swaggerapi/swagger-ui
```

Then open your browser to [http://localhost:8080](http://localhost:8080).

## API Endpoints

The API provides the following endpoints:

### Token Endpoints

- `GET /tokens`: Get all tokens
- `GET /tokens/{id}`: Get a token by ID

### Price Endpoints

- `GET /tokens/{id}/price-changes/{interval}`: Get price change for a token over a specified time interval
- `GET /price-changes/{interval}`: Get price changes for all tokens over a specified time interval
- `POST /token-price-change`: Get price change for a token (POST version)
- `POST /price-changes`: Get price changes for all tokens with sorting and filtering options

## Data Models

The API uses the following data models:

- **Token**: Represents a cryptocurrency token with its details and current price
- **PriceChange**: Represents a price change for a token over a specified time interval
- **TokenPriceChangeRequest**: Request format for getting a token's price change
- **PriceChangesRequest**: Request format for getting all price changes with sorting and filtering options

## Time Intervals

The API supports the following time intervals for price changes:

- `1h`: 1 hour
- `4h`: 4 hours
- `12h`: 12 hours
- `1d`: 1 day (24 hours)
- `7d`: 7 days (168 hours)
