# portlog

A small CLI that fetches Portainer container logs from a copied `curl` command.

Paste any `curl` you capture from the Portainer browser DevTools and
`portlog` extracts the URL, cookies, and CSRF token, then prints the
container logs. No login flow, no config file -- re-paste the curl when
auth rotates.

## Usage

    portlog [-f] [-n N] [-i duration] '<curl-command>'
    pbpaste | portlog [-f] [-n N]

Flags:

    -f            follow new log lines (polls every -i seconds)
    -i duration   poll interval for follow mode (default 2s)
    -n N          override tail=N from the URL

## Examples

    portlog 'curl "https://10.1.100.10:9443/api/endpoints/2/docker/containers/61a.../logs?tail=100&timestamps=0" \
      -H "X-CSRF-Token: ..." \
      -b "auth_tokens=...; portainer_api_key=...; _gorilla_csrf=..." \
      --insecure'

    xclip -o -selection clipboard | portlog -f
    xclip -o -selection clipboard | portlog -n 50

## How it works

The Portainer container logs endpoint returns either a JSON array of
strings (Portainer-wrapped) or Docker's raw multiplexed stream
(`application/vnd.docker.raw-stream`). portlog auto-detects which.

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
