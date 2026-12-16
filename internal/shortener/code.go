package shortener

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"strings"
)

const (
	alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	// CodeLength is the length of generated short codes (62^7 ≈ 3.5e12 codes).
	CodeLength = 7
	// MaxCodeLength matches the urls.code column width.
	MaxCodeLength = 16
)

// reserved codes would be shadowed by fixed routes, so they are never generated.
var reserved = map[string]bool{
	"api": true, "swagger": true, "healthz": true, "readyz": true, "favicon": true,
}

// NewCode returns a random base62 code of length n using crypto/rand.
func NewCode(n int) (string, error) {
	max := big.NewInt(int64(len(alphabet)))
	for {
		b := make([]byte, n)
		for i := range b {
			idx, err := rand.Int(rand.Reader, max)
			if err != nil {
				return "", fmt.Errorf("generate code: %w", err)
			}
			b[i] = alphabet[idx.Int64()]
		}
		if code := string(b); !reserved[code] {
			return code, nil
		}
	}
}

// ValidCode reports whether code could have been issued by this service.
func ValidCode(code string) bool {
	if code == "" || len(code) > MaxCodeLength || reserved[code] {
		return false
	}
	for i := 0; i < len(code); i++ {
		if strings.IndexByte(alphabet, code[i]) < 0 {
			return false
		}
	}
	return true
}
