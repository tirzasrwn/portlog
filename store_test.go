package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidServiceName(t *testing.T) {
	good := []string{"api", "worker-2", "svc.web", "a", strings.Repeat("a", 64)}
	bad := []string{"", "A", "a/b", "../x", "..", ".hidden", "a b", strings.Repeat("a", 65)}
	for _, n := range good {
		if !validServiceName(n) {
			t.Errorf("validServiceName(%q) = false, want true", n)
		}
	}
	for _, n := range bad {
		if validServiceName(n) {
			t.Errorf("validServiceName(%q) = true, want false", n)
		}
	}
}

func TestWriteListReadDelete(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "curls")
	if err := writeService(dir, "worker", "curl 'https://h/y'\n"); err != nil {
		t.Fatalf("writeService: %v", err)
	}
	if err := writeService(dir, "api", "curl 'https://h/x'\n"); err != nil {
		t.Fatalf("writeService: %v", err)
	}
	st, err := os.Stat(filepath.Join(dir, "api.curl"))
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Errorf("file mode = %o, want 600", st.Mode().Perm())
	}
	di, err := os.Stat(dir)
	if err != nil || di.Mode().Perm() != 0o700 {
		t.Errorf("dir mode = %v, err = %v, want 700", di.Mode().Perm(), err)
	}

	names, err := listServices(dir)
	if err != nil {
		t.Fatalf("listServices: %v", err)
	}
	if got := strings.Join(names, ","); got != "api,worker" {
		t.Errorf("names = %q, want %q", got, "api,worker")
	}

	got, err := readService(dir, "api")
	if err != nil || got != "curl 'https://h/x'\n" {
		t.Errorf("readService = %q, %v", got, err)
	}

	if err := writeService(dir, "api", "curl 'https://h/x2'\n"); err != nil {
		t.Fatalf("update: %v", err)
	}
	if got, _ := readService(dir, "api"); got != "curl 'https://h/x2'\n" {
		t.Errorf("updated read = %q", got)
	}

	if err := deleteService(dir, "api"); err != nil {
		t.Fatalf("deleteService: %v", err)
	}
	if _, err := readService(dir, "api"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("read after delete err = %v, want os.ErrNotExist", err)
	}
}

func TestListMissingDir(t *testing.T) {
	names, err := listServices(filepath.Join(t.TempDir(), "nope"))
	if err != nil || names != nil {
		t.Errorf("listServices = %v, %v, want nil, nil", names, err)
	}
}

func TestServicePathRejectsTraversal(t *testing.T) {
	if _, err := servicePath("curls", "../x"); err == nil {
		t.Error("servicePath accepted ../x")
	}
}
