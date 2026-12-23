//go:build windows

package netutil

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// FetchFunc fetches rawURL and returns HTTP status code and body bytes (up to maxBytes).
type FetchFunc func(ctx context.Context, rawURL string, maxBytes int64) (statusCode int, body []byte, err error)

var (
	winhttpDLL = windows.NewLazySystemDLL("winhttp.dll")

	procWinHttpOpen               = winhttpDLL.NewProc("WinHttpOpen")
	procWinHttpCloseHandle        = winhttpDLL.NewProc("WinHttpCloseHandle")
	procWinHttpSetTimeouts        = winhttpDLL.NewProc("WinHttpSetTimeouts")
	procWinHttpConnect            = winhttpDLL.NewProc("WinHttpConnect")
	procWinHttpOpenRequest        = winhttpDLL.NewProc("WinHttpOpenRequest")
	procWinHttpSendRequest        = winhttpDLL.NewProc("WinHttpSendRequest")
	procWinHttpReceiveResponse    = winhttpDLL.NewProc("WinHttpReceiveResponse")
	procWinHttpQueryHeaders       = winhttpDLL.NewProc("WinHttpQueryHeaders")
	procWinHttpQueryDataAvailable = winhttpDLL.NewProc("WinHttpQueryDataAvailable")
	procWinHttpReadData           = winhttpDLL.NewProc("WinHttpReadData")
)

const (
	winhttpAccessTypeDefaultProxy   = 0
	winhttpAccessTypeAutomaticProxy = 4

	winhttpFlagSecure = 0x00800000

	winhttpQueryStatusCode = 19
	winhttpQueryFlagNumber = 0x20000000

	defaultUserAgent = "JianLi-Calendar/1.0"
)

func utf16Ptr(s string) (*uint16, error) {
	return windows.UTF16PtrFromString(s)
}

// Fetch performs an HTTP/HTTPS GET using native Windows winhttp.dll, respecting system proxy,
// TLS certificates, and context deadline—without importing Go's net/http or crypto/tls.
func Fetch(ctx context.Context, rawURL string, maxBytes int64) (int, []byte, error) {
	if maxBytes <= 0 {
		maxBytes = 10 << 20
	}
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Host == "" {
		return 0, nil, fmt.Errorf("invalid URL: %s", rawURL)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return 0, nil, fmt.Errorf("unsupported scheme: %s", u.Scheme)
	}

	host := u.Hostname()
	port := uint16(80)
	flags := uintptr(0)
	if scheme == "https" {
		port = 443
		flags = winhttpFlagSecure
	}
	if ps := u.Port(); ps != "" {
		p, perr := strconv.Atoi(ps)
		if perr != nil || p <= 0 || p > 65535 {
			return 0, nil, fmt.Errorf("invalid port: %s", ps)
		}
		port = uint16(p)
	}

	pathAndQuery := u.EscapedPath()
	if pathAndQuery == "" {
		pathAndQuery = "/"
	}
	if u.RawQuery != "" {
		pathAndQuery += "?" + u.RawQuery
	}

	uaPtr, err := utf16Ptr(defaultUserAgent)
	if err != nil {
		return 0, nil, err
	}
	hSession, _, lastErr := procWinHttpOpen.Call(
		uintptr(unsafe.Pointer(uaPtr)),
		winhttpAccessTypeAutomaticProxy,
		0, 0, 0,
	)
	if hSession == 0 {
		hSession, _, lastErr = procWinHttpOpen.Call(
			uintptr(unsafe.Pointer(uaPtr)),
			winhttpAccessTypeDefaultProxy,
			0, 0, 0,
		)
	}
	if hSession == 0 {
		return 0, nil, fmt.Errorf("WinHttpOpen failed: %w", lastErr)
	}
	defer procWinHttpCloseHandle.Call(hSession)

	resolveMs, connectMs, sendMs, recvMs := 5000, 8000, 8000, 15000
	if dl, ok := ctx.Deadline(); ok {
		rem := int(time.Until(dl).Milliseconds())
		if rem <= 0 {
			return 0, nil, context.DeadlineExceeded
		}
		if rem < resolveMs {
			resolveMs = rem
		}
		if rem < connectMs {
			connectMs = rem
		}
		if rem < sendMs {
			sendMs = rem
		}
		if rem < recvMs {
			recvMs = rem
		}
	}
	_, _, _ = procWinHttpSetTimeouts.Call(
		hSession,
		uintptr(resolveMs),
		uintptr(connectMs),
		uintptr(sendMs),
		uintptr(recvMs),
	)

	hostPtr, err := utf16Ptr(host)
	if err != nil {
		return 0, nil, err
	}
	hConnect, _, lastErr := procWinHttpConnect.Call(
		hSession,
		uintptr(unsafe.Pointer(hostPtr)),
		uintptr(port),
		0,
	)
	if hConnect == 0 {
		return 0, nil, fmt.Errorf("WinHttpConnect failed: %w", lastErr)
	}
	defer procWinHttpCloseHandle.Call(hConnect)

	verbPtr, _ := utf16Ptr("GET")
	objPtr, err := utf16Ptr(pathAndQuery)
	if err != nil {
		return 0, nil, err
	}
	hReq, _, lastErr := procWinHttpOpenRequest.Call(
		hConnect,
		uintptr(unsafe.Pointer(verbPtr)),
		uintptr(unsafe.Pointer(objPtr)),
		0, // HTTP/1.1 default
		0, // no referrer
		0, // default accept types
		flags,
	)
	if hReq == 0 {
		return 0, nil, fmt.Errorf("WinHttpOpenRequest failed: %w", lastErr)
	}
	defer procWinHttpCloseHandle.Call(hReq)

	hdrPtr, _ := utf16Ptr("Accept: text/calendar, application/json, text/plain, */*\r\n")
	if ok, _, err := procWinHttpSendRequest.Call(
		hReq,
		uintptr(unsafe.Pointer(hdrPtr)),
		^uintptr(0), // -1 = null-terminated
		0, 0, 0, 0,
	); ok == 0 {
		return 0, nil, fmt.Errorf("WinHttpSendRequest failed: %w", err)
	}

	if ok, _, err := procWinHttpReceiveResponse.Call(hReq, 0); ok == 0 {
		return 0, nil, fmt.Errorf("WinHttpReceiveResponse failed: %w", err)
	}

	var statusCode uint32
	statusSize := uint32(unsafe.Sizeof(statusCode))
	if ok, _, err := procWinHttpQueryHeaders.Call(
		hReq,
		winhttpQueryStatusCode|winhttpQueryFlagNumber,
		0,
		uintptr(unsafe.Pointer(&statusCode)),
		uintptr(unsafe.Pointer(&statusSize)),
		0,
	); ok == 0 {
		return 0, nil, fmt.Errorf("WinHttpQueryHeaders failed: %w", err)
	}

	var body []byte
	for {
		select {
		case <-ctx.Done():
			return int(statusCode), nil, ctx.Err()
		default:
		}
		var avail uint32
		if ok, _, err := procWinHttpQueryDataAvailable.Call(hReq, uintptr(unsafe.Pointer(&avail))); ok == 0 {
			return int(statusCode), nil, fmt.Errorf("WinHttpQueryDataAvailable failed: %w", err)
		}
		if avail == 0 {
			break
		}
		chunk := make([]byte, avail)
		var read uint32
		if ok, _, err := procWinHttpReadData.Call(
			hReq,
			uintptr(unsafe.Pointer(&chunk[0])),
			uintptr(avail),
			uintptr(unsafe.Pointer(&read)),
		); ok == 0 {
			return int(statusCode), nil, fmt.Errorf("WinHttpReadData failed: %w", err)
		}
		if read == 0 {
			break
		}
		body = append(body, chunk[:read]...)
		if int64(len(body)) > maxBytes {
			return int(statusCode), nil, errors.New("response body exceeds maximum allowed size")
		}
	}

	return int(statusCode), body, nil
}
