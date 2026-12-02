package main

import (
	"sort"
	"strings"
)

// maskValue keeps the first and last two characters of a secret.
func maskValue(s string) string {
	if s == "" {
		return ""
	}
	if len(s) <= 4 {
		return "…"
	}
	return s[:2] + "…" + s[len(s)-2:]
}

// maskSecrets hides cookie values and the CSRF token for display. Each value
// appears once in a copied curl, so only its first occurrence is replaced;
// that avoids mangling unrelated text that happens to contain a short value.
func maskSecrets(curlText string) string {
	req, err := parseCurl(curlText)
	if err != nil {
		return curlText
	}
	var secrets []string
	for _, v := range req.Cookies {
		secrets = append(secrets, v)
	}
	if req.CSRF != "" {
		secrets = append(secrets, req.CSRF)
	}
	// Longest first so a shorter value cannot break a longer one.
	sort.Slice(secrets, func(i, j int) bool { return len(secrets[i]) > len(secrets[j]) })
	out := curlText
	for _, s := range secrets {
		if s == "" {
			continue
		}
		out = strings.Replace(out, s, maskValue(s), 1)
	}
	return out
}
