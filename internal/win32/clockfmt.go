//go:build windows

package win32

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	intlRegPath        = `Control Panel\International`
	shortDateVal       = "sShortDate"
	explorerAdvRegPath = `Software\Microsoft\Windows\CurrentVersion\Explorer\Advanced`
	showSecondsVal     = "ShowSecondsInSystemClock"
	wmExitExplorer     = 0x05B4
	win11LiveSecBuild  = 22621

	ClockPresetDefault = "default"
	ClockPresetWeekday = "weekday"
	ClockPresetCompact = "compact"
	ClockPresetCN      = "cn"

	ClockFmtWeekday  = "yyyy-MM-dd ddd"
	ClockFmtCompact  = "MM-dd ddd"
	ClockFmtCN       = "M'月'd'日' ddd"
	ClockFmtFallback = "yyyy-MM-dd"
)

type ClockFormatInfo struct {
	Preset               string `json:"preset"`               // "default" | "weekday" | "compact" | "cn"
	ShortDate            string `json:"shortDate"`            // current registry sShortDate
	OrigShortDate        string `json:"origShortDate"`        // backed-up original sShortDate
	Preview              string `json:"preview"`              // Windows-formatted preview of today
	ShowSeconds          bool   `json:"showSeconds"`          // Explorer ShowSecondsInSystemClock
	SecondsLiveSupported bool   `json:"secondsLiveSupported"` // true on Win11 22H2+ (build >= 22621)
}

// PresetFormat maps a preset identifier to its Windows sShortDate pattern.
func PresetFormat(preset string) (string, bool) {
	switch strings.TrimSpace(strings.ToLower(preset)) {
	case ClockPresetWeekday:
		return ClockFmtWeekday, true
	case ClockPresetCompact:
		return ClockFmtCompact, true
	case ClockPresetCN:
		return ClockFmtCN, true
	default:
		return "", false
	}
}

// DetectClockPreset returns the matching preset name for a Windows sShortDate value.
func DetectClockPreset(shortDate string) string {
	switch strings.TrimSpace(shortDate) {
	case ClockFmtWeekday:
		return ClockPresetWeekday
	case ClockFmtCompact:
		return ClockPresetCompact
	case ClockFmtCN:
		return ClockPresetCN
	default:
		return ClockPresetDefault
	}
}

// IsCustomClockFormat reports whether shortDate equals one of our custom presets.
func IsCustomClockFormat(shortDate string) bool {
	return DetectClockPreset(shortDate) != ClockPresetDefault
}

// ResolveRestoreShortDate returns a safe original Windows sShortDate to restore.
func ResolveRestoreShortDate(savedOrig string) string {
	orig := strings.TrimSpace(savedOrig)
	if orig == "" || IsCustomClockFormat(orig) {
		return ClockFmtFallback
	}
	return orig
}

// FormatDatePreview asks Windows to format today's local date with the given pattern.
func FormatDatePreview(format string) string {
	format = strings.TrimSpace(format)
	if format == "" {
		return ""
	}
	if procGetDateFormatEx.Find() != nil {
		return format
	}
	var buf [128]uint16
	n, _, _ := procGetDateFormatEx.Call(
		0,
		0,
		0,
		uintptr(unsafe.Pointer(utf16Ptr(format))),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)),
		0,
	)
	if n <= 1 {
		return format
	}
	out := windows.UTF16ToString(buf[:n-1])
	if out == "" {
		return format
	}
	return out
}

// ReadShortDateFormat reads HKCU\Control Panel\International\sShortDate.
func ReadShortDateFormat() string {
	k, err := registry.OpenKey(registry.CURRENT_USER, intlRegPath, registry.QUERY_VALUE)
	if err != nil {
		return ClockFmtFallback
	}
	defer k.Close()
	val, _, err := k.GetStringValue(shortDateVal)
	if err != nil {
		return ClockFmtFallback
	}
	val = strings.TrimSpace(val)
	if val == "" {
		return ClockFmtFallback
	}
	return val
}

// SupportsLiveTaskbarSeconds reports whether Explorer refreshes ShowSecondsInSystemClock live (Win11 22H2+).
func SupportsLiveTaskbarSeconds() bool {
	_, _, build := windows.RtlGetNtVersionNumbers()
	return build >= win11LiveSecBuild
}

// ReadTaskbarShowSeconds reads HKCU\Software\Microsoft\Windows\CurrentVersion\Explorer\Advanced\ShowSecondsInSystemClock.
func ReadTaskbarShowSeconds() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, explorerAdvRegPath, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	val, _, err := k.GetIntegerValue(showSecondsVal)
	return err == nil && val != 0
}

// BroadcastIntlSettingChange notifies Explorer and top-level windows that "intl" changed.
func BroadcastIntlSettingChange() {
	var res uintptr
	_, _, _ = procSendMessageTimeoutW.Call(
		HWND_BROADCAST,
		WM_SETTINGCHANGE,
		0,
		uintptr(unsafe.Pointer(utf16Ptr("intl"))),
		SMTO_ABORTIFHUNG,
		1500,
		uintptr(unsafe.Pointer(&res)),
	)
}

// BroadcastTraySettingsChange notifies Explorer that taskbar/tray settings changed.
func BroadcastTraySettingsChange() {
	var res uintptr
	_, _, _ = procSendMessageTimeoutW.Call(
		HWND_BROADCAST,
		WM_SETTINGCHANGE,
		0,
		uintptr(unsafe.Pointer(utf16Ptr("TraySettings"))),
		SMTO_ABORTIFHUNG,
		1500,
		uintptr(unsafe.Pointer(&res)),
	)
}

// GetClockFormatInfo inspects the live Windows short-date format and seconds setting without modifying the registry.
func GetClockFormatInfo(savedOrig string) ClockFormatInfo {
	cur := ReadShortDateFormat()
	orig := strings.TrimSpace(savedOrig)
	if orig == "" && !IsCustomClockFormat(cur) {
		orig = cur
	}
	if orig == "" {
		orig = ClockFmtFallback
	}
	return ClockFormatInfo{
		Preset:               DetectClockPreset(cur),
		ShortDate:            cur,
		OrigShortDate:        orig,
		Preview:              FormatDatePreview(cur),
		ShowSeconds:          ReadTaskbarShowSeconds(),
		SecondsLiveSupported: SupportsLiveTaskbarSeconds(),
	}
}

// ApplyClockPreset writes the target Windows sShortDate pattern and broadcasts WM_SETTINGCHANGE("intl").
func ApplyClockPreset(preset, savedOrig string) (ClockFormatInfo, string, error) {
	preset = strings.TrimSpace(strings.ToLower(preset))
	cur := ReadShortDateFormat()

	newOrig := strings.TrimSpace(savedOrig)
	if newOrig == "" && !IsCustomClockFormat(cur) {
		newOrig = cur
	}

	var target string
	if preset == ClockPresetDefault {
		target = ResolveRestoreShortDate(newOrig)
		if newOrig == "" {
			newOrig = target
		}
	} else {
		var ok bool
		target, ok = PresetFormat(preset)
		if !ok {
			return ClockFormatInfo{}, newOrig, errors.New("不支持的任务栏样式")
		}
	}

	k, err := registry.OpenKey(registry.CURRENT_USER, intlRegPath, registry.SET_VALUE)
	if err != nil {
		return ClockFormatInfo{}, newOrig, err
	}
	err = k.SetStringValue(shortDateVal, target)
	_ = k.Close()
	if err != nil {
		return ClockFormatInfo{}, newOrig, err
	}

	go BroadcastIntlSettingChange()

	return ClockFormatInfo{
		Preset:               DetectClockPreset(target),
		ShortDate:            target,
		OrigShortDate:        ResolveRestoreShortDate(newOrig),
		Preview:              FormatDatePreview(target),
		ShowSeconds:          ReadTaskbarShowSeconds(),
		SecondsLiveSupported: SupportsLiveTaskbarSeconds(),
	}, newOrig, nil
}

// ApplyTaskbarShowSeconds writes ShowSecondsInSystemClock and broadcasts TraySettings.
func ApplyTaskbarShowSeconds(enabled bool, savedOrig string) (ClockFormatInfo, error) {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, explorerAdvRegPath, registry.SET_VALUE)
	if err != nil {
		return ClockFormatInfo{}, err
	}
	var val uint32
	if enabled {
		val = 1
	}
	err = k.SetDWordValue(showSecondsVal, val)
	_ = k.Close()
	if err != nil {
		return ClockFormatInfo{}, err
	}

	go BroadcastTraySettingsChange()

	return GetClockFormatInfo(savedOrig), nil
}

// RestartExplorer gracefully exits Windows Explorer (with taskkill fallback) and relaunches it.
func RestartExplorer() error {
	tray, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(utf16Ptr("Shell_TrayWnd"))), 0)
	if tray != 0 {
		_, _, _ = procPostMessageW.Call(tray, wmExitExplorer, 0, 0)
		for i := 0; i < 25; i++ {
			time.Sleep(100 * time.Millisecond)
			cur, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(utf16Ptr("Shell_TrayWnd"))), 0)
			if cur == 0 {
				break
			}
		}
	}

	if cur, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(utf16Ptr("Shell_TrayWnd"))), 0); cur != 0 {
		cmd := exec.Command("taskkill.exe", "/F", "/IM", "explorer.exe")
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		_ = cmd.Run()
	}

	time.Sleep(250 * time.Millisecond)
	explorerExe := "explorer.exe"
	if winDir := os.Getenv("WINDIR"); winDir != "" {
		explorerExe = filepath.Join(winDir, "explorer.exe")
	}
	return exec.Command(explorerExe).Start()
}
