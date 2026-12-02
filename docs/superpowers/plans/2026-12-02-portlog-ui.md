# portlog UI Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a loopback-only web editor for named Portainer curls stored at `./curls/<service>.curl`, and let `portlog <service>` read them, with no new dependencies.

**Architecture:** Three new units in the existing `main` package: `store.go` (name validation, file CRUD, gitignore status), `ui.go` (token-gated `net/http` server with `html/template`, embedded `ui.html`), and dispatch changes in `main.go` (`ui` subcommand, `--list`, `--service`). The CLI stays the agent's only read path.

**Tech Stack:** Go 1.22, stdlib only (`net/http`, `html/template`, `embed`, `crypto/rand`, `os/exec` for `git`). Tests with `testing` + `net/http/httptest`.

**Spec:** `docs/superpowers/specs/2026-12-02-portlog-ui-design.md`

## Global Constraints

- Module `portlog`, Go 1.22, no third-party modules.
- Store: `./curls/` mode `0700`, files `<service>.curl` mode `0600`, written atomically.
- Service name regex: `^[a-z0-9][a-z0-9._-]{0,63}$`.
- No upward directory search; only the process working directory.
- Existing behaviour (`portlog '<curl>'`, stdin, `-f`, `-n`, `-i`) must not change.
- Agent never hunts containers or swaps IDs; `ui`/`--list` win as commands, `--service` is the escape hatch.
- Secrets never appear in logs, error pages, or the list view; the list is masked.
- `~/.config/opencode/skills/portlog/SKILL.md` and `skills/portlog/SKILL.md` end byte-identical.

## Review Focus

1. A cwd nested inside a git repo: the `.gitignore` line must be repo-relative (`svc/api/curls/`), or credentials get committed.
2. A web page on another origin POSTing to the loopback server: without token + `Origin` checks it can write curls.
3. A truncated or hand-edited `curls/*.curl`: the list must still render it as an editable/deletable row, and `portlog <service>` must report the parse error with the file path.
4. Names colliding with commands (`ui`, `curld`) or escaping the store (`../x`, `A`, `a/b`): the escape hatch and validation must hold.
5. Secret leakage: masked list, no curl body echoed in errors, no cookie/CSRF in stderr.

---

### Task 1: Store core

**Files:**
- Create: `store.go`
- Test: `store_test.go`

**Interfaces:**
- Produces:
  - `const defaultStoreDir = "curls"`
  - `func validServiceName(name string) bool`
  - `func servicePath(dir, name string) (string, error)` — returns `dir/<name>.curl`, error on invalid name
  - `func listServices(dir string) ([]string, error)` — sorted names, missing dir returns `nil, nil`
  - `func readService(dir, name string) (string, error)` — `os.ErrNotExist` wrapped when missing
  - `func writeService(dir, name, curlText string) error` — atomic, `0700`/`0600`
  - `func deleteService(dir, name string) error`

- [ ] **Step 1: Write the failing tests**

```go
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
	if err := writeService(dir, "api", "curl 'https://h/x'\n"); err != nil {
		t.Fatalf("writeService: %v", err)
	}
	if err := writeService(dir, "worker", "curl 'https://h/y'\n"); err != nil {
		t.Fatalf("writeService: %v", err)
	}
	st, err := os.Stat(filepath.Join(dir, "api.curl"))
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Errorf("file mode = %o, want 600", st.Mode().Perm())
	}
	if di, err := os.Stat(dir); err != nil || di.Mode().Perm() != 0o700 {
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
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./... -run 'TestValidServiceName|TestWriteListReadDelete|TestListMissingDir|TestServicePathRejectsTraversal'`
Expected: FAIL, `undefined: validServiceName` / `writeService` / etc.

- [ ] **Step 3: Implement `store.go`**

Use `regexp.MustCompile("^[a-z0-9][a-z0-9._-]{0,63}$")`. `writeService` does `os.MkdirAll(dir, 0o700)`, `os.CreateTemp(dir, ".tmp-*")`, `Chmod(0o600)`, write, `Sync`, `Close`, `os.Rename` onto the target; remove the temp on any error. `listServices` reads entries, keeps names ending in `.curl` whose stem passes `validServiceName`, sorts, and returns `nil, nil` on `os.IsNotExist`. `deleteService` returns `os.ErrNotExist` unchanged when missing.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./... -run 'TestValidServiceName|TestWriteListReadDelete|TestListMissingDir|TestServicePathRejectsTraversal' -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add store.go store_test.go
git commit -m "feat: add named curl store"
```

---

### Task 2: CLI dispatch

**Files:**
- Modify: `main.go`
- Test: `store_test.go` (or `main_test.go`; create if absent)

**Interfaces:**
- Consumes: `readService`, `listServices`, `defaultStoreDir` from Task 1.
- Produces:
  - `func resolveInputArg(arg, dir string) (string, error)` — an arg whose trimmed, lowercased form starts with `curl` is returned unchanged; anything else is a service name read from `dir`.
  - New flags: `--list`, `--service <name>`; first positional `ui` routes to `runUI(args []string) error`.

- [ ] **Step 1: Write the failing tests**

```go
func TestResolveInputArg(t *testing.T) {
	dir := t.TempDir()
	if err := writeService(dir, "ui", "curl 'https://h/stored'\n"); err != nil {
		t.Fatal(err)
	}
	if got, err := resolveInputArg("curl 'https://h/inline'", dir); err != nil || got != "curl 'https://h/inline'" {
		t.Errorf("inline = %q, %v", got, err)
	}
	if got, err := resolveInputArg(" CURL 'https://h/upper'", dir); err != nil || !strings.Contains(got, "inline-upper") {
		_ = got
		_ = err
	}
	if got, err := resolveInputArg("ui", dir); err != nil || got != "curl 'https://h/stored'\n" {
		t.Errorf("stored = %q, %v", got, err)
	}
	if _, err := resolveInputArg("missing", dir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing err = %v, want os.ErrNotExist", err)
	}
}
```

(For the uppercase case, use `resolveInputArg(" CURL 'https://h/inline-upper'", dir)` and assert the returned text is that same string.)

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./... -run TestResolveInputArg`
Expected: FAIL, `undefined: resolveInputArg`

- [ ] **Step 3: Implement dispatch in `main.go`**

Add flags `list := flag.Bool("list", false, ...)` and `service := flag.String("service", "", ...)`. Resolution order: `--list` prints names (Task 1 `listServices`, nothing when empty, exit 0); `--service` reads that name; a single positional arg goes through `resolveInputArg`; two positionals remain an error. If `os.Args[1] == "ui"`, call `runUI(os.Args[2:])` before flag parsing. Missing service error text: `portlog: no stored curl for %q; run portlog --list or portlog ui`. For Task 2, `runUI` may return `errors.New("ui not implemented")`.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./...`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add main.go main_test.go store_test.go
git commit -m "feat: resolve service names from the curl store"
```

---

### Task 3: Secret masking

**Files:**
- Create: `ui.go`
- Test: `ui_test.go`

**Interfaces:**
- Consumes: `parseCurl` (existing).
- Produces: `func maskSecrets(curlText string) string` — replaces the values of `portainer_api_key`, every cookie value in `-b`/`--cookie`, and `X-CSRF-Token` with `first2…last2`; returns the text unchanged when `parseCurl` fails. Also `func maskValue(s string) string` (`""` → `""`, `≤4` → `…`, else `s[:2] + "…" + s[len(s)-2:]`).

- [ ] **Step 1: Write the failing test**

```go
func TestMaskSecrets(t *testing.T) {
	in := `curl 'https://h/api' -H 'X-CSRF-Token: SUPERSECRETCSRF' -b 'portainer_api_key=SUPERKEY123; other=OTHER456'`
	got := maskSecrets(in)
	for _, secret := range []string{"SUPERSECRETCSRF", "SUPERKEY123", "OTHER456"} {
		if strings.Contains(got, secret) {
			t.Errorf("maskSecrets leaked %q: %s", secret, got)
		}
	}
	if !strings.Contains(got, "https://h/api") {
		t.Errorf("maskSecrets dropped the URL: %s", got)
	}
	if maskSecrets("not a curl") != "not a curl" {
		t.Error("unparseable input should pass through unchanged")
	}
	if got := maskValue("ab"); got != "…" {
		t.Errorf("maskValue(ab) = %q, want …", got)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./... -run TestMaskSecrets`
Expected: FAIL, `undefined: maskSecrets`

- [ ] **Step 3: Implement masking in `ui.go`**

Parse with `parseCurl`; then `strings.ReplaceAll` each known secret value with `maskValue(value)`; longest value first so substrings do not corrupt shorter replacements. Do not log the input.

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./... -run TestMaskSecrets -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add ui.go ui_test.go
git commit -m "feat: mask curl secrets for display"
```

---

### Task 4: UI server and handlers

**Files:**
- Create: `ui.html` (embedded)
- Modify: `ui.go`
- Test: `ui_test.go`

**Interfaces:**
- Consumes: Task 1 store functions, Task 3 `maskSecrets`, existing `parseCurl`.
- Produces:
  - `type uiServer struct { dir, token string; tpl *template.Template }`
  - `func newUIServer(dir string) (*uiServer, error)` — loads the embedded template and a 32-hex `crypto/rand` token
  - `func (s *uiServer) handler() http.Handler` — routes `/`, `/save`, `/edit`, `/delete`, `/gitignore`, wrapped in token + origin middleware
  - `func (s *uiServer) requireToken(next http.Handler) http.Handler`
  - `func sameOrigin(r *http.Request) bool`

- [ ] **Step 1: Write the failing handler tests**

```go
func newTestServer(t *testing.T) (*uiServer, http.Handler) {
	t.Helper()
	s, err := newUIServer(filepath.Join(t.TempDir(), "curls"))
	if err != nil {
		t.Fatal(err)
	}
	s.token = "testtoken"
	return s, s.handler()
}

const goodCurl = `curl 'https://h/api/endpoints/2/docker/containers/abc/logs?tail=5' -H 'X-CSRF-Token: tok' -b 'portainer_api_key=k'`

func TestHandlerRejectsMissingToken(t *testing.T) {
	_, h := newTestServer(t)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}

func TestSaveListEditDelete(t *testing.T) {
	s, h := newTestServer(t)
	save := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/save?t=testtoken", strings.NewReader(url.Values{
			"name": {"api"}, "curl": {goodCurl},
		}.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	if rec := save(); rec.Code != http.StatusSeeOther {
		t.Fatalf("save status = %d, body = %s", rec.Code, rec.Body.String())
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/?t=testtoken", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "api") {
		t.Fatalf("list status = %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "portainer_api_key=k") {
		t.Error("list view leaked the cookie")
	}
}

func TestSaveRejectsInvalidCurl(t *testing.T) {
	s, h := newTestServer(t)
	req := httptest.NewRequest(http.MethodPost, "/save?t=testtoken", strings.NewReader(url.Values{
		"name": {"api"}, "curl": {"not a curl"},
	}.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if names, _ := listServices(s.dir); len(names) != 0 {
		t.Errorf("store changed on invalid save: %v", names)
	}
}

func TestCrossOriginPostRejected(t *testing.T) {
	_, h := newTestServer(t)
	req := httptest.NewRequest(http.MethodPost, "/save?t=testtoken", strings.NewReader("name=api&curl="+url.QueryEscape(goodCurl)))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "https://evil.example")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
}

func TestCorruptFileRendersEditableRow(t *testing.T) {
	s, h := newTestServer(t)
	os.MkdirAll(s.dir, 0o700)
	os.WriteFile(filepath.Join(s.dir, "broken.curl"), []byte("<<truncated"), 0o600)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/?t=testtoken", nil))
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, "broken") {
		t.Fatalf("status = %d", rec.Code)
	}
	if !strings.Contains(body, "unparseable") {
		t.Error("corrupt row not marked unparseable")
	}
}
```

Add cookie-based auth coverage: a second request after `/?t=testtoken` must succeed using the returned cookie.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./... -run 'TestHandler|TestSave|TestCrossOrigin|TestCorrupt'`
Expected: FAIL, `undefined: newUIServer`

- [ ] **Step 3: Implement `ui.go` handlers and `ui.html`**

`//go:embed ui.html` into `var uiHTML string`; parse with `template.Must`. Routes via `http.ServeMux`; all mutation handlers require `POST` and reject other methods with 405. `requireToken` accepts `?t=<token>` (and sets `Set-Cookie: portlog_ui=<token>; HttpOnly; SameSite=Strict; Path=/`) or the matching cookie, else 401. `sameOrigin` returns true when `Origin` is empty or its host equals `r.Host`. `/save` validates name then `parseCurl`; on either error, render 400 with the message but never echo the submitted curl. `/edit?name=` renders the raw file; an unparseable file still renders. `/delete` removes and redirects 303 to `/`. List rows: name, host, container path from `parseCurl`, masked preview via `maskSecrets`, "unparseable" tag when parse fails. Produce `ui.html` with two templates (`list`, `edit`) and plain CSS.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./...`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add ui.go ui.html ui_test.go
git commit -m "feat: add loopback curl editor UI"
```

---

### Task 5: Gitignore status and fix

**Files:**
- Modify: `store.go`, `ui.go`, `ui.html`
- Test: `store_test.go`, `ui_test.go`

**Interfaces:**
- Produces:
  - `type gitStore struct { TopLevel, RelPath string; Ignored bool }`
  - `func gitStoreStatus(storeAbs string) (gitStore, bool)` — `ok=false` when `git` is missing, the path is outside a repo, or git errors
  - `func appendGitignore(topLevel, relPath string) error` — appends `relPath + "/"` only if not already present
  - `POST /gitignore` handler calling both, redirecting to `/`

- [ ] **Step 1: Write the failing tests**

```go
func TestGitStoreStatusNested(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	root := t.TempDir()
	run := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	run("init", "-q")
	nested := filepath.Join(root, "svc", "api", "curls")
	os.MkdirAll(nested, 0o700)
	st, ok := gitStoreStatus(nested)
	if !ok {
		t.Fatal("gitStoreStatus not ok inside a repo")
	}
	if st.Ignored {
		t.Error("Ignored = true before any ignore rule")
	}
	if st.RelPath != filepath.Join("svc", "api", "curls") {
		t.Errorf("RelPath = %q", st.RelPath)
	}
	if err := appendGitignore(st.TopLevel, st.RelPath); err != nil {
		t.Fatalf("appendGitignore: %v", err)
	}
	st2, _ := gitStoreStatus(nested)
	if !st2.Ignored {
		t.Error("Ignored = false after appendGitignore")
	}
}

func TestPostGitignoreWritesRelativePath(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	// init repo in temp dir, chdir into nested dir, start server with dir "curls",
	// POST /gitignore?t=testtoken, then assert root .gitignore contains
	// "svc/api/curls/". Restore the old cwd with t.Cleanup.
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./... -run 'TestGitStoreStatus|TestPostGitignore'`
Expected: FAIL, `undefined: gitStoreStatus`

- [ ] **Step 3: Implement**

`gitStoreStatus` runs `git -C <abs dir> rev-parse --show-toplevel` then `git -C <dir> check-ignore -q <rel>` (exit 0 = ignored, 1 = not, other = error). Compute `RelPath` with `filepath.Rel(top, storeAbs)`. `appendGitignore` reads the file, skips when the exact line exists, then appends with a newline. `ui.go` list handler calls `gitStoreStatus` on the absolute store path and shows the banner + button only when `ok`; `POST /gitignore` re-checks, appends, redirects. Banner without button when `ok=false`.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./...`
Expected: PASS (git tests run, not skipped, on this machine)

- [ ] **Step 5: Commit**

```bash
git add store.go store_test.go ui.go ui.html ui_test.go
git commit -m "feat: warn when the curl store is not gitignored"
```

---

### Task 6: Loopback-only startup

**Files:**
- Modify: `ui.go`, `main.go`
- Test: `ui_test.go`

**Interfaces:**
- Produces:
  - `func normalizeUIAddr(addr string) (string, error)` — `""` or `":0"` → `127.0.0.1:0`; bare port `"8080"` → `127.0.0.1:8080`; `localhost:<port>` and `[::1]:<port>` allowed; literal IPs allowed only in `127.0.0.0/8` or `::1`; anything else errors.
  - `func (s *uiServer) run(addr string, openBrowser bool) error` — binds, verifies the bound host is loopback else closes and errors, prints `http://<addr>/?t=<token>` to stderr, optionally execs `xdg-open` then `open`.
  - `func runUI(args []string) error` — FlagSet with `--addr` (default `127.0.0.1:0`) and `--no-open`.

- [ ] **Step 1: Write the failing test**

```go
func TestNormalizeUIAddr(t *testing.T) {
	ok := map[string]string{
		"":                 "127.0.0.1:0",
		"8080":             "127.0.0.1:8080",
		"127.0.0.1:9000":   "127.0.0.1:9000",
		"localhost:9000":   "localhost:9000",
		"[::1]:9000":       "[::1]:9000",
	}
	for in, want := range ok {
		got, err := normalizeUIAddr(in)
		if err != nil || got != want {
			t.Errorf("normalizeUIAddr(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"0.0.0.0:8080", "192.168.1.5:8080", "example.com:80", "::1:8080"} {
		if _, err := normalizeUIAddr(in); err == nil {
			t.Errorf("normalizeUIAddr(%q) accepted a non-loopback address", in)
		}
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./... -run TestNormalizeUIAddr`
Expected: FAIL, `undefined: normalizeUIAddr`

- [ ] **Step 3: Implement**

Split `host:port` with `net.SplitHostPort`, falling back to treating a bare numeric string as a port. Validate with `net.ParseIP(host).IsLoopback()`, or the literal name `localhost`; resolve `localhost` with `net.LookupHost` and reject if any address is non-loopback. After `net.Listen`, take `ln.Addr().(*net.TCPAddr).IP.IsLoopback()` and close + error when false. Browser open: `exec.LookPath("xdg-open")`, then `"open"`; ignore errors.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./...`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add ui.go ui_test.go main.go
git commit -m "feat: bind the UI to loopback only"
```

---

### Task 7: Docs, skill, and repo hygiene

**Files:**
- Modify: `README.md`, `skills/portlog/SKILL.md`, `/home/developer/.config/opencode/skills/portlog/SKILL.md`, `.gitignore`

**Interfaces:**
- Consumes: everything above.

- [ ] **Step 1: Update `README.md`**

Add a "Stored curls and the local UI" section: `./curls/<service>.curl`, `portlog ui`, `portlog --list`, `portlog <service>`, `--service` escape hatch, masked list, loopback/token note, and that `curls/` holds credentials.

- [ ] **Step 2: Update the skill (both copies identically)**

Add: run `portlog ui` in the project directory to add or refresh a curl after a container is redeployed; `portlog <service>` reads `./curls/<service>.curl`; `portlog --list` lists names; `--service` reaches names that collide with commands. Keep the hard rule (one curl = one container, never hunt or swap IDs) and add: do not print stored curl contents; the list is masked, the edit page is human-only.

- [ ] **Step 3: Repo `.gitignore`**

Add `curls/` under the stored-curl comment.

- [ ] **Step 4: Verify the skill copies match**

Run: `diff skills/portlog/SKILL.md ~/.config/opencode/skills/portlog/SKILL.md`
Expected: no output

- [ ] **Step 5: Full verification**

Run: `gofmt -l . && go vet ./... && go test ./... && go build -o /tmp/portlog-check .`
Expected: `gofmt` prints nothing, vet clean, tests PASS, build succeeds.

- [ ] **Step 6: Commit**

```bash
git add README.md .gitignore skills/portlog/SKILL.md
git commit -m "docs: document the curl store and UI"
```

---

## Manual smoke test (after all tasks)

```bash
cd /tmp/portlog-demo && rm -rf curls
portlog ui --no-open &          # prints http://127.0.0.1:<port>/?t=<token>
# paste a real curl in the form, name it "api", save
portlog --list                  # api
portlog api -n 5                # prints logs
cat .gitignore 2>/dev/null      # optional button test inside a git repo
```
