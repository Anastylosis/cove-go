# Contributing

## Tests

`go test ./...` must pass with **no outbound network**. Every unit test drives
an `httptest` stub; CI enforces it with `offline-isolation`. Every request a
test sends is validated against `openapi/v1.9.0.json`, and the run fails
listing the ones Cove would reject; see [docs/testing.md](docs/testing.md).

The live suites run against a real Cove, the dev rig in `dev/`:

```sh
dev/make-media.sh   # once, if dev/media is empty: two clips and a Stash database
dev/reset.sh        # fresh rig: owner, libraries, auth, token, scan
dev/test.sh         # the read-only suite, then the writing one
```

CI's `Cove integration` job runs exactly these on every push. The suites,
the rig and what each test may touch are described in
[docs/testing.md](docs/testing.md#live-suites).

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

`cove-release.yml` runs the live suites against a new Cove release every
Monday and opens an issue with what failed and what changed. The same here:
`RIG_VERSION=1.10.0 dev/reset.sh`, then `dev/test.sh` with it set too, and
`dev/diff.sh`.

1. Change the image tag in `dev/docker-compose.yml` (CI follows it), run
   `dev/reset.sh`.
2. Save `http://localhost:5074/openapi/v1.json` as `openapi/v<new>.json`.
3. `go run ./internal/cmd/specdiff openapi/v<old>.json openapi/v<new>.json`
   and fix what it lists. Change `targetSpec` in `spec_test.go` and run
   `go test ./...`: it lists every request the new document rejects.
4. Run `dev/test.sh`, update `TestedCoveVersion`, delete the old spec
   file.

## Cutting a release

Tag `vMAJOR.MINOR.PATCH`, signed, and push the tag: `release.yml` publishes
the GitHub release (after the `release` environment's approval) and opens an
*Announcements* discussion. There are no assets; a Go module is fetched from
its tag. A published version
cannot be withdrawn: the module proxy keeps it, and the fix for a bad one is a
new patch release. CI runs the integration suite against generated clips;
also run it on a rig with a real library before tagging.

### Release notes: CHANGELOG.md

The release notes are written by hand, once per release, in `CHANGELOG.md`;
nobody writes them per commit, contributors included. The tag carries the same
text, and the release workflow refuses a tag that has no section there.

1. Draft from the commits since the last release:

   ```sh
   git log --reverse --format='- %s' "$(git describe --tags --abbrev=0)"..HEAD
   ```

2. Add `## vX.Y.Z (YYYY-MM-DD) — a few words` at the top of `CHANGELOG.md`
   and say what changed for someone using the library: new, fixed, changed,
   and breaking (with the upgrade notes, where the repo has them). Leave out
   what only touches tests, CI or docs. Commit it: `changelog for vX.Y.Z`.
3. Push `master` and wait for its CI. Then tag with that section as the message, signed, and push the tag:

   ```sh
   v=vX.Y.Z
   if grep -qF "## $v " CHANGELOG.md; then
       { echo "$v"; echo; awk -v h="## $v " 'index($0, h) == 1 {f = 1; next} /^## v/ {f = 0} f' CHANGELOG.md; } |
           git tag -s "$v" --cleanup=whitespace -F - && git push origin "$v"
   else echo "no section for $v"; fi
   ```

## Documentation

- [README.md](README.md): what it is and what it covers
- [SECURITY.md](SECURITY.md): what the client guards, and reporting
- [docs/cove-api.md](docs/cove-api.md): Cove's API where its spec is silent
- [docs/usage.md](docs/usage.md): the API and how to use it
- [docs/upgrading-to-v1.md](docs/upgrading-to-v1.md): every change that breaks a
  caller on the way to v1
- [docs/design.md](docs/design.md): why the client is shaped this way
- [docs/testing.md](docs/testing.md): the request check against the OpenAPI
  document
