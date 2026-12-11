// Package config loads service configuration from environment variables with
// sensible defaults so every service runs out of the box with zero setup.
package config

import (
	"os"
	"strings"
)

// Config holds settings shared by all services.
type Config struct {
	// Addr is the TCP address the service listens on, e.g. ":8001".
	Addr string
	// JWTSecret signs and verifies access tokens. All services MUST share it.
	JWTSecret string
	// DatabaseURL, when set, selects the Postgres store; empty uses in-memory.
	DatabaseURL string
	// Env is "dev" or "prod"; controls log verbosity and seeding.
	Env string

	// Upstream addresses used by the gateway to reach each service.
	AuthURL    string
	ListingURL string
	BookingURL string
}

// Get reads an env var or returns the fallback.
func Get(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
		return v
	}
	return fallback
}

// Load builds a Config for a service listening on defaultAddr.
func Load(defaultAddr string) Config {
	return Config{
		Addr:        Get("ADDR", defaultAddr),
		JWTSecret:   Get("JWT_SECRET", "dev-insecure-secret-change-me"),
		DatabaseURL: Get("DATABASE_URL", ""),
		Env:         Get("ENV", "dev"),
		AuthURL:     Get("AUTH_URL", "http://localhost:8001"),
		ListingURL:  Get("LISTING_URL", "http://localhost:8002"),
		BookingURL:  Get("BOOKING_URL", "http://localhost:8003"),
	}
}
