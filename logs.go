package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
)

func fetchLogs(ctx context.Context, c *http.Client, req *Request, params url.Values) ([]string, error) {
	httpReq, err := buildRequest(req, params)
	if err != nil {
		return nil, err
	}
	httpReq = httpReq.WithContext(ctx)

	resp, err := c.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, truncate(string(body), 200))
	}

	lines, err := parseLogBody(body)
	if err != nil {
		return nil, fmt.Errorf("decode response: %w\nbody: %s", err, truncate(string(body), 200))
	}
	return lines, nil
}

// parseLogBody accepts either a JSON array of strings (Portainer sometimes)
// or Docker's raw multiplexed stream (the default). In the multiplexed stream
// each frame is header(8) + payload, with header = streamType(1) + padding(3)
// + size(4, big-endian). Stream types: 0=stdin, 1=stdout, 2=stderr.
func parseLogBody(body []byte) ([]string, error) {
	if len(body) == 0 {
		return nil, nil
	}
	if body[0] == '[' {
		var lines []string
		if err := json.Unmarshal(body, &lines); err != nil {
			return nil, err
		}
		return lines, nil
	}
	return parseDockerStream(body), nil
}

func parseDockerStream(body []byte) []string {
	var lines []string
	for i := 0; i+8 <= len(body); {
		size := binary.BigEndian.Uint32(body[i+4 : i+8])
		i += 8
		if uint32(i) > uint32(len(body)) || size > uint32(len(body)-i) {
			size = uint32(len(body) - i)
		}
		payload := body[i : i+int(size)]
		i += int(size)

		for _, l := range strings.Split(string(payload), "\n") {
			if l == "" {
				continue
			}
			lines = append(lines, l)
		}
	}
	return lines
}

func writeLines(lines []string) {
	for _, l := range lines {
		os.Stdout.WriteString(l)
		os.Stdout.WriteString("\n")
	}
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}
