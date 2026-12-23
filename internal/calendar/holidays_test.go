package calendar

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestHolidayEmbeddedAndCountdown(t *testing.T) {
	hs := NewHolidayService("")
	if !hs.HasYear(2026) || !hs.HasYear(2027) {
		t.Fatalf("expected embedded 2026 and 2027 years, got %v", hs.CachedYears())
	}

	cd := hs.NextCountdown(time.Date(2026, 12, 22, 9, 0, 0, 0, time.Local))
	if cd == nil {
		t.Fatal("expected countdown info")
	}
	if cd.Kind != "upcoming" || cd.Name != "元旦" || cd.DaysUntil != 10 || cd.StartDate != "2027-01-01" {
		t.Fatalf("unexpected countdown: %+v", cd)
	}

	cdIn := hs.NextCountdown(time.Date(2027, 1, 1, 12, 0, 0, 0, time.Local))
	if cdIn == nil || cdIn.Kind != "in_holiday" || cdIn.Name != "元旦" || cdIn.DayIndex != 1 {
		t.Fatalf("unexpected in-holiday countdown: %+v", cdIn)
	}
}

func TestHolidaySyncAndCache(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"year":2028,"days":[{"name":"元旦","date":"2028-01-01","isOffDay":true}]}`))
	}))
	defer srv.Close()

	cacheDir := t.TempDir()
	hs := NewHolidayService(cacheDir)
	hs.urls = []string{srv.URL + "/%d.json"}

	changed, err := hs.SyncYear(context.Background(), 2028)
	if err != nil {
		t.Fatalf("SyncYear failed: %v", err)
	}
	if !changed {
		t.Fatal("expected changed=true for new year")
	}
	if h, ok := hs.Lookup("2028-01-01"); !ok || !h.IsOffDay {
		t.Fatalf("expected 2028-01-01 loaded, got %+v %v", h, ok)
	}
	if _, err := os.Stat(filepath.Join(cacheDir, "holidays-2028.json")); err != nil {
		t.Fatalf("expected cached file: %v", err)
	}

	// Reload from cache
	hs2 := NewHolidayService(cacheDir)
	if !hs2.HasYear(2028) {
		t.Fatal("expected reloaded service to include cached 2028")
	}
}

func TestUpcomingHolidaysIncludesEveAndSpringFestival(t *testing.T) {
	hs := NewHolidayService("")

	// 2026-12-22: expect 元旦, 除夕 (2027-02-05, 放假首日), 春节 (2027-02-06, 正月初一, 9天), 清明节, 劳动节, 端午节
	list := hs.UpcomingHolidays(time.Date(2026, 12, 22, 9, 0, 0, 0, time.Local), 6)
	if len(list) != 6 {
		t.Fatalf("expected 6 upcoming holidays, got %d: %+v", len(list), list)
	}
	if list[0].Name != "元旦" || list[0].DaysUntil != 10 || list[0].TotalDays != 3 {
		t.Fatalf("unexpected list[0]: %+v", list[0])
	}
	if list[1].Name != "除夕" || list[1].StartDate != "2027-02-05" || list[1].DaysUntil != 45 || list[1].SubNote != "放假首日" {
		t.Fatalf("unexpected list[1]: %+v", list[1])
	}
	if list[2].Name != "春节" || list[2].StartDate != "2027-02-06" || list[2].DaysUntil != 46 || list[2].TotalDays != 9 || list[2].SubNote != "正月初一" {
		t.Fatalf("unexpected list[2]: %+v", list[2])
	}
	if list[3].Name != "清明节" || list[4].Name != "劳动节" || list[5].Name != "端午节" {
		t.Fatalf("unexpected tail holidays: %+v", list[3:])
	}

	// On 除夕 (2027-02-05)
	eveList := hs.UpcomingHolidays(time.Date(2027, 2, 5, 10, 0, 0, 0, time.Local), 4)
	if len(eveList) < 2 || eveList[0].Name != "除夕" || eveList[0].Kind != "in_holiday" || eveList[0].DaysUntil != 0 {
		t.Fatalf("unexpected eve day item[0]: %+v", eveList)
	}
	if eveList[1].Name != "春节" || eveList[1].Kind != "upcoming" || eveList[1].DaysUntil != 1 {
		t.Fatalf("unexpected eve day item[1]: %+v", eveList[1])
	}

	// On 正月初一 (2027-02-06): keep statutory Spring Festival in_holiday (day 2/9), no past 除夕
	cnyList := hs.UpcomingHolidays(time.Date(2027, 2, 6, 10, 0, 0, 0, time.Local), 4)
	if len(cnyList) == 0 || cnyList[0].Name != "春节" || cnyList[0].Kind != "in_holiday" || cnyList[0].DayIndex != 2 || cnyList[0].TotalDays != 9 {
		t.Fatalf("unexpected CNY day item[0]: %+v", cnyList)
	}
	for _, it := range cnyList {
		if it.Name == "除夕" {
			t.Fatalf("did not expect past 除夕 on 正月初一: %+v", cnyList)
		}
	}

	// Late 2027 without 2028 JSON embedded: still computes 2028 除夕 and 春节 via lunar-go
	lateList := hs.UpcomingHolidays(time.Date(2027, 11, 15, 10, 0, 0, 0, time.Local), 4)
	var sawEve, sawCNY bool
	for _, it := range lateList {
		if it.Name == "除夕" && it.StartDate == "2028-01-25" {
			sawEve = true
		}
		if it.Name == "春节" && it.StartDate == "2028-01-26" {
			sawCNY = true
		}
	}
	if !sawEve || !sawCNY {
		t.Fatalf("expected 2028 lunar 除夕/春节 fallback, got %+v", lateList)
	}
}
