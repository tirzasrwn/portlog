package main

import (
	"net/url"
	"reflect"
	"strings"
	"testing"
)

const curlTail = `'https://h/api/endpoints/2/docker/containers/abc/logs' -H 'X-CSRF-Token: t' -b 'portainer_api_key=k'`

// F1: flags that take a separate value must not leave that value as the URL.
func TestParseCurlFlagValuesBeforeURL(t *testing.T) {
	flags := [][]string{
		{"--connect-timeout", "5"},
		{"-m", "5"},
		{"--max-time", "5"},
		{"--retry", "3"},
		{"--retry-delay", "1"},
		{"--retry-max-time", "30"},
		{"--resolve", "h:443:127.0.0.1"},
		{"--cacert", "/tmp/ca.pem"},
		{"--capath", "/tmp/ca"},
		{"--cert", "/tmp/c.pem"},
		{"--cert-type", "PEM"},
		{"--key", "/tmp/k.pem"},
		{"--key-type", "PEM"},
		{"--proxy", "http://p:8080"},
		{"-x", "http://p:8080"},
		{"--interface", "eth0"},
		{"--limit-rate", "1m"},
		{"--form", "a=b"},
		{"-F", "a=b"},
		{"--form-string", "a=b"},
		{"--max-redirs", "3"},
		{"--connect-to", "h:443:x:443"},
		{"--local-port", "1000-2000"},
		{"--trace", "/tmp/t"},
		{"--trace-ascii", "/tmp/t"},
		{"--unix-socket", "/tmp/s"},
		{"--request-target", "/x"},
		{"-w", "%{http_code}"},
		{"--write-out", "%{http_code}"},
		{"-D", "/tmp/h"},
		{"--dump-header", "/tmp/h"},
		{"-c", "/tmp/cj"},
		{"--cookie-jar", "/tmp/cj"},
		{"-E", "/tmp/c.pem"},
		{"-T", "/tmp/up"},
	}
	for _, f := range flags {
		in := "curl " + strings.Join(f, " ") + " " + curlTail
		req, err := parseCurl(in)
		if err != nil {
			t.Errorf("flag %v: %v", f, err)
			continue
		}
		if want := "/api/endpoints/2/docker/containers/abc/logs"; req.Path != want {
			t.Errorf("flag %v: path = %q, want %q", f, req.Path, want)
		}
	}
}

// F1: --flag=value must be self-contained, and boolean flags must not swallow the URL.
func TestParseCurlEqualsValueAndBooleanFlags(t *testing.T) {
	cases := []string{
		`curl --connect-timeout=5 ` + curlTail,
		`curl --retry=3 --max-time=10 ` + curlTail,
		`curl --compressed ` + curlTail,
		`curl -sS ` + curlTail,
	}
	for _, in := range cases {
		req, err := parseCurl(in)
		if err != nil {
			t.Errorf("%s: %v", in, err)
			continue
		}
		if want := "/api/endpoints/2/docker/containers/abc/logs"; req.Path != want {
			t.Errorf("%s: path = %q, want %q", in, req.Path, want)
		}
	}
}

func TestParseCurlURLFlag(t *testing.T) {
	cases := []string{
		`curl --url 'https://h/api/endpoints/2/docker/containers/abc/logs' -H 'X-CSRF-Token: t' -b 'portainer_api_key=k'`,
		`curl --url='https://h/api/endpoints/2/docker/containers/abc/logs' -H 'X-CSRF-Token: t' -b 'portainer_api_key=k'`,
	}
	for _, in := range cases {
		req, err := parseCurl(in)
		if err != nil {
			t.Errorf("%s: %v", in, err)
			continue
		}
		if want := "/api/endpoints/2/docker/containers/abc/logs"; req.Path != want {
			t.Errorf("%s: path = %q, want %q", in, req.Path, want)
		}
	}
}

// F2: header values may arrive via --header=... or attached to -H.
func TestParseCurlHeaderForms(t *testing.T) {
	forms := []string{
		`-H 'X-CSRF-Token: t'`,
		`--header 'X-CSRF-Token: t'`,
		`--header='X-CSRF-Token: t'`,
		`-H'X-CSRF-Token: t'`,
	}
	for _, h := range forms {
		in := `curl 'https://h/api/endpoints/2/docker/containers/abc/logs' ` + h + ` -b 'portainer_api_key=k'`
		req, err := parseCurl(in)
		if err != nil {
			t.Errorf("header form %s: %v", h, err)
			continue
		}
		if req.CSRF != "t" {
			t.Errorf("header form %s: CSRF = %q, want %q", h, req.CSRF, "t")
		}
	}
}

// F2: cookie values may arrive via --cookie=... or attached to -b.
func TestParseCurlCookieForms(t *testing.T) {
	forms := []string{
		`-b 'portainer_api_key=k'`,
		`--cookie 'portainer_api_key=k'`,
		`--cookie='portainer_api_key=k'`,
		`-b'portainer_api_key=k'`,
	}
	for _, b := range forms {
		in := `curl 'https://h/api/endpoints/2/docker/containers/abc/logs' -H 'X-CSRF-Token: t' ` + b
		req, err := parseCurl(in)
		if err != nil {
			t.Errorf("cookie form %s: %v", b, err)
			continue
		}
		if req.Cookies["portainer_api_key"] != "k" {
			t.Errorf("cookie form %s: portainer_api_key = %q", b, req.Cookies["portainer_api_key"])
		}
	}
}

// F3: a copied follow=1 must be dropped; portlog polls itself.
func TestPrepareLogsRequestDropsFollow(t *testing.T) {
	for _, p := range []string{
		"/api/endpoints/2/docker/containers/abc/logs",
		"/api/endpoints/2/docker/containers/abc/exec",
	} {
		req := &Request{Path: p, Params: url.Values{"follow": {"1"}, "tail": {"5"}}}
		if err := prepareLogsRequest(req); err != nil {
			t.Fatalf("prepareLogsRequest(%q): %v", p, err)
		}
		if got := req.Params.Get("follow"); got != "" {
			t.Errorf("prepareLogsRequest(%q): follow = %q, want dropped", p, got)
		}
		if got := req.Params.Get("tail"); got != "5" {
			t.Errorf("prepareLogsRequest(%q): tail = %q, want 5", p, got)
		}
	}
}

// F4: parseCookies never fails; it fills the destination map.
func TestParseCookies(t *testing.T) {
	dst := map[string]string{}
	parseCookies(" a=1; b=2 ; junk; c = 3 ", dst)
	want := map[string]string{"a": "1", "b": "2", "c": "3"}
	if !reflect.DeepEqual(dst, want) {
		t.Errorf("parseCookies = %v, want %v", dst, want)
	}
}

// F5: the Cookie header must be deterministic (sorted by name).
func TestBuildRequestCookieOrder(t *testing.T) {
	req := &Request{
		BaseURL: "https://h",
		Path:    "/x",
		CSRF:    "t",
		Cookies: map[string]string{"b": "2", "a": "1", "c": "3"},
	}
	r, err := buildRequest(req, url.Values{})
	if err != nil {
		t.Fatalf("buildRequest: %v", err)
	}
	if got, want := r.Header.Get("Cookie"), "a=1; b=2; c=3"; got != want {
		t.Errorf("Cookie = %q, want %q", got, want)
	}
}
