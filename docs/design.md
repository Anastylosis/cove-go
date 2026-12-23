# Design

Why the client is shaped this way. What Cove's API itself does is in
[cove-api.md](cove-api.md); this file is about what the client does with it.

## One Cove release at a time

Cove's REST API is unversioned and changes between releases. Each cove-go
release is tested against one Cove release, `TestedCoveVersion`, and the
OpenAPI document that release serves is committed as `openapi/v<version>.json`.
`Status` reports the server's version so a caller can warn on a mismatch.

Bumping Cove: save the new spec, run
`go run ./internal/cmd/specdiff openapi/v<old>.json openapi/v<new>.json`, fix
what it lists, point `targetSpec` in `spec_test.go` at the new document (the
unit tests then list every request it rejects), run `dev/test.sh` against the
new image, then replace the old spec file. `openapi/used.txt` is the list
both check; it has to grow with the client.

## Versioning

Versions describe the **Go API**, by semver; the Cove release a version is tested
against is stated apart from it, in the README's table, `TestedCoveVersion` and the
changelog.

- **Patch**: fixes, same Cove.
- **Minor**: new calls or fields, or a new Cove release. Callers keep compiling.
- **Major**: only when the Go API has to break.

Not part of the promise: struct types gain fields, so name the fields in literals and
do not compare them with `==`; types for fixed values gain constants; the text of errors
changes (match with `errors.Is` and `errors.As`); and what Cove itself does with a
request can change with Cove. What goes away is marked `Deprecated:` for at least one
minor release and removed in the next major.

## Hand-written types

The spec is OpenAPI 3.1 with nullable unions on almost every field, and many
responses are undocumented ("200 OK", no schema). A generator would produce
600 types, many of them unused, and nothing for the responses that matter.
The types here hold the fields callers read, decoded leniently: an unknown
field is ignored, so an additive Cove change is not a break.

## Reads bypass Cove's cache

Cove output-caches `GET` responses for a second and does not evict on write.
A program that writes and then reads (as an import's read-back does) would see
the old value. Every `GET` carries a random `_cg` query key; Cove varies its
cache on the query string, so each read is a miss. Writes return the saved
entity, which callers can use instead of a second read.

## The token never leaves the client

Cove appends the caller's token to image URLs (`imagePath=…&access_token=…`).
Those values get printed, logged and written to files, so every image URL is
stripped of `access_token` when decoded. The token is also scrubbed from
error text, which some failures echo.

## Stable paging

Cove's default order is `updated_at`. A run that lists videos while updating
them would see rows move between pages, skipping some and repeating others.
So the client asks for `created_at`, with ties broken by id, unless the caller names
another order. `ListOptions` is the same for every list, and what a list cannot do is
refused: Cove would ignore it, and cut a page that is too large, which a caller
counting pages would not notice.

`FindAllVideos` pages at 1000 (Cove's cap on GET lists; its POST finds have
none) and returns the pages it has read along with an error, including
cancellation.

## Exact names

Cove's `name` filter is a case-insensitive substring match, and its `equals`
modifier is case-sensitive, while names are unique regardless of case. So the
`Find*ByName` calls page through the substring results and compare on the
client: an exact-case match first, then a case-insensitive one. Performers are
unique by name plus disambiguation, and a disambiguated performer is a
different person: `FindPerformerByName` only returns the one without a
disambiguation, so a scraped "Jo" is never linked to "Jo (singer)".
`FindPerformersByName` returns them all for a caller that wants to choose.

A create that loses a race returns `ErrConflict`; the caller re-finds.

## Partial updates

`VideoUpdate` fields are pointers with `omitempty`: nil is "leave it". Cove
treats a blank or whitespace-only string as "clear it", so a scraped `" "`
would wipe a title; `UpdateVideo` refuses blank strings, and clearing has one
door, `ClearVideoFields`, which maps each field to whichever mechanism Cove
honours for it (a blank string, or `clearFields` for date and studio).

`FindVideosByFingerprint` refuses an empty type or value: Cove drops a
fingerprint criterion with a blank type, and the lookup would return the whole
library.

## Lists: atomic where Cove allows

Tags and performers are added and removed through Cove's bulk endpoint, which
merges on the server: another add or remove at the same time survives (a
concurrent full update that sets the list still replaces it).
URLs have no such mode. `AddVideoURLs`/`RemoveVideoURLs` read the list and
write it back whole, and say so: a URL added by another client in between is
lost.

## Covers cannot be restored

Uploading a cover makes Cove delete the previously uploaded one. Nothing can
bring it back, so a caller that may need to undo should check
`Video.ImagePath` (nil when nothing was uploaded) before replacing it.
`DeleteEntityImage` answers `ErrNotFound` both for a missing video and for one
with no uploaded cover.

## What it does not do

**It does not fetch images from elsewhere.** `SetEntityImage` takes a reader.
Downloading a scraped URL needs SSRF rules, a size cap and an expiry policy,
all of which belong to the caller. (`EntityImage` downloads what Cove itself
holds.)

**It does not define a media-manager interface.** Consumers declare the few
methods they call, and a Stash client and this one can both satisfy it.

**Every wrapper is tested.** The client covers Cove's whole API, and
each call has a unit test that puts its request
through the OpenAPI check and a test against a real Cove where the rig can
answer; `TestEveryCallIsTested` holds it to that. An untested wrapper is worse than
none.
