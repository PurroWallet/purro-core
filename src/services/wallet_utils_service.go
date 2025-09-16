package service

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"log"
	"strings"
)

// encryptAES encrypts data using AES-256-GCM
func (s *TradingBotService) encryptAES(data []byte) ([]byte, error) {
	key := []byte(s.encryptionKey)
	// Ensure key is 32 bytes for AES-256
	if len(key) < 32 {
		// Pad key to 32 bytes
		paddedKey := make([]byte, 32)
		copy(paddedKey, key)
		key = paddedKey
	} else if len(key) > 32 {
		// Truncate key to 32 bytes
		key = key[:32]
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}

	ciphertext := gcm.Seal(nonce, nonce, data, nil)
	return ciphertext, nil
}

// decryptAES decrypts data using AES-256-GCM with retry mechanism for multi-encrypted keys
func (s *TradingBotService) decryptAES(data []byte) ([]byte, error) {
	const maxDecryptionAttempts = 10

	log.Printf("🔍 [DECRYPT DEBUG] Starting decryption with input data length: %d bytes", len(data))
	log.Printf("🔍 [DECRYPT DEBUG] Input data (first 100 chars): %s", string(data[:min(len(data), 100)]))

	key := []byte(s.encryptionKey)
	log.Printf("🔍 [DECRYPT DEBUG] Original key length: %d bytes", len(key))

	// Ensure key is 32 bytes for AES-256
	if len(key) < 32 {
		// Pad key to 32 bytes
		paddedKey := make([]byte, 32)
		copy(paddedKey, key)
		key = paddedKey
		log.Printf("🔍 [DECRYPT DEBUG] Key padded to 32 bytes")
	} else if len(key) > 32 {
		// Truncate key to 32 bytes
		key = key[:32]
		log.Printf("🔍 [DECRYPT DEBUG] Key truncated to 32 bytes")
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		log.Printf("❌ [DECRYPT DEBUG] Failed to create AES cipher: %v", err)
		return nil, err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		log.Printf("❌ [DECRYPT DEBUG] Failed to create GCM: %v", err)
		return nil, err
	}

	log.Printf("🔍 [DECRYPT DEBUG] GCM nonce size: %d bytes", gcm.NonceSize())

	// Attempt multiple decryptions in case key was encrypted multiple times
	currentData := data
	for attempt := 0; attempt < maxDecryptionAttempts; attempt++ {
		log.Printf("🔄 [DECRYPT DEBUG] Attempt %d/%d - Current data length: %d bytes", attempt+1, maxDecryptionAttempts, len(currentData))

		nonceSize := gcm.NonceSize()
		if len(currentData) < nonceSize {
			log.Printf("❌ [DECRYPT DEBUG] Attempt %d failed: ciphertext too short (need %d, have %d)", attempt+1, nonceSize, len(currentData))
			return nil, errors.New("ciphertext too short")
		}

		nonce, ciphertext := currentData[:nonceSize], currentData[nonceSize:]
		log.Printf("🔍 [DECRYPT DEBUG] Attempt %d - Nonce: %x, Ciphertext length: %d", attempt+1, nonce, len(ciphertext))

		decryptedBytes, err := gcm.Open(nil, nonce, ciphertext, nil)
		if err != nil {
			log.Printf("❌ [DECRYPT DEBUG] Attempt %d GCM decryption failed: %v", attempt+1, err)
			// If first attempt fails, this is likely a single-encrypted key
			if attempt == 0 {
				return nil, err
			}
			// For subsequent attempts, continue with what we have
			log.Printf("⚠️ [DECRYPT DEBUG] Attempt %d failed, continuing with current data", attempt+1)
			break
		}

		log.Printf("✅ [DECRYPT DEBUG] Attempt %d GCM decryption succeeded, result length: %d bytes", attempt+1, len(decryptedBytes))

		// Check if result looks like a hex-encoded private key (64 hex chars)
		decryptedStr := string(decryptedBytes)
		log.Printf("🔍 [DECRYPT DEBUG] Attempt %d decrypted string (first 100 chars): %s", attempt+1, decryptedStr[:min(len(decryptedStr), 100)])

		if s.isValidPrivateKeyFormat(decryptedStr) {
			log.Printf("🎉 [DECRYPT DEBUG] Attempt %d SUCCESS - Valid private key format found!", attempt+1)
			return decryptedBytes, nil
		}

		log.Printf("⚠️ [DECRYPT DEBUG] Attempt %d - Not valid private key format, trying hex decode", attempt+1)

		// Try to decode as hex for next iteration (might be multi-encrypted)
		if nextData, hexErr := hex.DecodeString(decryptedStr); hexErr == nil && len(nextData) > 0 {
			log.Printf("✅ [DECRYPT DEBUG] Attempt %d - Hex decode succeeded, next data length: %d", attempt+1, len(nextData))
			currentData = nextData
			continue
		} else {
			log.Printf("❌ [DECRYPT DEBUG] Attempt %d - Hex decode failed: %v", attempt+1, hexErr)
		}

		// If not valid hex, use bytes directly for next attempt
		log.Printf("🔄 [DECRYPT DEBUG] Attempt %d - Using raw bytes for next attempt", attempt+1)
		currentData = decryptedBytes
	}

	log.Printf("⚠️ [DECRYPT DEBUG] All attempts exhausted, returning current data length: %d", len(currentData))
	return currentData, nil
}

// Helper function to get minimum of two integers
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// isValidPrivateKeyFormat checks if decrypted string looks like a valid private key
func (s *TradingBotService) isValidPrivateKeyFormat(key string) bool {
	log.Printf("🔍 [KEY VALIDATION] Input key length: %d, key: %s", len(key), key)

	originalKey := key
	// Remove "0x" prefix if present
	if strings.HasPrefix(key, "0x") {
		key = key[2:]
		log.Printf("🔍 [KEY VALIDATION] Removed 0x prefix, new length: %d", len(key))
	}

	// Private key should be exactly 64 hex characters
	if len(key) != 64 {
		log.Printf("❌ [KEY VALIDATION] Invalid length: expected 64, got %d", len(key))
		return false
	}

	// Check if all characters are hex
	for i, char := range key {
		if !((char >= '0' && char <= '9') || (char >= 'a' && char <= 'f') || (char >= 'A' && char <= 'F')) {
			log.Printf("❌ [KEY VALIDATION] Invalid character at position %d: %c (0x%x)", i, char, char)
			return false
		}
	}

	log.Printf("✅ [KEY VALIDATION] Valid private key format: %s", originalKey)
	return true
}
