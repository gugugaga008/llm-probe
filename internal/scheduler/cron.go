package scheduler

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"modellens/internal/store"
)

const (
	Interval = "interval"
	Daily    = "daily"
	Cron     = "cron"
)

type cronField [60]bool

func parseField(text string, low, high int) (cronField, error) {
	var values cronField
	invalid := fmt.Errorf("Cron 字段 %q 无效（范围 %d–%d）", text, low, high)
	number := func(raw string) int {
		if raw == "" || strings.Trim(raw, "0123456789") != "" {
			return -1
		}
		value, err := strconv.Atoi(raw)
		if err != nil {
			return -1
		}
		return value
	}
	for _, part := range strings.Split(text, ",") {
		base, stride, stepped := strings.Cut(part, "/")
		start, end, step := low, high, 1
		if stepped {
			step = number(stride)
			if step < 1 || step > high-low+1 {
				return values, invalid
			}
		}
		if base != "*" {
			left, right, span := strings.Cut(base, "-")
			start = number(left)
			end = start
			if span {
				end = number(right)
			} else if stepped {
				return values, invalid
			}
			if start < low || end > high || start > end {
				return values, invalid
			}
		}
		for value := start; value <= end; value += step {
			values[value] = true
		}
	}
	return values, nil
}

func calendarRule(plan store.Schedule) (func(time.Time) bool, func(time.Time) bool, error) {
	if plan.ScheduleMode == Daily {
		slots := map[int]bool{}
		if len(plan.DailyTimes) == 0 {
			return nil, nil, errors.New("请添加每日执行时间")
		}
		for _, text := range plan.DailyTimes {
			at, err := time.Parse("15:04", text)
			if err != nil || len(text) != 5 {
				return nil, nil, errors.New("每日时间格式应为 HH:MM")
			}
			slots[at.Hour()*60+at.Minute()] = true
		}
		return func(time.Time) bool { return true }, func(at time.Time) bool { return slots[at.Hour()*60+at.Minute()] }, nil
	}
	if plan.ScheduleMode != Cron {
		return nil, nil, errors.New("调度模式无效")
	}
	parts := strings.Fields(plan.CronExpr)
	if len(parts) != 5 {
		return nil, nil, errors.New("Cron 需要 5 个字段：分 时 日 月 星期")
	}
	var fields [5]cronField
	for index, bounds := range [][2]int{{0, 59}, {0, 23}, {1, 31}, {1, 12}, {0, 7}} {
		field, err := parseField(parts[index], bounds[0], bounds[1])
		if err != nil {
			return nil, nil, err
		}
		fields[index] = field
	}
	fields[4][0] = fields[4][0] || fields[4][7]
	day := func(at time.Time) bool {
		if !fields[3][at.Month()] {
			return false
		}
		dom, dow := fields[2][at.Day()], fields[4][at.Weekday()]
		if strings.HasPrefix(parts[2], "*") || strings.HasPrefix(parts[4], "*") {
			return dom && dow
		}
		return dom || dow
	}
	return day, func(at time.Time) bool { return fields[1][at.Hour()] && fields[0][at.Minute()] }, nil
}

func NextRuns(plan store.Schedule, from time.Time, count int) ([]time.Time, error) {
	if count < 0 {
		return nil, errors.New("预览次数无效")
	}
	runs := []time.Time{}
	if plan.ScheduleMode == "" || plan.ScheduleMode == Interval {
		if plan.IntervalMinutes < 1 || plan.IntervalMinutes > 1440 {
			return nil, errors.New("间隔应为 1–1440 分钟")
		}
		for len(runs) < count {
			from = from.Add(time.Duration(plan.IntervalMinutes) * time.Minute)
			runs = append(runs, from)
		}
		return runs, nil
	}
	day, clock, err := calendarRule(plan)
	if err != nil {
		return nil, err
	}
	at := from.Truncate(time.Minute).Add(time.Minute)
	limit := at.AddDate(8, 0, 1)
	for len(runs) < count {
		if at.After(limit) {
			return nil, errors.New("Cron 表达式没有可执行日期")
		}
		if !day(at) {
			nextDay := time.Date(at.Year(), at.Month(), at.Day()+1, 0, 0, 0, 0, at.Location())
			if !nextDay.After(at) {
				nextDay = at.Add(time.Minute)
			}
			at = nextDay
			continue
		}
		if clock(at) {
			runs = append(runs, at)
			limit = at.AddDate(8, 0, 1)
		}
		at = at.Add(time.Minute)
	}
	return runs, nil
}

func reschedule(plan *store.Schedule, now time.Time) error {
	next, err := NextRuns(*plan, now.Local(), 1)
	if err != nil {
		return err
	}
	plan.Reschedule(now, next[0].UTC().Format(time.RFC3339))
	return nil
}
