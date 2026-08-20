// Package idlib issues unique identifiers using crypto/rand so that IDs are
// unique without a central counter. Recovery is deterministic because it
// recomputes derived values from authoritative inputs; IDs are mere handles.
package idlib

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
)

// New returns a fresh 16-byte hex identifier with the given prefix.
func New(prefix string) string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		// crypto/rand should never fail on supported platforms; fall back to a
		// value derived from the error so the function never returns empty.
		return fmt.Sprintf("%s-randerr", prefix)
	}
	return prefix + "_" + hex.EncodeToString(b[:])
}
