//go:build windows

package netutil

import (
	"encoding/hex"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	bcryptDLL           = windows.NewLazySystemDLL("bcrypt.dll")
	procBCryptGenRandom = bcryptDLL.NewProc("BCryptGenRandom")
)

const bcryptUseSystemPreferredRNG = 0x00000002

// RandomHex generates nBytes of cryptographically strong randomness via Windows BCryptGenRandom
// without pulling Go's crypto/* or FIPS140 packages into the binary.
func RandomHex(nBytes int) (string, error) {
	if nBytes <= 0 {
		return "", nil
	}
	buf := make([]byte, nBytes)
	status, _, _ := procBCryptGenRandom.Call(
		0,
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)),
		bcryptUseSystemPreferredRNG,
	)
	if status != 0 {
		return "", fmt.Errorf("BCryptGenRandom failed: 0x%x", status)
	}
	return hex.EncodeToString(buf), nil
}
