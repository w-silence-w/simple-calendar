//go:build windows

package main

import (
	"context"
	"flag"
	"log"
	"os"
	"runtime"
	"time"

	"golang.org/x/sys/windows"
	"jianli/internal/calendar"
	"jianli/internal/ics"
	"jianli/internal/server"
	"jianli/internal/store"
	"jianli/internal/timesync"
	"jianli/internal/updater"
	"jianli/internal/weather"
	"jianli/internal/win32"
	"jianli/ui"
)

const singleInstanceMutexName = `Local\JianLi_SimpleCalendar_SingleInstance`

func toServerClockInfo(info win32.ClockFormatInfo) server.ClockFormatInfo {
	return server.ClockFormatInfo{
		Preset:               info.Preset,
		ShortDate:            info.ShortDate,
		OrigShortDate:        info.OrigShortDate,
		Preview:              info.Preview,
		ShowSeconds:          info.ShowSeconds,
		SecondsLiveSupported: info.SecondsLiveSupported,
	}
}

func main() {
	startSilent := flag.Bool("silent", false, "start hidden in system tray")
	debug := flag.Bool("debug", false, "enable WebView2 DevTools and debug logging")
	syncTimeOnly := flag.Bool("sync-time", false, "elevated helper: sync Windows clock via NTP and exit")
	autoSyncTime := flag.Bool("auto-sync-time", false, "elevated helper: sync Windows clock via NTP only if offset >= 500ms")
	installAutoNTP := flag.Bool("install-auto-ntp", false, "elevated helper: register scheduled task for silent auto NTP sync")
	uninstallAutoNTP := flag.Bool("uninstall-auto-ntp", false, "elevated helper: remove scheduled task for auto NTP sync")
	waitPID := flag.Int("wait-pid", 0, "internal: wait for previous process PID to exit before startup")
	flag.Parse()

	// Headless helper invoked via UAC RunAs to apply NTP time to Windows system clock
	if *syncTimeOnly {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		st, err := timesync.Query(ctx)
		if err != nil {
			os.Exit(1)
		}
		if err := timesync.ApplySystemTime(st.NetworkTime.UTC()); err != nil {
			os.Exit(2)
		}
		os.Exit(0)
	}

	// Headless helper invoked by Windows Scheduled Task (SYSTEM) on logon/network/wake/6h
	if *autoSyncTime {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		st, err := timesync.Query(ctx)
		if err != nil {
			os.Exit(1)
		}
		if timesync.ShouldAutoApplyOffset(st.OffsetMs) {
			if err := timesync.ApplySystemTime(st.NetworkTime.UTC()); err != nil {
				os.Exit(2)
			}
		}
		os.Exit(0)
	}

	// One-time elevated helper to install silent auto-NTP scheduled task
	if *installAutoNTP {
		if err := timesync.InstallAutoNTPTask(); err != nil {
			os.Exit(1)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		if st, err := timesync.Query(ctx); err == nil && timesync.ShouldAutoApplyOffset(st.OffsetMs) {
			_ = timesync.ApplySystemTime(st.NetworkTime.UTC())
		}
		cancel()
		os.Exit(0)
	}

	// One-time elevated helper to remove auto-NTP scheduled task
	if *uninstallAutoNTP {
		if err := timesync.UninstallAutoNTPTask(); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}

	// Lock main goroutine to a dedicated OS thread for Win32 message loop & COM STA
	runtime.LockOSThread()

	win32.EnableDPIAwareness()

	if *waitPID > 0 {
		updater.WaitForProcessExit(*waitPID, 15*time.Second)
		updater.CleanupOldBinary()
	} else {
		go updater.CleanupOldBinary()
	}

	// Single-instance check
	mutexName, _ := windows.UTF16PtrFromString(singleInstanceMutexName)
	mutex, err := windows.CreateMutex(nil, false, mutexName)
	if err == windows.ERROR_ALREADY_EXISTS {
		if existing := win32.FindExistingInstance(); existing != 0 {
			win32.PostShowExisting(existing)
		}
		if mutex != 0 {
			_ = windows.CloseHandle(mutex)
		}
		return
	}
	if err == nil && mutex != 0 {
		defer windows.CloseHandle(mutex)
	}

	st, err := store.NewStore("")
	if err != nil {
		log.Fatalf("init store failed: %v", err)
	}

	// Keep stored autostart flag aligned with actual Windows registry state,
	// and refresh the executable path if renamed (e.g. jianli.exe -> 简单日历.exe).
	settings := st.GetSettings()
	actual := win32.IsAutostartEnabled()
	if actual {
		_ = win32.SetAutostart(true)
	}
	if actual != settings.Autostart {
		settings.Autostart = actual
		if saved, serr := st.UpdateSettings(settings); serr == nil {
			settings = saved
		}
	}

	holidays := calendar.NewHolidayService(st.CacheDir())
	icsMgr := ics.NewManager(st)
	weatherSvc := weather.NewService(st)
	timeSvc := timesync.NewService()

	var appWin *win32.AppWindow
	var netWatcher *win32.NetworkWatcher
	stopBg := make(chan struct{})

	updaterSvc := updater.NewService(server.AppVersion, func(_ updater.Status) {
		if appWin != nil {
			appWin.PostNotifyUI("update_status")
		}
	})

	coord := newSyncCoordinator(
		st,
		holidays,
		icsMgr,
		weatherSvc,
		timeSvc,
		updaterSvc,
		func(eventType string) {
			if appWin != nil {
				appWin.PostNotifyUI(eventType)
			}
		},
		func(day int) {
			if appWin != nil {
				appWin.PostUpdateDayIcon(day)
			}
		},
		func() bool {
			return appWin != nil && appWin.IsVisible()
		},
		func() {
			if appWin != nil {
				appWin.PostQuit()
			}
		},
	)

	apiSrv, err := server.New(st, holidays, icsMgr, weatherSvc, timeSvc, ui.FS, server.Callbacks{
		OnSettingsChanged: func(s store.Settings) {
			if appWin != nil {
				appWin.PostApplySettings(s)
			}
		},
		OnHideWindow: func() {
			if appWin != nil {
				appWin.PostHide()
			}
		},
		OnQuitApp: func() {
			if appWin != nil {
				appWin.PostQuit()
			}
		},
		OnNotifyUI: func(eventType string) {
			if appWin != nil {
				appWin.PostNotifyUI(eventType)
			}
		},
		OnSuppressAutoHide: func(suppress bool) {
			if appWin != nil {
				appWin.SetSuppressAutoHide(suppress)
			}
		},
		OnRestoreFocus: func() {
			if appWin != nil {
				appWin.PostRestoreFocus()
			}
		},
		OnDrawerOpen: func(open bool) {
			if appWin != nil {
				appWin.SetDrawerOpen(open)
			}
		},
		GetSystemTheme: func() (bool, string) {
			return win32.IsSystemDarkMode(), win32.GetSystemAccentHex()
		},
		GetClockFormat: func(savedOrig string) server.ClockFormatInfo {
			return toServerClockInfo(win32.GetClockFormatInfo(savedOrig))
		},
		ApplyClockPreset: func(preset, savedOrig string) (server.ClockFormatInfo, string, error) {
			info, newOrig, err := win32.ApplyClockPreset(preset, savedOrig)
			return toServerClockInfo(info), newOrig, err
		},
		ApplyTaskbarSeconds: func(enabled bool, savedOrig string) (server.ClockFormatInfo, error) {
			info, err := win32.ApplyTaskbarShowSeconds(enabled, savedOrig)
			return toServerClockInfo(info), err
		},
		RestartExplorer: win32.RestartExplorer,
		SetAutoTimeSync: timesync.SetAutoTimeSyncEnabled,
		OpenURL:         win32.OpenURL,
	})
	if err != nil {
		log.Fatalf("init server failed: %v", err)
	}
	apiSrv.SetUpdater(updaterSvc)

	url, err := apiSrv.Start()
	if err != nil {
		log.Fatalf("start server failed: %v", err)
	}
	defer func() {
		_ = apiSrv.Close()
	}()

	appWin = win32.NewAppWindow(st.Dir(), *debug, settings, win32.AppCallbacks{
		GetSettings:    st.GetSettings,
		SaveSettings:   st.UpdateSettings,
		OnManualSync:   func() { coord.TriggerAll(true) },
		OnSystemResume: coord.OnResume,
		OnWindowHidden: coord.OnWindowHidden,
		OnCleanShutdown: func() {
			if netWatcher != nil {
				netWatcher.Close()
			}
			select {
			case <-stopBg:
			default:
				close(stopBg)
			}
		},
	})

	netWatcher = win32.StartNetworkWatcher(2500*time.Millisecond, func() {
		coord.TriggerAll(false)
	})

	// Background sync, network retry backoff, & midnight rollover watcher
	go func() {
		select {
		case <-time.After(1500 * time.Millisecond):
			coord.TriggerAll(true)
		case <-stopBg:
			return
		}

		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-stopBg:
				return
			case now := <-ticker.C:
				coord.Tick(now)
			}
		}
	}()

	if err := appWin.Run(url, apiSrv.Token(), *startSilent); err != nil {
		log.Fatalf("app window error: %v", err)
	}
}
