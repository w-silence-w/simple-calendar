package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"jianli/internal/netutil"
)

const (
	PortableMarker = "jianli.portable"
	AppDirName     = "JianLi"
)

var (
	ErrNotFound = errors.New("record not found")
)

type Settings struct {
	Theme                string  `json:"theme"`                // "system" | "dark" | "light"
	AccentColor          string  `json:"accentColor"`          // "system" | "blue" | "teal" | "amber" | "violet"
	TakeoverTaskbarClock bool    `json:"takeoverTaskbarClock"` // intercept TrayClockWClass left-click
	EnableHotkey         bool    `json:"enableHotkey"`         // Alt+C global hotkey
	Autostart            bool    `json:"autostart"`            // launch on login with --silent
	Pinned               bool    `json:"pinned"`               // keep popup open on blur
	ShowSeconds          bool    `json:"showSeconds"`          // show :SS in live header clock
	ShowCountdown        bool    `json:"showCountdown"`        // show holiday/countdown stack next to live clock
	WeatherEnabled       bool    `json:"weatherEnabled"`       // show dynamic weather card
	DashOrder            string  `json:"dashOrder"`            // "weather_first" | "work_first"
	WorkCardStyle        string  `json:"workCardStyle"`        // "classic" | "charge"
	WorkTimeFormat       string  `json:"workTimeFormat"`       // "cn" | "colon"
	WeatherProvince      string  `json:"weatherProvince"`      // e.g. 四川
	WeatherCity          string  `json:"weatherCity"`          // e.g. 成都
	WeatherCounty        string  `json:"weatherCounty"`        // optional county
	WeatherLat           float64 `json:"weatherLat"`           // latitude (for overseas Open-Meteo fallback)
	WeatherLon           float64 `json:"weatherLon"`           // longitude
	AgendaExpanded       bool    `json:"agendaExpanded"`       // expand/collapse bottom agenda panel

	// Work schedule & off-work countdown
	WorkEnabled          bool   `json:"workEnabled"`
	WorkStart            string `json:"workStart"`            // HH:MM
	WorkEnd              string `json:"workEnd"`              // HH:MM
	WorkRestMode         string `json:"workRestMode"`         // "double" | "single" | "alt" | "custom"
	WorkSingleRestDay    int    `json:"workSingleRestDay"`    // 1=Mon..7=Sun
	WorkAltBigWeekAnchor string `json:"workAltBigWeekAnchor"` // YYYY-MM-DD in a 大周
	WorkCustomRestDays   []int  `json:"workCustomRestDays"`   // 1=Mon..7=Sun
	WorkRespectHolidays  bool   `json:"workRespectHolidays"`
	TaskbarClockOrigDate string `json:"taskbarClockOrigDate,omitempty"` // backed-up Windows sShortDate before first preset change
	AutoTimeSync         bool   `json:"autoTimeSync"`                   // silent auto NTP sync (admin direct or SYSTEM scheduled task)
	AutoUpdate           bool   `json:"autoUpdate"`                     // silently download and apply updates when popup is hidden
}

func DefaultSettings() Settings {
	return Settings{
		Theme:                "system",
		AccentColor:          "system",
		TakeoverTaskbarClock: true,
		EnableHotkey:         true,
		Autostart:            false,
		Pinned:               false,
		ShowSeconds:          true,
		ShowCountdown:        true,
		WeatherEnabled:       true,
		DashOrder:            "weather_first",
		WorkCardStyle:        "classic",
		WorkTimeFormat:       "cn",
		AgendaExpanded:       false,
		WorkEnabled:          true,
		WorkStart:            "09:00",
		WorkEnd:              "18:00",
		WorkRestMode:         "double",
		WorkSingleRestDay:    7,
		WorkAltBigWeekAnchor: "2026-12-21",
		WorkCustomRestDays:   []int{6, 7},
		WorkRespectHolidays:  true,
		AutoUpdate:           true,
	}
}

func isValidHexColor(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for i := 1; i < 7; i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func (s *Settings) normalize() {
	switch s.Theme {
	case "system", "dark", "light":
	default:
		s.Theme = "system"
	}
	switch s.DashOrder {
	case "weather_first", "work_first":
	default:
		s.DashOrder = "weather_first"
	}
	switch s.WorkCardStyle {
	case "classic", "charge":
	default:
		s.WorkCardStyle = "classic"
	}
	switch s.WorkTimeFormat {
	case "cn", "colon":
	default:
		s.WorkTimeFormat = "cn"
	}
	ac := strings.TrimSpace(strings.ToLower(s.AccentColor))
	switch ac {
	case "system", "blue", "teal", "amber", "violet":
		s.AccentColor = ac
	default:
		if isValidHexColor(ac) {
			s.AccentColor = ac
		} else {
			s.AccentColor = "system"
		}
	}
	if _, err := time.Parse("15:04", s.WorkStart); err != nil {
		s.WorkStart = "09:00"
	}
	if _, err := time.Parse("15:04", s.WorkEnd); err != nil {
		s.WorkEnd = "18:00"
	}
	switch s.WorkRestMode {
	case "double", "single", "alt", "custom":
	default:
		s.WorkRestMode = "double"
	}
	if s.WorkSingleRestDay < 1 || s.WorkSingleRestDay > 7 {
		s.WorkSingleRestDay = 7
	}
	if _, err := time.Parse("2006-01-02", s.WorkAltBigWeekAnchor); err != nil {
		s.WorkAltBigWeekAnchor = "2026-12-21"
	}
	if s.WorkCustomRestDays == nil {
		s.WorkCustomRestDays = []int{6, 7}
	} else {
		seen := make(map[int]bool)
		clean := make([]int, 0, len(s.WorkCustomRestDays))
		for _, d := range s.WorkCustomRestDays {
			if d >= 1 && d <= 7 && !seen[d] {
				seen[d] = true
				clean = append(clean, d)
			}
		}
		sort.Ints(clean)
		s.WorkCustomRestDays = clean
	}
	s.TaskbarClockOrigDate = strings.TrimSpace(s.TaskbarClockOrigDate)
}

type Todo struct {
	ID        string    `json:"id"`
	Date      string    `json:"date"` // YYYY-MM-DD
	Text      string    `json:"text"`
	Time      string    `json:"time"` // optional HH:MM
	Done      bool      `json:"done"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type TodoPatch struct {
	Date *string `json:"date"`
	Text *string `json:"text"`
	Time *string `json:"time"`
	Done *bool   `json:"done"`
}

type Subscription struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	URL        string     `json:"url"`
	Color      string     `json:"color"`
	Enabled    bool       `json:"enabled"`
	LastSync   *time.Time `json:"lastSync"`
	LastError  string     `json:"lastError"`
	EventCount int        `json:"eventCount"`
}

type SubscriptionPatch struct {
	Name    *string `json:"name"`
	URL     *string `json:"url"`
	Color   *string `json:"color"`
	Enabled *bool   `json:"enabled"`
}

type CountdownItem struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Date      string    `json:"date"` // YYYY-MM-DD
	Yearly    bool      `json:"yearly"`
	Pinned    bool      `json:"pinned"`
	Color     string    `json:"color"`
	CreatedAt time.Time `json:"createdAt"`
}

type CountdownPatch struct {
	Name   *string `json:"name"`
	Date   *string `json:"date"`
	Yearly *bool   `json:"yearly"`
	Pinned *bool   `json:"pinned"`
	Color  *string `json:"color"`
}

type Store struct {
	mu            sync.RWMutex
	dir           string
	cacheDir      string
	settings      Settings
	todos         []Todo
	subscriptions []Subscription
	countdowns    []CountdownItem
}

func ResolveDefaultDir() (string, error) {
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		if _, statErr := os.Stat(filepath.Join(exeDir, PortableMarker)); statErr == nil {
			return filepath.Join(exeDir, "data"), nil
		}
	}
	cfgDir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config dir: %w", err)
	}
	return filepath.Join(cfgDir, AppDirName), nil
}

func NewStore(dir string) (*Store, error) {
	if dir == "" {
		var err error
		dir, err = ResolveDefaultDir()
		if err != nil {
			return nil, err
		}
	}
	cacheDir := filepath.Join(dir, "cache")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return nil, fmt.Errorf("create store dir: %w", err)
	}

	s := &Store{
		dir:           dir,
		cacheDir:      cacheDir,
		settings:      DefaultSettings(),
		todos:         []Todo{},
		subscriptions: []Subscription{},
		countdowns:    []CountdownItem{},
	}

	if err := s.loadJSON(filepath.Join(dir, "settings.json"), &s.settings); err != nil {
		return nil, err
	}
	s.settings.normalize()

	if err := s.loadJSON(filepath.Join(dir, "todos.json"), &s.todos); err != nil {
		return nil, err
	}
	if s.todos == nil {
		s.todos = []Todo{}
	}

	if err := s.loadJSON(filepath.Join(dir, "subscriptions.json"), &s.subscriptions); err != nil {
		return nil, err
	}
	if s.subscriptions == nil {
		s.subscriptions = []Subscription{}
	}

	if err := s.loadJSON(filepath.Join(dir, "countdowns.json"), &s.countdowns); err != nil {
		return nil, err
	}
	if s.countdowns == nil {
		s.countdowns = []CountdownItem{}
	}

	return s, nil
}

func (s *Store) Dir() string {
	return s.dir
}

func (s *Store) CacheDir() string {
	return s.cacheDir
}

func (s *Store) CachePath(name string) string {
	safe := filepath.Base(name)
	return filepath.Join(s.cacheDir, safe)
}

func (s *Store) loadJSON(path string, target any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("read %s: %w", path, err)
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, target); err != nil {
		_ = os.Rename(path, path+".corrupt")
		return nil
	}
	return nil
}

func writeAtomicJSON(path string, val any) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(val, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func NewID() string {
	if id, err := netutil.RandomHex(8); err == nil && id != "" {
		return id
	}
	return fmt.Sprintf("%d", time.Now().UnixNano())
}

// --- Settings ---

func (s *Store) GetSettings() Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cp := s.settings
	if s.settings.WorkCustomRestDays != nil {
		cp.WorkCustomRestDays = append([]int(nil), s.settings.WorkCustomRestDays...)
	}
	return cp
}

func (s *Store) UpdateSettings(next Settings) (Settings, error) {
	next.normalize()
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := writeAtomicJSON(filepath.Join(s.dir, "settings.json"), next); err != nil {
		return s.settings, err
	}
	s.settings = next
	cp := s.settings
	cp.WorkCustomRestDays = append([]int(nil), s.settings.WorkCustomRestDays...)
	return cp, nil
}

// --- Todos ---

func sortTodos(list []Todo) {
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].Done != list[j].Done {
			return !list[i].Done
		}
		if list[i].Time != list[j].Time {
			if list[i].Time == "" {
				return false
			}
			if list[j].Time == "" {
				return true
			}
			return list[i].Time < list[j].Time
		}
		return list[i].CreatedAt.Before(list[j].CreatedAt)
	})
}

func (s *Store) ListTodosByRange(startDate, endDate string) map[string][]Todo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(map[string][]Todo)
	for _, t := range s.todos {
		if t.Date >= startDate && t.Date <= endDate {
			out[t.Date] = append(out[t.Date], t)
		}
	}
	for k := range out {
		sortTodos(out[k])
	}
	return out
}

func (s *Store) ListTodosByDate(date string) []Todo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []Todo
	for _, t := range s.todos {
		if t.Date == date {
			out = append(out, t)
		}
	}
	sortTodos(out)
	if out == nil {
		out = []Todo{}
	}
	return out
}

func (s *Store) AddTodo(date, text, timeStr string) (Todo, error) {
	date = strings.TrimSpace(date)
	text = strings.TrimSpace(text)
	timeStr = strings.TrimSpace(timeStr)
	if date == "" || text == "" {
		return Todo{}, errors.New("date and text are required")
	}
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return Todo{}, fmt.Errorf("invalid date: %w", err)
	}
	if timeStr != "" {
		if _, err := time.Parse("15:04", timeStr); err != nil {
			return Todo{}, fmt.Errorf("invalid time: %w", err)
		}
	}
	now := time.Now()
	todo := Todo{
		ID:        NewID(),
		Date:      date,
		Text:      text,
		Time:      timeStr,
		Done:      false,
		CreatedAt: now,
		UpdatedAt: now,
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	next := append(append([]Todo(nil), s.todos...), todo)
	if err := writeAtomicJSON(filepath.Join(s.dir, "todos.json"), next); err != nil {
		return Todo{}, err
	}
	s.todos = next
	return todo, nil
}

func (s *Store) UpdateTodo(id string, patch TodoPatch) (Todo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := -1
	for i := range s.todos {
		if s.todos[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return Todo{}, ErrNotFound
	}
	t := s.todos[idx]
	if patch.Date != nil {
		d := strings.TrimSpace(*patch.Date)
		if _, err := time.Parse("2006-01-02", d); err != nil {
			return Todo{}, fmt.Errorf("invalid date: %w", err)
		}
		t.Date = d
	}
	if patch.Text != nil {
		txt := strings.TrimSpace(*patch.Text)
		if txt == "" {
			return Todo{}, errors.New("text cannot be empty")
		}
		t.Text = txt
	}
	if patch.Time != nil {
		tm := strings.TrimSpace(*patch.Time)
		if tm != "" {
			if _, err := time.Parse("15:04", tm); err != nil {
				return Todo{}, fmt.Errorf("invalid time: %w", err)
			}
		}
		t.Time = tm
	}
	if patch.Done != nil {
		t.Done = *patch.Done
	}
	t.UpdatedAt = time.Now()

	next := append([]Todo(nil), s.todos...)
	next[idx] = t
	if err := writeAtomicJSON(filepath.Join(s.dir, "todos.json"), next); err != nil {
		return Todo{}, err
	}
	s.todos = next
	return t, nil
}

func (s *Store) DeleteTodo(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := -1
	for i := range s.todos {
		if s.todos[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return ErrNotFound
	}
	next := make([]Todo, 0, len(s.todos)-1)
	next = append(next, s.todos[:idx]...)
	next = append(next, s.todos[idx+1:]...)
	if err := writeAtomicJSON(filepath.Join(s.dir, "todos.json"), next); err != nil {
		return err
	}
	s.todos = next
	return nil
}

// --- Subscriptions ---

func (s *Store) ListSubscriptions() []Subscription {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Subscription, len(s.subscriptions))
	copy(out, s.subscriptions)
	return out
}

func (s *Store) GetSubscription(id string) (Subscription, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, sub := range s.subscriptions {
		if sub.ID == id {
			return sub, nil
		}
	}
	return Subscription{}, ErrNotFound
}

func (s *Store) AddSubscription(sub Subscription) (Subscription, error) {
	if sub.ID == "" {
		sub.ID = NewID()
	}
	if sub.Color == "" {
		sub.Color = "#4d8eff"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next := append(append([]Subscription(nil), s.subscriptions...), sub)
	if err := writeAtomicJSON(filepath.Join(s.dir, "subscriptions.json"), next); err != nil {
		return Subscription{}, err
	}
	s.subscriptions = next
	return sub, nil
}

func (s *Store) UpdateSubscription(id string, fn func(*Subscription) error) (Subscription, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := -1
	for i := range s.subscriptions {
		if s.subscriptions[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return Subscription{}, ErrNotFound
	}
	sub := s.subscriptions[idx]
	if err := fn(&sub); err != nil {
		return Subscription{}, err
	}
	next := append([]Subscription(nil), s.subscriptions...)
	next[idx] = sub
	if err := writeAtomicJSON(filepath.Join(s.dir, "subscriptions.json"), next); err != nil {
		return Subscription{}, err
	}
	s.subscriptions = next
	return sub, nil
}

func (s *Store) DeleteSubscription(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := -1
	for i := range s.subscriptions {
		if s.subscriptions[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return ErrNotFound
	}
	next := make([]Subscription, 0, len(s.subscriptions)-1)
	next = append(next, s.subscriptions[:idx]...)
	next = append(next, s.subscriptions[idx+1:]...)
	if err := writeAtomicJSON(filepath.Join(s.dir, "subscriptions.json"), next); err != nil {
		return err
	}
	s.subscriptions = next
	_ = os.Remove(s.CachePath("ics-" + id + ".json"))
	return nil
}

// --- Custom Countdowns ---

func (s *Store) ListCountdowns() []CountdownItem {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]CountdownItem, len(s.countdowns))
	copy(out, s.countdowns)
	return out
}

func (s *Store) AddCountdown(name, date, color string, yearly, pinned bool) (CountdownItem, error) {
	name = strings.TrimSpace(name)
	date = strings.TrimSpace(date)
	color = strings.TrimSpace(color)
	if name == "" || date == "" {
		return CountdownItem{}, errors.New("名称和日期不能为空")
	}
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return CountdownItem{}, errors.New("日期格式无效")
	}
	if color == "" {
		color = "#4d8eff"
	}
	item := CountdownItem{
		ID:        NewID(),
		Name:      name,
		Date:      date,
		Yearly:    yearly,
		Pinned:    pinned,
		Color:     color,
		CreatedAt: time.Now(),
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	next := make([]CountdownItem, len(s.countdowns)+1)
	copy(next, s.countdowns)
	if pinned {
		for i := range s.countdowns {
			next[i].Pinned = false
		}
	}
	next[len(s.countdowns)] = item
	if err := writeAtomicJSON(filepath.Join(s.dir, "countdowns.json"), next); err != nil {
		return CountdownItem{}, err
	}
	s.countdowns = next
	return item, nil
}

func (s *Store) UpdateCountdown(id string, patch CountdownPatch) (CountdownItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := -1
	for i := range s.countdowns {
		if s.countdowns[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return CountdownItem{}, ErrNotFound
	}
	next := make([]CountdownItem, len(s.countdowns))
	copy(next, s.countdowns)
	it := next[idx]
	if patch.Name != nil {
		n := strings.TrimSpace(*patch.Name)
		if n == "" {
			return CountdownItem{}, errors.New("名称不能为空")
		}
		it.Name = n
	}
	if patch.Date != nil {
		d := strings.TrimSpace(*patch.Date)
		if _, err := time.Parse("2006-01-02", d); err != nil {
			return CountdownItem{}, errors.New("日期格式无效")
		}
		it.Date = d
	}
	if patch.Yearly != nil {
		it.Yearly = *patch.Yearly
	}
	if patch.Color != nil && strings.TrimSpace(*patch.Color) != "" {
		it.Color = strings.TrimSpace(*patch.Color)
	}
	if patch.Pinned != nil {
		if *patch.Pinned {
			for i := range next {
				next[i].Pinned = false
			}
		}
		it.Pinned = *patch.Pinned
	}
	next[idx] = it
	if err := writeAtomicJSON(filepath.Join(s.dir, "countdowns.json"), next); err != nil {
		return CountdownItem{}, err
	}
	s.countdowns = next
	return it, nil
}

func (s *Store) DeleteCountdown(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := -1
	for i := range s.countdowns {
		if s.countdowns[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return ErrNotFound
	}
	next := make([]CountdownItem, 0, len(s.countdowns)-1)
	next = append(next, s.countdowns[:idx]...)
	next = append(next, s.countdowns[idx+1:]...)
	if err := writeAtomicJSON(filepath.Join(s.dir, "countdowns.json"), next); err != nil {
		return err
	}
	s.countdowns = next
	return nil
}
