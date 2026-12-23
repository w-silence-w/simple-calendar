package store

import (
	"errors"
	"os"
	"testing"
	"time"
)

func TestStoreSettingsAndPersistence(t *testing.T) {
	dir := t.TempDir()
	st, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	def := st.GetSettings()
	if def.Theme != "system" || def.AccentColor != "system" || !def.TakeoverTaskbarClock || !def.EnableHotkey || !def.ShowCountdown {
		t.Fatalf("unexpected default settings: %+v", def)
	}

	updated := def
	updated.Theme = "light"
	updated.AccentColor = "teal"
	updated.Pinned = true
	updated.ShowCountdown = false
	updated.TaskbarClockOrigDate = " yyyy/M/d "
	updated.AutoTimeSync = true
	if _, err := st.UpdateSettings(updated); err != nil {
		t.Fatalf("UpdateSettings failed: %v", err)
	}

	// Reload from disk
	st2, err := NewStore(dir)
	if err != nil {
		t.Fatalf("reload NewStore failed: %v", err)
	}
	got := st2.GetSettings()
	if got.Theme != "light" || got.AccentColor != "teal" || !got.Pinned || got.ShowCountdown || got.TaskbarClockOrigDate != "yyyy/M/d" || !got.AutoTimeSync {
		t.Fatalf("settings not persisted: %+v", got)
	}

	// Custom hex accent color normalizes to lowercase; invalid hex falls back to system
	got.AccentColor = " #E11D48 "
	savedHex, err := st2.UpdateSettings(got)
	if err != nil {
		t.Fatalf("UpdateSettings custom hex failed: %v", err)
	}
	if savedHex.AccentColor != "#e11d48" {
		t.Fatalf("expected #e11d48, got %q", savedHex.AccentColor)
	}
	savedHex.AccentColor = "#zzzzzz"
	savedBad, err := st2.UpdateSettings(savedHex)
	if err != nil {
		t.Fatalf("UpdateSettings bad hex failed: %v", err)
	}
	if savedBad.AccentColor != "system" {
		t.Fatalf("expected fallback 'system' for invalid hex, got %q", savedBad.AccentColor)
	}
}

func TestStoreTodoCRUD(t *testing.T) {
	dir := t.TempDir()
	st, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}

	t1, err := st.AddTodo("2026-12-22", "买冬至饺子", "18:30")
	if err != nil {
		t.Fatalf("AddTodo failed: %v", err)
	}
	t2, err := st.AddTodo("2026-12-22", "整理年终总结", "")
	if err != nil {
		t.Fatalf("AddTodo failed: %v", err)
	}
	if _, err := st.AddTodo("2026-12-23", "交报告", ""); err != nil {
		t.Fatalf("AddTodo failed: %v", err)
	}

	// Validation
	if _, err := st.AddTodo("bad-date", "x", ""); err == nil {
		t.Fatal("expected error for invalid date")
	}
	if _, err := st.AddTodo("2026-12-22", "  ", ""); err == nil {
		t.Fatal("expected error for empty text")
	}

	// Patch done
	done := true
	newText := "买三鲜饺子"
	u, err := st.UpdateTodo(t1.ID, TodoPatch{Done: &done, Text: &newText})
	if err != nil {
		t.Fatalf("UpdateTodo failed: %v", err)
	}
	if !u.Done || u.Text != newText {
		t.Fatalf("unexpected updated todo: %+v", u)
	}

	// Active todo should sort before completed todo
	day := st.ListTodosByDate("2026-12-22")
	if len(day) != 2 || day[0].ID != t2.ID || day[1].ID != t1.ID {
		t.Fatalf("unexpected sort order: %+v", day)
	}

	// Delete
	if err := st.DeleteTodo(t1.ID); err != nil {
		t.Fatalf("DeleteTodo failed: %v", err)
	}
	if err := st.DeleteTodo(t1.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	ranged := st.ListTodosByRange("2026-12-22", "2026-12-23")
	if len(ranged["2026-12-22"]) != 1 || len(ranged["2026-12-23"]) != 1 {
		t.Fatalf("unexpected range result: %+v", ranged)
	}
}

func TestStoreSubscriptionCRUD(t *testing.T) {
	dir := t.TempDir()
	st, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	now := time.Now()
	sub, err := st.AddSubscription(Subscription{
		Name:       "世界杯赛程",
		URL:        "https://example.com/wc.ics",
		Color:      "#22C55E",
		Enabled:    true,
		LastSync:   &now,
		EventCount: 10,
	})
	if err != nil {
		t.Fatalf("AddSubscription failed: %v", err)
	}
	if err := os.WriteFile(st.CachePath("ics-"+sub.ID+".json"), []byte("[]"), 0o644); err != nil {
		t.Fatalf("write cache failed: %v", err)
	}

	enabled := false
	updated, err := st.UpdateSubscription(sub.ID, func(s *Subscription) error {
		s.Enabled = enabled
		return nil
	})
	if err != nil {
		t.Fatalf("UpdateSubscription failed: %v", err)
	}
	if updated.Enabled {
		t.Fatal("expected subscription disabled")
	}

	if err := st.DeleteSubscription(sub.ID); err != nil {
		t.Fatalf("DeleteSubscription failed: %v", err)
	}
	if _, err := os.Stat(st.CachePath("ics-" + sub.ID + ".json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("expected cache file removed on delete")
	}
}

func TestStoreCountdownCRUDAndPinExclusivity(t *testing.T) {
	st, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	c1, err := st.AddCountdown("发薪日", "2026-12-30", "#22c55e", false, true)
	if err != nil {
		t.Fatalf("AddCountdown c1 failed: %v", err)
	}
	c2, err := st.AddCountdown("生日", "2027-05-10", "#ec4899", true, true)
	if err != nil {
		t.Fatalf("AddCountdown c2 failed: %v", err)
	}
	list := st.ListCountdowns()
	if len(list) != 2 {
		t.Fatalf("expected 2 countdowns, got %d", len(list))
	}
	for _, it := range list {
		if it.ID == c1.ID && it.Pinned {
			t.Fatal("expected c1 unpinned when c2 pinned")
		}
		if it.ID == c2.ID && !it.Pinned {
			t.Fatal("expected c2 pinned")
		}
	}
	if err := st.DeleteCountdown(c1.ID); err != nil {
		t.Fatalf("DeleteCountdown failed: %v", err)
	}
	if len(st.ListCountdowns()) != 1 {
		t.Fatal("expected 1 countdown remaining")
	}
}
