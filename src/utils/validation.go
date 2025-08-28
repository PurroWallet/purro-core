package utils

import "strings"

// IsValidAddress validates Ethereum address format
func IsValidAddress(address string) bool {
	if len(address) != 42 {
		return false
	}
	if !strings.HasPrefix(address, "0x") {
		return false
	}
	return true
}
