# Shared Curl Derivation Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** One stored curl per container, usable by both `portlog` and `portsh` by deriving the other operation from the URL path.

**Architecture:** Two small path transforms, one per repo: portlog turns `/exec` into `/logs`; portsh turns `/logs` into `/exec` with a default JSON body. Detection is always the URL path, never the file name.

**Tech Stack:** Go 1.22 (portlog) / 1.25 (portsh), stdlib only.

**Spec:** `docs/superpowers/specs/2026-12-03-shared-curl-derivation-design.md`

## Global Constraints

- One transform only: `/logs` ↔ `/exec`. Any other non-container path keeps today's error.
- Never touch cookie, CSRF, `-k`, host, endpoint id, or Docker version segment.
- portsh drops the logs query string when deriving an exec request.
- portsh's default exec body: `{"Cmd":["/bin/sh"],"Tty":true,"AttachStdin":true,"AttachStdout":true,"AttachStderr":true}`; `--cmd` rewrites it afterwards.
- UI and store format unchanged; the `-exec` name suffix becomes optional.
- The agent still never swaps container ids.

## Review Focus

1. An exec curl fed to `portlog` must not keep `/exec` (Portainer would reject the GET).
2. A logs curl fed to `portsh` must not keep `tail`/`timestamps` in the exec URL.
3. A derived exec body must be valid JSON before `--cmd` rewrites it, and `AttachStdin` must stay true for interactive shells.
4. A non-container curl must still fail loudly in both tools.
5. Exec curls must keep working exactly as before (no double transform).

---

### Task 1: portlog derives a logs request from an exec curl

**Files:**
- Modify: `curl.go`, `main.go`
- Test: `portlog_test.go`

**Interfaces:**
- Produces: `func derivedLogsPath(path string) string` — `/containers/<id>/exec` → `/containers/<id>/logs`; any other path unchanged.

- [ ] **Step 1: Write the failing test**

```go
func TestDerivedLogsPath(t *testing.T) {
	cases := map[string]string{
		"/api/endpoints/2/docker/containers/abc/exec":     "/api/endpoints/2/docker/containers/abc/logs",
		"/api/endpoints/2/docker/v1.41/containers/abc/exec": "/api/endpoints/2/docker/v1.41/containers/abc/logs",
		"/api/endpoints/2/docker/containers/abc/logs":     "/api/endpoints/2/docker/containers/abc/logs",
		"/api/endpoints/2/docker/version":                 "/api/endpoints/2/docker/version",
	}
	for in, want := range cases {
		if got := derivedLogsPath(in); got != want {
			t.Errorf("derivedLogsPath(%q) = %q, want %q", in, got, want)
		}
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./... -run TestDerivedLogsPath`
Expected: FAIL, `undefined: derivedLogsPath`

- [ ] **Step 3: Implement**

`derivedLogsPath` uses `strings.HasSuffix(path, "/exec")` + `strings.TrimSuffix`; in `main`, after `parseInput` succeeds, set `req.Path = derivedLogsPath(req.Path)` before fetching/following.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./...`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add curl.go main.go portlog_test.go
git commit -m "feat: read logs from a stored exec curl"
```

---

### Task 2: portsh derives an exec request from a logs curl

**Files:**
- Modify: `curl.go`, `main.go`, `exec.go`
- Test: `main_test.go`, `curl_test.go`

**Interfaces:**
- Produces:
  - `func isContainerLogsPath(path string) bool`
  - `func defaultExecBody() []byte`
  - `func deriveExec(c curlRequest) (curlRequest, error)` — logs path → `/exec`, `RawQuery` cleared, body set; exec path returned unchanged.
- Consumes: existing `parseCurl` (relaxed to accept logs and require a body only for exec).

- [ ] **Step 1: Write the failing tests**

```go
func TestDeriveExecFromLogsCurl(t *testing.T) {
	raw := `curl 'https://h/api/endpoints/2/docker/containers/abc/logs?tail=100&timestamps=0' -H 'X-CSRF-Token: t' -b 'portainer_api_key=k'`
	c, err := parseCurl(raw)
	if err != nil {
		t.Fatalf("parseCurl: %v", err)
	}
	got, err := deriveExec(c)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(got.url.Path, "/containers/abc/exec") {
		t.Errorf("path = %q", got.url.Path)
	}
	if got.url.RawQuery != "" {
		t.Errorf("logs query kept: %q", got.url.RawQuery)
	}
	var body map[string]any
	if err := json.Unmarshal(got.body, &body); err != nil {
		t.Fatalf("body not JSON: %v", err)
	}
	if got, _ := body["AttachStdin"].(bool); !got {
		t.Error("AttachStdin should be true for an interactive shell")
	}
}

func TestDeriveExecKeepsExecCurl(t *testing.T) {
	raw := `curl 'https://h/api/endpoints/2/docker/containers/abc/exec' -X POST -H 'X-CSRF-Token: t' -b 'portainer_api_key=k' --data '{"Cmd":["bash"],"Tty":true}'`
	c, err := parseCurl(raw)
	if err != nil {
		t.Fatal(err)
	}
	got, err := deriveExec(c)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got.body), "bash") || !strings.HasSuffix(got.url.Path, "/exec") {
		t.Errorf("exec curl changed: %q %s", got.url.Path, got.body)
	}
}

func TestParseCurlRejectsUnknownContainerPath(t *testing.T) {
	raw := `curl 'https://h/api/endpoints/2/docker/containers/abc/start' -H 'X-CSRF-Token: t' -b 'portainer_api_key=k'`
	if _, err := parseCurl(raw); err == nil {
		t.Error("non-container path accepted")
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./... -run 'TestDeriveExec|TestParseCurlRejects'`
Expected: FAIL (`parseCurl` rejects the logs path; `deriveExec` undefined).

- [ ] **Step 3: Implement**

- `parseCurl`: accept exec or logs paths; require valid JSON body only for exec.
- `deriveExec`: if logs path → replace the trailing `/logs` with `/exec`, set `RawQuery` to "", set body to `defaultExecBody()`; if exec path → return unchanged; otherwise error.
- `run()`: after `parseCurl`, call `deriveExec` before `--cmd` rewriting and `createExec`.
- Update the old error text to `cURL URL is not a Portainer container endpoint (logs or exec)`.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./...`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add curl.go main.go exec.go main_test.go curl_test.go
git commit -m "feat: exec into a container from a stored logs curl"
```

---

### Task 3: Docs, skills, install

**Files:**
- Modify: `portlog/README.md`, `portlog/skills/portlog/SKILL.md`,
  `/home/developer/.config/opencode/skills/portlog/SKILL.md`,
  `portsh/README.md`, `/home/developer/.config/opencode/skills/portsh/SKILL.md`

- [ ] **Step 1: Docs**

Replace the "`-exec` suffix" convention with: one curl per container, either
logs or exec; both tools derive the other. Keep the note that the agent never
changes container ids or prints curls. Update portsh's failure-mode table entry
that quotes the old URL error text.

- [ ] **Step 2: Verify and install**

```bash
cd /home/developer/personal/portlog && gofmt -l . && go vet ./... && go test ./... && go build -o portlog .
cp portlog ~/.local/bin/.portlog.new && mv ~/.local/bin/.portlog.new ~/.local/bin/portlog
cp skills/portlog/SKILL.md ~/.config/opencode/skills/portlog/SKILL.md
cd /home/developer/personal/portsh && gofmt -l . && go vet ./... && go test ./... && go build -o portsh .
cp portsh ~/.local/bin/.portsh.new && mv ~/.local/bin/.portsh.new ~/.local/bin/portsh
```

- [ ] **Step 3: Commit both**

```bash
cd /home/developer/personal/portlog && git add README.md skills/portlog/SKILL.md && git commit -m "docs: one curl per container works for both tools"
cd /home/developer/personal/portsh && git add README.md && git commit -m "docs: one curl per container works for both tools"
```
