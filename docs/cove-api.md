# Cove's REST API, as found

What Cove 1.8.0's REST API actually does, checked against a running server
and its source, where the OpenAPI document is silent or misleading. The
client's design ([design.md](design.md)) follows from these; a Cove bump
re-checks them.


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
- Scans skip truncated media ("moov atom not found") and retries next scan.
