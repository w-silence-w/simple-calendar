//go:build windows

package win32

import "testing"

func TestFindClockInTaskbarNoCallbackLeak(t *testing.T) {
	// Go allocates syscall.NewCallback slots from a fixed table of 2000 entries.
	// Exceeding 2000 calls ensures findClockInTaskbar reuses a single callback.
	for i := 0; i < 2500; i++ {
		_, _ = FindPrimaryClockRect()
	}
}
