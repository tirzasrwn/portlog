# portlog

A small CLI that fetches Portainer container logs from a copied `curl` command.

Paste any `curl` you capture from the Portainer browser DevTools and
`portlog` extracts the URL, cookies, and CSRF token, then prints the
container logs. No login flow, no config file -- re-paste the curl when
auth rotates.

## Usage

    portlog [-f] [-n N] [-i duration] '<curl-command>'
    portlog [-f] [-n N] <service>
    portlog --service <name> [-f] [-n N]
    pbpaste | portlog [-f] [-n N]
    portlog --list
    portlog ui [--addr 127.0.0.1:0] [--no-open]

Flags:

    -f            follow new log lines (polls every -i seconds)
    -i duration   poll interval for follow mode (default 2s, must be > 0)
    -n N          override tail=N from the URL
    --list        print stored service names only
    --service     use the stored curl for this name (escape hatch for names
                  that collide with commands)

## Examples

    portlog 'curl "https://10.1.100.10:9443/api/endpoints/2/docker/containers/61a.../logs?tail=100&timestamps=0" \
      -H "X-CSRF-Token: ..." \
      -b "auth_tokens=...; portainer_api_key=...; _gorilla_csrf=..." \
      --insecure'

    xclip -o -selection clipboard | portlog -f
    xclip -o -selection clipboard | portlog -n 50

## Stored curls and the local UI

To avoid editing a curl file by hand, store each service's curl under
`./curls/<service>.curl` in the directory where you run portlog:

    portlog ui            # opens a loopback-only editor, token in the URL
    portlog --list        # api, worker, ...
    portlog api -n 50     # fetch logs using curls/api.curl

`portlog ui` binds to `127.0.0.1` only, prints
`http://127.0.0.1:<port>/?t=<token>`, and refuses non-loopback addresses. Every
service is shown with its raw curl in an editable field; the page warns that it
holds live credentials. The container cell takes a full 64-hex id and rewrites
the stored curl, so a redeployed container needs only a new id; pasting a whole
new curl takes precedence over that cell.

`curls/` holds live credentials. When it is inside a git repo and not ignored,
the UI warns and offers a button that appends its repo-relative path to the
repo's top-level `.gitignore`. Commit `curls/` and you commit your session.

Service names match `[a-z0-9][a-z0-9._-]{0,63}`. A name that collides with a
command (`ui`) is reachable with `portlog --service ui`.

`portsh` (container exec) reads the same store: `portsh api` runs
`curls/api.curl`, and `portsh ui` opens this editor. One curl per container is
enough: a logs curl works for `portsh` (it derives the `/exec` request and drops
the logs query) and an exec curl works for `portlog` (it swaps `/exec` for
`/logs`). An `-exec` suffix is optional, not required.

## How it works

The Portainer container logs endpoint returns either a JSON array of
strings (Portainer-wrapped) or Docker's raw log stream. portlog auto-detects
which. A multiplexed stream is trusted only when every frame header validates;
an unframed TTY stream is printed as-is, and lines split across frames are
rejoined rather than given artificial newlines.

### Portainer version compatibility

- **Newer Portainer (CE 2.21+):** no `auth_tokens` cookie. `portainer_api_key`
  + `_gorilla_csrf` + `X-CSRF-Token` are sufficient.
- **Older Portainer:** `auth_tokens` is no longer required by portlog but
  was historically needed; it's now optional.
- If the URL includes a Docker API version segment like `/docker/v1.47/`,
  portlog strips it on HTTP error and retries once. The underlying engine
  may not support the explicit version advertised by the browser.

### Stream format

The multiplexed stream is a sequence of frames, each:

    [STREAM_TYPE(1)][PADDING(3)][SIZE(4 BE)][PAYLOAD(SIZE)]

STREAM_TYPE values: 0=stdin, 1=stdout, 2=stderr. See
https://docs.docker.com/engine/api/latest/#tag/Container/operation/ContainerLogs
for the full spec.

In follow mode portlog forces timestamps on internally for cursor
tracking and strips them from the printed output.

## Build

    go build -o portlog .

## License

GPL-2.0. See LICENSE.
