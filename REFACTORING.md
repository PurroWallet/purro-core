# Refactoring Recommendations for Purro Token Price API

The current codebase has some structural issues that should be addressed to improve maintainability and readability. Here are some recommendations for refactoring:

## Current Issues

1. **Large Files**: `api_server.go` is 839 lines, which is too large for a single file.
2. **Mixed Responsibilities**: The API server file contains handler functions, middleware, and utility functions.
3. **Lack of Separation of Concerns**: Business logic, HTTP handling, and database operations are mixed together.

## Recommended Structure

```
purro-core/
├── cmd/
│   ├── api/
│   │   └── main.go           # API server entry point
│   └── updater/
│       └── main.go           # Price updater entry point
├── config/
│   ├── app.ini
│   └── config.go
├── data/
│   └── hyperliquid_tokens_latest.json
├── domain/
│   └── entity/
│       ├── price.go
│       ├── timeinterval.go
│       └── token.go
├── handler/
│   ├── token_handler.go      # Token handlers
│   ├── price_handler.go      # Price handlers
│   └── health_handler.go     # Health check handlers
├── middleware/
│   ├── logging.go            # Logging middleware
│   └── rate_limiter.go       # Rate limiting middleware
├── repository/
│   ├── postgres/
│   │   ├── token_repository.go
│   │   └── price_repository.go
│   ├── token_repository.go
│   └── price_repository.go
├── router/
│   └── router.go             # Router setup
├── scripts/
│   ├── export_hyperliquid.go
│   ├── hyperliquid-importer.service
│   ├── hyperliquid_daemon.go
│   ├── hyperliquid_importer.go
│   ├── import_hyperliquid.go
│   ├── import_to_db.go
│   ├── init_database.sql
│   └── run.sh
├── service/
│   ├── token_service.go
│   ├── token_service_impl.go
│   ├── price_service.go
│   └── price_service_impl.go
├── utils/
│   ├── response.go           # HTTP response utilities
│   └── logger.go             # Logging utilities
├── Makefile                  # Build and run commands
├── go.mod
└── go.sum
```

## Refactoring Steps

1. **Create Command Entry Points**:
   - Move API server code to `cmd/api/main.go`
   - Move price updater code to `cmd/updater/main.go`

2. **Split Handler Functions**:
   - Move token handlers to `handler/token_handler.go`
   - Move price handlers to `handler/price_handler.go`
   - Move health check handlers to `handler/health_handler.go`

3. **Extract Middleware**:
   - Move rate limiting middleware to `middleware/rate_limiter.go`
   - Move logging middleware to `middleware/logging.go`

4. **Improve Repository Layer**:
   - Create separate repositories for tokens and prices
   - Ensure repositories follow the interface pattern

5. **Enhance Service Layer**:
   - Create separate services for tokens and prices
   - Move business logic from handlers to services

6. **Update Router**:
   - Keep router.go focused on route definitions
   - Use handler functions from the handler package

## Benefits

1. **Improved Maintainability**: Smaller files with clear responsibilities
2. **Better Testability**: Isolated components are easier to test
3. **Clearer Structure**: Following standard Go project layout
4. **Easier Onboarding**: New developers can understand the codebase more quickly
5. **Scalability**: Easier to add new features without modifying existing code

## Implementation Plan

1. Start by creating the directory structure
2. Move code to appropriate files without changing functionality
3. Update imports and references
4. Test thoroughly after each step
5. Commit changes incrementally

This refactoring should be done carefully to avoid introducing bugs. Consider using feature flags to gradually roll out changes in a production environment.
