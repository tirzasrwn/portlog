# One stored curl for both tools — design

Date: 2026-12-03
Repos: `/home/developer/personal/portlog`, `/home/developer/personal/portsh`
Status: awaiting approval (small change)

## Intent

A debug usually needs both logs and an exec into the same container. Today that
means two curls per container because `GET .../logs` and `POST .../exec` differ.
Store one curl per container instead; each tool derives the request it needs
from the URL path. The human copies whichever curl is handy.

## Design

- Detection is by the URL path, never by file name:
  - `/containers/<id>/logs` → logs request
  - `/containers/<id>/exec` → exec request
  - anything else → current error ("not a container endpoint")
- Storage unchanged: `./curls/<name>.curl`, one entry per container.
- `portlog <name>`:
  - logs curl → use as-is.
  - exec curl → replace the `/exec` path segment with `/logs`; the request is
    already GET; the body is ignored. Query params in the URL are kept (exec
    curls normally have none).
- `portsh <name>`:
  - exec curl → use as-is.
  - logs curl → replace `/logs` with `/exec`, drop the logs query params
    (`tail`, `since`, `until`, `timestamps`, ...), and supply a default body
    `{"Cmd":["/bin/sh"],"Tty":true,"AttachStdin":true,"AttachStdout":true,"AttachStderr":true}`.
    `--cmd` then rewrites that body exactly as it does today.
- Cookie, CSRF, `-k`, host, endpoint ID, Docker version segment: untouched.
- The `-exec` name suffix is no longer required; existing `api` / `api-exec`
  setups keep working unchanged.
- UI unchanged: the container cell still rewrites `/containers/<id>` on either
  path. No new type badge.

## Non-goals

- Translating other endpoints (`/start`, `/stop`, ...).
- Guessing a container id or host.
- Changing the store format or adding a type field.

## Safety

- The agent still never changes a container id; only the human does, in the UI.
- A transform only ever swaps `/logs` ↔ `/exec`; any other path keeps today's
  error, so a wrong curl fails loudly instead of hitting an unintended endpoint.

## Tests

- portlog: exec curl → fetch path `/logs`, GET, auth headers preserved.
- portlog: logs curl unchanged.
- portsh: logs curl → `/exec`, POST, query dropped, body is valid JSON with the
  default Cmd; `--cmd` still rewrites the body.
- portsh: exec curl unchanged.
- Both: non-container path still errors with the existing message.
