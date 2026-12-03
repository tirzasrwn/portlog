package main

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

type Request struct {
	BaseURL string
	Path    string
	Cookies map[string]string
	CSRF    string
	SkipTLS bool
	Params  url.Values
}

func parseCurl(input string) (*Request, error) {
	args, err := tokenize(input)
	if err != nil {
		return nil, fmt.Errorf("tokenize: %w", err)
	}
	if len(args) == 0 {
		return nil, fmt.Errorf("empty curl input")
	}
	if strings.ToLower(args[0]) != "curl" {
		return nil, fmt.Errorf("input must start with `curl`")
	}
	args = args[1:]

	req := &Request{
		Cookies: map[string]string{},
		Params:  url.Values{},
	}

	var rawURL string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-k" || a == "--insecure":
			req.SkipTLS = true
		case a == "-b" || a == "--cookie" || a == "--cookie-jar":
			if i+1 >= len(args) {
				return nil, fmt.Errorf("%s requires a value", a)
			}
			i++
			parseCookies(args[i], req.Cookies)
		case strings.HasPrefix(a, "--cookie=") || strings.HasPrefix(a, "--cookie-jar="):
			parseCookies(strings.SplitN(a, "=", 2)[1], req.Cookies)
		case strings.HasPrefix(a, "-b") && len(a) > 2 && !strings.HasPrefix(a, "--"):
			parseCookies(a[2:], req.Cookies)
		case a == "-H" || a == "--header":
			if i+1 >= len(args) {
				return nil, fmt.Errorf("%s requires a value", a)
			}
			i++
			parseHeader(args[i], req)
		case strings.HasPrefix(a, "--header="):
			parseHeader(strings.SplitN(a, "=", 2)[1], req)
		case strings.HasPrefix(a, "-H") && len(a) > 2 && !strings.HasPrefix(a, "--"):
			parseHeader(a[2:], req)
		case a == "--url":
			if i+1 >= len(args) {
				return nil, fmt.Errorf("%s requires a value", a)
			}
			i++
			if rawURL == "" {
				rawURL = args[i]
			}
		case strings.HasPrefix(a, "--url="):
			if rawURL == "" {
				rawURL = strings.SplitN(a, "=", 2)[1]
			}
		case strings.HasPrefix(a, "-") && len(a) > 1:
			i = skipFlagValue(args, i)
		default:
			if rawURL == "" {
				rawURL = a
			}
		}
	}

	if rawURL == "" {
		return nil, fmt.Errorf("no URL found in curl")
	}

	u, err := url.Parse(rawURL)
	if err != nil {
		// Do not echo rawURL: it can carry query-string credentials.
		var uerr *url.Error
		if errors.As(err, &uerr) {
			err = uerr.Err
		}
		return nil, fmt.Errorf("parse URL: %w", err)
	}
	if u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("URL missing scheme or host")
	}

	req.BaseURL = u.Scheme + "://" + u.Host
	req.Path = u.Path
	q := u.Query()
	for k, vs := range q {
		for _, v := range vs {
			req.Params.Set(k, v)
		}
	}

	if _, ok := req.Cookies["portainer_api_key"]; !ok {
		return nil, fmt.Errorf("cookie `portainer_api_key` not found; paste the full `-b` value from DevTools")
	}
	if req.CSRF == "" {
		return nil, fmt.Errorf("X-CSRF-Token header not found")
	}

	return req, nil
}

func parseHeader(s string, req *Request) {
	name, val, ok := strings.Cut(s, ":")
	if !ok {
		return
	}
	if strings.EqualFold(strings.TrimSpace(name), "X-CSRF-Token") {
		req.CSRF = strings.TrimSpace(val)
	}
}

func parseCookies(s string, dst map[string]string) {
	for _, part := range strings.Split(s, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		dst[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
}

// skipFlagValue returns the index of the last argument belonging to the flag at
// args[i]. Long flags carrying an inline =value and short flags with an attached
// value are self-contained; otherwise a known value flag consumes the next
// non-flag argument.
func skipFlagValue(args []string, i int) int {
	a := args[i]
	if strings.HasPrefix(a, "--") {
		if strings.Contains(a, "=") {
			return i
		}
		if looksLikeFlagWithValue(a) && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
			return i + 1
		}
		return i
	}
	if len(a) > 2 {
		return i // value attached, e.g. -m5
	}
	if shortFlagTakesValue(a[1]) && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
		return i + 1
	}
	return i
}

func looksLikeFlagWithValue(flag string) bool {
	if strings.Contains(flag, "=") {
		return false
	}
	switch flag {
	case "-d", "--data", "--data-raw", "--data-binary", "--data-urlencode",
		"-u", "--user", "-A", "--user-agent", "-e", "--referer",
		"-X", "--request", "-o", "--output", "-T", "--upload-file",
		"-m", "--max-time", "--connect-timeout", "--retry", "--retry-delay",
		"--retry-max-time", "--resolve", "--cacert", "--capath", "--cert",
		"--cert-type", "--key", "--key-type", "--proxy", "-x", "--interface",
		"--limit-rate", "--form", "-F", "--form-string", "--max-redirs",
		"--connect-to", "--local-port", "--trace", "--trace-ascii",
		"--unix-socket", "--request-target", "-w", "--write-out",
		"-D", "--dump-header", "-c", "--cookie-jar", "-E":
		return true
	}
	return false
}

func shortFlagTakesValue(c byte) bool {
	switch c {
	case 'd', 'u', 'A', 'e', 'X', 'o', 'T', 'm', 'x', 'F', 'w', 'D', 'c', 'E',
		'r', 'b', 'H', 'K', 'C', 'P', 'Q', 't', 'U', 'y', 'Y', 'z':
		return true
	}
	return false
}

// tokenize splits a curl command into shell-like arguments,
// honoring single quotes, double quotes, and backslash line continuations.
func tokenize(input string) ([]string, error) {
	var out []string
	var cur strings.Builder
	quote := byte(0)

	flush := func() {
		if cur.Len() > 0 {
			out = append(out, cur.String())
			cur.Reset()
		}
	}

	for i := 0; i < len(input); i++ {
		c := input[i]
		switch {
		case quote == 0 && (c == '"' || c == '\''):
			quote = c
		case quote == c:
			quote = 0
		case quote != 0 && c == '\\' && quote == '"' && i+1 < len(input):
			i++
			cur.WriteByte(input[i])
		case quote == 0 && c == '\\':
			if i+1 < len(input) && (input[i+1] == '\n' || input[i+1] == '\r') {
				if input[i+1] == '\r' && i+2 < len(input) && input[i+2] == '\n' {
					i += 2
				} else {
					i++
				}
				continue
			}
			cur.WriteByte(c)
		case quote == 0 && (c == ' ' || c == '\t' || c == '\n' || c == '\r'):
			flush()
		default:
			cur.WriteByte(c)
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("unterminated %c quote", quote)
	}
	flush()
	return out, nil
}

var containerLogsPathRE = regexp.MustCompile(`/containers/[^/]+/logs$`)

// prepareLogsRequest validates the path and completes a request derived from an
// exec curl: the logs stream flags and a bounded tail that exec curls never carry.
func prepareLogsRequest(req *Request) error {
	path := strings.TrimSuffix(req.Path, "/")
	if strings.HasSuffix(path, "/exec") {
		path = strings.TrimSuffix(path, "/exec") + "/logs"
		req.Params.Del("timestamps")
		req.Params.Set("stdout", "1")
		req.Params.Set("stderr", "1")
		if req.Params.Get("tail") == "" {
			req.Params.Set("tail", "200")
		}
	}
	if !containerLogsPathRE.MatchString(path) {
		return fmt.Errorf("URL is not a Portainer container logs endpoint")
	}
	// A pasted follow=1 would stream until the client timeout. portlog polls
	// with since= itself, so drop it for logs and exec-derived curls.
	req.Params.Del("follow")
	req.Path = path
	return nil
}
