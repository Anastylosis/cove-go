# Testing

## Every request is checked against Cove's OpenAPI document

`go test ./...` runs offline against `httptest` stubs, so a stub alone cannot
tell a request Cove would accept from one it would reject: a misspelt path, an
unknown query parameter or a body field of the wrong type all pass.

`spec_test.go` closes that gap. Its `TestMain` replaces
`http.DefaultTransport` with one that checks each request on its way to the
stub against `openapi/v1.8.0.json`, the document of the Cove release this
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
- a multipart body names only fields the form declares.

The tests run as usual; if any request failed, the run fails at the end
listing every offending request and the reason. So any wrapper a unit test
exercises is also shown to send what the target Cove accepts.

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
- Only clients using the default transport are checked. A test that passes
  its own `http.Client` with a custom `Transport` bypasses the check.
- The cache nonce `_cg` (see [cove-api.md](cove-api.md)) is the one query
  parameter allowed without being in the document.
- The check covers the request, not the response: Cove documents almost no
  response bodies. Decoding is pinned by the stub bodies and, on a real
  server, by the integration suite.
- The integration suite runs with the same check, so every request a live
  test sends is validated too.

## The OpenAPI document

`openapi/v1.8.0.json` is what Cove 1.8.0 serves at `/openapi/v1.json`,
unmodified (Cove is AGPL-3.0; see [openapi/README.md](../openapi/README.md)).
The directory carries its own `go.mod`, which keeps it out of the module zip
that dependents download; the tests read it from the checkout. On a new
target release, save the new document, change `targetSpec` in
`spec_test.go`, and run the tests: every request the new document rejects is
listed. [CONTRIBUTING.md](../CONTRIBUTING.md#bumping-the-tested-cove-release)
has the whole procedure.

## Live suites

See [CONTRIBUTING.md](../CONTRIBUTING.md#tests) for the dev rig in `dev/`
and the integration suite.
