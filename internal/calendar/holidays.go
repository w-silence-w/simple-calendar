package calendar

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	lunarcal "github.com/6tail/lunar-go/calendar"
	"jianli/internal/netutil"
)

//go:embed data/*.json
var embeddedHolidays embed.FS

var holidayURLTemplates = []string{
	"https://cdn.jsdelivr.net/gh/NateScarlet/holiday-cn@master/%d.json",
	"https://fastly.jsdelivr.net/gh/NateScarlet/holiday-cn@master/%d.json",
	"https://raw.githubusercontent.com/NateScarlet/holiday-cn/master/%d.json",
}

type HolidayFile struct {
	Year int          `json:"year"`
	Days []HolidayDay `json:"days"`
}

type HolidayDay struct {
	Name     string `json:"name"`
	Date     string `json:"date"`     // YYYY-MM-DD
	IsOffDay bool   `json:"isOffDay"` // true = 休, false = 班
}

type CountdownInfo struct {
	Kind            string `json:"kind"` // "in_holiday" | "upcoming"
	Name            string `json:"name"`
	DaysUntil       int    `json:"daysUntil"`
	DayIndex        int    `json:"dayIndex"`
	TotalDays       int    `json:"totalDays"`
	StartDate       string `json:"startDate"`
	EndDate         string `json:"endDate"`
	SubNote         string `json:"subNote,omitempty"`
	NextWorkdayNote string `json:"nextWorkdayNote,omitempty"`
}

type HolidayService struct {
	mu       sync.RWMutex
	cacheDir string
	byDate   map[string]HolidayDay
	years    map[int]bool
	syncing  map[int]bool
	fetch    netutil.FetchFunc
	urls     []string
}

func NewHolidayService(cacheDir string) *HolidayService {
	s := &HolidayService{
		cacheDir: cacheDir,
		byDate:   make(map[string]HolidayDay),
		years:    make(map[int]bool),
		syncing:  make(map[int]bool),
		fetch:    netutil.Fetch,
		urls:     holidayURLTemplates,
	}
	s.loadEmbedded()
	s.loadCached()
	return s
}

func (s *HolidayService) loadEmbedded() {
	entries, err := embeddedHolidays.ReadDir("data")
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		raw, err := embeddedHolidays.ReadFile("data/" + entry.Name())
		if err != nil {
			continue
		}
		var hf HolidayFile
		if err := json.Unmarshal(raw, &hf); err != nil || len(hf.Days) == 0 {
			continue
		}
		s.applyFile(hf)
	}
}

func (s *HolidayService) loadCached() {
	if s.cacheDir == "" {
		return
	}
	entries, err := os.ReadDir(s.cacheDir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, "holidays-") || !strings.HasSuffix(name, ".json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(s.cacheDir, name))
		if err != nil {
			continue
		}
		var hf HolidayFile
		if err := json.Unmarshal(raw, &hf); err != nil || len(hf.Days) == 0 {
			continue
		}
		s.applyFile(hf)
	}
}

func (s *HolidayService) applyFile(hf HolidayFile) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	changed := !s.years[hf.Year]
	for _, d := range hf.Days {
		if old, ok := s.byDate[d.Date]; !ok || old != d {
			changed = true
		}
		s.byDate[d.Date] = d
	}
	if hf.Year > 0 {
		s.years[hf.Year] = true
	}
	return changed
}

func (s *HolidayService) HasYear(year int) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.years[year]
}

func (s *HolidayService) CachedYears() []int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]int, 0, len(s.years))
	for y := range s.years {
		out = append(out, y)
	}
	sort.Ints(out)
	return out
}

func (s *HolidayService) Lookup(dateStr string) (*HolidayDay, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	d, ok := s.byDate[dateStr]
	if !ok {
		return nil, false
	}
	cp := d
	return &cp, true
}

func (s *HolidayService) SyncYear(ctx context.Context, year int) (bool, error) {
	if year < 2007 || year > 2100 {
		return false, fmt.Errorf("year out of range: %d", year)
	}
	s.mu.Lock()
	if s.syncing[year] {
		s.mu.Unlock()
		return false, nil
	}
	s.syncing[year] = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.syncing, year)
		s.mu.Unlock()
	}()

	var lastErr error
	for _, tpl := range s.urls {
		url := fmt.Sprintf(tpl, year)
		status, body, err := s.fetch(ctx, url, 2<<20)
		if err != nil {
			lastErr = err
			continue
		}
		if status != 200 {
			lastErr = fmt.Errorf("HTTP %d from %s", status, url)
			continue
		}
		var hf HolidayFile
		if err := json.Unmarshal(body, &hf); err != nil {
			lastErr = err
			continue
		}
		if len(hf.Days) == 0 {
			lastErr = errors.New("empty holiday data")
			continue
		}
		if hf.Year == 0 {
			hf.Year = year
		}
		if s.cacheDir != "" {
			if err := os.MkdirAll(s.cacheDir, 0o755); err == nil {
				cachePath := filepath.Join(s.cacheDir, "holidays-"+strconv.Itoa(year)+".json")
				_ = os.WriteFile(cachePath, body, 0o644)
			}
		}
		changed := s.applyFile(hf)
		return changed, nil
	}
	return false, lastErr
}

func (s *HolidayService) SyncAroundNow(ctx context.Context) (bool, error) {
	y := time.Now().Year()
	anyChanged := false
	var firstErr error
	for _, yr := range []int{y, y + 1} {
		changed, err := s.SyncYear(ctx, yr)
		if err != nil && firstErr == nil {
			firstErr = err
		}
		if changed {
			anyChanged = true
		}
	}
	return anyChanged, firstErr
}

func (s *HolidayService) NextCountdown(now time.Time) *CountdownInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()

	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	todayStr := today.Format("2006-01-02")

	// Collect all dates sorted
	keys := make([]string, 0, len(s.byDate))
	for k := range s.byDate {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var note string
	// Find upcoming compensatory workday within 7 days
	for _, k := range keys {
		d := s.byDate[k]
		if d.IsOffDay || k < todayStr {
			continue
		}
		dt, err := time.ParseInLocation("2006-01-02", k, time.Local)
		if err != nil {
			continue
		}
		diff := int(dt.Sub(today).Hours() / 24)
		if diff == 0 {
			note = fmt.Sprintf("今日(%d月%d日)调休上班", dt.Month(), dt.Day())
			break
		}
		if diff > 0 && diff <= 7 {
			note = fmt.Sprintf("%s(%d月%d日)调休上班", relativeDayLabel(today, dt), dt.Month(), dt.Day())
			break
		}
	}

	// If today is an official off-day, compute contiguous range
	if cur, ok := s.byDate[todayStr]; ok && cur.IsOffDay {
		start, end := today, today
		for {
			prev := start.AddDate(0, 0, -1)
			if p, ok := s.byDate[prev.Format("2006-01-02")]; ok && p.IsOffDay && p.Name == cur.Name {
				start = prev
			} else {
				break
			}
		}
		for {
			next := end.AddDate(0, 0, 1)
			if n, ok := s.byDate[next.Format("2006-01-02")]; ok && n.IsOffDay && n.Name == cur.Name {
				end = next
			} else {
				break
			}
		}
		total := int(end.Sub(start).Hours()/24) + 1
		idx := int(today.Sub(start).Hours()/24) + 1
		return &CountdownInfo{
			Kind:            "in_holiday",
			Name:            cur.Name,
			DaysUntil:       0,
			DayIndex:        idx,
			TotalDays:       total,
			StartDate:       start.Format("2006-01-02"),
			EndDate:         end.Format("2006-01-02"),
			NextWorkdayNote: note,
		}
	}

	// Otherwise find the next future off-day
	for _, k := range keys {
		d := s.byDate[k]
		if !d.IsOffDay || k <= todayStr {
			continue
		}
		start, err := time.ParseInLocation("2006-01-02", k, time.Local)
		if err != nil {
			continue
		}
		end := start
		for {
			next := end.AddDate(0, 0, 1)
			if n, ok := s.byDate[next.Format("2006-01-02")]; ok && n.IsOffDay && n.Name == d.Name {
				end = next
			} else {
				break
			}
		}
		daysUntil := int(start.Sub(today).Hours() / 24)
		total := int(end.Sub(start).Hours()/24) + 1
		return &CountdownInfo{
			Kind:            "upcoming",
			Name:            d.Name,
			DaysUntil:       daysUntil,
			TotalDays:       total,
			StartDate:       start.Format("2006-01-02"),
			EndDate:         end.Format("2006-01-02"),
			NextWorkdayNote: note,
		}
	}

	return nil
}

func daysBetween(a, b time.Time) int {
	aUTC := time.Date(a.Year(), a.Month(), a.Day(), 0, 0, 0, 0, time.UTC)
	bUTC := time.Date(b.Year(), b.Month(), b.Day(), 0, 0, 0, 0, time.UTC)
	return int(bUTC.Sub(aUTC) / (24 * time.Hour))
}

func (s *HolidayService) UpcomingHolidays(now time.Time, limit int) []CountdownInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()

	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)

	// Collect all sorted off-days
	keys := make([]string, 0, len(s.byDate))
	for k, d := range s.byDate {
		if d.IsOffDay {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)

	type holBlock struct {
		name  string
		start time.Time
		end   time.Time
	}
	var rawBlocks []holBlock
	for _, k := range keys {
		d := s.byDate[k]
		dt, err := time.ParseInLocation("2006-01-02", k, time.Local)
		if err != nil {
			continue
		}
		if len(rawBlocks) > 0 {
			last := &rawBlocks[len(rawBlocks)-1]
			if last.name == d.Name && daysBetween(last.end, dt) == 1 {
				last.end = dt
				continue
			}
		}
		rawBlocks = append(rawBlocks, holBlock{name: d.Name, start: dt, end: dt})
	}

	var out []CountdownInfo
	var cnyBlockIdx = -1
	var cnyBlockStart, cnyBlockEnd time.Time

	todaySolar := lunarcal.NewSolarFromYmd(today.Year(), int(today.Month()), today.Day())
	baseLY := todaySolar.GetLunar().GetYear()
	var cnyDate time.Time
	for ly := baseLY; ly <= baseLY+1; ly++ {
		cnySol := lunarcal.NewLunarFromYmd(ly, 1, 1).GetSolar()
		cand := time.Date(cnySol.GetYear(), time.Month(cnySol.GetMonth()), cnySol.GetDay(), 0, 0, 0, 0, time.Local)
		if !cand.Before(today) {
			cnyDate = cand
			break
		}
	}
	eveDate := cnyDate.AddDate(0, 0, -1)

	for _, blk := range rawBlocks {
		if blk.end.Before(today) {
			continue
		}
		total := daysBetween(blk.start, blk.end) + 1
		var info CountdownInfo
		if !today.Before(blk.start) && !today.After(blk.end) {
			info = CountdownInfo{
				Kind:      "in_holiday",
				Name:      blk.name,
				DaysUntil: 0,
				DayIndex:  daysBetween(blk.start, today) + 1,
				TotalDays: total,
				StartDate: blk.start.Format("2006-01-02"),
				EndDate:   blk.end.Format("2006-01-02"),
			}
		} else {
			info = CountdownInfo{
				Kind:      "upcoming",
				Name:      blk.name,
				DaysUntil: daysBetween(today, blk.start),
				TotalDays: total,
				StartDate: blk.start.Format("2006-01-02"),
				EndDate:   blk.end.Format("2006-01-02"),
			}
		}
		if blk.name == "春节" && !cnyDate.Before(blk.start) && !cnyDate.After(blk.end) {
			cnyBlockIdx = len(out)
			cnyBlockStart = blk.start
			cnyBlockEnd = blk.end
		}
		out = append(out, info)
	}

	if !cnyDate.IsZero() {
		if cnyBlockIdx >= 0 {
			if today.Before(cnyDate) {
				out[cnyBlockIdx].Kind = "upcoming"
				out[cnyBlockIdx].StartDate = cnyDate.Format("2006-01-02")
				out[cnyBlockIdx].DaysUntil = daysBetween(today, cnyDate)
				out[cnyBlockIdx].DayIndex = 0
				out[cnyBlockIdx].SubNote = "正月初一"
				if !eveDate.Before(today) {
					eveStr := eveDate.Format("2006-01-02")
					if eveDate.Equal(today) {
						out = append(out, CountdownInfo{
							Kind:      "in_holiday",
							Name:      "除夕",
							DaysUntil: 0,
							DayIndex:  1,
							TotalDays: 1,
							StartDate: eveStr,
							EndDate:   eveStr,
							SubNote:   "今日除夕",
						})
					} else {
						subNote := "农历除夕"
						if eveDate.Equal(cnyBlockStart) {
							subNote = "放假首日"
						} else if !eveDate.Before(cnyBlockStart) && !eveDate.After(cnyBlockEnd) {
							subNote = "春节假期"
						}
						out = append(out, CountdownInfo{
							Kind:      "upcoming",
							Name:      "除夕",
							DaysUntil: daysBetween(today, eveDate),
							TotalDays: 0,
							StartDate: eveStr,
							EndDate:   eveStr,
							SubNote:   subNote,
						})
					}
				}
			}
		} else {
			if !eveDate.Before(today) {
				eveStr := eveDate.Format("2006-01-02")
				kind := "upcoming"
				dayIdx := 0
				total := 0
				if eveDate.Equal(today) {
					kind = "in_holiday"
					dayIdx = 1
					total = 1
				}
				out = append(out, CountdownInfo{
					Kind:      kind,
					Name:      "除夕",
					DaysUntil: daysBetween(today, eveDate),
					DayIndex:  dayIdx,
					TotalDays: total,
					StartDate: eveStr,
					EndDate:   eveStr,
					SubNote:   "农历除夕",
				})
			}
			cnyStr := cnyDate.Format("2006-01-02")
			kind := "upcoming"
			dayIdx := 0
			total := 0
			if cnyDate.Equal(today) {
				kind = "in_holiday"
				dayIdx = 1
				total = 1
			}
			out = append(out, CountdownInfo{
				Kind:      kind,
				Name:      "春节",
				DaysUntil: daysBetween(today, cnyDate),
				DayIndex:  dayIdx,
				TotalDays: total,
				StartDate: cnyStr,
				EndDate:   cnyStr,
				SubNote:   "正月初一",
			})
		}
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].DaysUntil != out[j].DaysUntil {
			return out[i].DaysUntil < out[j].DaysUntil
		}
		iIn := out[i].Kind == "in_holiday"
		jIn := out[j].Kind == "in_holiday"
		if iIn != jIn {
			return iIn
		}
		if out[i].Name != out[j].Name {
			if out[i].Name == "除夕" && out[j].Name == "春节" {
				return true
			}
			if out[i].Name == "春节" && out[j].Name == "除夕" {
				return false
			}
		}
		return out[i].StartDate < out[j].StartDate
	})

	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

func relativeDayLabel(today, target time.Time) string {
	weekdays := [...]string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}
	diff := int(target.Sub(today).Hours() / 24)
	switch diff {
	case 0:
		return "今天"
	case 1:
		return "明天"
	case 2:
		return "后天"
	default:
		return weekdays[target.Weekday()]
	}
}
