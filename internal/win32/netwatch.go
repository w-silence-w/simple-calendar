//go:build windows

package win32

import (
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	iphlpapi                 = windows.NewLazySystemDLL("iphlpapi.dll")
	procNotifyAddrChange     = iphlpapi.NewProc("NotifyAddrChange")
	procCancelIPChangeNotify = iphlpapi.NewProc("CancelIPChangeNotify")
)

// NetworkWatcher listens for Windows IP address/interface changes using overlapped
// NotifyAddrChange with zero polling overhead and debounces rapid bursts.
type NetworkWatcher struct {
	stopEvent windows.Handle
	done      chan struct{}
	stopOnce  sync.Once
}

// StartNetworkWatcher starts monitoring network address changes on a background goroutine.
// Returns nil safely if event creation or iphlpapi procs are unavailable.
func StartNetworkWatcher(debounce time.Duration, onChange func()) *NetworkWatcher {
	if onChange == nil {
		return nil
	}
	if debounce <= 0 {
		debounce = 2500 * time.Millisecond
	}
	if procNotifyAddrChange.Find() != nil || procCancelIPChangeNotify.Find() != nil {
		return nil
	}
	stopEvent, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return nil
	}
	netEvent, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		_ = windows.CloseHandle(stopEvent)
		return nil
	}

	w := &NetworkWatcher{
		stopEvent: stopEvent,
		done:      make(chan struct{}),
	}

	go func() {
		defer close(w.done)
		defer windows.CloseHandle(netEvent)
		defer windows.CloseHandle(stopEvent)

		var timer *time.Timer
		var timerMu sync.Mutex
		stopped := false
		stopTimer := func() {
			timerMu.Lock()
			stopped = true
			if timer != nil {
				timer.Stop()
				timer = nil
			}
			timerMu.Unlock()
		}
		defer stopTimer()

		schedule := func() {
			timerMu.Lock()
			defer timerMu.Unlock()
			if stopped {
				return
			}
			if timer != nil {
				timer.Reset(debounce)
				return
			}
			timer = time.AfterFunc(debounce, func() {
				timerMu.Lock()
				if stopped {
					timerMu.Unlock()
					return
				}
				timer = nil
				timerMu.Unlock()
				onChange()
			})
		}

		handles := []windows.Handle{stopEvent, netEvent}
		for {
			_ = windows.ResetEvent(netEvent)
			var handle uintptr
			var ov windows.Overlapped
			ov.HEvent = netEvent

			ret, _, _ := procNotifyAddrChange.Call(
				uintptr(unsafe.Pointer(&handle)),
				uintptr(unsafe.Pointer(&ov)),
			)
			if ret != 0 && ret != uintptr(windows.ERROR_IO_PENDING) {
				// Back off briefly unless stopped
				ev, _ := windows.WaitForSingleObject(stopEvent, 2000)
				if ev == windows.WAIT_OBJECT_0 {
					return
				}
				continue
			}

			ev, err := windows.WaitForMultipleObjects(handles, false, windows.INFINITE)
			if err != nil || ev == windows.WAIT_OBJECT_0 {
				_, _, _ = procCancelIPChangeNotify.Call(uintptr(unsafe.Pointer(&ov)))
				return
			}
			if ev == windows.WAIT_OBJECT_0+1 {
				schedule()
			}
		}
	}()

	return w
}

// Close cancels the pending NotifyAddrChange wait and exits the watcher goroutine.
func (w *NetworkWatcher) Close() {
	if w == nil {
		return
	}
	w.stopOnce.Do(func() {
		_ = windows.SetEvent(w.stopEvent)
		select {
		case <-w.done:
		case <-time.After(1 * time.Second):
		}
	})
}
