package trigger

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// CronMatches reports whether a five-field cron expression matches t in UTC.
// Supported tokens are *, a number, and comma-separated numbers.
func CronMatches(expr string, t time.Time) (bool, error) {
	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return false, fmt.Errorf("cron must have 5 fields")
	}
	t = t.UTC()
	values := []int{t.Minute(), t.Hour(), t.Day(), int(t.Month()), int(t.Weekday())}
	for i, field := range fields {
		ok, err := fieldMatches(field, values[i], i)
		if err != nil {
			return false, err
		}
		if !ok {
			return false, nil
		}
	}
	return true, nil
}

func fieldMatches(field string, value, index int) (bool, error) {
	if field == "*" {
		return true, nil
	}
	max := []int{59, 23, 31, 12, 6}[index]
	for _, part := range strings.Split(field, ",") {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 || n > max {
			return false, fmt.Errorf("bad cron field %q", field)
		}
		if n == value {
			return true, nil
		}
	}
	return false, nil
}
