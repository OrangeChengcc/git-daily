package app

import (
	"testing"
	"time"

	"gitdaily/api/internal/contexts/discovery/application/listdaily"
)

func TestDailyScheduleUsesPublicationCalendar(t *testing.T) {
	for _, test := range []struct {
		name string
		now  string
		due  bool
		next string
	}{
		{name: "before publication", now: "2026-11-06T16:00:00Z", due: false, next: "2026-11-07T00:05:00+08:00"},
		{name: "after publication", now: "2026-11-06T16:05:00Z", due: true, next: "2026-11-08T00:05:00+08:00"},
		{name: "before configured start", now: "2026-11-04T16:04:00Z", due: false, next: "2026-11-05T00:05:00+08:00"},
	} {
		t.Run(test.name, func(t *testing.T) {
			now, err := time.Parse(time.RFC3339, test.now)
			if err != nil {
				t.Fatal(err)
			}
			due, next := dailySchedule(now, "2026-11-06")
			if due != test.due || next.Format(time.RFC3339) != test.next {
				t.Fatalf("got due=%v next=%s", due, next.Format(time.RFC3339))
			}
			if next.Location() != listdaily.PublicationLocation {
				t.Fatal("next publication must use Asia/Shanghai")
			}
		})
	}
}
