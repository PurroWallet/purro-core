# Purro Core API Test Commands

# 1. Get Leaderboard (Default - Top 10)
curl -X GET "http://localhost:8080/leaderboard"

# 2. Get Leaderboard with pagination
curl -X GET "http://localhost:8080/leaderboard?page=1&limit=5"

# 3. Get Leaderboard with filters
curl -X GET "http://localhost:8080/leaderboard?min_volume=100&min_transactions=5"

# 4. Get Leaderboard for specific time period (7 days)
curl -X GET "http://localhost:8080/leaderboard?days=7&limit=20"

# 5. Get Trader Detail (replace with actual address)
curl -X GET "http://localhost:8080/leaderboard/trader/0x742d35Cc6081C4C9e4c857FC83Eb85e4F3c19299"

# 6. Test Sync API (for cronjob)
curl -X POST "http://localhost:8080/sync" -H "Content-Type: application/json" -d "{}"

# 7. Get Sync Status
curl -X GET "http://localhost:8080/sync/status"

# Pretty formatted versions (with jq if available)
echo "=== PRETTY FORMATTED VERSIONS ==="

# 8. Pretty Leaderboard
curl -s -X GET "http://localhost:8080/leaderboard" | jq .

# 9. Pretty Sync Status
curl -s -X GET "http://localhost:8080/sync/status" | jq .

# 10. Test with sample address (if data exists)
curl -s -X GET "http://localhost:8080/leaderboard/trader/0x1234567890123456789012345678901234567890" | jq .
