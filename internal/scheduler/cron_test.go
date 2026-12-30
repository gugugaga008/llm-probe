package scheduler

import (
	"testing"
	"time"

	"modellens/internal/store"
)

func TestNextRuns(t *testing.T) {
	from := time.Date(2026, 12, 30, 14, 0, 0, 0, time.FixedZone("local", 8*3600))
	for _, test := range []struct {
		name string
		plan store.Schedule
		want []string
	}{
		{"legacy", store.Schedule{IntervalMinutes: 15}, []string{"12-30 14:15", "12-30 14:30", "12-30 14:45"}},
		{"daily", store.Schedule{ScheduleMode: Daily, DailyTimes: []string{"21:00", "09:00", "14:00", "21:00"}}, []string{"12-30 21:00", "12-31 09:00", "12-31 14:00"}},
		{"steps", store.Schedule{ScheduleMode: Cron, CronExpr: "*/25 9,14-15 * 12 1-5"}, []string{"12-30 14:25", "12-30 14:50", "12-30 15:00"}},
		{"dom or dow", store.Schedule{ScheduleMode: Cron, CronExpr: "0 9 1 * 7"}, []string{"01-01 09:00", "01-03 09:00", "01-10 09:00"}},
		{"leap years", store.Schedule{ScheduleMode: Cron, CronExpr: "0 0 29 2 *"}, []string{"02-29 00:00", "02-29 00:00", "02-29 00:00"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			runs, err := NextRuns(test.plan, from, 3)
			if err != nil || len(runs) != 3 {
				t.Fatalf("runs=%v error=%v", runs, err)
			}
			last := from
			for index, at := range runs {
				if !at.After(last) || at.Location() != from.Location() || at.Format("01-02 15:04") != test.want[index] {
					t.Fatalf("unexpected times %v", runs)
				}
				last = at
			}
		})
	}
}

func TestInvalidRules(t *testing.T) {
	bad := []store.Schedule{{}, {ScheduleMode: "unknown"}, {ScheduleMode: Daily}, {ScheduleMode: Daily, DailyTimes: []string{"9:00"}}, {ScheduleMode: Daily, DailyTimes: []string{"24:00"}}}
	for _, expr := range []string{"* * * *", "* * * * * *", "60 * * * *", "* 24 * * *", "0 9 0 * *", "* * * 13 *", "* * * * 8", "*/0 * * * *", "1, * * * *", "* 5-3 * * *", "0 9 30 2 *", "* * * * x"} {
		bad = append(bad, store.Schedule{ScheduleMode: Cron, CronExpr: expr})
	}
	for _, plan := range bad {
		if _, err := NextRuns(plan, time.Now(), 3); err == nil {
			t.Errorf("accepted %+v", plan)
		}
	}
}
