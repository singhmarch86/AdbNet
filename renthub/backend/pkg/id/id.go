// Package id generates short, URL-safe, sortable-ish unique identifiers.
package id

import (
	"crypto/rand"
	"encoding/hex"
	"time"
)

// New returns a prefixed id like "usr_1a2b..." combining a time component with
// random bytes, so ids are unique and roughly creation-ordered.
func New(prefix string) string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	ts := uint64(time.Now().UnixNano())
	tb := []byte{
		byte(ts >> 40), byte(ts >> 32), byte(ts >> 24), byte(ts >> 16),
	}
	return prefix + "_" + hex.EncodeToString(tb) + hex.EncodeToString(b)
}
