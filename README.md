# cove-go

[![CI](https://github.com/Anastylosis/cove-go/actions/workflows/ci.yml/badge.svg)](https://github.com/Anastylosis/cove-go/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/Anastylosis/cove-go.svg)](https://pkg.go.dev/github.com/Anastylosis/cove-go)
[![Go Report Card](https://goreportcard.com/badge/github.com/Anastylosis/cove-go)](https://goreportcard.com/report/github.com/Anastylosis/cove-go)

A Go client for the REST API of a running [Cove](https://yourcove.net) server.

Cove publishes an OpenAPI document, but much of what matters is not in it:
responses with no schema, reads that are cached across your own writes, image
URLs that carry your token, filters that widen to the whole library when a
field is blank. This client handles those once, so a program pushing metadata
into Cove does not rediscover them one bug at a time.

```go
import cove "github.com/Anastylosis/cove-go"

c := cove.NewClient("http://localhost:5073", cove.WithAPIToken(token))

videos, err := c.FindAllVideos(ctx, cove.VideoFilter{PathIncludes: "/media/studio-x/"}, nil)
```

## What it gives you

- **No dependencies.** The library is standard library only; the tests use
  one JSON Schema validator.
- **Your HTTP client.** `WithHTTPClient` takes whatever retry, proxy and
  timeout behaviour your program already uses. The library imposes none.
- **Typed errors.** `ErrNotFound`, `ErrConflict` and `ErrNoFilePaths` match
  with `errors.Is`; `*HTTPError` carries the status and Cove's own error code;
  `IsRetryable` picks out the transient ones.
- **The token stays out of your logs.** It is scrubbed from error text, and
  stripped from the image URLs Cove embeds it in.
- **Reads that see your writes.** Cove caches `GET` responses for a second
  and does not drop them on write; every read here bypasses that.
- **Updates that cannot blank a field by accident.** Unset fields are left
  alone, a blank string is refused, and clearing is a separate, explicit
  call.
- **Paging that holds still.** Cove orders lists by last update by default,
  so rows move between pages while anything writes. The client asks for a
  stable order.

## What it covers

Videos: reading, filtering by path, performer, studio and metadata-server
link, paging through the whole library, lookup by file path or fingerprint;
updating and clearing their fields; adding and removing tags, performers and
URLs; uploading and removing covers.

Files: moving into a folder and deleting, with Cove's silent "moved nothing"
answer turned into an error; sidecar subtitles (texts) by path, and their
content. Videos:
deleting, merging, splitting, choosing the primary file, rescanning, setting
metadata-server links.

Duplicate searches by fingerprint or phash. Jobs: scan, generate, identify,
and waiting for them. Metadata-server search and lookup, and scraping a page
with Cove's own scrapers. Library stats and
folders, database backup, and logging in with a user instead of a token.

Tags, performers and studios: exact lookup by name or alias, by id, create
and delete; every performer and studio at once.

Server status and version.

Galleries, images, groups, segments and the rest of the administration are not
wrapped; they will be added when something needs them, each with tests against
a real server.

## Which Cove it works against

**Cove 1.8.0.** Cove's API is unversioned and changes between releases, so
each release of this module is tested against one Cove release,
`cove.TestedCoveVersion`:

| cove-go | Cove |
|---|---|
| 0.3.x | 1.8.0 |
| 0.2.x | 1.8.0 |
| 0.1.x | 1.8.0 |

`Status` reports the server's version, so a program can warn on a mismatch:

```go
s, err := c.Status(ctx)
if err == nil && s.Version != cove.TestedCoveVersion {
    log.Printf("Cove %s; cove-go is tested against %s", s.Version, cove.TestedCoveVersion)
}
```

Newer releases usually add fields rather than change them, and the client
ignores what it does not know. A Cove bump is checked with a diff of the
OpenAPI documents limited to what the client uses.

## Three things that surprise people

**Byte-identical files can be separate videos.** Two copies first seen in one
scan become two videos, so a fingerprint lookup can return several; a copy
scanned later is attached to the existing video as a second file.

**Covers cannot be restored.** Uploading one deletes the previous upload for
good. `Video.ImagePath` is nil exactly when nothing was uploaded; check it
before replacing a cover you may want back.

**URL edits are not atomic.** Tags and performers are added and removed on
the server, so concurrent edits survive. URLs have no such operation:
`AddVideoURLs` reads the list and writes it back whole.

## Documentation

- [docs/usage.md](docs/usage.md): the API, call by call
- [docs/design.md](docs/design.md): why it is shaped this way, and what it
  deliberately does not do
- [docs/cove-api.md](docs/cove-api.md): what Cove's API does where its
  OpenAPI document is silent
- [docs/upgrading-to-v1.md](docs/upgrading-to-v1.md): every breaking change
  on the way to v1, with the code before and after
- [docs/testing.md](docs/testing.md): how requests are checked against
  Cove's OpenAPI document
- [CONTRIBUTING.md](CONTRIBUTING.md): tests, the dev rig, bumping Cove,
  cutting a release

## Tests

`go test ./...` needs no network: every unit test drives an `httptest` stub,
and CI enforces that nothing reaches out. Every request the tests send is
validated against Cove's OpenAPI document; see
[docs/testing.md](docs/testing.md).

Two live suites run against a real Cove: a read-only one, safe against any
server, and one that writes, which refuses to run anywhere but the
disposable rig in `dev/`. On every push, CI builds the rig from the pinned
Cove image and generated clips and runs both; locally the same three
commands do it:

```sh
dev/make-media.sh   # two generated clips
dev/reset.sh        # Cove 1.8.0 on :5074: owner, libraries, token, scan
dev/test.sh         # both suites
```

## Status

New. The surface it has is tested against a live server, writes included, and
was reviewed before its first release. The surface it lacks is most of Cove.

## License

MIT. The OpenAPI document in `openapi/` is Cove's, under AGPL-3.0; it is
not part of the module download (see [openapi/README.md](openapi/README.md)).
