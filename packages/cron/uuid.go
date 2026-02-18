package cron

import (
	"crypto/rand"
	"encoding/hex"
)

// generateUUID creates a random 16-character hex string.
// This provides 64 bits of entropy, which is sufficient for job identification.
func generateUUID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}
