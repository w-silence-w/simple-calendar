package server

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"path"
	"strconv"
	"strings"
	"time"

	"jianli/internal/calendar"
	"jianli/internal/ics"
	"jianli/internal/netutil"
	"jianli/internal/store"
	"jianli/internal/timesync"
	"jianli/internal/updater"
	"jianli/internal/weather"
)

var AppVersion = "1.7.1"

const RepoURL = "https://github.com/w-silence-w/simple-calendar"

type ClockFormatInfo struct {
	Preset               string `json:"preset"`
	ShortDate            string `json:"shortDate"`
	OrigShortDate        string `json:"origShortDate"`
	Preview              string `json:"preview"`
	ShowSeconds          bool   `json:"showSeconds"`
	SecondsLiveSupported bool   `json:"secondsLiveSupported"`
}

type Callbacks struct {
	OnSettingsChanged   func(store.Settings)
	OnHideWindow        func()
	OnQuitApp           func()
	OnNotifyUI          func(eventType string)
	OnSuppressAutoHide  func(bool)
	OnRestoreFocus      func()
	OnDrawerOpen        func(bool)
	GetSystemTheme      func() (isDark bool, accentHex string)
	GetClockFormat      func(savedOrig string) ClockFormatInfo
	ApplyClockPreset    func(preset, savedOrig string) (ClockFormatInfo, string, error)
	ApplyTaskbarSeconds func(enabled bool, savedOrig string) (ClockFormatInfo, error)
	RestartExplorer     func() error
	SetAutoTimeSync     func(enabled bool) error
	OpenURL             func(rawURL string) error
}

type Server struct {
	store    *store.Store
	holidays *calendar.HolidayService
	ics      *ics.Manager
	weather  *weather.Service
	timesync *timesync.Service
	updater  *updater.Service
	uiFS     fs.FS
	cb       Callbacks
	token    string
	mini     *miniHTTPServer
	url      string
}

func (s *Server) SetUpdater(u *updater.Service) {
	s.updater = u
}

func New(st *store.Store, holidays *calendar.HolidayService, icsMgr *ics.Manager, weatherSvc *weather.Service, timeSvc *timesync.Service, uiFS fs.FS, cb Callbacks) (*Server, error) {
	tok, err := netutil.RandomHex(32)
	if err != nil {
		return nil, err
	}
	s := &Server{
		store:    st,
		holidays: holidays,
		ics:      icsMgr,
		weather:  weatherSvc,
		timesync: timeSvc,
		uiFS:     uiFS,
		cb:       cb,
		token:    tok,
	}
	s.mini = newMiniHTTPServer(s.Dispatch)
	return s, nil
}

func (s *Server) Start() (string, error) {
	u, err := s.mini.start()
	if err != nil {
		return "", err
	}
	s.url = u
	return u, nil
}

func (s *Server) URL() string {
	return s.url
}

func (s *Server) Token() string {
	return s.token
}

func (s *Server) Close() error {
	return s.mini.close()
}

func jsonResp(status int, val any) *Response {
	b, err := json.Marshal(val)
	if err != nil {
		return &Response{
			Status:  500,
			Headers: map[string]string{"Content-Type": "application/json; charset=utf-8"},
			Body:    []byte(`{"error":"marshal error"}`),
		}
	}
	return &Response{
		Status:  status,
		Headers: map[string]string{"Content-Type": "application/json; charset=utf-8"},
		Body:    b,
	}
}

func contentTypeFor(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".html":
		return "text/html; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".js":
		return "application/javascript; charset=utf-8"
	case ".json":
		return "application/json; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".png":
		return "image/png"
	default:
		return "application/octet-stream"
	}
}

func (s *Server) Dispatch(r *Request) *Response {
	if strings.HasPrefix(r.Path, "/api/") {
		if r.Header("X-App-Token") != s.token {
			return jsonResp(403, map[string]string{"error": "forbidden"})
		}
		return s.handleAPI(r)
	}
	if s.uiFS == nil {
		return &Response{Status: 404, Headers: map[string]string{"Content-Type": "text/plain; charset=utf-8"}, Body: []byte("not found")}
	}
	name := strings.TrimPrefix(path.Clean("/"+r.Path), "/")
	if name == "" {
		name = "index.html"
	}
	data, err := fs.ReadFile(s.uiFS, name)
	if err != nil {
		return &Response{Status: 404, Headers: map[string]string{"Content-Type": "text/plain; charset=utf-8"}, Body: []byte("not found")}
	}
	return &Response{
		Status:  200,
		Headers: map[string]string{"Content-Type": contentTypeFor(name)},
		Body:    data,
	}
}

func (s *Server) handleAPI(r *Request) *Response {
	p := strings.Trim(strings.TrimPrefix(r.Path, "/api/"), "/")

	switch {
	case p == "bootstrap" && r.Method == "GET":
		return s.handleBootstrap()
	case p == "month" && r.Method == "GET":
		return s.handleMonth(r)
	case p == "todos" && r.Method == "POST":
		return s.handleCreateTodo(r)
	case strings.HasPrefix(p, "todos/"):
		id := strings.TrimPrefix(p, "todos/")
		if r.Method == "PATCH" {
			return s.handleUpdateTodo(r, id)
		} else if r.Method == "DELETE" {
			return s.handleDeleteTodo(id)
		}
		return jsonResp(405, map[string]string{"error": "method not allowed"})
	case p == "subscriptions" && r.Method == "GET":
		return jsonResp(200, s.store.ListSubscriptions())
	case p == "subscriptions" && r.Method == "POST":
		return s.handleCreateSub(r)
	case p == "subscriptions/sync" && r.Method == "POST":
		return s.handleSyncSubs(r)
	case strings.HasPrefix(p, "subscriptions/"):
		id := strings.TrimPrefix(p, "subscriptions/")
		if r.Method == "PATCH" {
			return s.handleUpdateSub(r, id)
		} else if r.Method == "DELETE" {
			return s.handleDeleteSub(id)
		}
		return jsonResp(405, map[string]string{"error": "method not allowed"})
	case p == "countdowns" && r.Method == "GET":
		return jsonResp(200, calendar.EvaluateCountdowns(s.store.ListCountdowns(), time.Now()))
	case p == "countdowns" && r.Method == "POST":
		return s.handleCreateCountdown(r)
	case strings.HasPrefix(p, "countdowns/"):
		id := strings.TrimPrefix(p, "countdowns/")
		if r.Method == "PATCH" {
			return s.handleUpdateCountdown(r, id)
		} else if r.Method == "DELETE" {
			return s.handleDeleteCountdown(id)
		}
		return jsonResp(405, map[string]string{"error": "method not allowed"})
	case p == "weather" && r.Method == "GET":
		if s.weather == nil {
			return jsonResp(200, nil)
		}
		return jsonResp(200, s.weather.Get())
	case p == "weather/refresh" && r.Method == "POST":
		return s.handleWeatherRefresh(r)
	case p == "weather/search" && r.Method == "GET":
		return s.handleWeatherSearch(r)
	case p == "weather/city" && r.Method == "PUT":
		return s.handleWeatherCity(r)
	case p == "time/sync" && r.Method == "POST":
		return s.handleTimeSync(r)
	case p == "time/auto" && r.Method == "PUT":
		return s.handleSetAutoTimeSync(r)
	case p == "settings" && r.Method == "GET":
		return jsonResp(200, s.store.GetSettings())
	case p == "settings" && r.Method == "PUT":
		return s.handleUpdateSettings(r)
	case p == "system/theme" && r.Method == "GET":
		return jsonResp(200, s.systemThemeInfo())
	case p == "system/clock-format" && r.Method == "GET":
		return jsonResp(200, s.clockFormatInfo())
	case p == "system/clock-format" && r.Method == "PUT":
		return s.handleApplyClockFormat(r)
	case p == "system/clock-seconds" && r.Method == "PUT":
		return s.handleApplyClockSeconds(r)
	case p == "system/restart-explorer" && r.Method == "POST":
		return s.handleRestartExplorer()
	case p == "window/pin" && r.Method == "POST":
		return s.handleTogglePin(r)
	case p == "window/agenda" && r.Method == "POST":
		return s.handleToggleAgenda(r)
	case p == "window/drawer" && r.Method == "POST":
		return s.handleDrawerState(r)
	case p == "window/hide" && r.Method == "POST":
		if s.cb.OnHideWindow != nil {
			s.cb.OnHideWindow()
		}
		return jsonResp(200, map[string]bool{"ok": true})
	case p == "app/quit" && r.Method == "POST":
		if s.cb.OnQuitApp != nil {
			s.cb.OnQuitApp()
		}
		return jsonResp(200, map[string]bool{"ok": true})
	case p == "app/open-repo" && r.Method == "POST":
		if s.cb.OpenURL == nil {
			return jsonResp(500, map[string]string{"error": "当前环境不支持打开浏览器"})
		}
		if err := s.cb.OpenURL(RepoURL); err != nil {
			return jsonResp(500, map[string]string{"error": "打开浏览器失败：" + err.Error()})
		}
		return jsonResp(200, map[string]any{"ok": true, "url": RepoURL})
	case p == "update/status" && r.Method == "GET":
		if s.updater == nil {
			return jsonResp(200, nil)
		}
		return jsonResp(200, s.updater.Status())
	case p == "update/check" && r.Method == "POST":
		if s.updater == nil {
			return jsonResp(500, map[string]string{"error": "当前未启用更新服务"})
		}
		ctx, cancel := context.WithTimeout(r.Context, 15*time.Second)
		defer cancel()
		st, err := s.updater.Check(ctx, true)
		if err != nil {
			return jsonResp(502, map[string]any{"error": err.Error(), "status": st})
		}
		return jsonResp(200, st)
	case p == "update/apply" && r.Method == "POST":
		if s.updater == nil {
			return jsonResp(500, map[string]string{"error": "当前未启用更新服务"})
		}
		st, err := s.updater.StartApply(s.cb.OnQuitApp)
		if err != nil {
			return jsonResp(400, map[string]any{"error": err.Error(), "status": st})
		}
		return jsonResp(202, st)
	case p == "update/open-release" && r.Method == "POST":
		if s.cb.OpenURL == nil {
			return jsonResp(500, map[string]string{"error": "当前环境不支持打开浏览器"})
		}
		target := updater.ReleasesPageURL
		if s.updater != nil {
			if u := strings.TrimSpace(s.updater.Status().ReleaseURL); u != "" {
				target = u
			}
		}
		if err := s.cb.OpenURL(target); err != nil {
			return jsonResp(500, map[string]string{"error": "打开浏览器失败：" + err.Error()})
		}
		return jsonResp(200, map[string]any{"ok": true, "url": target})
	default:
		return jsonResp(404, map[string]string{"error": "not found"})
	}
}

func (s *Server) systemThemeInfo() map[string]any {
	isDark, accent := true, "#2f64e8"
	if s.cb.GetSystemTheme != nil {
		isDark, accent = s.cb.GetSystemTheme()
	}
	if accent == "" {
		accent = "#2f64e8"
	}
	return map[string]any{
		"isDark": isDark,
		"accent": accent,
	}
}

func (s *Server) clockFormatInfo() ClockFormatInfo {
	orig := s.store.GetSettings().TaskbarClockOrigDate
	if s.cb.GetClockFormat != nil {
		return s.cb.GetClockFormat(orig)
	}
	if orig == "" {
		orig = "yyyy-MM-dd"
	}
	return ClockFormatInfo{
		Preset:        "default",
		ShortDate:     orig,
		OrigShortDate: orig,
		Preview:       time.Now().Format("2006-01-02"),
	}
}

func (s *Server) handleApplyClockFormat(r *Request) *Response {
	var body struct {
		Preset string `json:"preset"`
	}
	if err := json.Unmarshal(r.Body, &body); err != nil {
		return jsonResp(400, map[string]string{"error": "请求格式错误"})
	}
	if s.cb.ApplyClockPreset == nil {
		return jsonResp(500, map[string]string{"error": "当前环境不支持修改任务栏格式"})
	}
	cur := s.store.GetSettings()
	info, newOrig, err := s.cb.ApplyClockPreset(body.Preset, cur.TaskbarClockOrigDate)
	if err != nil {
		return jsonResp(400, map[string]string{"error": err.Error()})
	}
	if newOrig != "" && newOrig != cur.TaskbarClockOrigDate {
		cur.TaskbarClockOrigDate = newOrig
		if _, serr := s.store.UpdateSettings(cur); serr != nil {
			return jsonResp(500, map[string]string{"error": serr.Error()})
		}
	}
	return jsonResp(200, info)
}

func (s *Server) handleApplyClockSeconds(r *Request) *Response {
	var body struct {
		ShowSeconds bool `json:"showSeconds"`
	}
	if err := json.Unmarshal(r.Body, &body); err != nil {
		return jsonResp(400, map[string]string{"error": "请求格式错误"})
	}
	if s.cb.ApplyTaskbarSeconds == nil {
		return jsonResp(500, map[string]string{"error": "当前环境不支持修改任务栏秒数"})
	}
	info, err := s.cb.ApplyTaskbarSeconds(body.ShowSeconds, s.store.GetSettings().TaskbarClockOrigDate)
	if err != nil {
		return jsonResp(500, map[string]string{"error": err.Error()})
	}
	return jsonResp(200, info)
}

func (s *Server) handleRestartExplorer() *Response {
	if s.cb.RestartExplorer == nil {
		return jsonResp(500, map[string]string{"error": "当前环境不支持重启任务栏"})
	}
	if s.cb.OnSuppressAutoHide != nil {
		s.cb.OnSuppressAutoHide(true)
	}
	defer func() {
		if s.cb.OnRestoreFocus != nil {
			s.cb.OnRestoreFocus()
		}
		if s.cb.OnSuppressAutoHide != nil {
			go func() {
				time.Sleep(800 * time.Millisecond)
				s.cb.OnSuppressAutoHide(false)
			}()
		}
	}()
	if err := s.cb.RestartExplorer(); err != nil {
		return jsonResp(500, map[string]string{"error": err.Error()})
	}
	return jsonResp(200, map[string]bool{"ok": true})
}

func (s *Server) handleBootstrap() *Response {
	now := time.Now()
	todayStr := now.Format("2006-01-02")
	todayInfo := calendar.BuildDayInfo(now, todayStr, s.holidays)
	settings := s.store.GetSettings()
	var wData any
	if s.weather != nil {
		wData = s.weather.Get()
	}
	var tStatus any
	if s.timesync != nil {
		tStatus = s.timesync.Status()
	}
	var uStatus any
	if s.updater != nil {
		uStatus = s.updater.Status()
	}
	return jsonResp(200, map[string]any{
		"today":            todayInfo,
		"settings":         settings,
		"systemTheme":      s.systemThemeInfo(),
		"clockFormat":      s.clockFormatInfo(),
		"workToday":        calendar.EvaluateWorkDay(now, settings, s.holidays),
		"countdown":        s.holidays.NextCountdown(now),
		"upcomingHolidays": s.holidays.UpcomingHolidays(now, 6),
		"countdowns":       calendar.EvaluateCountdowns(s.store.ListCountdowns(), now),
		"subscriptions":    s.store.ListSubscriptions(),
		"holidayYears":     s.holidays.CachedYears(),
		"weather":          wData,
		"timeSync":         tStatus,
		"update":           uStatus,
		"version":          AppVersion,
	})
}

func (s *Server) handleMonth(r *Request) *Response {
	now := time.Now()
	year := now.Year()
	month := int(now.Month())
	if ys := r.Query.Get("year"); ys != "" {
		if y, err := strconv.Atoi(ys); err == nil && y >= 1901 && y <= 2100 {
			year = y
		}
	}
	if ms := r.Query.Get("month"); ms != "" {
		if m, err := strconv.Atoi(ms); err == nil && m >= 1 && m <= 12 {
			month = m
		}
	}

	start, end := calendar.GridRange(year, month)
	startStr := start.Format("2006-01-02")
	endStr := end.Format("2006-01-02")

	eventsByDate := s.ics.EventsForRange(startStr, endStr)
	todosByDate := s.store.ListTodosByRange(startStr, endStr)
	mv := calendar.BuildMonth(year, month, now, s.holidays, eventsByDate, todosByDate)

	if !s.holidays.HasYear(year) && year >= 2007 && year <= time.Now().Year()+1 {
		go func(yr int) {
			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			defer cancel()
			if changed, err := s.holidays.SyncYear(ctx, yr); err == nil && changed {
				if s.cb.OnNotifyUI != nil {
					s.cb.OnNotifyUI("data_updated")
				}
			}
		}(year)
	}

	return jsonResp(200, mv)
}

func (s *Server) handleCreateTodo(r *Request) *Response {
	var body struct {
		Date string `json:"date"`
		Text string `json:"text"`
		Time string `json:"time"`
	}
	if err := json.Unmarshal(r.Body, &body); err != nil {
		return jsonResp(400, map[string]string{"error": "请求格式错误"})
	}
	todo, err := s.store.AddTodo(body.Date, body.Text, body.Time)
	if err != nil {
		return jsonResp(400, map[string]string{"error": err.Error()})
	}
	return jsonResp(201, todo)
}

func (s *Server) handleUpdateTodo(r *Request, id string) *Response {
	var patch store.TodoPatch
	if err := json.Unmarshal(r.Body, &patch); err != nil {
		return jsonResp(400, map[string]string{"error": "请求格式错误"})
	}
	todo, err := s.store.UpdateTodo(id, patch)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return jsonResp(404, map[string]string{"error": "待办不存在"})
		}
		return jsonResp(400, map[string]string{"error": err.Error()})
	}
	return jsonResp(200, todo)
}

func (s *Server) handleDeleteTodo(id string) *Response {
	if err := s.store.DeleteTodo(id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return jsonResp(404, map[string]string{"error": "待办不存在"})
		}
		return jsonResp(500, map[string]string{"error": err.Error()})
	}
	return jsonResp(200, map[string]bool{"ok": true})
}

func (s *Server) handleCreateSub(r *Request) *Response {
	var body struct {
		Name  string `json:"name"`
		URL   string `json:"url"`
		Color string `json:"color"`
	}
	if err := json.Unmarshal(r.Body, &body); err != nil {
		return jsonResp(400, map[string]string{"error": "请求格式错误"})
	}
	baseCtx := r.Context
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	ctx, cancel := context.WithTimeout(baseCtx, 18*time.Second)
	defer cancel()
	sub, err := s.ics.AddSubscription(ctx, body.Name, body.URL, body.Color)
	if err != nil {
		return jsonResp(400, map[string]string{"error": err.Error()})
	}
	return jsonResp(201, sub)
}

func (s *Server) handleUpdateSub(r *Request, id string) *Response {
	var patch store.SubscriptionPatch
	if err := json.Unmarshal(r.Body, &patch); err != nil {
		return jsonResp(400, map[string]string{"error": "请求格式错误"})
	}
	sub, err := s.ics.UpdateSubscription(id, patch)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return jsonResp(404, map[string]string{"error": "订阅不存在"})
		}
		return jsonResp(400, map[string]string{"error": err.Error()})
	}
	return jsonResp(200, sub)
}

func (s *Server) handleDeleteSub(id string) *Response {
	if err := s.ics.DeleteSubscription(id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return jsonResp(404, map[string]string{"error": "订阅不存在"})
		}
		return jsonResp(500, map[string]string{"error": err.Error()})
	}
	return jsonResp(200, map[string]bool{"ok": true})
}

func (s *Server) handleSyncSubs(r *Request) *Response {
	id := r.Query.Get("id")
	baseCtx := r.Context
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	ctx, cancel := context.WithTimeout(baseCtx, 25*time.Second)
	defer cancel()
	if id != "" {
		sub, err := s.ics.SyncSubscription(ctx, id)
		if err != nil {
			return jsonResp(502, map[string]any{"error": err.Error(), "subscription": sub})
		}
		return jsonResp(200, map[string]any{"subscription": sub, "subscriptions": s.store.ListSubscriptions()})
	}
	synced, err := s.ics.SyncAll(ctx)
	resp := map[string]any{
		"synced":        synced,
		"subscriptions": s.store.ListSubscriptions(),
	}
	if err != nil {
		resp["error"] = err.Error()
	}
	return jsonResp(200, resp)
}

func (s *Server) handleUpdateSettings(r *Request) *Response {
	next := s.store.GetSettings()
	if err := json.Unmarshal(r.Body, &next); err != nil {
		return jsonResp(400, map[string]string{"error": "请求格式错误"})
	}
	saved, err := s.store.UpdateSettings(next)
	if err != nil {
		return jsonResp(500, map[string]string{"error": err.Error()})
	}
	if s.cb.OnSettingsChanged != nil {
		s.cb.OnSettingsChanged(saved)
	}
	return jsonResp(200, saved)
}

func (s *Server) handleTogglePin(r *Request) *Response {
	var body struct {
		Pinned *bool `json:"pinned"`
	}
	if len(r.Body) > 0 {
		_ = json.Unmarshal(r.Body, &body)
	}
	cur := s.store.GetSettings()
	if body.Pinned != nil {
		cur.Pinned = *body.Pinned
	} else {
		cur.Pinned = !cur.Pinned
	}
	saved, err := s.store.UpdateSettings(cur)
	if err != nil {
		return jsonResp(500, map[string]string{"error": err.Error()})
	}
	if s.cb.OnSettingsChanged != nil {
		s.cb.OnSettingsChanged(saved)
	}
	return jsonResp(200, saved)
}

func (s *Server) handleToggleAgenda(r *Request) *Response {
	var body struct {
		Expanded *bool `json:"expanded"`
	}
	if len(r.Body) > 0 {
		_ = json.Unmarshal(r.Body, &body)
	}
	cur := s.store.GetSettings()
	if body.Expanded != nil {
		cur.AgendaExpanded = *body.Expanded
	} else {
		cur.AgendaExpanded = !cur.AgendaExpanded
	}
	saved, err := s.store.UpdateSettings(cur)
	if err != nil {
		return jsonResp(500, map[string]string{"error": err.Error()})
	}
	if s.cb.OnSettingsChanged != nil {
		s.cb.OnSettingsChanged(saved)
	}
	return jsonResp(200, saved)
}

func (s *Server) handleDrawerState(r *Request) *Response {
	var body struct {
		Open bool `json:"open"`
	}
	if len(r.Body) > 0 {
		if err := json.Unmarshal(r.Body, &body); err != nil {
			return jsonResp(400, map[string]string{"error": "请求格式错误"})
		}
	}
	if s.cb.OnDrawerOpen != nil {
		s.cb.OnDrawerOpen(body.Open)
	}
	return jsonResp(200, map[string]bool{"ok": true, "open": body.Open})
}

func (s *Server) handleWeatherRefresh(r *Request) *Response {
	if s.weather == nil {
		return jsonResp(500, map[string]string{"error": "天气服务未启用"})
	}
	baseCtx := r.Context
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	ctx, cancel := context.WithTimeout(baseCtx, 12*time.Second)
	defer cancel()
	data, err := s.weather.Refresh(ctx)
	if err != nil {
		return jsonResp(502, map[string]string{"error": err.Error()})
	}
	return jsonResp(200, data)
}

func (s *Server) handleWeatherSearch(r *Request) *Response {
	if s.weather == nil {
		return jsonResp(200, []any{})
	}
	q := r.Query.Get("q")
	baseCtx := r.Context
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	ctx, cancel := context.WithTimeout(baseCtx, 10*time.Second)
	defer cancel()
	list, err := s.weather.SearchCities(ctx, q)
	if err != nil {
		return jsonResp(502, map[string]string{"error": err.Error()})
	}
	return jsonResp(200, list)
}

func (s *Server) handleCreateCountdown(r *Request) *Response {
	var body struct {
		Name   string `json:"name"`
		Date   string `json:"date"`
		Color  string `json:"color"`
		Yearly bool   `json:"yearly"`
		Pinned bool   `json:"pinned"`
	}
	if err := json.Unmarshal(r.Body, &body); err != nil {
		return jsonResp(400, map[string]string{"error": "请求格式错误"})
	}
	if _, err := s.store.AddCountdown(body.Name, body.Date, body.Color, body.Yearly, body.Pinned); err != nil {
		return jsonResp(400, map[string]string{"error": err.Error()})
	}
	return jsonResp(201, calendar.EvaluateCountdowns(s.store.ListCountdowns(), time.Now()))
}

func (s *Server) handleUpdateCountdown(r *Request, id string) *Response {
	var patch store.CountdownPatch
	if err := json.Unmarshal(r.Body, &patch); err != nil {
		return jsonResp(400, map[string]string{"error": "请求格式错误"})
	}
	if _, err := s.store.UpdateCountdown(id, patch); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return jsonResp(404, map[string]string{"error": "倒数日不存在"})
		}
		return jsonResp(400, map[string]string{"error": err.Error()})
	}
	return jsonResp(200, calendar.EvaluateCountdowns(s.store.ListCountdowns(), time.Now()))
}

func (s *Server) handleDeleteCountdown(id string) *Response {
	if err := s.store.DeleteCountdown(id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return jsonResp(404, map[string]string{"error": "倒数日不存在"})
		}
		return jsonResp(500, map[string]string{"error": err.Error()})
	}
	return jsonResp(200, calendar.EvaluateCountdowns(s.store.ListCountdowns(), time.Now()))
}

func (s *Server) handleWeatherCity(r *Request) *Response {
	if s.weather == nil {
		return jsonResp(500, map[string]string{"error": "天气服务未启用"})
	}
	var opt weather.CityOption
	if err := json.Unmarshal(r.Body, &opt); err != nil {
		return jsonResp(400, map[string]string{"error": "请求格式错误"})
	}
	baseCtx := r.Context
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	ctx, cancel := context.WithTimeout(baseCtx, 12*time.Second)
	defer cancel()
	data, err := s.weather.SetCity(ctx, opt)
	if err != nil {
		return jsonResp(502, map[string]string{"error": err.Error()})
	}
	return jsonResp(200, map[string]any{
		"weather":  data,
		"settings": s.store.GetSettings(),
	})
}

func (s *Server) handleTimeSync(r *Request) *Response {
	if s.timesync == nil {
		return jsonResp(500, map[string]string{"error": "校时服务未启用"})
	}
	if s.cb.OnSuppressAutoHide != nil {
		s.cb.OnSuppressAutoHide(true)
	}
	defer func() {
		if s.cb.OnRestoreFocus != nil {
			s.cb.OnRestoreFocus()
		}
		if s.cb.OnSuppressAutoHide != nil {
			go func() {
				time.Sleep(500 * time.Millisecond)
				s.cb.OnSuppressAutoHide(false)
			}()
		}
	}()
	baseCtx := r.Context
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	ctx, cancel := context.WithTimeout(baseCtx, 25*time.Second)
	defer cancel()
	st, err := s.timesync.SyncSystemClock(ctx)
	if err != nil {
		return jsonResp(502, map[string]any{"error": err.Error(), "status": st})
	}
	return jsonResp(200, st)
}

func (s *Server) handleSetAutoTimeSync(r *Request) *Response {
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.Unmarshal(r.Body, &body); err != nil {
		return jsonResp(400, map[string]string{"error": "请求格式错误"})
	}
	if s.cb.OnSuppressAutoHide != nil {
		s.cb.OnSuppressAutoHide(true)
	}
	defer func() {
		if s.cb.OnRestoreFocus != nil {
			s.cb.OnRestoreFocus()
		}
		if s.cb.OnSuppressAutoHide != nil {
			go func() {
				time.Sleep(500 * time.Millisecond)
				s.cb.OnSuppressAutoHide(false)
			}()
		}
	}()
	if s.cb.SetAutoTimeSync != nil {
		if err := s.cb.SetAutoTimeSync(body.Enabled); err != nil {
			return jsonResp(400, map[string]string{"error": err.Error()})
		}
	}
	cur := s.store.GetSettings()
	cur.AutoTimeSync = body.Enabled
	saved, err := s.store.UpdateSettings(cur)
	if err != nil {
		return jsonResp(500, map[string]string{"error": err.Error()})
	}
	var tStatus any
	if s.timesync != nil {
		s.timesync.RefreshPrivilegeState()
		if body.Enabled {
			baseCtx := r.Context
			if baseCtx == nil {
				baseCtx = context.Background()
			}
			ctx, cancel := context.WithTimeout(baseCtx, 5*time.Second)
			_, _ = s.timesync.Check(ctx)
			cancel()
		}
		tStatus = s.timesync.Status()
	}
	return jsonResp(200, map[string]any{
		"settings": saved,
		"timeSync": tStatus,
	})
}
