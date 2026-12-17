package scheduler

import (
	"testing"
	"time"
)

func TestNextRun(t *testing.T) {
	loc := time.Local
	now := time.Date(2026, 12, 17, 10, 30, 0, 0, loc)

	daily, err := NextRun("daily", "02:00", 0, 24, now)
	if err != nil {
		t.Fatal(err)
	}
	wantDaily := time.Date(2026, 12, 18, 2, 0, 0, 0, loc)
	if !daily.Equal(wantDaily) {
		t.Fatalf("daily next = %v, want %v", daily, wantDaily)
	}

	dailySameDay, _ := NextRun("daily", "18:00", 0, 24, now)
	wantSame := time.Date(2026, 12, 17, 18, 0, 0, 0, loc)
	if !dailySameDay.Equal(wantSame) {
		t.Fatalf("same-day daily next = %v, want %v", dailySameDay, wantSame)
	}

	// For weekly, use the next weekday and an early time so it must be 1 day out.
	target := (int(now.Weekday()) + 1) % 7
	weekly, err := NextRun("weekly", "09:00", target, 24, now)
	if err != nil {
		t.Fatal(err)
	}
	wantWeekly := time.Date(2026, 12, 18, 9, 0, 0, 0, loc)
	if !weekly.Equal(wantWeekly) {
		t.Fatalf("weekly next = %v, want %v", weekly, wantWeekly)
	}

	hourly, err := NextRun("hourly", "", 0, 2, now)
	if err != nil {
		t.Fatal(err)
	}
	if !hourly.Equal(now.Add(2 * time.Hour)) {
		t.Fatalf("hourly next = %v", hourly)
	}

	if _, err := NextRun("monthly", "02:00", 0, 24, now); err == nil {
		t.Fatal("unsupported frequency should fail")
	}
	if _, err := NextRun("daily", "25:99", 0, 24, now); err == nil {
		t.Fatal("invalid clock should fail")
	}
	if _, err := NextRun("weekly", "09:00", 7, 24, now); err == nil {
		t.Fatal("invalid weekday should fail")
	}
}
