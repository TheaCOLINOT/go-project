// Package identifier provides technical ID validation and readable business IDs.
package identifier

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
)

// NewBusiness returns a random business ID with 128 bits of entropy.
func NewBusiness(prefix string) (string, error) {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", err
	}
	return prefix + "-" + strings.ToUpper(hex.EncodeToString(value[:])), nil
}

// ValidUUID accepts the canonical hexadecimal UUID representation.
func ValidUUID(value string) bool {
	if len(value) != 36 {
		return false
	}
	for i, c := range value {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
			continue
		}
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return false
		}
	}
	return true
}
