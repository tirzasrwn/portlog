package main

import (
	"crypto/tls"
	"net/http"
	"net/url"
	"sort"
	"time"
)

func newClient(req *Request) *http.Client {
	tr := &http.Transport{
		TLSClientConfig:     &tls.Config{InsecureSkipVerify: req.SkipTLS},
		IdleConnTimeout:     90 * time.Second,
		DisableCompression:  false,
		MaxIdleConnsPerHost: 4,
	}
	return &http.Client{Transport: tr, Timeout: 30 * time.Second}
}

func buildRequest(req *Request, params url.Values) (*http.Request, error) {
	return buildRequestWithPath(req, req.Path, params)
}

func buildRequestWithPath(req *Request, path string, params url.Values) (*http.Request, error) {
	u := req.BaseURL + path
	if encoded := params.Encode(); encoded != "" {
		u += "?" + encoded
	}
	r, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	r.Header.Set("Accept", "application/json, text/plain, */*")
	r.Header.Set("User-Agent", "portlog/1.0")
	r.Header.Set("Referer", req.BaseURL+"/")
	r.Header.Set("X-CSRF-Token", req.CSRF)
	r.Header.Set("X-Requested-With", "XMLHttpRequest")

	var cookieParts []string
	for k, v := range req.Cookies {
		cookieParts = append(cookieParts, k+"="+v)
	}
	sort.Strings(cookieParts)
	r.Header.Set("Cookie", joinSemicolons(cookieParts))
	return r, nil
}

func joinSemicolons(parts []string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += "; "
		}
		out += p
	}
	return out
}
