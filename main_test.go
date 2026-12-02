package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
