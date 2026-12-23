//go:build windows

package timesync

import (
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

const AutoNTPTaskName = "JianLiAutoTimeSync"

// IsElevated reports whether the current process token is elevated (Administrator).
func IsElevated() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}

// IsAutoNTPTaskInstalled checks whether the silent SYSTEM scheduled task exists.
func IsAutoNTPTaskInstalled() bool {
	cmd := exec.Command("schtasks.exe", "/Query", "/TN", AutoNTPTaskName)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Run() == nil
}

func xmlEscape(s string) string {
	r := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&apos;",
	)
	return r.Replace(s)
}

// BuildAutoNTPTaskXML generates a Task Scheduler v1.2 XML definition that runs
// "<exePath>" --auto-sync-time silently as SYSTEM on logon, network connect, wake, and every 6 hours.
func BuildAutoNTPTaskXML(exePath string) string {
	cmdPath := strings.TrimSpace(exePath)
	if strings.ContainsAny(cmdPath, " \t") && !strings.HasPrefix(cmdPath, `"`) {
		cmdPath = `"` + cmdPath + `"`
	}
	escapedCmd := xmlEscape(cmdPath)
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <RegistrationInfo>
    <Description>简单日历后台静默自动网络校时（仅偏差达到 0.5 秒时同步）</Description>
  </RegistrationInfo>
  <Triggers>
    <LogonTrigger>
      <Enabled>true</Enabled>
      <Delay>PT15S</Delay>
    </LogonTrigger>
    <TimeTrigger>
      <StartBoundary>2026-01-01T00:00:00</StartBoundary>
      <Enabled>true</Enabled>
      <Repetition>
        <Interval>PT6H</Interval>
        <StopAtDurationEnd>false</StopAtDurationEnd>
      </Repetition>
    </TimeTrigger>
    <EventTrigger>
      <Enabled>true</Enabled>
      <Subscription>&lt;QueryList&gt;&lt;Query Id="0" Path="Microsoft-Windows-NetworkProfile/Operational"&gt;&lt;Select Path="Microsoft-Windows-NetworkProfile/Operational"&gt;*[System[EventID=10000]]&lt;/Select&gt;&lt;/Query&gt;&lt;/QueryList&gt;</Subscription>
      <Delay>PT5S</Delay>
    </EventTrigger>
    <EventTrigger>
      <Enabled>true</Enabled>
      <Subscription>&lt;QueryList&gt;&lt;Query Id="0" Path="System"&gt;&lt;Select Path="System"&gt;*[System[Provider[@Name='Microsoft-Windows-Power-Troubleshooter'] and EventID=1]]&lt;/Select&gt;&lt;/Query&gt;&lt;/QueryList&gt;</Subscription>
      <Delay>PT5S</Delay>
    </EventTrigger>
  </Triggers>
  <Principals>
    <Principal id="Author">
      <UserId>S-1-5-18</UserId>
      <RunLevel>HighestAvailable</RunLevel>
    </Principal>
  </Principals>
  <Settings>
    <MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <AllowHardTerminate>true</AllowHardTerminate>
    <StartWhenAvailable>true</StartWhenAvailable>
    <RunOnlyIfNetworkAvailable>true</RunOnlyIfNetworkAvailable>
    <AllowStartOnDemand>true</AllowStartOnDemand>
    <Enabled>true</Enabled>
    <Hidden>true</Hidden>
    <RunOnlyIfIdle>false</RunOnlyIfIdle>
    <WakeToRun>false</WakeToRun>
    <ExecutionTimeLimit>PT1M</ExecutionTimeLimit>
    <Priority>7</Priority>
  </Settings>
  <Actions Context="Author">
    <Exec>
      <Command>%s</Command>
      <Arguments>--auto-sync-time</Arguments>
    </Exec>
  </Actions>
</Task>
`, escapedCmd)
}

// EncodeUTF16LEBOM encodes a UTF-8 string into UTF-16LE bytes with a leading BOM for schtasks /XML.
func EncodeUTF16LEBOM(s string) []byte {
	u16 := utf16.Encode([]rune(s))
	buf := make([]byte, 2+len(u16)*2)
	buf[0], buf[1] = 0xFF, 0xFE
	for i, v := range u16 {
		binary.LittleEndian.PutUint16(buf[2+i*2:], v)
	}
	return buf
}

// InstallAutoNTPTask registers or updates the SYSTEM scheduled task (must be called while elevated).
func InstallAutoNTPTask() error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("获取程序路径失败: %w", err)
	}
	tmp, err := os.CreateTemp("", "jianli-ntp-*.xml")
	if err != nil {
		return fmt.Errorf("创建任务配置失败: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	data := EncodeUTF16LEBOM(BuildAutoNTPTaskXML(exe))
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("写入任务配置失败: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return err
	}

	cmd := exec.Command("schtasks.exe", "/Create", "/TN", AutoNTPTaskName, "/XML", tmpPath, "/F")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if out, err := cmd.CombinedOutput(); err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return fmt.Errorf("注册自动校时任务失败: %s", msg)
		}
		return fmt.Errorf("注册自动校时任务失败: %w", err)
	}
	return nil
}

// UninstallAutoNTPTask removes the scheduled task if present (must be called while elevated).
func UninstallAutoNTPTask() error {
	if !IsAutoNTPTaskInstalled() {
		return nil
	}
	cmd := exec.Command("schtasks.exe", "/Delete", "/TN", AutoNTPTaskName, "/F")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if out, err := cmd.CombinedOutput(); err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return fmt.Errorf("移除自动校时任务失败: %s", msg)
		}
		return fmt.Errorf("移除自动校时任务失败: %w", err)
	}
	return nil
}

// SetAutoTimeSyncEnabled installs or removes the silent auto-NTP scheduled task,
// skipping UAC prompts when already running elevated.
func SetAutoTimeSyncEnabled(enabled bool) error {
	if enabled {
		if IsElevated() {
			return InstallAutoNTPTask()
		}
		return runElevatedSelf("--install-auto-ntp", 20000)
	}
	if !IsAutoNTPTaskInstalled() {
		return nil
	}
	if IsElevated() {
		return UninstallAutoNTPTask()
	}
	return runElevatedSelf("--uninstall-auto-ntp", 20000)
}
