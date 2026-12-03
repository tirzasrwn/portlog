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
	"regexp"
	"strings"
)

var dockerVersionRE = regexp.MustCompile(`(/docker)/v\d+\.\d+`)

func stripDockerVersion(path string) string {
	return dockerVersionRE.ReplaceAllString(path, "$1")
}

func fetchLogs(ctx context.Context, c *http.Client, req *Request, params url.Values) ([]string, error) {
	body, status, err := doFetch(ctx, c, req, params, req.Path)
	if err != nil {
		return nil, err
	}

	if status < 200 || status >= 300 {
		stripped := stripDockerVersion(req.Path)
		if stripped != req.Path {
			retryBody, retryStatus, retryErr := doFetch(ctx, c, req, params, stripped)
			if retryErr != nil {
				return nil, fmt.Errorf("HTTP %d: %s", status, truncate(string(body), 200))
			}
			if retryStatus >= 200 && retryStatus < 300 {
				body, status = retryBody, retryStatus
			}
		}
	}

	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("HTTP %d: %s", status, truncate(string(body), 200))
	}

	lines, err := parseLogBody(body)
	if err != nil {
		return nil, fmt.Errorf("decode response: %w\nbody: %s", err, truncate(string(body), 200))
	}
	return lines, nil
}

func doFetch(ctx context.Context, c *http.Client, req *Request, params url.Values, path string) ([]byte, int, error) {
	httpReq, err := buildRequestWithPath(req, path, params)
	if err != nil {
		return nil, 0, err
	}
	httpReq = httpReq.WithContext(ctx)
	resp, err := c.Do(httpReq)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, err
	}
	return body, resp.StatusCode, nil
}

// parseLogBody accepts either a JSON array of strings (Portainer sometimes)
// or Docker's multiplexed stream. In the multiplexed stream each frame is
// header(8) + payload, with header = streamType(1) + padding(3) + size(4,
// big-endian). Stream types: 0=stdin, 1=stdout, 2=stderr.
//
// A container with a TTY gets the raw stream with no framing at all, so the
// multiplexed framing is only trusted when the whole body validates; anything
// else is treated as raw text.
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
	if payloads, ok := dockerPayloads(body); ok {
		return splitLines(payloads), nil
	}
	return splitLines(body), nil
}

// dockerPayloads greedily parses a sequence of multiplexed frames and returns
// their payloads concatenated in frame order. A valid prefix is kept: when the
// remaining bytes are too short or the next header/size is invalid, those bytes
// are appended verbatim instead of discarding the frames already parsed. It
// reports false only when no valid frame was seen, so callers fall back to raw
// text for TTY/unframed bodies.
func dockerPayloads(body []byte) ([]byte, bool) {
	payloads := make([]byte, 0, len(body))
	frames := 0
	sawPayload := false
	for i := 0; i < len(body); {
		start := i
		if len(body)-i < 8 {
			if frames == 0 {
				return nil, false
			}
			payloads = append(payloads, body[start:]...)
			break
		}
		stream := body[i]
		if stream > 2 || body[i+1] != 0 || body[i+2] != 0 || body[i+3] != 0 {
			if frames == 0 {
				return nil, false
			}
			payloads = append(payloads, body[start:]...)
			break
		}
		size := binary.BigEndian.Uint32(body[i+4 : i+8])
		i += 8
		if uint64(size) > uint64(len(body)-i) {
			if frames == 0 {
				return nil, false
			}
			payloads = append(payloads, body[start:]...)
			break
		}
		payloads = append(payloads, body[i:i+int(size)]...)
		if size > 0 {
			sawPayload = true
		}
		i += int(size)
		frames++
	}
	// A body made only of zero-size frames would otherwise vanish silently.
	return payloads, frames > 0 && sawPayload
}

// splitLines splits text into lines, keeping interior empty lines and dropping
// the empty string a single trailing newline would otherwise produce.
func splitLines(text []byte) []string {
	if len(text) == 0 {
		return nil
	}
	lines := strings.Split(string(text), "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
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
