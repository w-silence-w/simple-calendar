//go:build windows

package win32

import (
	"slices"
	"testing"
)

func TestCollectProcessTree(t *testing.T) {
	if got := collectProcessTree(0, map[uint32][]uint32{0: {1}}); got != nil {
		t.Fatalf("rootPID=0: got %v, want nil", got)
	}

	flat := map[uint32][]uint32{
		100: {101, 102, 103},
		200: {201},
	}
	if got, want := collectProcessTree(100, flat), []uint32{100, 101, 102, 103}; !slices.Equal(got, want) {
		t.Fatalf("flat tree: got %v, want %v", got, want)
	}

	nested := map[uint32][]uint32{
		10: {20, 30},
		20: {40},
		40: {50, 10}, // cycle back to root
		30: {30, 0},  // self-cycle and zero PID
	}
	if got, want := collectProcessTree(10, nested), []uint32{10, 20, 30, 40, 50}; !slices.Equal(got, want) {
		t.Fatalf("nested/cyclic tree: got %v, want %v", got, want)
	}
}
