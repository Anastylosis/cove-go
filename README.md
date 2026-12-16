# cove-go

A Go client for the REST API of a running [Cove](https://yourcove.net) server.
Standard library only. Tested against Cove **1.8.0** (`TestedCoveVersion`);
Cove's API is unversioned, so each release pins one Cove release.

Covers what fss needs: auth, typed errors, filtered and paged video
listing, entity lookups, partial video updates and clears, tag/performer
add and remove, URL edits, covers, and tag/performer/studio create and
delete.

[docs/usage.md](docs/usage.md) shows how to use it;
[docs/design.md](docs/design.md) says why it is shaped this way.

## Dev rig

```sh
docker compose -f dev/docker-compose.yml up -d     # Cove 1.8.0 on :5074
set -a; . dev/credentials.env; set +a               # COVE_URL, COVE_API_TOKEN, admin login
go test ./...                                       # unit
go test -tags integration ./...                     # against the rig, read-only
COVE_IT_WRITE=1 go test -tags integration ./...     # also tests that write (rig only)
dev/reset.sh                                        # wipe and rebuild the rig
dev/make-media.sh                                   # generated clips, for a rig with no library
```

`dev/media` (read-only at `/media`) and `dev/_cove-data` are gitignored. The
data dir is root-owned by the container; remove it with docker or sudo.
`openapi/v1.8.0.json` is the spec served by that release.

## API facts found so far (1.8.0)

- Spec is OpenAPI 3.1.1 with nullable unions (`"type": ["null","string"]`,
  `oneOf` with `null`) and no `securitySchemes`. Many responses are
  undocumented (`/api/videos/find` returns just "OK").
- Auth: API tokens (`POST /api/apitokens`, returned once as `plaintextToken`)
  and session tokens (`POST /api/auth/login` → `token`) both go in
  `Authorization: Bearer`. `X-Api-Key` and query params are rejected.
- With auth disabled, anonymous requests run as the owner, including
  `POST /api/users/{id}/password`.
- `GET /api/system/status` is anonymous and reports `version`, `authEnabled`.
- Errors: 401 is `{"code","message"}`; 404 is an RFC 9457 problem.
- `POST /api/videos/find` filters by `pathCriterion` and
  `fingerprintCriterion` (oshash/md5/phash). List results omit fingerprints;
  `GET /api/videos/{id}` has them.
- Byte-identical files become separate videos, so a fingerprint lookup can
  return several.
- `GET`s are output-cached for 1 s per Authorization + query string and are
  not evicted on write; the client adds a nonce query key to every GET.
- Image URLs in responses carry `access_token=<your token>`; the client
  strips it.
- Default list order is `updated_at`; the client sorts by `created_at` /
  `name` so paging is stable while writing.
- Names are unique case-insensitively (409 on duplicate); `name` filter is
  a case-insensitive substring, `equals` is case-sensitive.
- `PUT /api/videos/{id}` is partial (null = unchanged). Strings clear with
  `""`; `clearFields` only knows date, productionDate, studioId and vr.
  Lists given to `PUT` replace the whole list.
- `POST /api/videos/bulk` adds/removes tags and performers atomically and
  answers `{"updated":0}` (not 404) for a missing video. URLs have no such
  mode, so URL edits are read-then-replace.
- Scan skips truncated media ("moov atom not found") and retries next scan.
