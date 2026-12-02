package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	defaultStoreDir  = "curls"
	serviceNameRegex = `^[a-z0-9][a-z0-9._-]{0,63}$`
)

var serviceNameRE = regexp.MustCompile(serviceNameRegex)

func validServiceName(name string) bool {
	return serviceNameRE.MatchString(name)
}

func servicePath(dir, name string) (string, error) {
	if !validServiceName(name) {
		return "", fmt.Errorf("invalid service name %q", name)
	}
	return filepath.Join(dir, name+".curl"), nil
}

func listServices(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var names []string
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ".curl")
		if !ok || !e.Type().IsRegular() || !validServiceName(name) {
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)
	return names, nil
}

func readService(dir, name string) (string, error) {
	path, err := servicePath(dir, name)
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func writeService(dir, name, curlText string) error {
	path, err := servicePath(dir, name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer func() {
		if tmp != "" {
			os.Remove(tmp)
		}
	}()
	if err := f.Chmod(0o600); err != nil {
		f.Close()
		return err
	}
	if _, err := f.WriteString(curlText); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	tmp = ""
	return nil
}

func deleteService(dir, name string) error {
	path, err := servicePath(dir, name)
	if err != nil {
		return err
	}
	return os.Remove(path)
}
