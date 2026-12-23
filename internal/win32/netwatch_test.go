//go:build windows

package win32

import (
	"testing"
	"time"
)

func TestNetworkWatcherStartClose(t *testing.T) {
	w := StartNetworkWatcher(100*time.Millisecond, func() {})
	if w == nil {
		t.Fatal("expected non-nil NetworkWatcher")
	}
	time.Sleep(50 * time.Millisecond)
	start := time.Now()
	w.Close()
	if elapsed := time.Since(start); elapsed > 900*time.Millisecond {
		t.Fatalf("NetworkWatcher.Close took too long: %v", elapsed)
	}
}
