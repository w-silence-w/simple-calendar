//go:build windows

package win32

import (
	"fmt"
	"math"

	"golang.org/x/sys/windows/registry"
)

// IsSystemDarkMode reads Windows app dark/light theme preference from HKCU.
func IsSystemDarkMode() bool {
	k, err := registry.OpenKey(
		registry.CURRENT_USER,
		`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`,
		registry.QUERY_VALUE,
	)
	if err != nil {
		return true
	}
	defer k.Close()
	val, _, err := k.GetIntegerValue("AppsUseLightTheme")
	if err != nil {
		return true
	}
	return val == 0
}

// GetSystemAccentHex reads the Windows DWM accent color as #rrggbb.
// Falls back to classic blue (#2f64e8) when unavailable or too desaturated/dark.
func GetSystemAccentHex() string {
	const fallback = "#2f64e8"
	k, err := registry.OpenKey(
		registry.CURRENT_USER,
		`Software\Microsoft\Windows\DWM`,
		registry.QUERY_VALUE,
	)
	if err != nil {
		return fallback
	}
	defer k.Close()
	val, _, err := k.GetIntegerValue("AccentColor")
	if err != nil {
		return fallback
	}
	// DWM AccentColor DWORD is 0xAABBGGRR
	r := float64(val & 0xFF)
	g := float64((val >> 8) & 0xFF)
	b := float64((val >> 16) & 0xFF)
	maxC := math.Max(r, math.Max(g, b))
	minC := math.Min(r, math.Min(g, b))
	if maxC < 40 || (maxC-minC) < 18 {
		return fallback
	}
	return fmt.Sprintf("#%02x%02x%02x", uint8(r), uint8(g), uint8(b))
}

// ResolveIsDark converts a theme setting ("system" | "dark" | "light") to effective dark mode.
func ResolveIsDark(theme string) bool {
	switch theme {
	case "light":
		return false
	case "dark":
		return true
	default:
		return IsSystemDarkMode()
	}
}
