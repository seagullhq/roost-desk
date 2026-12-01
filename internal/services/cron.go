package services

import (
	"errors"
	"strconv"
	"strings"
	"time"
)

// cron is a parsed expression "minute hour day month weekday": each field is a set of
// bits, one per allowed value.
type cron struct {
	minute, hour, day, month, weekday uint64
	// as in cron: with both days restricted, either one is enough
	anyDay, anyWeekday bool
}

var errCron = errors.New("schedule: five fields (minute hour day month weekday) with numbers, *, ranges, lists and /steps")

func parseCron(expr string) (out cron, err error) {
	f := strings.Fields(expr)
	if len(f) != 5 || len(expr) > 100 {
		return out, errCron
	}
	for i, field := range []struct {
		set      *uint64
		min, max int
	}{{&out.minute, 0, 59}, {&out.hour, 0, 23}, {&out.day, 1, 31}, {&out.month, 1, 12}, {&out.weekday, 0, 7}} {
		for part := range strings.SplitSeq(f[i], ",") {
			span, step, stepped := strings.Cut(part, "/")
			every := 1
			if stepped {
				if every, err = strconv.Atoi(step); err != nil || every < 1 {
					return out, errCron
				}
			}
			from, to := field.min, field.max
			if span != "*" {
				a, b, ranged := strings.Cut(span, "-")
				if from, err = strconv.Atoi(a); err != nil {
					return out, errCron
				}
				switch {
				case ranged:
					if to, err = strconv.Atoi(b); err != nil {
						return out, errCron
					}
				case !stepped:
					to = from
				}
			}
			if from < field.min || to > field.max || from > to {
				return out, errCron
			}
			for v := from; v <= to; v += every {
				*field.set |= 1 << v
			}
		}
	}
	// Sunday is both 0 and 7
	if out.weekday&(1<<7) != 0 {
		out.weekday |= 1
	}
	out.anyDay, out.anyWeekday = strings.HasPrefix(f[2], "*"), strings.HasPrefix(f[4], "*")
	return out, nil
}

// next returns the first matching minute after t, in the zone of t; zero if there is
// none, as for February 30.
func (c cron) next(t time.Time) time.Time {
	has := func(set uint64, v int) bool { return set&(1<<v) != 0 }
	// February 29 can be eight years away
	for i := range 9 * 366 {
		date := time.Date(t.Year(), t.Month(), t.Day()+i, 12, 0, 0, 0, t.Location())
		day, weekday := has(c.day, date.Day()), has(c.weekday, int(date.Weekday()))
		matches := day && weekday
		if !c.anyDay && !c.anyWeekday {
			matches = day || weekday
		}
		if !matches || !has(c.month, int(date.Month())) {
			continue
		}
		for hour := range 24 {
			for minute := range 60 {
				if !has(c.hour, hour) || !has(c.minute, minute) {
					continue
				}
				if at := time.Date(date.Year(), date.Month(), date.Day(), hour, minute, 0, 0, t.Location()); at.After(t) {
					return at
				}
			}
		}
	}
	return time.Time{}
}
