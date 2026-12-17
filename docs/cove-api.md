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
- Byte-identical files first seen in one scan become separate videos, so a
  fingerprint lookup can return several; a copy added and scanned later is
  attached to the existing video as a second file.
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
- Auth cost: an API token is checked at about 220 ms per request, a session
  token (`POST /api/auth/login`) at about 1 ms. Session tokens are JWTs that
  last 15 minutes.
- Video lists and finds return `files[].fingerprints` and `captions` empty;
  only `GET /api/videos/{id}` fills them (md5 only if it was generated).
  `files[0]` is not necessarily the primary: use `primaryFileId`.
- `updatedAtCriterion` on `/api/videos/find` works (`greaterThan`, ISO time),
  but moving, splitting and assigning files does not bump a video's time.
- Files:
  - `POST /api/files/move {fileIds,destinationPath}` moves into an existing
    folder only and keeps the basename. A missing folder is a 400 with a plain
    text body; no endpoint creates one. A name conflict, or a file already in
    that folder, is a 200 `{"moved":0,"total":1}`. A destination outside every
    library path is accepted, even `/tmp`. A sidecar subtitle does not move
    with its video. Ids of text items (sidecars) work too.
  - `POST /api/files/delete {fileIds,deleteFromDisk}` answers `{deleted:n}`;
    a video's primary or only file is a 409. Bytes go a few seconds later.
- `DELETE /api/videos/{id}?deleteFile=` answers 204 and takes the last file.
- Merge (`POST /api/videos/merge`): the target wins every non-empty scalar, a
  source fills empty ones, `organized` is OR-ed, urls/tags/performers/remote
  ids are union-ed, and the target's primary file never changes.
  `metadata.fields` maps a field name to `"source"` or `"target"` (title,
  code, details, director, date, studioId, organized, productionDate, isVr);
  `metadata.urls/tagIds/performerIds/remoteIds` replace the union.
  `fileHandling.deleteFiles` needs mode `remove`.
- Set primary is `POST /api/videos/{id}/alignments/apply` with
  `resolution: "direct"`; without `expectedPrimaryFileId` it is a 409.
  `split-file` answers `{videoId}`; `assign-file` is a 409 for a file that is
  its video's primary or only file.
- Duplicate searches: `GET /api/videos/duplicates` is dead. `POST
  /api/videos/duplicate-searches` starts a job (`candidateCount` in the answer
  is always 0). `phash` honours `distance` as "at most D bits", capped at 16,
  and groups are transitive; `durationDiff` 0 is strict. An unknown
  `matchType` silently means `fingerprint`.
- Jobs: starts answer `{jobId}` (200 or 202); a phash job with nothing to do
  still returns an id. `GET /api/jobs/{id}` has `status`, `progress`, `subTask`
  and `error`, and works after the job finishes.
- `POST /api/database/backup` is synchronous and writes a `pg_dump` SQL file
  on the server; there is no download.
- A directory scan imports `.srt` files as text items; a video rescan attaches
  `name.en.srt` as a caption.
- Business errors (400, 409, 500) are often plain text, not JSON.
