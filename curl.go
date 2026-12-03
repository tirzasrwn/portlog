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
			if err := parseCookies(args[i], req.Cookies); err != nil {
				return nil, err
			}
		case strings.HasPrefix(a, "--cookie=") || strings.HasPrefix(a, "--cookie-jar="):
			if err := parseCookies(strings.SplitN(a, "=", 2)[1], req.Cookies); err != nil {
				return nil, err
			}
		case a == "-H" || a == "--header":
			if i+1 >= len(args) {
				return nil, fmt.Errorf("%s requires a value", a)
			}
			i++
			name, val, ok := strings.Cut(args[i], ":")
			if !ok {
				continue
			}
			if strings.EqualFold(strings.TrimSpace(name), "X-CSRF-Token") {
				req.CSRF = strings.TrimSpace(val)
			}
		case strings.HasPrefix(a, "-") || strings.HasPrefix(a, "--"):
			// unknown flag with separate value
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") && looksLikeFlagWithValue(a) {
				i++
			}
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

func parseCookies(s string, dst map[string]string) error {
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
	return nil
}

func looksLikeFlagWithValue(flag string) bool {
	switch flag {
	case "-d", "--data", "--data-raw", "--data-binary", "--data-urlencode",
		"-u", "--user", "-A", "--user-agent", "-e", "--referer",
		"-X", "--request", "-o", "--output", "-T", "--upload-file":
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
	req.Path = path
	return nil
}
