//go:build windows

package win32

import (
	"fmt"
	"os"

	"golang.org/x/sys/windows/registry"
)

const (
	runRegPath   = `Software\Microsoft\Windows\CurrentVersion\Run`
	runValueName = "JianLiCalendar"
)

func IsAutostartEnabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runRegPath, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	val, _, err := k.GetStringValue(runValueName)
	return err == nil && val != ""
}

func SetAutostart(enabled bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runRegPath, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !enabled {
		err := k.DeleteValue(runValueName)
		if err == registry.ErrNotExist {
			return nil
		}
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := fmt.Sprintf(`"%s" --silent`, exe)
	return k.SetStringValue(runValueName, cmd)
}
