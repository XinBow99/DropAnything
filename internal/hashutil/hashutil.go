// Package hashutil computes the content hash DropAnything identifies files
// by: BLAKE3 with a 256-bit digest, written as 64 lowercase hex characters.
// The phone computes the same value with hash-wasm before uploading, and the
// server recomputes it after the upload to verify the bytes it received.
package hashutil

import (
	"encoding/hex"
	"fmt"
	"io"
	"os"

	"lukechampine.com/blake3"
)

// Size is the digest length in bytes.
const Size = 32

// File returns the hash of the file at path.
func File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("hash %q: %w", path, err)
	}
	defer f.Close()
	return Reader(f)
}

// Reader returns the hash of everything read from r.
func Reader(r io.Reader) (string, error) {
	h := blake3.New(Size, nil)
	if _, err := io.Copy(h, r); err != nil {
		return "", fmt.Errorf("hash: %w", err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Valid reports whether s looks like a hash from this package: exactly 64
// lowercase hex characters. Anything else from a client is rejected.
func Valid(s string) bool {
	if len(s) != Size*2 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
