//go:build windows

package win32

import (
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	iphlpapi                         = windows.NewLazySystemDLL("iphlpapi.dll")
	procNotifyUnicastIpAddressChange = iphlpapi.NewProc("NotifyUnicastIpAddressChange")
	procCancelMibChangeNotify2       = iphlpapi.NewProc("CancelMibChangeNotify2")

	netWatchMu       sync.Mutex
	netWatchNextID   uintptr
	netWatchers      = make(map[uintptr]*NetworkWatcher)
	netWatchCallback = syscall.NewCallback(unicastIPChangeCallback)
)

func unicastIPChangeCallback(callerCtx, _, _ uintptr) uintptr {
	netWatchMu.Lock()
	w := netWatchers[callerCtx]
	netWatchMu.Unlock()
	if w != nil {
		w.schedule()
	}
	return 0
}

// NetworkWatcher listens for Windows IP address changes using
// NotifyUnicastIpAddressChange with zero polling and debounces rapid bursts.
type NetworkWatcher struct {
	id           uintptr
	notifyHandle uintptr
	debounce     time.Duration
	onChange     func()

	timerMu  sync.Mutex
	timer    *time.Timer
	stopped  bool
	stopOnce sync.Once
}

// StartNetworkWatcher starts monitoring unicast IP address changes.
// Returns nil safely if iphlpapi procs are unavailable or registration fails.
func StartNetworkWatcher(debounce time.Duration, onChange func()) *NetworkWatcher {
	if onChange == nil {
		return nil
	}
	if debounce <= 0 {
		debounce = 2500 * time.Millisecond
	}
	if procNotifyUnicastIpAddressChange.Find() != nil || procCancelMibChangeNotify2.Find() != nil {
		return nil
	}

	netWatchMu.Lock()
	netWatchNextID++
	id := netWatchNextID
	w := &NetworkWatcher{
		id:       id,
		debounce: debounce,
		onChange: onChange,
	}
	netWatchers[id] = w
	netWatchMu.Unlock()

	var notifyHandle uintptr
	ret, _, _ := procNotifyUnicastIpAddressChange.Call(
		0, // AF_UNSPEC (IPv4 + IPv6)
		netWatchCallback,
		w.id,
		0, // InitialNotification = FALSE
		uintptr(unsafe.Pointer(&notifyHandle)),
	)
	if ret != 0 || notifyHandle == 0 {
		netWatchMu.Lock()
		delete(netWatchers, w.id)
		netWatchMu.Unlock()
		return nil
	}
	w.notifyHandle = notifyHandle
	return w
}

func (w *NetworkWatcher) schedule() {
	w.timerMu.Lock()
	defer w.timerMu.Unlock()
	if w.stopped {
		return
	}
	if w.timer != nil {
		w.timer.Reset(w.debounce)
		return
	}
	w.timer = time.AfterFunc(w.debounce, func() {
		w.timerMu.Lock()
		if w.stopped {
			w.timerMu.Unlock()
			return
		}
		w.timer = nil
		w.timerMu.Unlock()
		w.onChange()
	})
}

// Close cancels the registered IP change notification and stops pending timers.
func (w *NetworkWatcher) Close() {
	if w == nil {
		return
	}
	w.stopOnce.Do(func() {
		w.timerMu.Lock()
		w.stopped = true
		if w.timer != nil {
			w.timer.Stop()
			w.timer = nil
		}
		w.timerMu.Unlock()

		netWatchMu.Lock()
		delete(netWatchers, w.id)
		netWatchMu.Unlock()

		if w.notifyHandle != 0 {
			_, _, _ = procCancelMibChangeNotify2.Call(w.notifyHandle)
		}
	})
}
