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

## Install

```sh
go get github.com/Anastylosis/cove-go
```

It needs Go 1.26 or later. The package is called `cove`.

## Quick start

Make an API token in Cove's settings, then:

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	cove "github.com/Anastylosis/cove-go"
)

func main() {
	ctx := context.Background()
	c := cove.NewClient("http://localhost:5073", cove.WithAPIToken(os.Getenv("COVE_API_TOKEN")))

	videos, total, err := c.FindVideos(ctx, cove.VideoFilter{PathIncludes: "/media/"}, cove.ListOptions{PerPage: 10})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(total, "videos, the first of them:")
	for _, v := range videos {
		for _, f := range v.Files {
			fmt.Println(v.ID, f.Path)
		}
	}
}
```

More [examples](https://pkg.go.dev/github.com/Anastylosis/cove-go#pkg-examples) are on
pkg.go.dev, and [docs/usage.md](docs/usage.md) goes through the API by task.

## What it gives you

- **No dependencies.** The library is standard library only; the tests use
  one JSON Schema validator.
- **Your HTTP client.** `WithHTTPClient` takes whatever retry, proxy and
  timeout behaviour your program already uses. The library only stops redirects
  that would drop a write or leave the server.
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

It wraps 592 of the 611 operations in Cove 1.9.0's OpenAPI document, and
lists the 19 it leaves out on purpose (duplicates of a wrapped one, or retired). A test keeps this count honest.

- **Videos:** reading, filtering (typed fields and any criterion Cove has),
  paging, totals and ids; lookup by path or fingerprint; creating, updating
  every field and clearing; tags, performers and URLs; covers and images;
  deleting, merging, splitting, primary files (with aligning what is timed
  on them), rescans; cutting parts out and converting files.
- **Tags, performers and studios:** lookup by name, alias or id; creating,
  updating and clearing every field; bulk updates and deletes; merges;
  aliases; images; a tag graph; performer co-stars, groups, pairings and
  scraping.
- **Metadata servers:** search, fetch, import and draft submission for
  videos, tags, performers and studios; batch matching; identify;
  research previews, runs and their results, and rejecting candidates.
- **Groups:** creating, updating, clearing, bulk updates and deletes,
  finding; items (videos, ranges of a video and any other kind), sub-groups
  and their order; dynamic groups' queries and snapshots; playback manifests.
- **Images, galleries, audios and texts:** creating (from a file, too),
  updating and clearing every field, bulk updates and deletes, finding and
  totals; gallery images, covers and chapters; a text's file and content.
- **Segments and spans:** marking stretches of a video, finding them across
  videos, the spans Cove or a query of yours makes of them, and the display
  profiles that decide it.
- **Ratings, favorites, plays, likes, bookmarks and history**, per user.
- **Custom fields, tag groups and tag applications;** saved filters and dashboards.
- **Scrape attempts:** scraping a video, audio, text, image, gallery or group
  with a scraper, keeping the result to review, and applying it.
- **Files and duplicates:** moves, deletes, fingerprints, sidecar texts,
  browsing the server's disk; duplicate searches with keeper rules and
  resolution.
- **Streaming:** files, transcodes and HLS playlists, previews, sprites,
  thumbnails and captions, as readers or as addresses for a player.
- **Jobs and maintenance:** scans, generation, cleans, exports and imports,
  backups, database optimisation; listing, cancelling, reordering and
  retrying jobs.
- **The server:** status, health, statistics, configuration, scrapers,
  downloaders, logs, global search, updates, restoring and wiping, and importing
  a Stash library.
- **Accounts:** sessions, API tokens, first-owner setup, users, invitations,
  roles, content rules, share links and the audit log.
- **AI results:** detections, embeddings and their search, shots, AI runs, and
  clearing what an AI made.
- **Faces:** find, link to performers, merge and undo, similar faces,
  suggestions, reviews.
- **Extensions and plugins:** installing, updating, enabling and removing them,
  their settings, data and jobs, and Cove's registry.
- **File health:** running the checks, their issues and fixes.

The other 19 operations are duplicates of wrapped ones, or retired:
[openapi/used.txt](openapi/used.txt) lists each with the reason.

## Which Cove it works against

**Cove 1.9.0.** Cove's API is unversioned and changes between releases, so
each release of this module is tested against one Cove release,
`cove.TestedCoveVersion`:

| cove-go | Cove |
|---|---|
| 1.0.x | 1.9.0 |
| 0.7.x | 1.9.0 |
| 0.6.x | 1.9.0 |
| 0.5.x | 1.9.0 |
| 0.4.x | 1.8.0 |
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
OpenAPI documents limited to what the client uses, and comes as a minor release of
cove-go: see [versioning](docs/design.md#versioning).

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

- [docs/usage.md](docs/usage.md): the API by task, with what each call costs or
  cannot undo
- [pkg.go.dev](https://pkg.go.dev/github.com/Anastylosis/cove-go): every call and type
- [CHANGELOG.md](CHANGELOG.md): what changed in each release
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
dev/reset.sh        # Cove 1.9.0 on :5074: owner, libraries, token, scan
dev/test.sh         # both suites
```

## Status

v1: the whole Cove 1.9.0 API, and a Go API frozen within v1: nothing changes in a way
that breaks a caller until v2. Every request the tests send and every field the client reads are
checked against Cove's OpenAPI document. Nearly every call also has a test
against a live server, writes included; the rest are
[listed with the reason](docs/testing.md#live-suites). Coming from a 0.x release,
[docs/upgrading-to-v1.md](docs/upgrading-to-v1.md) lists every change to make. Only the
latest minor release gets fixes; see [SECURITY.md](SECURITY.md).

## License

MIT. The OpenAPI document in `openapi/` is Cove's, under AGPL-3.0; it is
not part of the module download (see [openapi/README.md](openapi/README.md)).
