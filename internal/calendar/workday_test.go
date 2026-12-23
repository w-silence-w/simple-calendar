package calendar

import (
	"testing"
	"time"

	"jianli/internal/store"
)

func TestEvaluateWorkDayModes(t *testing.T) {
	hs := NewHolidayService("")
	cfg := store.DefaultSettings()

	// 2026-12-22 Tuesday -> workday
	tue := time.Date(2026, 12, 22, 10, 0, 0, 0, time.Local)
	if st := EvaluateWorkDay(tue, cfg, hs); !st.IsWorkday {
		t.Fatalf("expected Tuesday workday: %+v", st)
	}

	// 2027-01-01 Friday -> statutory holiday off-day
	ny := time.Date(2027, 1, 1, 10, 0, 0, 0, time.Local)
	if st := EvaluateWorkDay(ny, cfg, hs); st.IsWorkday {
		t.Fatalf("expected 2027-01-01 holiday rest: %+v", st)
	}

	// 大小周: anchor 2026-12-21 is 大周 (Sat 2026-12-26 rests)
	cfg.WorkRestMode = "alt"
	cfg.WorkAltBigWeekAnchor = "2026-12-21"
	cfg.WorkSingleRestDay = 7 // Sun
	bigSat := time.Date(2026, 12, 26, 10, 0, 0, 0, time.Local)
	if st := EvaluateWorkDay(bigSat, cfg, hs); st.IsWorkday || !st.IsBigWeek {
		t.Fatalf("expected big week Saturday rest: %+v", st)
	}
	// Next week Sat 2027-01-02 is 小周, wait it's 元旦 holiday so disable holiday override to test pure 小周
	cfg.WorkRespectHolidays = false
	smallSat := time.Date(2027, 1, 2, 10, 0, 0, 0, time.Local)
	if st := EvaluateWorkDay(smallSat, cfg, hs); !st.IsWorkday || st.IsBigWeek {
		t.Fatalf("expected small week Saturday workday: %+v", st)
	}
	smallSun := time.Date(2027, 1, 3, 10, 0, 0, 0, time.Local)
	if st := EvaluateWorkDay(smallSun, cfg, hs); st.IsWorkday {
		t.Fatalf("expected small week Sunday rest: %+v", st)
	}

	// Single rest (rest Wednesday = 3)
	cfg.WorkRestMode = "single"
	cfg.WorkSingleRestDay = 3
	if st := EvaluateWorkDay(tue, cfg, hs); !st.IsWorkday {
		t.Fatalf("expected Tue work in single-rest Wed: %+v", st)
	}
	wed := time.Date(2026, 12, 23, 10, 0, 0, 0, time.Local)
	if st := EvaluateWorkDay(wed, cfg, hs); st.IsWorkday {
		t.Fatalf("expected Wed rest in single-rest Wed: %+v", st)
	}

	// Custom rest days (Mon=1, Fri=5)
	cfg.WorkRestMode = "custom"
	cfg.WorkCustomRestDays = []int{1, 5}
	mon := time.Date(2026, 12, 21, 10, 0, 0, 0, time.Local)
	if st := EvaluateWorkDay(mon, cfg, hs); st.IsWorkday {
		t.Fatalf("expected Mon rest in custom mode: %+v", st)
	}
}

func TestEvaluateCountdownsYearly(t *testing.T) {
	now := time.Date(2026, 12, 22, 15, 0, 0, 0, time.Local)
	items := []store.CountdownItem{
		{ID: "1", Name: "过去纪念日", Date: "2026-06-01", Yearly: true},
		{ID: "2", Name: "置顶发薪", Date: "2026-12-30", Yearly: false, Pinned: true},
		{ID: "3", Name: "已过期事件", Date: "2026-12-01", Yearly: false},
	}
	views := EvaluateCountdowns(items, now)
	if len(views) != 3 {
		t.Fatalf("expected 3 views, got %d", len(views))
	}
	if views[0].ID != "2" || views[0].DaysUntil != 8 {
		t.Fatalf("expected pinned item first with 8 days, got %+v", views[0])
	}
	if views[1].ID != "1" || views[1].TargetDate != "2027-06-01" || views[1].IsPast {
		t.Fatalf("expected yearly rollover to 2027-06-01, got %+v", views[1])
	}
	if views[2].ID != "3" || !views[2].IsPast {
		t.Fatalf("expected expired event last with IsPast=true, got %+v", views[2])
	}
}
