package main

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"
)

func TestResolveInputArg(t *testing.T) {
	dir := t.TempDir()
	if err := writeService(dir, "ui", "curl 'https://h/stored'\n"); err != nil {
		t.Fatal(err)
	}
	if got, err := resolveInputArg("curl 'https://h/inline'", dir); err != nil || got != "curl 'https://h/inline'" {
		t.Errorf("inline = %q, %v", got, err)
	}
	upper := " CURL 'https://h/inline-upper'"
	if got, err := resolveInputArg(upper, dir); err != nil || got != strings.TrimSpace(upper) {
		t.Errorf("upper = %q, %v", got, err)
	}
	if got, err := resolveInputArg("ui", dir); err != nil || got != "curl 'https://h/stored'\n" {
		t.Errorf("stored = %q, %v", got, err)
	}
	if _, err := resolveInputArg("missing", dir); !errors.Is(err, os.ErrNotExist) {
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
