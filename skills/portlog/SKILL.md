---
name: portlog
description: Use when fetching or analyzing container logs behind Portainer with the portlog CLI (Docker logs API from a copied curl) — including "logs from N days ago", time windows, follow mode, or when portlog returns empty output, HTTP 500 with strconv.ParseInt, or HTTP 401/403.
---

# portlog — Portainer container logs from a copied curl

`portlog` lives in this repo: it parses a curl copied from the Portainer browser
DevTools, then GETs that container's Docker logs endpoint. Read-only; one request
per call (plus polling in follow mode).

Install elsewhere: `cp -r skills/portlog ~/.config/opencode/skills/` (personal skill,
all projects). To use straight from this repo, add `"skills": {"paths": ["skills"]}`
to `opencode.json`.

## Hard rule: one curl, one container

The curl you were given is the **only** container you may read. Never enumerate,
locate, or switch containers on your own — no `docker ps -a`, no Portainer
container or API listing, no editing the container ID in the URL, no guessing
IDs. Debugging that spans several services means asking your human partner for
each one: "send me the curl for service <X>". They find the container and hand
you its curl.

## Fetch logs

1. Portainer → container → Logs → DevTools → Network → copy as cURL. It must carry
   cookie `portainer_api_key` and header `X-CSRF-Token`; add `-k` when the Portainer
   cert is self-signed.
2. Resolve the binary with `which portlog` first; do not hunt the filesystem with
   `find`, `locate`, or directory crawling. Build only if missing: `go build -o portlog .`
   (then `cp portlog ~/.local/bin`).
3. Run:

```bash
portlog '<curl ...>'                 # whatever tail= the URL has
portlog -n 50 '<curl ...>'           # override tail only
xclip -o -selection clipboard | portlog -f -n 20
```

`-f` follows by polling (`-i`, default `2s`), forces `timestamps=1` internally,
strips timestamps from output, and defaults to `tail=200` when the URL has none.

## Time windows — set in the URL, not in flags

`portlog` forwards every query param from the pasted URL; only `tail` has a flag.
Edit the URL with `sed`, keep `curl.txt` as the stored curl:

```bash
SINCE=$(date -d '3 days ago' +%s)
UNTIL=$((SINCE + 7200))
sed -e "s|/logs?|/logs?since=${SINCE}\&until=${UNTIL}\&timestamps=1\&|" curl.txt \
  | ./portlog -n 100000 | head -5
```

Rules that cost real time to rediscover:

- `since`/`until` must be **epoch seconds**. RFC3339 → `HTTP 500 {"message":"strconv.ParseInt ... invalid syntax"}`.
- `tail` is applied from the newest end **before** `since`/`until` filtering, so
  `-n 5` with `until=...` returns **empty**. Use a big `-n` (100000) and cut with
  `head`/`grep`/`awk`.
- Printed timestamps are **UTC** (`08:36Z` = `15:36 WIB`).
- Portainer caps a response at ~100000 lines; exactly 100000 lines means truncated.
- HTTP client timeout is 30s. A `since` many days back can hit
  `context deadline exceeded` — narrow the window or query per day.
- Docker API version in the path (`/docker/v1.41/`) is stripped and retried once
  when the response is non-2xx.

## Prove what exists before saying "no logs"

Count per day to find the retention edge:

```bash
for D in 11-03 11-04 11-05; do
  S=$(date -d "2026-$D 00:00:00" +%s); U=$((S + 86400))
  echo "$D $(sed -e "s|/logs?|/logs?since=${S}\&until=${U}\&timestamps=1\&|" curl.txt \
    | ./portlog -n 100000 | wc -l)"
done
```

Empty on a day means that container's json-file no longer holds it (container
recreated, or rotation on the remote host) — retention lives on the host, not in
portlog. Do not go looking for another container yourself; if you suspect an
older container holds it, ask your human partner for that container's curl.
Gone containers = gone logs.

## Failure modes

| Symptom | Cause |
|---|---|
| `cookie portainer_api_key not found` / `X-CSRF-Token header not found` | curl copy incomplete or wrong `-b`/`-H` value |
| `HTTP 401` / `HTTP 403` | cookie or CSRF rotated — recopy the curl |
| `HTTP 500 ... strconv.ParseInt` | `since`/`until` not epoch seconds |
| empty output | empty window, small `tail` combined with `until`, or rotated away |
| logs from the wrong container | the curl points elsewhere — ask your human partner for the right container's curl; never swap the ID yourself |
| `context deadline exceeded` | 30s timeout; window too wide or `since` too old |
| `HTTP 500` on a URL with `/docker/v1.xx/` | engine rejects the version; portlog retries stripped, re-copy the curl without it if it persists |

## Safety

- Never echo, commit, or paste the `portainer_api_key` cookie or `X-CSRF-Token` into
  chat, logs, or issues. Keep the stored curl in `curl.txt` (gitignored) or pipe it
  from the clipboard.
- Read-only tool. Fetch logs; do not repurpose these params to change anything on the
  host.
- Your access is scoped to the container named in the curl you were given. Locating
  other containers (listing, ID guessing, URL swapping) is out of scope — ask your
  human partner for the relevant service's curl instead.
