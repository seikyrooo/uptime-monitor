package main

import "time"

// span is a time a monitor was down. A zero to means it still is.
type span struct{ from, to time.Time }

// downIn is how much of [from, to) the spans cover.
func downIn(from, to time.Time, down []span) time.Duration {
	var total time.Duration
	for _, d := range down {
		end := d.to
		if end.IsZero() || end.After(to) {
			end = to
		}
		start := d.from
		if start.Before(from) {
			start = from
		}
		if end.After(start) {
			total += end.Sub(start)
		}
	}
	return total
}

// uptime is the share of the last window, or of the time since the monitor
// was made if that is shorter, that it was not down.
func uptime(created, now time.Time, window time.Duration, down []span) *float64 {
	from := now.Add(-window)
	if created.After(from) {
		from = created
	}
	if !now.After(from) {
		return nil
	}
	u := 1 - float64(downIn(from, now, down))/float64(now.Sub(from))
	u = max(0, min(1, u))
	return &u
}

type day struct {
	Day string `json:"day"`
	// From 0 to 1, or null on days before the monitor was made.
	Uptime *float64 `json:"uptime"`
}

// daily is the uptime of each of the last n days in loc, oldest first,
// today counting up to now.
func daily(created, now time.Time, n int, down []span, loc *time.Location) []day {
	now = now.In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	out := make([]day, 0, n)
	for i := n - 1; i >= 0; i-- {
		start := today.AddDate(0, 0, -i)
		end := start.AddDate(0, 0, 1)
		if end.After(now) {
			end = now
		}
		d := day{Day: start.Format("2006-01-02")}
		if created.After(start) {
			start = created
		}
		if end.After(start) {
			u := 1 - float64(downIn(start, end, down))/float64(end.Sub(start))
			u = max(0, min(1, u))
			d.Uptime = &u
		}
		out = append(out, d)
	}
	return out
}
