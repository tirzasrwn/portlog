package main

import (
	"net/url"
	"testing"
)

func TestStripDockerVersion(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"/api/endpoints/3/docker/v1.47/containers/abc/logs", "/api/endpoints/3/docker/containers/abc/logs"},
		{"/api/endpoints/2/docker/containers/abc/logs", "/api/endpoints/2/docker/containers/abc/logs"},
		{"/api/endpoints/3/docker/v1.40/containers/x/logs?timestamps=0", "/api/endpoints/3/docker/containers/x/logs?timestamps=0"},
		{"", ""},
	}
	for _, c := range cases {
		got := stripDockerVersion(c.in)
		if got != c.want {
			t.Errorf("stripDockerVersion(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestParseCurlNewerPortainer(t *testing.T) {
	in := `curl 'https://portainer.example.com/api/endpoints/3/docker/v1.47/containers/abc/logs?tail=100' -H 'X-CSRF-Token: tok' -b 'portainer_api_key=k; _gorilla_csrf=c'`
	req, err := parseCurl(in)
	if err != nil {
		t.Fatalf("parseCurl: %v", err)
	}
	if req.CSRF != "tok" {
		t.Errorf("CSRF = %q, want %q", req.CSRF, "tok")
	}
	if req.Cookies["portainer_api_key"] != "k" {
		t.Errorf("portainer_api_key = %q, want %q", req.Cookies["portainer_api_key"], "k")
	}
	if _, ok := req.Cookies["auth_tokens"]; ok {
		t.Errorf("auth_tokens should not be required")
	}
	want := "/api/endpoints/3/docker/v1.47/containers/abc/logs"
	if req.Path != want {
		t.Errorf("Path = %q, want %q", req.Path, want)
	}
	if req.Params.Get("tail") != "100" {
		t.Errorf("tail = %q, want %q", req.Params.Get("tail"), "100")
	}
}

func TestPrepareLogsRequestFromExec(t *testing.T) {
	req := &Request{Path: "/api/endpoints/2/docker/v1.41/containers/abc/exec", Params: url.Values{}}
	if err := prepareLogsRequest(req); err != nil {
		t.Fatalf("prepareLogsRequest: %v", err)
	}
	if req.Path != "/api/endpoints/2/docker/v1.41/containers/abc/logs" {
		t.Errorf("path = %q", req.Path)
	}
	for _, k := range []string{"stdout", "stderr"} {
		if req.Params.Get(k) != "1" {
			t.Errorf("%s = %q, want 1", k, req.Params.Get(k))
		}
	}
	if req.Params.Get("tail") != "200" {
		t.Errorf("tail = %q, want 200", req.Params.Get("tail"))
	}
}

func TestPrepareLogsRequestKeepsLogsCurl(t *testing.T) {
	req := &Request{Path: "/api/endpoints/2/docker/containers/abc/logs", Params: url.Values{"tail": {"5"}, "stdout": {"1"}}}
	if err := prepareLogsRequest(req); err != nil {
		t.Fatalf("prepareLogsRequest: %v", err)
	}
	if req.Path != "/api/endpoints/2/docker/containers/abc/logs" || req.Params.Get("tail") != "5" || req.Params.Get("stderr") != "" {
		t.Errorf("logs curl changed: %q %v", req.Path, req.Params)
	}
}

func TestPrepareLogsRequestRejectsOtherPaths(t *testing.T) {
	for _, p := range []string{"/api/endpoints/2/docker/version", "/api/status", "/api/websocket/exec"} {
		req := &Request{Path: p, Params: url.Values{}}
		if err := prepareLogsRequest(req); err == nil {
			t.Errorf("prepareLogsRequest(%q) accepted a non-logs path", p)
		}
	}
}

func TestPrepareLogsRequestTrailingSlash(t *testing.T) {
	req := &Request{Path: "/api/endpoints/2/docker/containers/abc/exec/", Params: url.Values{}}
	if err := prepareLogsRequest(req); err != nil {
		t.Fatalf("prepareLogsRequest: %v", err)
	}
	if req.Path != "/api/endpoints/2/docker/containers/abc/logs" {
		t.Errorf("path = %q", req.Path)
	}
}
