//go:build windows

package main

import (
	"context"
	"sync"
	"time"

	"jianli/internal/calendar"
	"jianli/internal/ics"
	"jianli/internal/store"
	"jianli/internal/timesync"
	"jianli/internal/updater"
	"jianli/internal/weather"
)

func nextRetryDelay(fails int) time.Duration {
	switch {
	case fails <= 1:
		return 15 * time.Second
	case fails == 2:
		return 30 * time.Second
	case fails == 3:
		return 60 * time.Second
	case fails == 4:
		return 5 * time.Minute
	default:
		return 30 * time.Minute
	}
}

type syncCoordinator struct {
	st              *store.Store
	holidays        *calendar.HolidayService
	icsMgr          *ics.Manager
	weatherSvc      *weather.Service
	timeSvc         *timesync.Service
	updaterSvc      *updater.Service
	notifyUI        func(string)
	updateDayIcon   func(int)
	isWindowVisible func() bool
	requestQuit     func()

	mu            sync.Mutex
	commitTimer   *time.Timer
	lastDate      string
	weatherOK     bool
	holidaysOK    bool
	icsOK         bool
	ntpOK         bool
	updateOK      bool
	weatherFails  int
	holidaysFails int
	icsFails      int
	ntpFails      int
	updateFails   int
	lastWeatherAt time.Time
	lastHolidayAt time.Time
	lastICSAt     time.Time
	lastNTPAt     time.Time
	lastUpdateAt  time.Time
	weatherBusy   bool
	holidaysBusy  bool
	icsBusy       bool
	ntpBusy       bool
	updateBusy    bool
}

func newSyncCoordinator(
	st *store.Store,
	holidays *calendar.HolidayService,
	icsMgr *ics.Manager,
	weatherSvc *weather.Service,
	timeSvc *timesync.Service,
	updaterSvc *updater.Service,
	notifyUI func(string),
	updateDayIcon func(int),
	isWindowVisible func() bool,
	requestQuit func(),
) *syncCoordinator {
	return &syncCoordinator{
		st:              st,
		holidays:        holidays,
		icsMgr:          icsMgr,
		weatherSvc:      weatherSvc,
		timeSvc:         timeSvc,
		updaterSvc:      updaterSvc,
		notifyUI:        notifyUI,
		updateDayIcon:   updateDayIcon,
		isWindowVisible: isWindowVisible,
		requestQuit:     requestQuit,
		lastDate:        time.Now().Format("2006-01-02"),
	}
}

func (c *syncCoordinator) checkDateRollover(now time.Time) {
	curDate := now.Format("2006-01-02")
	c.mu.Lock()
	changed := curDate != c.lastDate
	if changed {
		c.lastDate = curDate
	}
	c.mu.Unlock()
	if changed {
		if c.updateDayIcon != nil {
			c.updateDayIcon(now.Day())
		}
		if c.notifyUI != nil {
			c.notifyUI("data_updated")
		}
	}
}

// OnResume runs immediately on WM_POWERBROADCAST wake: refreshes date icon and triggers sync after Wi-Fi settles.
func (c *syncCoordinator) OnResume() {
	c.checkDateRollover(time.Now())
	go func() {
		time.Sleep(3 * time.Second)
		c.TriggerAll(false)
	}()
}

// TriggerAll kicks off eligible subsystems. When force is true (startup/manual), all run regardless of cooldown.
func (c *syncCoordinator) TriggerAll(force bool) {
	now := time.Now()
	weatherEnabled := c.st.GetSettings().WeatherEnabled

	c.mu.Lock()
	runWeather := weatherEnabled && (force || !c.weatherOK || now.Sub(c.lastWeatherAt) >= 2*time.Minute)
	runNTP := force || !c.ntpOK || now.Sub(c.lastNTPAt) >= 2*time.Minute
	runHolidays := force || !c.holidaysOK || now.Sub(c.lastHolidayAt) >= 6*time.Hour
	runICS := force || !c.icsOK || now.Sub(c.lastICSAt) >= 10*time.Minute
	runUpdate := c.updaterSvc != nil && (c.lastUpdateAt.IsZero() || (!c.updateOK && now.Sub(c.lastUpdateAt) >= 5*time.Minute) || (force && now.Sub(c.lastUpdateAt) >= 30*time.Minute))
	c.mu.Unlock()

	if runHolidays {
		c.launchHolidays()
	}
	if runICS {
		c.launchICS()
	}
	if runWeather {
		c.launchWeather()
	}
	if runNTP {
		c.launchNTP()
	}
	if runUpdate {
		c.launchUpdateCheck()
	}
}

// Tick evaluates midnight rollover, steady-state intervals, and offline exponential backoff retries.
func (c *syncCoordinator) Tick(now time.Time) {
	c.checkDateRollover(now)
	weatherEnabled := c.st.GetSettings().WeatherEnabled

	c.mu.Lock()
	runWeather := weatherEnabled && !c.lastWeatherAt.IsZero() && (
		(c.weatherOK && now.Sub(c.lastWeatherAt) >= 30*time.Minute) ||
			(!c.weatherOK && now.Sub(c.lastWeatherAt) >= nextRetryDelay(c.weatherFails)))
	runNTP := !c.lastNTPAt.IsZero() && (
		(c.ntpOK && now.Sub(c.lastNTPAt) >= 6*time.Hour) ||
			(!c.ntpOK && now.Sub(c.lastNTPAt) >= nextRetryDelay(c.ntpFails)))
	runICS := !c.lastICSAt.IsZero() && (
		(c.icsOK && now.Sub(c.lastICSAt) >= 6*time.Hour) ||
			(!c.icsOK && now.Sub(c.lastICSAt) >= nextRetryDelay(c.icsFails)))
	runHolidays := !c.lastHolidayAt.IsZero() && (
		(c.holidaysOK && now.Sub(c.lastHolidayAt) >= 24*time.Hour) ||
			(!c.holidaysOK && now.Sub(c.lastHolidayAt) >= nextRetryDelay(c.holidaysFails)))
	updRetry := nextRetryDelay(c.updateFails)
	if updRetry < 5*time.Minute {
		updRetry = 5 * time.Minute
	}
	runUpdate := c.updaterSvc != nil && !c.lastUpdateAt.IsZero() && (
		(c.updateOK && now.Sub(c.lastUpdateAt) >= 24*time.Hour) ||
			(!c.updateOK && now.Sub(c.lastUpdateAt) >= updRetry))
	c.mu.Unlock()

	if runWeather {
		c.launchWeather()
	}
	if runNTP {
		c.launchNTP()
	}
	if runICS {
		c.launchICS()
	}
	if runHolidays {
		c.launchHolidays()
	}
	if runUpdate {
		c.launchUpdateCheck()
	}
	c.tryAutoUpdate()
}

func (c *syncCoordinator) launchWeather() {
	c.mu.Lock()
	if c.weatherBusy {
		c.mu.Unlock()
		return
	}
	c.weatherBusy = true
	c.lastWeatherAt = time.Now()
	c.mu.Unlock()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		_, err := c.weatherSvc.Refresh(ctx)
		cancel()

		c.mu.Lock()
		c.weatherBusy = false
		c.lastWeatherAt = time.Now()
		if err == nil {
			c.weatherOK = true
			c.weatherFails = 0
		} else {
			c.weatherOK = false
			c.weatherFails++
		}
		c.mu.Unlock()

		if err == nil && c.notifyUI != nil {
			c.notifyUI("data_updated")
		}
	}()
}

func (c *syncCoordinator) launchHolidays() {
	c.mu.Lock()
	if c.holidaysBusy {
		c.mu.Unlock()
		return
	}
	c.holidaysBusy = true
	c.lastHolidayAt = time.Now()
	c.mu.Unlock()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		changed, err := c.holidays.SyncAroundNow(ctx)
		cancel()

		c.mu.Lock()
		c.holidaysBusy = false
		c.lastHolidayAt = time.Now()
		if err == nil {
			c.holidaysOK = true
			c.holidaysFails = 0
		} else {
			c.holidaysOK = false
			c.holidaysFails++
		}
		c.mu.Unlock()

		if err == nil && changed && c.notifyUI != nil {
			c.notifyUI("data_updated")
		}
	}()
}

func (c *syncCoordinator) launchICS() {
	c.mu.Lock()
	if c.icsBusy {
		c.mu.Unlock()
		return
	}
	c.icsBusy = true
	c.lastICSAt = time.Now()
	c.mu.Unlock()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		synced, err := c.icsMgr.SyncAll(ctx)
		cancel()

		c.mu.Lock()
		c.icsBusy = false
		c.lastICSAt = time.Now()
		if err == nil {
			c.icsOK = true
			c.icsFails = 0
		} else {
			c.icsOK = false
			c.icsFails++
		}
		c.mu.Unlock()

		if synced > 0 && c.notifyUI != nil {
			c.notifyUI("data_updated")
		}
	}()
}

func (c *syncCoordinator) launchNTP() {
	c.mu.Lock()
	if c.ntpBusy {
		c.mu.Unlock()
		return
	}
	c.ntpBusy = true
	c.lastNTPAt = time.Now()
	c.mu.Unlock()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		var err error
		if c.st.GetSettings().AutoTimeSync && timesync.IsElevated() {
			_, _, err = c.timeSvc.AutoSyncIfNeeded(ctx)
		} else {
			_, err = c.timeSvc.Check(ctx)
		}
		cancel()

		c.mu.Lock()
		c.ntpBusy = false
		c.lastNTPAt = time.Now()
		if err == nil {
			c.ntpOK = true
			c.ntpFails = 0
		} else {
			c.ntpOK = false
			c.ntpFails++
		}
		c.mu.Unlock()

		if err == nil && c.notifyUI != nil {
			c.notifyUI("data_updated")
		}
	}()
}

func (c *syncCoordinator) launchUpdateCheck() {
	c.mu.Lock()
	if c.updaterSvc == nil || c.updateBusy {
		c.mu.Unlock()
		return
	}
	c.updateBusy = true
	c.lastUpdateAt = time.Now()
	c.mu.Unlock()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		st, err := c.updaterSvc.Check(ctx, false)
		cancel()

		c.mu.Lock()
		c.updateBusy = false
		c.lastUpdateAt = time.Now()
		if err == nil {
			c.updateOK = true
			c.updateFails = 0
		} else {
			c.updateOK = false
			c.updateFails++
		}
		c.mu.Unlock()

		if err == nil && st.HasUpdate {
			if c.notifyUI != nil {
				c.notifyUI("update_status")
			}
			c.tryAutoUpdate()
		}
	}()
}

func (c *syncCoordinator) OnWindowHidden() {
	c.scheduleSilentCommit(1500 * time.Millisecond)
}

func (c *syncCoordinator) scheduleSilentCommit(delay time.Duration) {
	if c.updaterSvc == nil || !c.st.GetSettings().AutoUpdate || !c.updaterSvc.IsReady() {
		return
	}
	c.mu.Lock()
	if c.commitTimer != nil {
		c.commitTimer.Stop()
	}
	c.commitTimer = time.AfterFunc(delay, func() {
		if c.updaterSvc == nil || !c.st.GetSettings().AutoUpdate || !c.updaterSvc.IsReady() {
			return
		}
		if c.isWindowVisible != nil && c.isWindowVisible() {
			return
		}
		_, _ = c.updaterSvc.CommitStaged(true, c.requestQuit)
	})
	c.mu.Unlock()
}

func (c *syncCoordinator) tryAutoUpdate() {
	if c.updaterSvc == nil || !c.st.GetSettings().AutoUpdate {
		return
	}
	if c.updaterSvc.IsReady() {
		if c.isWindowVisible == nil || !c.isWindowVisible() {
			c.scheduleSilentCommit(1500 * time.Millisecond)
		}
		return
	}
	if c.updaterSvc.CanAutoStage() {
		c.updaterSvc.StartStage(func() {
			c.scheduleSilentCommit(1500 * time.Millisecond)
		})
	}
}
