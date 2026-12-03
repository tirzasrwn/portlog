package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

func followLogs(ctx context.Context, c *http.Client, req *Request, params url.Values, interval time.Duration) error {
	params.Set("timestamps", "1")
	if params.Get("tail") == "" {
		params.Set("tail", "200")
	}

	lines, err := fetchLogs(ctx, c, req, params)
	if err != nil {
		return err
	}

	var filter followFilter
	for _, l := range lines {
		fmt.Fprintln(os.Stdout, filter.prime(l))
	}

	ctx, cancel := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer cancel()

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}

		next := cloneValues(params)
		if !filter.lastTS.IsZero() {
			next.Set("since", fmt.Sprintf("%d", filter.lastTS.Unix()))
		}

		lines, err := fetchLogs(ctx, c, req, next)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return nil
			}
			fmt.Fprintf(os.Stderr, "portlog: %v (retrying)\n", err)
			continue
		}

		for _, msg := range filter.poll(lines) {
			fmt.Fprintln(os.Stdout, msg)
		}
	}
}

// followFilter tracks the newest timestamp already printed and the multiset of
// messages seen at exactly that timestamp. Docker's since parameter has second
// granularity, so later polls may re-send the whole boundary second; the
// multiset lets those re-sends be consumed while still letting new lines that
// share the boundary timestamp through.
type followFilter struct {
	lastTS time.Time
	seen   map[string]int
}

// prime handles the initial batch: every line is printed and the newest
// timestamp with its message multiset is remembered for later polls.
func (f *followFilter) prime(line string) string {
	ts, msg, ok := splitTimestamped(line)
	if !ok {
		return line
	}
	switch {
	case ts.After(f.lastTS):
		f.lastTS = ts
		f.seen = map[string]int{msg: 1}
	case ts.Equal(f.lastTS):
		if f.seen == nil {
			f.seen = make(map[string]int)
		}
		f.seen[msg]++
	}
	return msg
}

// poll handles a later batch. It prints every line newer than the previously
// newest timestamp, including all lines sharing the batch's newest timestamp,
// and consumes boundary-second re-sends from the multiset instead of printing
// them again.
func (f *followFilter) poll(lines []string) []string {
	newest := f.lastTS
	for _, line := range lines {
		if ts, _, ok := splitTimestamped(line); ok && ts.After(newest) {
			newest = ts
		}
	}
	advanced := newest.After(f.lastTS)
	oldTS, oldSeen := f.lastTS, f.seen
	if advanced {
		f.lastTS = newest
		f.seen = make(map[string]int)
	}

	out := make([]string, 0, len(lines))
	// budget counts how many boundary-second copies this poll has already
	// attributed to earlier prints, so a poll that re-sends two known copies
	// plus one genuinely new copy prints exactly the new one.
	budget := make(map[string]int)
	for _, line := range lines {
		ts, msg, ok := splitTimestamped(line)
		if !ok {
			out = append(out, line)
			continue
		}
		switch {
		case ts.Equal(f.lastTS):
			if advanced {
				// Every line at the new newest timestamp is new.
				f.seen[msg]++
				out = append(out, msg)
				continue
			}
			if f.seen == nil {
				f.seen = make(map[string]int)
			}
			if budget[msg] < f.seen[msg] {
				budget[msg]++
				continue
			}
			f.seen[msg]++
			budget[msg]++
			out = append(out, msg)
		case advanced && ts.After(oldTS):
			// Newer than the old boundary but behind the batch's newest.
			out = append(out, msg)
		case advanced && ts.Equal(oldTS):
			// Boundary-second re-send while a newer timestamp arrived.
			if budget[msg] < oldSeen[msg] {
				budget[msg]++
			} else {
				out = append(out, msg)
			}
		}
		// Anything else is older than the previously printed boundary.
	}
	return out
}

func splitTimestamped(line string) (time.Time, string, bool) {
	space := strings.IndexByte(line, ' ')
	if space <= 0 {
		return time.Time{}, "", false
	}
	ts, err := time.Parse(time.RFC3339Nano, line[:space])
	if err != nil {
		return time.Time{}, "", false
	}
	return ts, line[space+1:], true
}

func cloneValues(v url.Values) url.Values {
	out := make(url.Values, len(v))
	for k, vs := range v {
		cp := make([]string, len(vs))
		copy(cp, vs)
		out[k] = cp
	}
	return out
}
