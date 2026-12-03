package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestResolveInputArg(t *testing.T) {
	dir := t.TempDir()
	if err := writeService(dir, "ui", "curl 'https://h/stored'\n"); err != nil {
		t.Fatal(err)
	}
	if got, _, err := resolveInputArg("curl 'https://h/inline'", dir); err != nil || got != "curl 'https://h/inline'" {
		t.Errorf("inline = %q, %v", got, err)
	}
	upper := " CURL 'https://h/inline-upper'"
	if got, _, err := resolveInputArg(upper, dir); err != nil || got != strings.TrimSpace(upper) {
		t.Errorf("upper = %q, %v", got, err)
	}
	if got, _, err := resolveInputArg("ui", dir); err != nil || got != "curl 'https://h/stored'\n" {
		t.Errorf("stored = %q, %v", got, err)
	}
	if _, _, err := resolveInputArg("missing", dir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing err = %v, want os.ErrNotExist", err)
	}
}

func TestPrintServices(t *testing.T) {
	dir := t.TempDir()
	if err := writeService(dir, "worker", "curl 'https://h/2'\n"); err != nil {
		t.Fatal(err)
	}
	if err := writeService(dir, "api", "curl 'https://h/1'\n"); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := printServices(&buf, dir); err != nil {
		t.Fatalf("printServices: %v", err)
	}
	if buf.String() != "api\nworker\n" {
		t.Errorf("output = %q, want %q", buf.String(), "api\nworker\n")
	}
	buf.Reset()
	if err := printServices(&buf, t.TempDir()); err != nil || buf.Len() != 0 {
		t.Errorf("empty store = %q, %v, want empty and nil", buf.String(), err)
	}
}

func TestReorderArgs(t *testing.T) {
	const curlArg = `curl "https://invalid.example/api/endpoints/2/docker/containers/abc/logs" -H "X-CSRF-Token: t" -b "portainer_api_key=k"`
	tests := []struct {
		name string
		in   []string
		want []string
	}{
		{"tail after service", []string{"api", "-n", "50"}, []string{"-n", "50", "api"}},
		{"follow after service", []string{"api", "-f"}, []string{"-f", "api"}},
		{"flags before service unchanged", []string{"-n", "50", "api"}, []string{"-n", "50", "api"}},
		{"service flag with value", []string{"--service", "api", "-n", "50"}, []string{"--service", "api", "-n", "50"}},
		{"interval before service unchanged", []string{"-i", "5s", "api"}, []string{"-i", "5s", "api"}},
		{"follow after curl", []string{curlArg, "-f"}, []string{"-f", curlArg}},
		{"curl token is never split", []string{"curl 'https://h' -n 5 -f", "-f"}, []string{"-f", "curl 'https://h' -n 5 -f"}},
		{"equals form after service", []string{"api", "-n=50"}, []string{"-n=50", "api"}},
		{"negative interval value stays with flag", []string{"api", "-i", "-1s", "-f"}, []string{"-i", "-1s", "-f", "api"}},
		{"list untouched", []string{"--list"}, []string{"--list"}},
		{"unknown flag not reordered", []string{"api", "--bogus"}, []string{"api", "--bogus"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := reorderArgs(tt.in); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("reorderArgs(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestValidateFollowInterval(t *testing.T) {
	if err := validateFollowInterval(true, 2*time.Second); err != nil {
		t.Errorf("positive interval = %v, want nil", err)
	}
	if err := validateFollowInterval(false, 0); err != nil {
		t.Errorf("zero interval without follow = %v, want nil", err)
	}
	for _, d := range []time.Duration{0, -time.Second} {
		if err := validateFollowInterval(true, d); err == nil {
			t.Errorf("interval %v with follow = nil, want error", d)
		}
	}
}

func TestParseInputAddsSource(t *testing.T) {
	_, err := parseInput("not a curl", "curls/api.curl")
	if err == nil || !strings.Contains(err.Error(), "curls/api.curl") {
		t.Errorf("err = %v, want it to name the file", err)
	}
	if _, err := parseInput(goodCurl, "curls/api.curl"); err != nil {
		t.Errorf("valid curl failed: %v", err)
	}
}

func TestResolveInputArgReturnsSource(t *testing.T) {
	dir := t.TempDir()
	if err := writeService(dir, "api", goodCurl+"\n"); err != nil {
		t.Fatal(err)
	}
	if _, src, err := resolveInputArg("api", dir); err != nil || src != filepath.Join(dir, "api.curl") {
		t.Errorf("source = %q, %v", src, err)
	}
	if _, src, err := resolveInputArg(goodCurl, dir); err != nil || src != "" {
		t.Errorf("inline source = %q, %v", src, err)
	}
}
