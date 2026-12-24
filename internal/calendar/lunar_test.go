package calendar

import (
	"testing"
	"time"
)

func TestLunarAndMonthGrid(t *testing.T) {
	hs := NewHolidayService("")
	today := time.Date(2026, 12, 22, 14, 30, 0, 0, time.Local)

	mv := BuildMonth(2026, 12, today, hs, nil, nil)
	if len(mv.Days) != 35 {
		t.Fatalf("expected 35 cells (5 rows) for 2026-12, got %d", len(mv.Days))
	}
	if mv.Days[0].Weekday != 1 {
		t.Fatalf("expected Monday-first grid, got weekday %d", mv.Days[0].Weekday)
	}
	// 2026-12-01 is Tuesday, so cell 0 is 2026-11-30 and last cell is 2027-01-03
	if mv.Days[0].Date != "2026-11-30" {
		t.Fatalf("expected first cell 2026-11-30, got %s", mv.Days[0].Date)
	}
	if mv.Days[len(mv.Days)-1].Date != "2027-01-03" {
		t.Fatalf("expected last cell 2027-01-03, got %s", mv.Days[len(mv.Days)-1].Date)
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
	if dec22.Almanac == nil {
		t.Fatal("expected Almanac to be populated for 2026-12-22")
	}
	if dec22.Almanac.GanZhiMonth == "" || dec22.Almanac.GanZhiDay == "" {
		t.Fatalf("expected ganZhiMonth/ganZhiDay, got %+v", dec22.Almanac)
	}
	if len(dec22.Almanac.Yi) == 0 || len(dec22.Almanac.Ji) == 0 {
		t.Fatalf("expected Yi and Ji items, got yi=%v ji=%v", dec22.Almanac.Yi, dec22.Almanac.Ji)
	}
	if dec22.Almanac.Chong == "" || dec22.Almanac.Sha == "" || dec22.Almanac.NaYin == "" || dec22.Almanac.ZhiXing == "" || dec22.Almanac.TianShen == "" {
		t.Fatalf("expected chong/sha/naYin/zhiXing/tianShen, got %+v", dec22.Almanac)
	}
	if dec22.Almanac.PosXi == "" || dec22.Almanac.PosCai == "" || dec22.Almanac.PosFu == "" {
		t.Fatalf("expected directional positions, got %+v", dec22.Almanac)
	}
	if dec22.Almanac.XingZuo != "摩羯座" {
		t.Fatalf("expected XingZuo 摩羯座 for 2026-12-22, got %q", dec22.Almanac.XingZuo)
	}
	if dec22.Almanac.ShuJiu == "" {
		t.Fatalf("expected ShuJiu on winter solstice 2026-12-22, got empty")
	}
	if len(dec22.Almanac.ShiChen) != 12 {
		t.Fatalf("expected 12 shiChen entries, got %d", len(dec22.Almanac.ShiChen))
	}
	if dec22.Almanac.ShiChen[0].Zhi != "子" || dec22.Almanac.ShiChen[11].Zhi != "亥" {
		t.Fatalf("unexpected shiChen order: first=%q last=%q", dec22.Almanac.ShiChen[0].Zhi, dec22.Almanac.ShiChen[11].Zhi)
	}
	for i, sc := range dec22.Almanac.ShiChen {
		if sc.GanZhi == "" || sc.TianShen == "" || (sc.Luck != "吉" && sc.Luck != "凶") {
			t.Fatalf("invalid shiChen[%d]: %+v", i, sc)
		}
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

	// 4-week February (2027-02) pads to minimum 5 rows (35 cells) to avoid stretched cell height
	feb27 := BuildMonth(2027, 2, today, hs, nil, nil)
	if len(feb27.Days) != 35 {
		t.Fatalf("expected 35 cells (5 rows) for 2027-02, got %d", len(feb27.Days))
	}
	if feb27.Days[0].Date != "2027-02-01" || feb27.Days[34].Date != "2027-03-07" {
		t.Fatalf("unexpected 2027-02 range: %s .. %s", feb27.Days[0].Date, feb27.Days[34].Date)
	}
	for i, d := range feb27.Days {
		wantIn := i < 28
		if d.InMonth != wantIn {
			t.Fatalf("cell %d (%s): expected InMonth=%v, got %v", i, d.Date, wantIn, d.InMonth)
		}
	}

	// 6-week month: 2026-03 starts on Sunday (offset=6) and has 31 days
	mar26 := BuildMonth(2026, 3, today, hs, nil, nil)
	if len(mar26.Days) != 42 {
		t.Fatalf("expected 42 cells (6 rows) for 2026-03, got %d", len(mar26.Days))
	}
	if mar26.Days[0].Date != "2026-02-23" || mar26.Days[41].Date != "2026-04-05" {
		t.Fatalf("unexpected 2026-03 range: %s .. %s", mar26.Days[0].Date, mar26.Days[41].Date)
	}
}
