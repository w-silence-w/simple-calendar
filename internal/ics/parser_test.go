package ics

import (
	"strings"
	"testing"
	"time"

	"jianli/internal/calendar"
)

func TestParseWorldCupAndFeatures(t *testing.T) {
	shanghai := time.FixedZone("Asia/Shanghai", 8*3600)
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, shanghai)

	sample := strings.Join([]string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"PRODID:-//Test//WorldCup//EN",
		"BEGIN:VEVENT",
		"UID:wc-open",
		"DTSTART:20260611T190000Z",
		"DTEND:20260611T210000Z",
		"SUMMARY:世界杯揭幕战：墨西哥 vs 南非\\, 墨西哥城",
		"DESCRIPTION:揭幕战直播",
		" 记得调好闹钟\\n带零食",
		"LOCATION:阿兹特克体育场",
		"END:VEVENT",
		"BEGIN:VEVENT",
		"UID:wc-ny",
		"DTSTART;TZID=America/New_York:20260719T150000",
		"DURATION:PT2H",
		"SUMMARY:世界杯决赛",
		"END:VEVENT",
		"BEGIN:VEVENT",
		"UID:all-day-multi",
		"DTSTART;VALUE=DATE:20261224",
		"DTEND;VALUE=DATE:20261227",
		"SUMMARY:圣诞假期出游",
		"END:VEVENT",
		"BEGIN:VEVENT",
		"UID:cancelled-evt",
		"DTSTART:20261225T100000Z",
		"STATUS:CANCELLED",
		"SUMMARY:已取消比赛",
		"END:VEVENT",
		"BEGIN:VEVENT",
		"UID:weekly-evt",
		"DTSTART;TZID=Asia/Shanghai:20261221T200000",
		"DTEND;TZID=Asia/Shanghai:20261221T210000",
		"RRULE:FREQ=WEEKLY;COUNT=3",
		"EXDATE;TZID=Asia/Shanghai:20261228T200000",
		"SUMMARY:每周踢球",
		"END:VEVENT",
		"END:VCALENDAR",
	}, "\r\n")

	events, err := ParseInLocation(sample, now, shanghai)
	if err != nil {
		t.Fatalf("ParseInLocation failed: %v", err)
	}

	// Expect:
	// 1. wc-open: 2026-06-12 03:00 - 05:00 Asia/Shanghai
	// 2. wc-ny: 2026-07-19 15:00 EDT (-04:00) -> 2026-07-20 03:00 - 05:00 Asia/Shanghai
	// 3. weekly-evt: 2026-12-21, 2027-01-04 (2026-12-28 excluded by EXDATE)
	// 4. all-day-multi: 2026-12-24..2026-12-26 inclusive
	// cancelled-evt skipped
	if len(events) != 5 {
		t.Fatalf("expected 5 parsed events, got %d: %+v", len(events), events)
	}

	var openEvt, nyEvt, multiEvt *CachedEvent
	var weeklyDates []string
	for i := range events {
		e := &events[i]
		switch {
		case strings.HasPrefix(e.Title, "世界杯揭幕战"):
			openEvt = e
		case e.Title == "世界杯决赛":
			nyEvt = e
		case e.Title == "圣诞假期出游":
			multiEvt = e
		case e.Title == "每周踢球":
			weeklyDates = append(weeklyDates, e.StartDate)
		case e.Title == "已取消比赛":
			t.Fatal("cancelled event should have been skipped")
		}
	}

	if openEvt == nil || openEvt.StartDate != "2026-06-12" || openEvt.StartTime != "03:00" || openEvt.EndTime != "05:00" {
		t.Fatalf("unexpected UTC->Shanghai conversion: %+v", openEvt)
	}
	if !strings.Contains(openEvt.Description, "记得调好闹钟\n带零食") {
		t.Fatalf("line unfolding/unescaping failed: %q", openEvt.Description)
	}
	if !strings.Contains(openEvt.Title, ", 墨西哥城") {
		t.Fatalf("comma unescape failed: %q", openEvt.Title)
	}

	if nyEvt == nil || nyEvt.StartDate != "2026-07-20" || nyEvt.StartTime != "03:00" || nyEvt.EndTime != "05:00" {
		t.Fatalf("unexpected NY->Shanghai conversion: %+v", nyEvt)
	}

	if multiEvt == nil || !multiEvt.AllDay || multiEvt.StartDate != "2026-12-24" || multiEvt.EndDate != "2026-12-26" {
		t.Fatalf("unexpected multi-day all-day event: %+v", multiEvt)
	}

	if len(weeklyDates) != 2 || weeklyDates[0] != "2026-12-21" || weeklyDates[1] != "2027-01-04" {
		t.Fatalf("unexpected RRULE/EXDATE dates: %v", weeklyDates)
	}

	// Verify ExpandToDates for multi-day event
	dst := make(map[string][]calendar.EventView)
	ExpandToDates("假期", "s1", "#fff", []CachedEvent{*multiEvt}, "2026-12-01", "2026-12-31", dst)
	for _, d := range []string{"2026-12-24", "2026-12-25", "2026-12-26"} {
		if len(dst[d]) != 1 || !dst[d][0].MultiDay {
			t.Fatalf("expected multi-day event on %s, got %+v", d, dst[d])
		}
	}
	if len(dst["2026-12-27"]) != 0 {
		t.Fatalf("exclusive DTEND should not spill onto 2026-12-27")
	}
}
