# Editable Container ID Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Let the human replace a stored curl's container ID from the UI and store the rewritten curl.

**Architecture:** One helper in `ui.go` rewrites `/containers/<id>` in a curl text; `handleSave` applies it under an explicit precedence rule; `ui.html` turns the container cell into an input and submits `container`.

**Tech Stack:** Go 1.22 stdlib, existing `uiServer`, `net/http/httptest`.

**Spec:** `docs/superpowers/specs/2026-12-03-container-id-edit-design.md`

## Global Constraints

- Full 64 lowercase hex ID only: `^[0-9a-f]{64}$`. No short IDs, names, uppercase.
- Atomic write via existing `writeService`; never write on a 400.
- Rewrite only the `/containers/<id>` path segment; leave every other byte of the curl untouched.
- Precedence: submitted container != stored container → curl wins; equal (or field empty) → field wins.
- Agent rule unchanged: the human changes containers; no CLI flag, no discovery.

## Review Focus

1. A pasted new curl must not be rewritten back to the stale ID pre-filled in the container cell.
2. ID input containing `/`, `?`, `..`, or uppercase must never reach the URL.
3. Rewrite must be byte-exact outside the container segment (cookies, CSRF, query, `-k`, Docker version segment).
4. Corrupt stored curl plus a container value must 400 and leave the file untouched.
5. A curl path without `/containers/` and a non-empty container field must 400.

---

### Task 1: Rewrite helper and validation

**Files:**
- Modify: `ui.go`
- Test: `ui_test.go`

**Interfaces:**
- Produces:
  - `func validContainerID(s string) bool` — true only for `^[0-9a-f]{64}$`.
  - `func rewriteContainer(curlText, id string) (string, error)` — replaces the ID in the first `/containers/<id>` occurrence; error when the segment is absent.

- [ ] **Step 1: Write the failing tests**

```go
const fullID = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func TestValidContainerID(t *testing.T) {
	if !validContainerID(fullID) {
		t.Error("full lowercase id rejected")
	}
	for _, s := range []string{"", "abc", strings.ToUpper(fullID), fullID[:63], fullID + "0", fullID + "/x", "../" + fullID} {
		if validContainerID(s) {
			t.Errorf("validContainerID(%q) = true, want false", s)
		}
	}
}

func TestRewriteContainer(t *testing.T) {
	in := `curl 'https://h/api/endpoints/2/docker/v1.41/containers/8f3a1c2d9e/logs?tail=5&timestamps=0' -H 'X-CSRF-Token: tok' -b 'portainer_api_key=k' -k`
	got, err := rewriteContainer(in, fullID)
	if err != nil {
		t.Fatalf("rewriteContainer: %v", err)
	}
	want := strings.Replace(in, "containers/8f3a1c2d9e", "containers/"+fullID, 1)
	if got != want {
		t.Errorf("rewrite = %q, want %q", got, want)
	}
	if _, err := rewriteContainer(`curl 'https://h/api/endpoints/2/docker/version'`, fullID); err == nil {
		t.Error("path without /containers/ should error")
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./... -run 'TestValidContainerID|TestRewriteContainer'`
Expected: FAIL, `undefined: validContainerID`

- [ ] **Step 3: Implement in `ui.go`**

`validContainerID` uses a compiled `^[0-9a-f]{64}$`. `rewriteContainer` uses
`regexp.MustCompile("/containers/[^/?#]+")` with `FindStringIndex`; no match →
`errors.New("curl has no container in its path")`; otherwise splice
`"/containers/" + id` into that range.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./... -run 'TestValidContainerID|TestRewriteContainer' -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add ui.go ui_test.go
git commit -m "feat: rewrite a curl's container id"
```

---

### Task 2: Apply it on save

**Files:**
- Modify: `ui.go`
- Test: `ui_test.go`

**Interfaces:**
- Consumes: `validContainerID`, `rewriteContainer`, `readService`.

- [ ] **Step 1: Write the failing handler tests**

```go
func TestSaveRewritesContainerWhenTextareaUntouched(t *testing.T) {
	s, h := newTestServer(t)
	if rec := postForm(h, "/save?t=testtoken", url.Values{"name": {"api"}, "curl": {goodCurl}}); rec.Code != http.StatusSeeOther {
		t.Fatal(rec.Code)
	}
	rec := postForm(h, "/save?t=testtoken", url.Values{"name": {"api"}, "curl": {goodCurl}, "container": {fullID}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	got, _ := readService(s.dir, "api")
	if !strings.Contains(got, "containers/"+fullID+"/") {
		t.Errorf("stored curl not rewritten: %s", got)
	}
	if !strings.Contains(got, "portainer_api_key=k") || !strings.Contains(got, "X-CSRF-Token: tok") {
		t.Error("rewrite changed the credentials")
	}
}

func TestSavePastedCurlWinsOverStaleContainer(t *testing.T) {
	s, h := newTestServer(t)
	postForm(h, "/save?t=testtoken", url.Values{"name": {"api"}, "curl": {goodCurl}})
	newCurl := strings.Replace(goodCurl, "containers/abc", "containers/def", 1)
	rec := postForm(h, "/save?t=testtoken", url.Values{"name": {"api"}, "curl": {newCurl}, "container": {fullID}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d", rec.Code)
	}
	got, _ := readService(s.dir, "api")
	if !strings.Contains(got, "containers/def/") || strings.Contains(got, fullID) {
		t.Errorf("stale container overwrote the pasted curl: %s", got)
	}
}

func TestSaveRejectsBadContainer(t *testing.T) {
	s, h := newTestServer(t)
	postForm(h, "/save?t=testtoken", url.Values{"name": {"api"}, "curl": {goodCurl}})
	for _, bad := range []string{"abc", strings.ToUpper(fullID), fullID + "/x"} {
		rec := postForm(h, "/save?t=testtoken", url.Values{"name": {"api"}, "curl": {goodCurl}, "container": {bad}})
		if rec.Code != http.StatusBadRequest {
			t.Errorf("container %q status = %d, want 400", bad, rec.Code)
		}
	}
	if got, _ := readService(s.dir, "api"); !strings.Contains(got, "containers/abc/") {
		t.Errorf("file changed after a rejected id: %s", got)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./... -run 'TestSaveRewrites|TestSavePasted|TestSaveRejectsBadContainer'`
Expected: FAIL (no rewrite happens yet).

- [ ] **Step 3: Implement precedence in `handleSave`**

After `parseCurl(text)` succeeds: read the stored text (ignore error); extract
its container with `containerIDFull` (regexp, full match, not the 12-char
display helper); read the submitted curl's container the same way. If the
`container` field is non-empty and the two containers are equal → call
`rewriteContainer`, 400 on error; if they differ → skip the field. Then
re-`parseCurl` the final text and write.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./...`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add ui.go ui_test.go
git commit -m "feat: apply the container id on save"
```

---

### Task 3: UI cell, docs, install

**Files:**
- Modify: `ui.html`, `README.md`, `skills/portlog/SKILL.md`, `/home/developer/.config/opencode/skills/portlog/SKILL.md`

- [ ] **Step 1: Container cell becomes an input**

Replace the read-only `<span class="target">` with
`<input class="cell-name" form="f-<name>" type="text" name="container" value="{{.ContainerFull}}" title="{{.ContainerFull}}" ...>`.
Add `ContainerFull` (full, untruncated) to `serviceRow` in `ui.go`; keep
`containerID` (12-char) only where still needed. The add-row has no container
field.

- [ ] **Step 2: Tests and build**

Run: `gofmt -l . && go vet ./... && go test ./... && go build -o portlog .`
Expected: clean, 30+ tests pass.

- [ ] **Step 3: Docs**

README: one line under the UI section — editing the container cell rewrites the
curl, full 64-hex ID required, pasting a whole new curl takes precedence.
Skill: one line in "Stored curls" — the human may replace only the container ID
in `portlog ui`; the agent never does.

- [ ] **Step 4: Install**

```bash
cp portlog ~/.local/bin/.portlog.new && mv ~/.local/bin/.portlog.new ~/.local/bin/portlog
diff skills/portlog/SKILL.md ~/.config/opencode/skills/portlog/SKILL.md
```

- [ ] **Step 5: Commit**

```bash
git add ui.go ui.html ui_test.go README.md skills/portlog/SKILL.md
git commit -m "feat: edit the container id from the table"
```
