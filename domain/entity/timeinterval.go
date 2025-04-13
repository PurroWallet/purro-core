package entity

// TimeInterval represents a time interval for price change calculations
type TimeInterval struct {
	ID          int64  `json:"id"`
	Code        string `json:"code"`
	Description string `json:"description"`
	Hours       int    `json:"hours"`
}

// PredefinedTimeIntervals returns the predefined time intervals
func PredefinedTimeIntervals() []TimeInterval {
	return []TimeInterval{
		{ID: 1, Code: "1h", Description: "1 hour", Hours: 1},
		{ID: 2, Code: "4h", Description: "4 hours", Hours: 4},
		{ID: 3, Code: "12h", Description: "12 hours", Hours: 12},
		{ID: 4, Code: "1d", Description: "1 day", Hours: 24},
		{ID: 5, Code: "7d", Description: "7 days", Hours: 168},
	}
}
