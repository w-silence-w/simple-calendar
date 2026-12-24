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

func TestNetworkWatcherRepeatStartClose(t *testing.T) {
	for i := 0; i < 10; i++ {
		w := StartNetworkWatcher(100*time.Millisecond, func() {})
		if w == nil {
			t.Fatalf("iteration %d: expected non-nil NetworkWatcher", i)
		}
		start := time.Now()
		w.Close()
		if elapsed := time.Since(start); elapsed > 900*time.Millisecond {
			t.Fatalf("iteration %d: NetworkWatcher.Close took too long: %v", i, elapsed)
		}
	}
}
