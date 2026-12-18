# Contributing

## Tests

`go test ./...` must pass with **no outbound network**. Every unit test drives
an `httptest` stub; CI enforces it with `offline-isolation`. Every request a
test sends is validated against `openapi/v1.8.0.json`, and the run fails
listing the ones Cove would reject; see [docs/testing.md](docs/testing.md).

The integration suite (`-tags integration`) runs against a real Cove, the dev
rig in `dev/`:

```sh
dev/reset.sh                       # fresh rig: owner, library, auth, token, scan
set -a; . dev/credentials.env; set +a
go test -tags integration ./...    # read-only
COVE_IT_WRITE=1 go test -tags integration ./...
```

Without `COVE_IT_WRITE=1` the suite only reads. With it, tests create
`cove-go-it-*` tags, performers and studios, edit the rig's first two videos,
and undo all of it. **Never set it against a library you care about.** The
suite uses whatever videos the rig has (at least two); `dev/make-media.sh`
generates a pair for a rig with no library. The file tests (move, merge,
delete) work in `dev/scratch`, a second library mounted writable at
`/scratch`: they copy a clip from `dev/media` there with a unique tail, scan
it, act, and remove what they made (`COVE_SCRATCH_DIR`, `COVE_SCRATCH_PATH`
and `COVE_IT_CLIP` override the folder, its path in Cove and the source clip).
`dev/media` (mounted read-only at `/media`), `dev/scratch`,
`dev/_cove-data` and `dev/credentials.env` are gitignored; the
data directory is owned by the container, which is why `dev/reset.sh` empties
it through one.

CI's `Cove integration` job does exactly that on every push: generated clips,
`dev/reset.sh`, both modes, against the pinned Cove image.

## Adding to the surface

- **Dependencies are welcome when small**, and test-only ones freely. Check a
  new one's `go` line: it becomes this module's minimum Go.
- **Check the behaviour on the rig, not just the spec.** The spec omits most
  responses, and some fields behave in ways it cannot say (see
  [docs/cove-api.md](docs/cove-api.md)). A new call gets a typed signature, the errors it really
  returns, a doc comment on what it costs or cannot undo, an httptest-driven
  test, and an integration test.
- **Add what you call and decode to `openapi/used.txt`**, so a Cove bump
  checks it. The request check fails a test that calls an operation missing
  from the list.

## Bumping the tested Cove release

1. Change the image tag in `dev/docker-compose.yml` (CI follows it), run
   `dev/reset.sh`.
2. Save `http://localhost:5074/openapi/v1.json` as `openapi/v<new>.json`.
3. `go run ./internal/cmd/specdiff openapi/v<old>.json openapi/v<new>.json`
   and fix what it lists. Change `targetSpec` in `spec_test.go` and run
   `go test ./...`: it lists every request the new document rejects.
4. Run both integration modes, update `TestedCoveVersion`, delete the old
   spec file.

## Cutting a release

Tag `vMAJOR.MINOR.PATCH`, signed, and push the tag: `release.yml` publishes
the GitHub release (after the `release` environment's approval) and opens an
*Announcements* discussion. There are no assets; a Go module is fetched from
its tag. A published version
cannot be withdrawn: the module proxy keeps it, and the fix for a bad one is a
new patch release. CI runs the integration suite against generated clips;
also run it on a rig with a real library before tagging.

## Documentation

- [README.md](README.md): what it is and what it covers
- [docs/cove-api.md](docs/cove-api.md): Cove's API where its spec is silent
- [docs/usage.md](docs/usage.md): the API and how to use it
- [docs/design.md](docs/design.md): why the client is shaped this way
- [docs/testing.md](docs/testing.md): the request check against the OpenAPI
  document
