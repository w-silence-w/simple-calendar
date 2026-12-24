//go:build windows

package updater

import (
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// WaitForProcessExit blocks until the process with pid exits or timeout elapses.
func WaitForProcessExit(pid int, timeout time.Duration) {
	if pid <= 0 {
		return
	}
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return
	}
	defer windows.CloseHandle(h)

	ms := uint32(timeout.Milliseconds())
	if timeout <= 0 {
		ms = 10000
	}
	_, _ = windows.WaitForSingleObject(h, ms)
	// Give the OS a brief moment to release mutex/file handles cleanly.
	time.Sleep(150 * time.Millisecond)
}

// CleanupOldBinary removes leftover .old / .new artifacts created during in-app updates.
func CleanupOldBinary() {
	exe, err := os.Executable()
	if err != nil || exe == "" {
		return
	}
	oldPath := exe + ".old"
	for i := 0; i < 5; i++ {
		if err := os.Remove(oldPath); err == nil || os.IsNotExist(err) {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	_ = os.Remove(exe + ".new")
}

func launchUpdatedExe(exePath string, oldPID int, silent bool) error {
	args := []string{"--wait-pid", strconv.Itoa(oldPID)}
	if silent {
		args = append(args, "--silent")
	}
	cmd := exec.Command(exePath, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: windows.CREATE_NEW_PROCESS_GROUP,
	}
	return cmd.Start()
}

func isDirWritable(dir string) bool {
	if dir == "" {
		return false
	}
	f, err := os.CreateTemp(dir, ".jianli-upd-probe-*")
	if err != nil {
		return false
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return true
}
