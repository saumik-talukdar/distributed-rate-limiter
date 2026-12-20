package middleware

import (
	"errors"
	"net"
	"net/http"
	"strings"
)

var ErrInvalidClientKey = errors.New("invalid client key")

// KeyFunc extracts the identity used for rate limiting.
type KeyFunc func(*http.Request) (string, error)

// ClientIP extracts the client's IP address from RemoteAddr.
func ClientIP(r *http.Request) (string, error) {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return "", ErrInvalidClientKey
	}

	if strings.TrimSpace(host) == "" {
		return "", ErrInvalidClientKey
	}

	return host, nil
}
