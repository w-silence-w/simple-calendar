//go:build windows

package netutil

import (
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	procBCryptOpenAlgorithmProvider  = bcryptDLL.NewProc("BCryptOpenAlgorithmProvider")
	procBCryptCloseAlgorithmProvider = bcryptDLL.NewProc("BCryptCloseAlgorithmProvider")
	procBCryptGetProperty            = bcryptDLL.NewProc("BCryptGetProperty")
	procBCryptCreateHash             = bcryptDLL.NewProc("BCryptCreateHash")
	procBCryptHashData               = bcryptDLL.NewProc("BCryptHashData")
	procBCryptFinishHash             = bcryptDLL.NewProc("BCryptFinishHash")
	procBCryptDestroyHash            = bcryptDLL.NewProc("BCryptDestroyHash")
)

type bcryptHasher struct {
	hAlg    uintptr
	hHash   uintptr
	hashObj []byte
	digest  []byte
}

func newSHA256Hasher() (*bcryptHasher, error) {
	algName, _ := windows.UTF16PtrFromString("SHA256")
	var hAlg uintptr
	st, _, _ := procBCryptOpenAlgorithmProvider.Call(
		uintptr(unsafe.Pointer(&hAlg)),
		uintptr(unsafe.Pointer(algName)),
		0, 0,
	)
	if st != 0 {
		return nil, fmt.Errorf("BCryptOpenAlgorithmProvider failed: 0x%x", st)
	}

	propObjLen, _ := windows.UTF16PtrFromString("ObjectLength")
	var objLen, resLen uint32
	st, _, _ = procBCryptGetProperty.Call(
		hAlg,
		uintptr(unsafe.Pointer(propObjLen)),
		uintptr(unsafe.Pointer(&objLen)),
		unsafe.Sizeof(objLen),
		uintptr(unsafe.Pointer(&resLen)),
		0,
	)
	if st != 0 {
		procBCryptCloseAlgorithmProvider.Call(hAlg, 0)
		return nil, fmt.Errorf("BCryptGetProperty(ObjectLength) failed: 0x%x", st)
	}

	propHashLen, _ := windows.UTF16PtrFromString("HashDigestLength")
	var hashLen uint32
	st, _, _ = procBCryptGetProperty.Call(
		hAlg,
		uintptr(unsafe.Pointer(propHashLen)),
		uintptr(unsafe.Pointer(&hashLen)),
		unsafe.Sizeof(hashLen),
		uintptr(unsafe.Pointer(&resLen)),
		0,
	)
	if st != 0 {
		procBCryptCloseAlgorithmProvider.Call(hAlg, 0)
		return nil, fmt.Errorf("BCryptGetProperty(HashDigestLength) failed: 0x%x", st)
	}

	hashObj := make([]byte, objLen)
	var hHash uintptr
	st, _, _ = procBCryptCreateHash.Call(
		hAlg,
		uintptr(unsafe.Pointer(&hHash)),
		uintptr(unsafe.Pointer(&hashObj[0])),
		uintptr(objLen),
		0, 0, 0,
	)
	if st != 0 {
		procBCryptCloseAlgorithmProvider.Call(hAlg, 0)
		return nil, fmt.Errorf("BCryptCreateHash failed: 0x%x", st)
	}

	return &bcryptHasher{
		hAlg:    hAlg,
		hHash:   hHash,
		hashObj: hashObj,
		digest:  make([]byte, hashLen),
	}, nil
}

func (h *bcryptHasher) write(p []byte) error {
	if len(p) == 0 {
		return nil
	}
	st, _, _ := procBCryptHashData.Call(
		h.hHash,
		uintptr(unsafe.Pointer(&p[0])),
		uintptr(len(p)),
		0,
	)
	if st != 0 {
		return fmt.Errorf("BCryptHashData failed: 0x%x", st)
	}
	return nil
}

func (h *bcryptHasher) sumHex() (string, error) {
	st, _, _ := procBCryptFinishHash.Call(
		h.hHash,
		uintptr(unsafe.Pointer(&h.digest[0])),
		uintptr(len(h.digest)),
		0,
	)
	if st != 0 {
		return "", fmt.Errorf("BCryptFinishHash failed: 0x%x", st)
	}
	return hex.EncodeToString(h.digest), nil
}

func (h *bcryptHasher) close() {
	if h.hHash != 0 {
		procBCryptDestroyHash.Call(h.hHash)
		h.hHash = 0
	}
	if h.hAlg != 0 {
		procBCryptCloseAlgorithmProvider.Call(h.hAlg, 0)
		h.hAlg = 0
	}
}

// SHA256Bytes computes the lowercase hex SHA-256 digest via Windows bcrypt.dll.
func SHA256Bytes(data []byte) (string, error) {
	h, err := newSHA256Hasher()
	if err != nil {
		return "", err
	}
	defer h.close()
	if err := h.write(data); err != nil {
		return "", err
	}
	return h.sumHex()
}

// SHA256File streams path in 32 KiB chunks and returns its lowercase hex SHA-256 digest via Windows bcrypt.dll.
func SHA256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h, err := newSHA256Hasher()
	if err != nil {
		return "", err
	}
	defer h.close()

	buf := make([]byte, 32*1024)
	for {
		n, rerr := f.Read(buf)
		if n > 0 {
			if err := h.write(buf[:n]); err != nil {
				return "", err
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return "", rerr
		}
	}
	return h.sumHex()
}
