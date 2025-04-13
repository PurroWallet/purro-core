package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/gorilla/mux"
)

// ResponseRecorder is a wrapper for http.ResponseWriter that records the status code
type ResponseRecorder struct {
	http.ResponseWriter
	StatusCode int
	Body       *bytes.Buffer
}

// WriteHeader records the status code and calls the underlying ResponseWriter's WriteHeader
func (r *ResponseRecorder) WriteHeader(statusCode int) {
	r.StatusCode = statusCode
	r.ResponseWriter.WriteHeader(statusCode)
}

// Write records the response body and calls the underlying ResponseWriter's Write
func (r *ResponseRecorder) Write(b []byte) (int, error) {
	r.Body.Write(b)
	return r.ResponseWriter.Write(b)
}

// DebugMiddleware logs all API requests and responses with their status codes
func DebugMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Start timer
		start := time.Now()

		// Create a response recorder
		recorder := &ResponseRecorder{
			ResponseWriter: w,
			StatusCode:     http.StatusOK, // Default status code
			Body:           &bytes.Buffer{},
		}

		// Log request
		var requestBody []byte
		if r.Body != nil {
			requestBody, _ = io.ReadAll(r.Body)
			// Restore the body for the next handler
			r.Body = io.NopCloser(bytes.NewBuffer(requestBody))
		}

		// Call the next handler
		next.ServeHTTP(recorder, r)

		// Calculate duration
		duration := time.Since(start)

		// Log response
		var responseData map[string]interface{}
		if err := json.Unmarshal(recorder.Body.Bytes(), &responseData); err != nil {
			// If response is not valid JSON, just log the status code
			log.Printf("[DEBUG] %s %s - Status: %d - Duration: %s", r.Method, r.URL.Path, recorder.StatusCode, duration)
			return
		}

		// Log request and response details
		log.Printf("[DEBUG] %s %s - Status: %d - Duration: %s", r.Method, r.URL.Path, recorder.StatusCode, duration)
		
		// Log request body if it exists and is not too large
		if len(requestBody) > 0 && len(requestBody) < 1000 {
			log.Printf("[DEBUG] Request Body: %s", string(requestBody))
		}
		
		// Log response data
		if responseData["success"] != nil {
			success := responseData["success"].(bool)
			if success {
				// Log success response
				log.Printf("[DEBUG] Response: Success - Status: %d", recorder.StatusCode)
			} else {
				// Log error response
				errorMsg := "Unknown error"
				if responseData["error"] != nil {
					errorMsg = responseData["error"].(string)
				}
				log.Printf("[DEBUG] Response: Error - Status: %d - Message: %s", recorder.StatusCode, errorMsg)
			}
		}
	})
}

// DebugStatusResponse represents a debug status response
type DebugStatusResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// debugStatusHandler handles GET /api/v1/debug/status/{code}
func debugStatusHandler(w http.ResponseWriter, r *http.Request) {
	// Get status code from URL
	vars := mux.Vars(r)
	codeStr := vars["code"]
	
	// Convert status code to int
	code, err := strconv.Atoi(codeStr)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Invalid status code: "+err.Error())
		return
	}
	
	// Validate status code
	if code < 100 || code >= 600 {
		respondWithError(w, http.StatusBadRequest, "Invalid status code: must be between 100 and 599")
		return
	}
	
	// Create response
	response := DebugStatusResponse{
		Code:    code,
		Message: http.StatusText(code),
	}
	
	// Return response with the requested status code
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	
	// Add status code to response
	responseWithCode := map[string]interface{}{
		"success":     code >= 200 && code < 300,
		"status_code": code,
		"message":     http.StatusText(code),
		"data":        response,
	}
	
	if err := json.NewEncoder(w).Encode(responseWithCode); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

// debugAllStatusCodesHandler handles GET /api/v1/debug/status
func debugAllStatusCodesHandler(w http.ResponseWriter, r *http.Request) {
	// Create a map of all status codes
	statusCodes := map[string]map[int]string{
		"1xx Informational": {
			http.StatusContinue:           http.StatusText(http.StatusContinue),
			http.StatusSwitchingProtocols: http.StatusText(http.StatusSwitchingProtocols),
			http.StatusProcessing:         http.StatusText(http.StatusProcessing),
			http.StatusEarlyHints:         http.StatusText(http.StatusEarlyHints),
		},
		"2xx Success": {
			http.StatusOK:                   http.StatusText(http.StatusOK),
			http.StatusCreated:              http.StatusText(http.StatusCreated),
			http.StatusAccepted:             http.StatusText(http.StatusAccepted),
			http.StatusNonAuthoritativeInfo: http.StatusText(http.StatusNonAuthoritativeInfo),
			http.StatusNoContent:            http.StatusText(http.StatusNoContent),
			http.StatusResetContent:         http.StatusText(http.StatusResetContent),
			http.StatusPartialContent:       http.StatusText(http.StatusPartialContent),
		},
		"3xx Redirection": {
			http.StatusMultipleChoices:   http.StatusText(http.StatusMultipleChoices),
			http.StatusMovedPermanently:  http.StatusText(http.StatusMovedPermanently),
			http.StatusFound:             http.StatusText(http.StatusFound),
			http.StatusSeeOther:          http.StatusText(http.StatusSeeOther),
			http.StatusNotModified:       http.StatusText(http.StatusNotModified),
			http.StatusUseProxy:          http.StatusText(http.StatusUseProxy),
			http.StatusTemporaryRedirect: http.StatusText(http.StatusTemporaryRedirect),
			http.StatusPermanentRedirect: http.StatusText(http.StatusPermanentRedirect),
		},
		"4xx Client Errors": {
			http.StatusBadRequest:                   http.StatusText(http.StatusBadRequest),
			http.StatusUnauthorized:                 http.StatusText(http.StatusUnauthorized),
			http.StatusPaymentRequired:              http.StatusText(http.StatusPaymentRequired),
			http.StatusForbidden:                    http.StatusText(http.StatusForbidden),
			http.StatusNotFound:                     http.StatusText(http.StatusNotFound),
			http.StatusMethodNotAllowed:             http.StatusText(http.StatusMethodNotAllowed),
			http.StatusNotAcceptable:                http.StatusText(http.StatusNotAcceptable),
			http.StatusProxyAuthRequired:            http.StatusText(http.StatusProxyAuthRequired),
			http.StatusRequestTimeout:               http.StatusText(http.StatusRequestTimeout),
			http.StatusConflict:                     http.StatusText(http.StatusConflict),
			http.StatusGone:                         http.StatusText(http.StatusGone),
			http.StatusLengthRequired:               http.StatusText(http.StatusLengthRequired),
			http.StatusPreconditionFailed:           http.StatusText(http.StatusPreconditionFailed),
			http.StatusRequestEntityTooLarge:        http.StatusText(http.StatusRequestEntityTooLarge),
			http.StatusRequestURITooLong:            http.StatusText(http.StatusRequestURITooLong),
			http.StatusUnsupportedMediaType:         http.StatusText(http.StatusUnsupportedMediaType),
			http.StatusRequestedRangeNotSatisfiable: http.StatusText(http.StatusRequestedRangeNotSatisfiable),
			http.StatusExpectationFailed:            http.StatusText(http.StatusExpectationFailed),
			http.StatusTeapot:                       http.StatusText(http.StatusTeapot),
			http.StatusMisdirectedRequest:           http.StatusText(http.StatusMisdirectedRequest),
			http.StatusUnprocessableEntity:          http.StatusText(http.StatusUnprocessableEntity),
			http.StatusLocked:                       http.StatusText(http.StatusLocked),
			http.StatusFailedDependency:             http.StatusText(http.StatusFailedDependency),
			http.StatusTooEarly:                     http.StatusText(http.StatusTooEarly),
			http.StatusUpgradeRequired:              http.StatusText(http.StatusUpgradeRequired),
			http.StatusPreconditionRequired:         http.StatusText(http.StatusPreconditionRequired),
			http.StatusTooManyRequests:              http.StatusText(http.StatusTooManyRequests),
			http.StatusRequestHeaderFieldsTooLarge:  http.StatusText(http.StatusRequestHeaderFieldsTooLarge),
			http.StatusUnavailableForLegalReasons:   http.StatusText(http.StatusUnavailableForLegalReasons),
		},
		"5xx Server Errors": {
			http.StatusInternalServerError:           http.StatusText(http.StatusInternalServerError),
			http.StatusNotImplemented:                http.StatusText(http.StatusNotImplemented),
			http.StatusBadGateway:                    http.StatusText(http.StatusBadGateway),
			http.StatusServiceUnavailable:            http.StatusText(http.StatusServiceUnavailable),
			http.StatusGatewayTimeout:                http.StatusText(http.StatusGatewayTimeout),
			http.StatusHTTPVersionNotSupported:       http.StatusText(http.StatusHTTPVersionNotSupported),
			http.StatusVariantAlsoNegotiates:         http.StatusText(http.StatusVariantAlsoNegotiates),
			http.StatusInsufficientStorage:           http.StatusText(http.StatusInsufficientStorage),
			http.StatusLoopDetected:                  http.StatusText(http.StatusLoopDetected),
			http.StatusNotExtended:                   http.StatusText(http.StatusNotExtended),
			http.StatusNetworkAuthenticationRequired: http.StatusText(http.StatusNetworkAuthenticationRequired),
		},
	}
	
	// Return all status codes
	respondWithJSON(w, http.StatusOK, statusCodes)
}

// debugHealthHandler handles GET /api/v1/debug/health
func debugHealthHandler(w http.ResponseWriter, r *http.Request) {
	// Check database connection
	err := db.Ping()
	if err != nil {
		respondWithError(w, http.StatusServiceUnavailable, "Database connection failed: "+err.Error())
		return
	}
	
	// Check token count
	var tokenCount int
	err = db.QueryRow("SELECT COUNT(*) FROM tokens").Scan(&tokenCount)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Failed to get token count: "+err.Error())
		return
	}
	
	// Check price count
	var priceCount int
	err = db.QueryRow("SELECT COUNT(*) FROM token_prices").Scan(&priceCount)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Failed to get price count: "+err.Error())
		return
	}
	
	// Check latest price update time
	var latestUpdate time.Time
	err = db.QueryRow("SELECT MAX(recorded_at) FROM token_prices").Scan(&latestUpdate)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Failed to get latest price update time: "+err.Error())
		return
	}
	
	// Calculate time since last update
	timeSinceUpdate := time.Since(latestUpdate)
	
	// Create health response
	health := map[string]interface{}{
		"status":             "ok",
		"database_connected": true,
		"token_count":        tokenCount,
		"price_count":        priceCount,
		"latest_update":      latestUpdate.Format(time.RFC3339),
		"time_since_update":  timeSinceUpdate.String(),
		"server_time":        time.Now().Format(time.RFC3339),
	}
	
	// Return health status with status code
	responseWithCode := map[string]interface{}{
		"success":     true,
		"status_code": http.StatusOK,
		"message":     http.StatusText(http.StatusOK),
		"data":        health,
	}
	
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	
	if err := json.NewEncoder(w).Encode(responseWithCode); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

// debugErrorHandler handles GET /api/v1/debug/error/{code}
func debugErrorHandler(w http.ResponseWriter, r *http.Request) {
	// Get error code from URL
	vars := mux.Vars(r)
	codeStr := vars["code"]
	
	// Convert error code to int
	code, err := strconv.Atoi(codeStr)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Invalid error code: "+err.Error())
		return
	}
	
	// Validate error code
	if code < 400 || code >= 600 {
		respondWithError(w, http.StatusBadRequest, "Invalid error code: must be between 400 and 599")
		return
	}
	
	// Return error with the requested error code
	errorResponse := map[string]interface{}{
		"success":     false,
		"status_code": code,
		"message":     http.StatusText(code),
		"error":       "Debug error: " + http.StatusText(code),
	}
	
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	
	if err := json.NewEncoder(w).Encode(errorResponse); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

// PrintStatusCodes prints all HTTP status codes for reference
func PrintStatusCodes() {
	fmt.Println("HTTP Status Codes:")
	fmt.Println("--------------------------------------------------")
	fmt.Println("1xx Informational:")
	fmt.Printf("  %d: %s\n", http.StatusContinue, http.StatusText(http.StatusContinue))
	fmt.Printf("  %d: %s\n", http.StatusSwitchingProtocols, http.StatusText(http.StatusSwitchingProtocols))
	fmt.Printf("  %d: %s\n", http.StatusProcessing, http.StatusText(http.StatusProcessing))
	fmt.Printf("  %d: %s\n", http.StatusEarlyHints, http.StatusText(http.StatusEarlyHints))
	
	fmt.Println("\n2xx Success:")
	fmt.Printf("  %d: %s\n", http.StatusOK, http.StatusText(http.StatusOK))
	fmt.Printf("  %d: %s\n", http.StatusCreated, http.StatusText(http.StatusCreated))
	fmt.Printf("  %d: %s\n", http.StatusAccepted, http.StatusText(http.StatusAccepted))
	fmt.Printf("  %d: %s\n", http.StatusNonAuthoritativeInfo, http.StatusText(http.StatusNonAuthoritativeInfo))
	fmt.Printf("  %d: %s\n", http.StatusNoContent, http.StatusText(http.StatusNoContent))
	fmt.Printf("  %d: %s\n", http.StatusResetContent, http.StatusText(http.StatusResetContent))
	fmt.Printf("  %d: %s\n", http.StatusPartialContent, http.StatusText(http.StatusPartialContent))
	
	fmt.Println("\n3xx Redirection:")
	fmt.Printf("  %d: %s\n", http.StatusMultipleChoices, http.StatusText(http.StatusMultipleChoices))
	fmt.Printf("  %d: %s\n", http.StatusMovedPermanently, http.StatusText(http.StatusMovedPermanently))
	fmt.Printf("  %d: %s\n", http.StatusFound, http.StatusText(http.StatusFound))
	fmt.Printf("  %d: %s\n", http.StatusSeeOther, http.StatusText(http.StatusSeeOther))
	fmt.Printf("  %d: %s\n", http.StatusNotModified, http.StatusText(http.StatusNotModified))
	fmt.Printf("  %d: %s\n", http.StatusUseProxy, http.StatusText(http.StatusUseProxy))
	fmt.Printf("  %d: %s\n", http.StatusTemporaryRedirect, http.StatusText(http.StatusTemporaryRedirect))
	fmt.Printf("  %d: %s\n", http.StatusPermanentRedirect, http.StatusText(http.StatusPermanentRedirect))
	
	fmt.Println("\n4xx Client Errors:")
	fmt.Printf("  %d: %s\n", http.StatusBadRequest, http.StatusText(http.StatusBadRequest))
	fmt.Printf("  %d: %s\n", http.StatusUnauthorized, http.StatusText(http.StatusUnauthorized))
	fmt.Printf("  %d: %s\n", http.StatusPaymentRequired, http.StatusText(http.StatusPaymentRequired))
	fmt.Printf("  %d: %s\n", http.StatusForbidden, http.StatusText(http.StatusForbidden))
	fmt.Printf("  %d: %s\n", http.StatusNotFound, http.StatusText(http.StatusNotFound))
	fmt.Printf("  %d: %s\n", http.StatusMethodNotAllowed, http.StatusText(http.StatusMethodNotAllowed))
	fmt.Printf("  %d: %s\n", http.StatusNotAcceptable, http.StatusText(http.StatusNotAcceptable))
	fmt.Printf("  %d: %s\n", http.StatusProxyAuthRequired, http.StatusText(http.StatusProxyAuthRequired))
	fmt.Printf("  %d: %s\n", http.StatusRequestTimeout, http.StatusText(http.StatusRequestTimeout))
	fmt.Printf("  %d: %s\n", http.StatusConflict, http.StatusText(http.StatusConflict))
	fmt.Printf("  %d: %s\n", http.StatusGone, http.StatusText(http.StatusGone))
	fmt.Printf("  %d: %s\n", http.StatusLengthRequired, http.StatusText(http.StatusLengthRequired))
	fmt.Printf("  %d: %s\n", http.StatusPreconditionFailed, http.StatusText(http.StatusPreconditionFailed))
	fmt.Printf("  %d: %s\n", http.StatusRequestEntityTooLarge, http.StatusText(http.StatusRequestEntityTooLarge))
	fmt.Printf("  %d: %s\n", http.StatusRequestURITooLong, http.StatusText(http.StatusRequestURITooLong))
	fmt.Printf("  %d: %s\n", http.StatusUnsupportedMediaType, http.StatusText(http.StatusUnsupportedMediaType))
	fmt.Printf("  %d: %s\n", http.StatusRequestedRangeNotSatisfiable, http.StatusText(http.StatusRequestedRangeNotSatisfiable))
	fmt.Printf("  %d: %s\n", http.StatusExpectationFailed, http.StatusText(http.StatusExpectationFailed))
	fmt.Printf("  %d: %s\n", http.StatusTeapot, http.StatusText(http.StatusTeapot))
	fmt.Printf("  %d: %s\n", http.StatusMisdirectedRequest, http.StatusText(http.StatusMisdirectedRequest))
	fmt.Printf("  %d: %s\n", http.StatusUnprocessableEntity, http.StatusText(http.StatusUnprocessableEntity))
	fmt.Printf("  %d: %s\n", http.StatusLocked, http.StatusText(http.StatusLocked))
	fmt.Printf("  %d: %s\n", http.StatusFailedDependency, http.StatusText(http.StatusFailedDependency))
	fmt.Printf("  %d: %s\n", http.StatusTooEarly, http.StatusText(http.StatusTooEarly))
	fmt.Printf("  %d: %s\n", http.StatusUpgradeRequired, http.StatusText(http.StatusUpgradeRequired))
	fmt.Printf("  %d: %s\n", http.StatusPreconditionRequired, http.StatusText(http.StatusPreconditionRequired))
	fmt.Printf("  %d: %s\n", http.StatusTooManyRequests, http.StatusText(http.StatusTooManyRequests))
	fmt.Printf("  %d: %s\n", http.StatusRequestHeaderFieldsTooLarge, http.StatusText(http.StatusRequestHeaderFieldsTooLarge))
	fmt.Printf("  %d: %s\n", http.StatusUnavailableForLegalReasons, http.StatusText(http.StatusUnavailableForLegalReasons))
	
	fmt.Println("\n5xx Server Errors:")
	fmt.Printf("  %d: %s\n", http.StatusInternalServerError, http.StatusText(http.StatusInternalServerError))
	fmt.Printf("  %d: %s\n", http.StatusNotImplemented, http.StatusText(http.StatusNotImplemented))
	fmt.Printf("  %d: %s\n", http.StatusBadGateway, http.StatusText(http.StatusBadGateway))
	fmt.Printf("  %d: %s\n", http.StatusServiceUnavailable, http.StatusText(http.StatusServiceUnavailable))
	fmt.Printf("  %d: %s\n", http.StatusGatewayTimeout, http.StatusText(http.StatusGatewayTimeout))
	fmt.Printf("  %d: %s\n", http.StatusHTTPVersionNotSupported, http.StatusText(http.StatusHTTPVersionNotSupported))
	fmt.Printf("  %d: %s\n", http.StatusVariantAlsoNegotiates, http.StatusText(http.StatusVariantAlsoNegotiates))
	fmt.Printf("  %d: %s\n", http.StatusInsufficientStorage, http.StatusText(http.StatusInsufficientStorage))
	fmt.Printf("  %d: %s\n", http.StatusLoopDetected, http.StatusText(http.StatusLoopDetected))
	fmt.Printf("  %d: %s\n", http.StatusNotExtended, http.StatusText(http.StatusNotExtended))
	fmt.Printf("  %d: %s\n", http.StatusNetworkAuthenticationRequired, http.StatusText(http.StatusNetworkAuthenticationRequired))
}
