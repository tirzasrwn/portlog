package main

import (
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"html/template"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
)

//go:embed ui.html
var uiHTML string

type uiServer struct {
	dir   string
	token string
	tpl   *template.Template
}

func newUIServer(dir string) (*uiServer, error) {
	tpl, err := template.New("ui").Parse(uiHTML)
	if err != nil {
		return nil, err
	}
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return nil, err
	}
	return &uiServer{dir: dir, token: hex.EncodeToString(b[:]), tpl: tpl}, nil
}

func (s *uiServer) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleList)
	mux.HandleFunc("/save", s.handleSave)
	mux.HandleFunc("/edit", s.handleEdit)
	mux.HandleFunc("/delete", s.handleDelete)
	mux.HandleFunc("/gitignore", s.handleGitignore)
	return s.requireToken(mux)
}

// requireToken accepts the per-run token in the query string (setting a cookie)
// or in the cookie it set earlier. Mutations from a foreign origin are refused.
func (s *uiServer) requireToken(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && !sameOrigin(r) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if t := r.URL.Query().Get("t"); t != "" && t == s.token {
			http.SetCookie(w, &http.Cookie{
				Name:     "portlog_ui",
				Value:    s.token,
				Path:     "/",
				HttpOnly: true,
				SameSite: http.SameSiteStrictMode,
			})
			next.ServeHTTP(w, r)
			return
		}
		if c, err := r.Cookie("portlog_ui"); err == nil && c.Value == s.token {
			next.ServeHTTP(w, r)
			return
		}
		http.Error(w, "unauthorized", http.StatusUnauthorized)
	})
}

func sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	return u.Host == r.Host
}

type serviceRow struct {
	Name    string
	Host    string
	Path    string
	Preview string
	Corrupt bool
}

type listPage struct {
	Token      string
	Rows       []serviceRow
	GitWarn    bool
	GitRelPath string
}

func (s *uiServer) handleList(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	names, err := listServices(s.dir)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	page := listPage{Token: s.token}
	if st, ok := gitStoreStatus(s.dir); ok && !st.Ignored {
		page.GitWarn = true
		page.GitRelPath = filepath.ToSlash(st.RelPath) + "/"
	}
	for _, name := range names {
		text, err := readService(s.dir, name)
		if err != nil {
			continue
		}
		row := serviceRow{Name: name, Preview: preview(text)}
		if req, err := parseCurl(text); err != nil {
			row.Corrupt = true
		} else {
			row.Host = hostOf(req)
			row.Path = req.Path
		}
		page.Rows = append(page.Rows, row)
	}
	s.render(w, http.StatusOK, "list", page)
}

func (s *uiServer) handleSave(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	name := strings.TrimSpace(r.PostFormValue("name"))
	if !validServiceName(name) {
		http.Error(w, "invalid service name; use lowercase letters, digits, dot, dash, underscore", http.StatusBadRequest)
		return
	}
	text := r.PostFormValue("curl")
	if _, err := parseCurl(text); err != nil {
		http.Error(w, "invalid curl: "+err.Error(), http.StatusBadRequest)
		return
	}
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	if err := writeService(s.dir, name, text); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *uiServer) handleEdit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if !validServiceName(name) {
		http.Error(w, "invalid service name", http.StatusBadRequest)
		return
	}
	text, err := readService(s.dir, name)
	if err != nil {
		http.Error(w, "no stored curl for "+name, http.StatusNotFound)
		return
	}
	s.render(w, http.StatusOK, "edit", struct {
		Token string
		Name  string
		Curl  string
	}{s.token, name, text})
}

// handleGitignore appends the store's repo-relative path to the top-level
// .gitignore. It only runs when the human clicks the button.
func (s *uiServer) handleGitignore(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	st, ok := gitStoreStatus(s.dir)
	if !ok {
		http.Error(w, "not inside a git repository", http.StatusBadRequest)
		return
	}
	if err := appendGitignore(st.TopLevel, st.RelPath); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *uiServer) handleDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	name := strings.TrimSpace(r.PostFormValue("name"))
	if !validServiceName(name) {
		http.Error(w, "invalid service name", http.StatusBadRequest)
		return
	}
	if err := deleteService(s.dir, name); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *uiServer) render(w http.ResponseWriter, status int, tmpl string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := s.tpl.ExecuteTemplate(w, tmpl, data); err != nil {
		return
	}
}

func preview(text string) string {
	masked := maskSecrets(text)
	if len(masked) > 240 {
		masked = masked[:240] + "…"
	}
	return masked
}

func hostOf(req *Request) string {
	u, err := url.Parse(req.BaseURL)
	if err != nil {
		return req.BaseURL
	}
	return u.Host
}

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

// maskSecrets hides cookie values and the CSRF token for display. It matches
// each known cookie by name and the CSRF header, so short values cannot be
// replaced in unrelated parts of the command.
func maskSecrets(curlText string) string {
	req, err := parseCurl(curlText)
	if err != nil {
		return curlText
	}
	out := curlText
	for name := range req.Cookies {
		re := regexp.MustCompile(regexp.QuoteMeta(name) + `=[^;'"\s]*`)
		out = re.ReplaceAllStringFunc(out, func(m string) string {
			value := strings.TrimPrefix(m, name+"=")
			return name + "=" + maskValue(value)
		})
	}
	csrfRE := regexp.MustCompile(`(?i)(X-CSRF-Token:\s*)(\S+)`)
	out = csrfRE.ReplaceAllStringFunc(out, func(m string) string {
		loc := csrfRE.FindStringSubmatchIndex(m)
		return m[:loc[4]] + maskValue(m[loc[4]:loc[5]])
	})
	return out
}
