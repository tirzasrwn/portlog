package main

import (
	"strings"
	"testing"
)

func TestMaskSecrets(t *testing.T) {
	in := `curl 'https://h/api/endpoints/2/docker/containers/abc/logs?tail=5' -H 'X-CSRF-Token: SUPERSECRETCSRF' -b 'portainer_api_key=SUPERKEY123; other=OTHER456'`
	got := maskSecrets(in)
	for _, secret := range []string{"SUPERSECRETCSRF", "SUPERKEY123", "OTHER456"} {
		if strings.Contains(got, secret) {
			t.Errorf("maskSecrets leaked %q: %s", secret, got)
		}
	}
	if !strings.Contains(got, "https://h/api/endpoints/2/docker/containers/abc/logs") {
		t.Errorf("maskSecrets dropped the URL: %s", got)
	}
	if maskSecrets("not a curl") != "not a curl" {
		t.Error("unparseable input should pass through unchanged")
	}
}

func TestMaskValue(t *testing.T) {
	cases := map[string]string{
		"":       "",
		"ab":     "…",
		"abcd":   "…",
		"abcdef": "ab…ef",
	}
	for in, want := range cases {
		if got := maskValue(in); got != want {
			t.Errorf("maskValue(%q) = %q, want %q", in, got, want)
		}
	}
}
