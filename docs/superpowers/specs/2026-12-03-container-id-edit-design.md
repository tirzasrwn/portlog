# Editable container ID in the curl editor

Date: 2026-12-03
Repo: `/home/developer/personal/portlog`
Status: awaiting approval (small change)

## Intent

When a service's container is redeployed, the stored curl's Portainer
auth/endpoint parts stay valid; only the container ID changes. Instead of
re-copying the whole curl, the human edits the container ID cell and saves.
The rewritten curl is what gets stored, so `portlog <service>` keeps working.

## Design

- The `container` column becomes an `<input>` prefilled with the full container
  ID (no longer truncated). Full value in the input and its `title`.
- `POST /save` gains a `container` field:
  1. Parse the submitted curl; invalid → 400, nothing written.
  2. Extract the container from its path (`/containers/<id>/`).
  3. Decide precedence:
     - submitted container == stored container (textarea untouched) → the
       `container` field wins; rewrite `/containers/<old>/` to the new value.
     - submitted container != stored (a new curl was pasted) → the curl wins,
       the `container` field is ignored.
  4. If the field is used: require exactly 64 lowercase hex chars
     (`^[0-9a-f]{64}$`), else 400. If the path has no `/containers/<id>/`,
     400 "curl has no container in its path".
  5. Re-validate the rewritten curl with `parseCurl`, then write atomically.
- Redirect to `/`, so the textarea shows the rewritten curl.
- Corrupt stored curls keep an empty container cell; Save still 400s as today.
- The agent-facing rule is unchanged: only the human changes containers, via
  this cell; the skill's hard rule stays.

## Non-goals

- Accepting short IDs or container names (full 64-hex ID only).
- CLI flag for swapping containers.
- Auto-detecting or listing containers.

## Tests

- Full-ID rewrite: stored curl + new 64-hex ID → file contains the new ID,
  everything else byte-identical.
- Reject short ID, name, uppercase, 63 chars, `/` injection → 400, no write.
- Pasted new curl with a different ID → curl wins, `container` ignored.
- Empty container field → current behaviour.
- Curl without `/containers/` in path + non-empty field → 400, no write.
