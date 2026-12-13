package jst

import (
	"testing"
	"time"
)

func TestNextDaily(t *testing.T) {
	// 2026-12-13 02:00 JST = 2026-12-12 17:00 UTC.
	now := time.Date(2026, 12, 12, 17, 0, 0, 0, time.UTC)
	if got := NextDaily(now, 3, 0); !got.Equal(time.Date(2026, 12, 12, 18, 0, 0, 0, time.UTC)) {
		t.Errorf("NextDaily before = %v", got)
	}
	// Exactly 03:00 JST -> next day.
	now = time.Date(2026, 12, 12, 18, 0, 0, 0, time.UTC)
	if got := NextDaily(now, 3, 0); !got.Equal(time.Date(2026, 12, 13, 18, 0, 0, 0, time.UTC)) {
		t.Errorf("NextDaily at = %v", got)
	}
	if got := StartOfDay(now); !got.Equal(time.Date(2026, 12, 12, 15, 0, 0, 0, time.UTC)) {
		t.Errorf("StartOfDay = %v", got)
	}
}
