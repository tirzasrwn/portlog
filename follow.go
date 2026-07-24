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

	var lastTS time.Time
	for _, l := range lines {
		ts, msg, ok := splitTimestamped(l)
		if !ok {
			fmt.Fprintln(os.Stdout, l)
			continue
		}
		if ts.After(lastTS) {
			lastTS = ts
		}
		fmt.Fprintln(os.Stdout, msg)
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
		if !lastTS.IsZero() {
			next.Set("since", fmt.Sprintf("%d", lastTS.Unix()))
		}

		lines, err := fetchLogs(ctx, c, req, next)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return nil
			}
			fmt.Fprintf(os.Stderr, "portlog: %v (retrying)\n", err)
			continue
		}

		for _, l := range lines {
			ts, msg, ok := splitTimestamped(l)
			if !ok {
				fmt.Fprintln(os.Stdout, l)
				continue
			}
			if ts.After(lastTS) {
				lastTS = ts
				fmt.Fprintln(os.Stdout, msg)
			}
		}
	}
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
