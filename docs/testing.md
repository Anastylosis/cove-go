# Testing

## Every request is checked against Cove's OpenAPI document

`go test ./...` runs offline against `httptest` stubs, so a stub alone cannot
tell a request Cove would accept from one it would reject: a misspelt path, an
unknown query parameter or a body field of the wrong type all pass.

`spec_test.go` closes that gap. Its `TestMain` replaces
`http.DefaultTransport` with one that checks each request on its way to the
stub against `openapi/v1.9.0.json`, the document of the Cove release this
module targets:

- the method and path match an operation (the most specific template wins,
  so `/api/videos/find` before `/api/videos/{id}`), and that operation is
  listed in `openapi/used.txt`;
- path and query parameters validate against their schemas (a value that
  reads as a number or boolean is tried as one, then as a string), no query
  parameter is unknown, and every required one is there;
- a JSON body validates against the operation's request schema, with formats
  asserted (`uuid`, `date-time`, …) and no property the schema does not
  declare;
- a multipart body names only fields the form declares. Cove documents three
  uploads as URL-encoded forms; the check takes them as multipart, which is what
  the server reads.

The tests run as usual; if any request failed, the run fails at the end
listing every offending request and the reason. So any wrapper a unit test
exercises is shown to send the shape the target Cove takes. It says nothing of
values the document leaves open: an unknown `matchType` is a string like any other.

A whole run (no `-run` filter) also fails if an operation listed in
`openapi/used.txt` was never sent, so every call the client makes has at
least one test that puts its request through the check. Operations under a
"Called only by the integration tests" heading in the list, when there is one,
are exempt.

The validator is a JSON Schema 2020-12 implementation
(`github.com/santhosh-tekuri/jsonschema/v6`, test-only), the dialect OpenAPI
3.1 schemas use. The usual OpenAPI request validators need a newer Go than
this module's minimum.

Notes:

- **`required` is relaxed for nullable properties.** Cove's request types
  are positional C# records, and the generated document lists every
  constructor parameter without a default as required. Cove's JSON reader
  does not enforce that: a missing parameter gets its default. For a
  nullable property, leaving it out is the same as sending `null`, so the
  check does not demand it. A non-nullable one (`favorite` on a performer,
  an id) stays required, because leaving it out silently sends `false` or
  `0`.
- **Unknown body properties are rejected**, though Cove accepts them: it
  ignores what it does not know, so a misspelt field would be dropped
  without a word. Every object schema without its own
  `additionalProperties` is closed; dictionaries such as `customFields`
  stay open.
- A redirect Cove answers with is followed unchecked: the client did not write
  that URL.
- Only clients using the default transport are checked. A test that passes
  its own `http.Client` with a custom `Transport` bypasses the check.
- The cache nonce `_cg` (see [cove-api.md](cove-api.md)) is the one query
  parameter allowed without being in the document.
- The check covers the request; what the client reads is checked by name, below,
  and on a real server by the integration suite.
- The integration suite runs with the same check, so every request a live
  test sends is validated too.

## Every input field can be set

`TestInputTypesCoverTheSpec` (`input_test.go`) fills each Go input type
completely by reflection, encodes it the way the client sends it, and
compares the keys with Cove's request schema in both directions: every
property Cove takes must be reachable from Go, and nothing the Go type
sends may be unknown to Cove. A property set through another call is
listed with that call (`clearFields`: `ClearVideoFields`). A new field in a
Cove release fails the test until the Go type gains it.

## Every output field is one Cove sends

`TestOutputTypesMatchTheSpec` (`output_test.go`) compares the JSON names each Go type
reads with Cove's response schema, both ways: a misspelt name is one Cove does not
send, and a property the type leaves out has to be listed there. Responses Cove
does not document (accounts, roles, engagement) are pinned by stubs and the live
suites. `TestEveryAnswerIsChecked` walks the answers of every operation the client uses:
one that is neither compared nor listed with a reason fails.

## The coverage sentence

`TestREADMECoverage` counts the operations `openapi/used.txt` lists as used
by the client, and the operations in the OpenAPI document, and checks that
the README says "wraps N of the M operations". The list's "Not wrapped"
section names the operations left out on purpose, each with its reason; the
request check rejects them, and the test checks no operation is both used
and left out.

## The OpenAPI document

`openapi/v1.9.0.json` is what Cove 1.9.0 serves at `/openapi/v1.json`,
unmodified (Cove is AGPL-3.0; see [openapi/README.md](../openapi/README.md)).
The directory carries its own `go.mod`, which keeps it out of the module zip
that dependents download; the tests read it from the checkout. On a new
target release, save the new document, change `targetSpec` in
`spec_test.go`, and run the tests: every request the new document rejects is
listed. [CONTRIBUTING.md](../CONTRIBUTING.md#bumping-the-tested-cove-release)
has the whole procedure.

## Live suites

- **`-tags integration`** only reads, so it runs against any Cove
  (`COVE_URL`, `COVE_API_TOKEN`; `COVE_USER` and `COVE_PASSWORD` add the
  login test), a real library included. It uses whatever videos the server
  has (at least two) and sends no request that changes anything.
- **`-tags integration_rw`** adds the tests that create, change, move and
  delete. They run only when `COVE_RIG=1`, the server's library roots are exactly
  `/media` and `/scratch`, **and** it has the API token `cove-go-dev` that
  `dev/reset.sh` makes; anywhere else the first
  writing test fails before anything is sent. Each test removes what it
  made: `cove-go-it-*` records and segments, edits to the rig's first two
  videos, which it undoes, and clips, images, audio and texts of its own in
  `/scratch`.

`TestIntegrationWreck`, part of the writing suite, does what cannot be taken
back: it imports a Stash library, changes the web UI's configuration, downloads,
wipes engagement, wipes the database, restores it, and shuts the server down.
It backs up first and restores that backup, and Docker starts Cove again, so the
rig ends as it began. If it fails halfway, run `dev/reset.sh`.

`TestEveryCallIsTested` (`output_test.go`) fails for a call without a unit test, and
for one without a live test that its `notLive` list gives no reason for: matching and
importing from metadata servers and scraping (the rig has neither servers nor
scrapers), signing in through an extension, setting up with a setup token, and two
calls that ask servers elsewhere. An update and a file manager are only seen to fail
as they should.

```sh
dev/test.sh -race   # both, against the rig; extra flags go to go test
```

Both run with the request check above, so every request a live test sends
is validated too.

## The dev rig

`dev/` holds a disposable Cove pinned to the target release, for the live
suites and for trying things by hand:

```sh
dev/make-media.sh   # two generated clips and a Stash database into dev/media
dev/reset.sh        # wipe, start, set up, scan; writes dev/credentials.env
dev/test.sh         # both live suites
```

The rig listens on `http://localhost:5074` with authentication on: user
`admin`, a random password and an API token in `dev/credentials.env`
(gitignored). `reset.sh` bootstraps the owner, adds the two libraries, turns
security on, logs in and mints the token, so the suites use the same token
path a real deployment does. It needs Docker, `curl`, `openssl` and
`python3`.

The library is generated, never copied from anywhere: `make-media.sh`
renders an mp4 and a wmv with the ffmpeg inside the pinned Cove image, with
different patterns and tones, so the two never merge as one video. `/media`
(`dev/media`) is mounted read-only. `/scratch` (`dev/scratch`) is writable,
for the file tests (move, merge, delete). Each copies a clip from
`dev/media` there with a unique tail, scans it, acts, and removes what it
made. `COVE_SCRATCH_DIR`, `COVE_SCRATCH_PATH` and `COVE_IT_CLIP` override
the folder, its path in Cove and the source clip. `dev/_cove-data` is owned
by the container, which is why `reset.sh` empties it through one.

CI's `Cove integration` job runs `make-media.sh`, `reset.sh` and
`test.sh -race` on every push and pull request, so a failure there
reproduces locally with the same commands.
