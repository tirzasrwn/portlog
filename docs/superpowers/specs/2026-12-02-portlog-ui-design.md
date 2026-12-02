# portlog UI — local curl store with a web editor

Date: 2026-12-02
Status: awaiting approval
Repo: `/home/developer/personal/portlog`

## Intent and why

Today the stored curl lives in `curl.txt` and is replaced with `xclip` or an
editor. During debugging, a container is redeployed, its ID changes, and the
stored curl dies; the user has to re-paste it into a file. The user finds
pasting into a web page much easier than editing a file, and wants a visible
list of services (`name -> curl`) so both they and the agent can see what is
configured.

The user explicitly rejected a global store: the curls must live in the
directory where the skill/tool is invoked, so each project has its own set.

## Goals

- A local web UI to create, update, list, and delete named curls.
- Service names are stable; updating a curl for a new container keeps the name.
- The agent reads the same store through the existing CLI (`portlog <service>`),
  not over HTTP.
- Zero new dependencies: Go stdlib only, single binary.
- Secrets stay out of git and out of logs.

## Non-goals

- No log viewer in the UI in v1 (fetching/rendering logs stays in the CLI).
- No container discovery: portlog never lists, locates, or switches containers.
- No remote access, TLS, multi-user auth, or accounts.
- No parent-directory search: only `<cwd>/curls/`, no walking up the tree.

## Anti-goals

- Printing the API key or CSRF token to the terminal, log files, or test output.
- Binding to anything other than loopback.
- Writing `.gitignore` without an explicit click.
- Silently accepting an unparseable curl, or writing outside `<cwd>/curls/`.

## Constraints

- Go 1.22, module `portlog`, no third-party modules.
- Existing behaviour (`portlog '<curl>'`, stdin, `-f`, `-n`, `-i`) must not change.
- The installed personal skill at `~/.config/opencode/skills/portlog/SKILL.md`
  and the repo copy `skills/portlog/SKILL.md` must stay byte-identical.
- The skill's hard rule stays: one curl = one container, agent never hunts or
  swaps container IDs; it asks the human for the curl of another service.

## Approaches considered

**A. Clipboard only.** Zero code: `xclip -o | portlog -n 50`. Cheapest, but no
names, no list, and re-copying is still required every time. Rejected: the user
wants a managed list.

**B. Named curl store with a global directory.** `portlog api` reads
`~/.config/portlog/curls/api.curl`. Small code (~40 lines), but the user wants
the store next to the project, not global. Rejected on that basis.

**C. Named curl store in cwd + local web editor (chosen).** Store at
`./curls/<service>.curl`; `portlog ui` serves a loopback-only editor over it;
`portlog <service>` consumes it. More code than B, but it is the workflow the
user asked for, and the CLI stays the agent's only path in.

## Design

### Store layout

```
<cwd>/curls/                  mode 0700, created on first save
<cwd>/curls/<service>.curl   mode 0600, byte-for-byte the pasted curl
```

- Service name: `^[a-z0-9][a-z0-9._-]{0,63}$`. Reject anything else (path
  separators, `..`, uppercase, spaces) with HTTP 400 / CLI error. This is the
  path-traversal guard.
- Writes are atomic: create temp file in `curls/`, `0600`, write, `fsync`,
  rename over target.
- Save over an existing name is an update (the container-changed flow).
- The file contains only the curl text plus a trailing newline; no metadata.

### CLI

- `portlog <service>` — if the argument (trimmed) starts with `curl`, treat it
  as an inline curl exactly as today. Otherwise resolve
  `./curls/<service>.curl`. Missing file: `portlog: no stored curl for
  "<service>"; run `portlog --list` or `portlog ui``.
- `portlog --list` — print service names only (never contents), one per line,
  sorted. Empty store prints nothing and exits 0.
- `ui` and `--list` always win as commands. A stored service named `ui` or
  starting with `curl` is reachable with the escape hatch
  `portlog --service <name>`. `--service` never parses inline curl.
- stdin, `-f`, `-n`, `-i` keep working; stdin wins only when no positional arg.
- A stored file that fails `parseCurl` (hand-edited, truncated) errors with the
  parse message plus the file path; it must not be reported as "no such service".
- `portlog ui [--addr 127.0.0.1:0]` — start the editor. Default port is an
  ephemeral port chosen by the OS. `--addr` accepts a bare port (means
  `127.0.0.1:<port>`), `localhost`, `[::1]`, or a literal `127.0.0.0/8` address;
  after listening, the bound address is checked and the server refuses to serve
  if it is not loopback. Any other address is refused before binding.
- No upward directory search; only the process working directory.

### UI

Server-rendered `html/template` embedded with `go:embed`. No JavaScript needed
for CRUD. One template file.

- `GET /` — list of services with a masked preview (host, container path,
  `portainer_api_key=ab…yz`, CSRF masked) plus a paste form: name + curl
  textarea. A file that fails `parseCurl` renders as an "unparseable" row that
  stays editable and deletable; one bad file never breaks the page or locks the
  human out. A banner warns that `curls/` holds credentials and, when the cwd is
  inside a git repo and `curls/` is not ignored, offers a button to append the
  store's repo-relative path (`curls/` at the root, `svc/api/curls/` when nested)
  to the repo's top-level `.gitignore`.
- `POST /save` — validate the name, run `parseCurl` on the body; on error
  return 400 with the parse message and write nothing; on success write and
  redirect to `/`.
- `GET /edit?name=` — full textarea for that service (raw curl, needed for
  editing), plus delete.
- `POST /delete` — remove the file, redirect to `/`.
- Startup prints `http://127.0.0.1:<port>/?t=<token>` to stderr and tries
  `xdg-open` (then `open`) best-effort; failure to open is not fatal.

### Security

- Bind loopback only; reject any other `--addr` value.
- Token: 32 hex chars from `crypto/rand`, per-process, never written to disk.
  First request carrying `?t=<token>` sets an `HttpOnly; SameSite=Strict`
  cookie; every later request without a valid token or cookie gets 401.
- Mutating routes require `POST`. If an `Origin` header is present, its host
  must equal the request `Host`; otherwise 403. No CORS headers are sent.
- Secrets are never logged. Error pages echo only parse errors, never the
  submitted curl body.
- The UI shows raw curl only on the explicit edit page; the list is masked.
- The UI does not validate that the container still exists — an expired curl
  fails at fetch time in the CLI, as today.

### Failure modes

| Situation | Result |
|---|---|
| invalid service name | 400 / CLI error, nothing written |
| curl fails `parseCurl` | 400 with the parse error, nothing written |
| `curls/` missing | created `0700` on first save |
| missing token/cookie | 401 |
| cross-origin POST | 403 |
| `--addr` not loopback | refusal at startup |
| port already taken | startup error, non-zero exit |
| `.gitignore` not writable when clicked | banner error, server keeps running |

### Files touched

- `store.go` (new): name validation, list, read, atomic write, delete, gitignore
  detection and append. Gitignore detection shells out to
  `git rev-parse --show-toplevel` and `git check-ignore -q <relpath>`; when
  `git` is absent or the cwd is outside a repo, the banner shows without the
  button. The appended line is the store path relative to the repo root
  (`curls/` or `svc/api/curls/`), not a literal `curls/`.
- `ui.go` (new): server, token/cookie middleware, origin check, handlers,
  templates.
- `ui.html` (new, embedded): list, form, edit page.
- `main.go`: `ui` subcommand, `--list`, service-name resolution.
- `store_test.go`, `ui_test.go` (new): tests below.
- `SKILL.md` (both copies) and `README.md`: document `portlog ui`, the
  `./curls/` store, and that the agent reads via CLI and never prints contents.
- Repo `.gitignore`: add `curls/` for local development.

### Tests

- Name validation accepts `api`, `worker-2`, `svc.web`; rejects `../x`, `A`,
  `a/b`, empty, 65-char name.
- Store write sets `0600`, dir `0700`, updates in place, delete removes.
- Masking hides cookie and CSRF values, keeps host and container path.
- `httptest`: save rejects an invalid curl with 400 and leaves the store
  unchanged; save then list shows the service; delete works; missing token is
  401; POST with foreign `Origin` is 403; an unparseable stored file renders as
  an editable/deletable row.
- CLI: `portlog api -n 5` resolves the stored file (client stubbed, URL asserted);
  `--service ui` reaches a stored service named `ui`; `--list` prints names only.
- `--addr`: bare port, `localhost`, `[::1]`, and `127.*` are accepted; a
  non-loopback literal is refused before binding.

## Calls left to the builder

- Exact HTML/CSS; keep it plain and readable, no framework, no JS.
- Wording of banners and errors (English, matching the repo).
- Whether `--list` also prints the host; default is names only.
- Test granularity beyond the cases above.

## Later (not v1)

- Log viewer in the UI (fetch + tail/since filter) if the CLI gets annoying.
- Per-service notes or container ID hint.
