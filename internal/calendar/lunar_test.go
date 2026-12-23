package calendar

import (
	"testing"
	"time"
)

func TestLunarAndMonthGrid(t *testing.T) {
	hs := NewHolidayService("")
	today := time.Date(2026, 12, 22, 14, 30, 0, 0, time.Local)

	mv := BuildMonth(2026, 12, today, hs, nil, nil)
	if len(mv.Days) != 42 {
		t.Fatalf("expected 42 cells, got %d", len(mv.Days))
	}
	if mv.Days[0].Weekday != 1 {
		t.Fatalf("expected Monday-first grid, got weekday %d", mv.Days[0].Weekday)
	}
	// 2026-12-01 is Tuesday, so cell 0 is 2026-11-30
	if mv.Days[0].Date != "2026-11-30" {
		t.Fatalf("expected first cell 2026-11-30, got %s", mv.Days[0].Date)
	}

	var dec22, jan01 *DayView
	for i := range mv.Days {
		switch mv.Days[i].Date {
		case "2026-12-22":
			dec22 = &mv.Days[i]
		case "2027-01-01":
			jan01 = &mv.Days[i]
		}
	}
	if dec22 == nil {
		t.Fatal("missing 2026-12-22 in grid")
	}
	if !dec22.IsToday {
		t.Fatal("expected 2026-12-22 to be marked today")
	}
	if dec22.LunarMonth != "冬月" || dec22.LunarDay != "十四" {
		t.Fatalf("unexpected lunar date for 2026-12-22: %s %s", dec22.LunarMonth, dec22.LunarDay)
	}
	if dec22.JieQi != "冬至" || dec22.Label != "冬至" || dec22.LabelKind != "jieqi" {
		t.Fatalf("unexpected jieqi for 2026-12-22: jieqi=%q label=%q kind=%q", dec22.JieQi, dec22.Label, dec22.LabelKind)
	}

	if jan01 == nil {
		t.Fatal("missing 2027-01-01 in 2026-12 grid")
	}
	if jan01.Holiday == nil || !jan01.Holiday.IsOffDay || jan01.Holiday.Name != "元旦" {
		t.Fatalf("expected 2027-01-01 to be 元旦 off-day, got %+v", jan01.Holiday)
	}
	if jan01.InMonth {
		t.Fatal("expected 2027-01-01 InMonth=false for Dec 2026")
	}
}
