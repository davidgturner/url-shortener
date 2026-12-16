package shortener

import (
	"crypto/sha256"
	"errors"
	"net/url"
	"strings"
)

// MaxURLLength is the longest target URL accepted.
const MaxURLLength = 2048

// ErrInvalidURL is returned when a target URL is rejected.
var ErrInvalidURL = errors.New("invalid url")

// InvalidURLError explains why a URL was rejected. It matches ErrInvalidURL.
type InvalidURLError struct{ Reason string }

func (e *InvalidURLError) Error() string { return "invalid url: " + e.Reason }

// Is makes errors.Is(err, ErrInvalidURL) true.
func (e *InvalidURLError) Is(target error) bool { return target == ErrInvalidURL }

func invalid(reason string) error { return &InvalidURLError{Reason: reason} }

// NormalizeURL validates raw and returns its canonical form. selfHost, if set,
// is this service's own host: links back to it are rejected to avoid loops.
func NormalizeURL(raw, selfHost string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", invalid("target_url is required")
	}
	if len(raw) > MaxURLLength {
		return "", invalid("target_url is longer than 2048 characters")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", invalid("target_url could not be parsed")
	}
	u.Scheme = strings.ToLower(u.Scheme)
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", invalid("target_url must use http or https")
	}
	if u.Hostname() == "" {
		return "", invalid("target_url must include a host")
	}
	if u.User != nil {
		return "", invalid("target_url must not contain credentials")
	}
	u.Host = strings.ToLower(u.Host)
	if selfHost != "" && strings.EqualFold(u.Host, selfHost) {
		return "", invalid("target_url must not point at this service")
	}
	out := u.String()
	if len(out) > MaxURLLength {
		return "", invalid("target_url is longer than 2048 characters")
	}
	return out, nil
}

// HashURL returns the dedupe key for a normalized URL.
func HashURL(normalized string) []byte {
	sum := sha256.Sum256([]byte(normalized))
	return sum[:]
}
