//go:build windows

package netutil

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestSHA256BytesAndFile(t *testing.T) {
	cases := [][]byte{
		{},
		[]byte("abc"),
		bytes.Repeat([]byte("simple-calendar-sha256-test-0123456789\n"), 3000), // > 100 KiB
	}
	dir := t.TempDir()
	for i, data := range cases {
		sum := sha256.Sum256(data)
		want := hex.EncodeToString(sum[:])

		gotBytes, err := SHA256Bytes(data)
		if err != nil {
			t.Fatalf("case %d SHA256Bytes error: %v", i, err)
		}
		if gotBytes != want {
			t.Fatalf("case %d SHA256Bytes mismatch: got %s want %s", i, gotBytes, want)
		}

		p := filepath.Join(dir, "sample.bin")
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatalf("case %d write failed: %v", i, err)
		}
		gotFile, err := SHA256File(p)
		if err != nil {
			t.Fatalf("case %d SHA256File error: %v", i, err)
		}
		if gotFile != want {
			t.Fatalf("case %d SHA256File mismatch: got %s want %s", i, gotFile, want)
		}
	}
}
