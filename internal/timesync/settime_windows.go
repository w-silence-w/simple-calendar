//go:build windows

package timesync

import (
	"context"
	"errors"
	"fmt"
	"os"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	ErrPrivilegeRequired = errors.New("需要管理员权限")
	ErrCancelled         = errors.New("已取消管理员授权")
)

type systemTime struct {
	Year         uint16
	Month        uint16
	DayOfWeek    uint16
	Day          uint16
	Hour         uint16
	Minute       uint16
	Second       uint16
	Milliseconds uint16
}

type shellExecuteInfoW struct {
	CbSize       uint32
	FMask        uint32
	HWnd         uintptr
	LpVerb       *uint16
	LpFile       *uint16
	LpParameters *uint16
	LpDirectory  *uint16
	NShow        int32
	HInstApp     uintptr
	LpIDList     uintptr
	LpClass      *uint16
	HkeyClass    uintptr
	DwHotKey     uint32
	HIcon        uintptr
	HProcess     uintptr
}

const (
	errPrivilegeNotHeld = 1314
	errCancelled        = 1223
	seeMaskNoCloseProc  = 0x00000040
	swHide              = 0
	waitTimeout         = 0x00000102
)

var (
	kernel32DLL         = windows.NewLazySystemDLL("kernel32.dll")
	shell32DLL          = windows.NewLazySystemDLL("shell32.dll")
	procSetSystemTime   = kernel32DLL.NewProc("SetSystemTime")
	procShellExecuteExW = shell32DLL.NewProc("ShellExecuteExW")
)

// ApplySystemTime sets the Windows UTC system clock directly (requires SeSystemtimePrivilege / admin).
func ApplySystemTime(utc time.Time) error {
	utc = utc.UTC()
	st := systemTime{
		Year:         uint16(utc.Year()),
		Month:        uint16(utc.Month()),
		DayOfWeek:    uint16(utc.Weekday()),
		Day:          uint16(utc.Day()),
		Hour:         uint16(utc.Hour()),
		Minute:       uint16(utc.Minute()),
		Second:       uint16(utc.Second()),
		Milliseconds: uint16(utc.Nanosecond() / 1e6),
	}
	ok, _, err := procSetSystemTime.Call(uintptr(unsafe.Pointer(&st)))
	if ok == 0 {
		if errno, isErrno := err.(syscall.Errno); isErrno && errno == errPrivilegeNotHeld {
			return ErrPrivilegeRequired
		}
		return fmt.Errorf("SetSystemTime 失败: %w", err)
	}
	return nil
}

// runElevatedSelf launches the current executable with UAC RunAs and waits for exit code 0.
func runElevatedSelf(flagArg string, timeoutMs uint32) error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("获取程序路径失败: %w", err)
	}
	verb, _ := windows.UTF16PtrFromString("runas")
	file, _ := windows.UTF16PtrFromString(exe)
	params, _ := windows.UTF16PtrFromString(flagArg)
	sei := shellExecuteInfoW{
		CbSize:       uint32(unsafe.Sizeof(shellExecuteInfoW{})),
		FMask:        seeMaskNoCloseProc,
		LpVerb:       verb,
		LpFile:       file,
		LpParameters: params,
		NShow:        swHide,
	}
	ok, _, lastErr := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&sei)))
	if ok == 0 {
		if errno, isErrno := lastErr.(syscall.Errno); isErrno && errno == errCancelled {
			return ErrCancelled
		}
		return fmt.Errorf("请求管理员授权失败: %w", lastErr)
	}
	if sei.HProcess != 0 {
		defer windows.CloseHandle(windows.Handle(sei.HProcess))
		waitRes, werr := windows.WaitForSingleObject(windows.Handle(sei.HProcess), timeoutMs)
		if werr != nil || waitRes == waitTimeout {
			return errors.New("等待管理员操作超时")
		}
		var code uint32
		if err := windows.GetExitCodeProcess(windows.Handle(sei.HProcess), &code); err != nil {
			return fmt.Errorf("获取操作结果失败: %w", err)
		}
		if code != 0 {
			return fmt.Errorf("管理员操作返回错误码 %d", code)
		}
	}
	return nil
}

// SyncSystemClockElevated queries NTP and updates the Windows clock, requesting UAC elevation if needed.
func SyncSystemClockElevated(ctx context.Context) (Status, error) {
	st, err := Query(ctx)
	if err != nil {
		return st, err
	}

	applyErr := ApplySystemTime(st.NetworkTime.UTC())
	if applyErr == nil {
		// Re-query to report accurate post-sync offset
		if after, err2 := Query(ctx); err2 == nil {
			return after, nil
		}
		st.OffsetMs = 0
		st.CheckedAt = time.Now()
		return st, nil
	}

	if !errors.Is(applyErr, ErrPrivilegeRequired) {
		return st, applyErr
	}

	if err := runElevatedSelf("--sync-time", 15000); err != nil {
		return st, err
	}

	// Re-check offset right after elevated sync
	if after, err2 := Query(ctx); err2 == nil {
		return after, nil
	}
	st.OffsetMs = 0
	st.Error = ""
	st.CheckedAt = time.Now()
	return st, nil
}
