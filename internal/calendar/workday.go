package calendar

import (
	"sort"
	"time"

	"jianli/internal/store"
)

type WorkDayStatus struct {
	Enabled   bool   `json:"enabled"`
	IsWorkday bool   `json:"isWorkday"`
	WorkStart string `json:"workStart"`
	WorkEnd   string `json:"workEnd"`
	Reason    string `json:"reason"`
	IsBigWeek bool   `json:"isBigWeek"`
}

func mondayOf(t time.Time) time.Time {
	d := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
	offset := (int(d.Weekday()) + 6) % 7 // Mon=0..Sun=6
	return d.AddDate(0, 0, -offset)
}

func isoWeekday(t time.Time) int {
	return (int(t.Weekday())+6)%7 + 1 // Mon=1..Sun=7
}

func isBigWeek(date time.Time, anchorStr string) bool {
	anchor, err := time.ParseInLocation("2006-01-02", anchorStr, date.Location())
	if err != nil {
		return true
	}
	mDate := mondayOf(date)
	mAnchor := mondayOf(anchor)
	days := int(mDate.Sub(mAnchor).Hours() / 24)
	weeks := days / 7
	if days < 0 && days%7 != 0 {
		weeks--
	}
	mod := weeks % 2
	if mod < 0 {
		mod += 2
	}
	return mod == 0
}

// EvaluateWorkDay determines whether date is a workday under the user's rest schedule
// (double / single / alternating 大周·小周 / custom rest days) and optional statutory holiday overrides.
func EvaluateWorkDay(date time.Time, cfg store.Settings, holidays *HolidayService) WorkDayStatus {
	big := isBigWeek(date, cfg.WorkAltBigWeekAnchor)
	st := WorkDayStatus{
		Enabled:   cfg.WorkEnabled,
		WorkStart: cfg.WorkStart,
		WorkEnd:   cfg.WorkEnd,
		IsBigWeek: big,
	}
	if !cfg.WorkEnabled {
		st.IsWorkday = false
		st.Reason = "已关闭"
		return st
	}

	dateStr := date.Format("2006-01-02")
	if cfg.WorkRespectHolidays && holidays != nil {
		if h, ok := holidays.Lookup(dateStr); ok {
			if h.IsOffDay {
				st.IsWorkday = false
				st.Reason = h.Name + "放假"
				return st
			}
			st.IsWorkday = true
			st.Reason = h.Name + "调休"
			return st
		}
	}

	wd := isoWeekday(date)
	switch cfg.WorkRestMode {
	case "single":
		rest := cfg.WorkSingleRestDay
		if rest < 1 || rest > 7 {
			rest = 7
		}
		if wd == rest {
			st.IsWorkday = false
			st.Reason = "单休"
		} else {
			st.IsWorkday = true
			st.Reason = "工作日"
		}
	case "alt":
		rest := cfg.WorkSingleRestDay
		if rest < 1 || rest > 7 {
			rest = 7
		}
		if big {
			if wd == 6 || wd == 7 {
				st.IsWorkday = false
				st.Reason = "大周双休"
			} else {
				st.IsWorkday = true
				st.Reason = "大周工作日"
			}
		} else {
			if wd == rest {
				st.IsWorkday = false
				st.Reason = "小周单休"
			} else {
				st.IsWorkday = true
				st.Reason = "小周上班"
			}
		}
	case "custom":
		isRest := false
		for _, r := range cfg.WorkCustomRestDays {
			if r == wd {
				isRest = true
				break
			}
		}
		if isRest {
			st.IsWorkday = false
			st.Reason = "休息日"
		} else {
			st.IsWorkday = true
			st.Reason = "工作日"
		}
	default: // "double"
		if wd == 6 || wd == 7 {
			st.IsWorkday = false
			st.Reason = "周末休息"
		} else {
			st.IsWorkday = true
			st.Reason = "工作日"
		}
	}
	return st
}

type CountdownView struct {
	store.CountdownItem
	TargetDate string `json:"targetDate"`
	DaysUntil  int    `json:"daysUntil"`
	IsPast     bool   `json:"isPast"`
}

func safeYearlyDate(year int, month time.Month, day int, loc *time.Location) time.Time {
	if month == time.February && day == 29 {
		cand := time.Date(year, time.February, 29, 0, 0, 0, 0, loc)
		if cand.Month() != time.February {
			return time.Date(year, time.February, 28, 0, 0, 0, 0, loc)
		}
		return cand
	}
	return time.Date(year, month, day, 0, 0, 0, 0, loc)
}

func EvaluateCountdowns(items []store.CountdownItem, now time.Time) []CountdownView {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	out := make([]CountdownView, 0, len(items))
	for _, it := range items {
		orig, err := time.ParseInLocation("2006-01-02", it.Date, now.Location())
		if err != nil {
			continue
		}
		target := orig
		if it.Yearly {
			cand := safeYearlyDate(today.Year(), orig.Month(), orig.Day(), now.Location())
			if cand.Before(today) {
				cand = safeYearlyDate(today.Year()+1, orig.Month(), orig.Day(), now.Location())
			}
			target = cand
		}
		days := int(target.Sub(today).Hours() / 24)
		out = append(out, CountdownView{
			CountdownItem: it,
			TargetDate:    target.Format("2006-01-02"),
			DaysUntil:     days,
			IsPast:        days < 0,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Pinned != out[j].Pinned {
			return out[i].Pinned
		}
		if out[i].IsPast != out[j].IsPast {
			return !out[i].IsPast
		}
		if !out[i].IsPast {
			return out[i].DaysUntil < out[j].DaysUntil
		}
		return out[i].DaysUntil > out[j].DaysUntil
	})
	return out
}
