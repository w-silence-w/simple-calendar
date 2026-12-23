//go:build windows

package win32

import (
	"strings"
	"testing"
)

func TestClockPresetMapping(t *testing.T) {
	cases := []struct {
		preset string
		fmt    string
		ok     bool
	}{
		{"weekday", ClockFmtWeekday, true},
		{" COMPACT ", ClockFmtCompact, true},
		{"cn", ClockFmtCN, true},
		{"default", "", false},
		{"unknown", "", false},
	}
	for _, tc := range cases {
		got, ok := PresetFormat(tc.preset)
		if ok != tc.ok || got != tc.fmt {
			t.Fatalf("PresetFormat(%q) = (%q, %v), want (%q, %v)", tc.preset, got, ok, tc.fmt, tc.ok)
		}
	}

	if got := DetectClockPreset(ClockFmtWeekday); got != ClockPresetWeekday {
		t.Fatalf("DetectClockPreset weekday = %q", got)
	}
	if got := DetectClockPreset(ClockFmtCompact); got != ClockPresetCompact {
		t.Fatalf("DetectClockPreset compact = %q", got)
	}
	if got := DetectClockPreset(ClockFmtCN); got != ClockPresetCN {
		t.Fatalf("DetectClockPreset cn = %q", got)
	}
	if got := DetectClockPreset("yyyy/M/d"); got != ClockPresetDefault {
		t.Fatalf("DetectClockPreset custom/original = %q", got)
	}

	if !IsCustomClockFormat(ClockFmtCN) {
		t.Fatal("expected IsCustomClockFormat(ClockFmtCN) == true")
	}
	if IsCustomClockFormat("yyyy/M/d") {
		t.Fatal("expected IsCustomClockFormat(yyyy/M/d) == false")
	}

	if got := ResolveRestoreShortDate(""); got != ClockFmtFallback {
		t.Fatalf("ResolveRestoreShortDate empty = %q, want %q", got, ClockFmtFallback)
	}
	if got := ResolveRestoreShortDate(ClockFmtWeekday); got != ClockFmtFallback {
		t.Fatalf("ResolveRestoreShortDate custom = %q, want %q", got, ClockFmtFallback)
	}
	if got := ResolveRestoreShortDate(" yyyy/M/d "); got != "yyyy/M/d" {
		t.Fatalf("ResolveRestoreShortDate saved = %q, want yyyy/M/d", got)
	}
}

func TestFormatDatePreviewReadOnly(t *testing.T) {
	weekday := FormatDatePreview(ClockFmtWeekday)
	if weekday == "" || !strings.Contains(weekday, "-") || !strings.Contains(weekday, " ") {
		t.Fatalf("unexpected weekday preview: %q", weekday)
	}
	compact := FormatDatePreview(ClockFmtCompact)
	if compact == "" || !strings.Contains(compact, "-") || !strings.Contains(compact, " ") {
		t.Fatalf("unexpected compact preview: %q", compact)
	}
	cn := FormatDatePreview(ClockFmtCN)
	if cn == "" || !strings.Contains(cn, "月") || !strings.Contains(cn, "日") {
		t.Fatalf("unexpected cn preview: %q", cn)
	}
	t.Logf("previews: weekday=%q compact=%q cn=%q", weekday, compact, cn)
}

func TestTaskbarSecondsReadOnly(t *testing.T) {
	info := GetClockFormatInfo("")
	wantLive := SupportsLiveTaskbarSeconds()
	if info.SecondsLiveSupported != wantLive {
		t.Fatalf("SecondsLiveSupported = %v, want %v", info.SecondsLiveSupported, wantLive)
	}
	t.Logf("taskbar seconds: showSeconds=%v liveSupported=%v", info.ShowSeconds, info.SecondsLiveSupported)
}
