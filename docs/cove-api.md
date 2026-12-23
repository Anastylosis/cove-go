# Cove's REST API, as found

What Cove 1.9.0's REST API actually does, checked against a running server
and its source, where the OpenAPI document is silent or misleading. The
client's design ([design.md](design.md)) follows from these; a Cove bump
re-checks them.


- Spec is OpenAPI 3.1.1 with nullable unions (`"type": ["null","string"]`,
  `oneOf` with `null`) and no `securitySchemes`. Many responses are
  undocumented (`/api/videos/find` returns just "OK").
- Auth: API tokens (`POST /api/apitokens`, returned once as `plaintextToken`)
  and session tokens (`POST /api/auth/login` → `token`) both go in
  `Authorization: Bearer`. `X-Api-Key` and query params are rejected.
- With auth disabled, a request that is not local (address or host name) turns
  auth on and is a 403; local anonymous requests run as the owner, including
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
- Auth cost: an API token and a session token (`POST /api/auth/login`) both
  cost a few milliseconds per request. (Cove 1.8.0 spent about 220 ms
  checking an API token; 1.9.0 stores new tokens with a fast hash.) Session tokens are JWTs that
  last 15 minutes. `/api/auth/login`, `refresh`, the redeems and `bootstrap-owner`
  share a limit of ten requests in 15 seconds per address; past it they answer
  429 with no `Retry-After`. Revoking a session (logout, a refresh, a password
  change) kills its access token at once.
- Eight wrong passwords lock an account for 15 minutes; its sessions and API
  tokens stop working meanwhile.
- Video lists and finds return `files[].fingerprints` and `captions` empty;
  only `GET /api/videos/{id}` fills them (md5 only if it was generated).
  `files[0]` is not necessarily the primary: use `primaryFileId`.
- `updatedAtCriterion` on `/api/videos/find` works (`greaterThan`, ISO time),
  but moving, splitting and assigning files does not bump a video's time.
- Files:
  - `POST /api/files/move {fileIds,destinationPath}` moves into an existing
    folder only and keeps the basename. A missing folder is a 400 with a plain
    text body; no endpoint creates one. A name conflict, a file already in
    that folder, or a file Cove knows but cannot find on disk ("Source file
    does not exist" in its log) is a 200 `{"moved":0,"total":1}`; an unknown
    file id is `{"moved":0,"total":0}`. Several files in one call move one by
    one (`{"moved":1,"total":2}` when one clashes). Moving a video's primary
    file, of a one-file or a multi-file video, is a 200 like any other: the
    409 "Set another file as primary" belongs to `assign-file`, not to a
    move. A destination outside every library path is accepted, even `/tmp`.
    A sidecar subtitle does not move with its video. Ids of text items
    (sidecars) work too.
  - `POST /api/files/delete {fileIds,deleteFromDisk}` answers `{deleted:n}`;
    a video's primary or only file is a 409. Bytes go a few seconds later.
- `DELETE /api/videos/{id}?deleteFile=` answers 204 and takes the last file.
- A file deleted or moved behind Cove's back stays in the library at its old
  path (no `sourceUnreadableReason` either) until a clean
  (`POST /api/metadata/clean`). A scan finds a file moved by hand by its
  fingerprint and updates the path, but in our tests not for files under
  about 64 KiB: those were imported as new videos, the old video still
  pointing at nothing. `GET /api/files/browse?path=` lists the disk as it is
  (any readable folder, inside the library or not).
- Merge (`POST /api/videos/merge`): the target wins every non-empty scalar, a
  source fills empty ones, `organized` is OR-ed, urls/tags/performers/remote
  ids are union-ed, and the target's primary file never changes.
  `metadata.fields` maps a field name to `"source"` or `"target"` (title,
  code, details, director, date, studioId, organized, productionDate, isVr);
  `metadata.urls/tagIds/performerIds/remoteIds` replace the union, an empty
  list too (`"tagIds":[]` leaves none). A source's rating carries onto an
  unrated target (ratings are per user). `fileHandling.deleteFiles` needs
  mode `remove`.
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
  and `error`, for a queued or running job and the last 100 finished; one that was
  running when the server stopped is gone.
- `POST /api/database/backup` is synchronous and writes a `pg_dump` SQL file
  on the server; there is no download.
- A directory scan imports `.srt` files as text items; a video rescan attaches
  `name.en.srt` as a caption. `GET /api/texts/{id}/file` serves a text's bytes
  as stored; `/content` wraps them in JSON.
- Performers and studios: `POST /api/performers/find` and
  `/api/studios/find` honour `findFilter.sort: "id"`; an empty `objectFilter`
  lists everything.
- Metadata servers (stash-boxes) live in `scraping.metadataServers` of
  `GET /api/system/config`, keys included only server side. Cove talks to a
  server in GraphQL (`findScene(id)` for `find-by-ids`,
  `findScenesBySceneFingerprints` for a fingerprint search), sending the key
  as an `ApiKey` header. `POST /api/videos/metadata-server/find-by-ids` leaves
  out ids the server does not have; an endpoint Cove is not configured for,
  a server that cannot be reached, or one that answers with an error (GraphQL
  `errors`, 401, 429, 500) is a 500, for the search too.
  `GET /api/videos/{id}/metadata-server/search` without `term` searches by the
  video's fingerprints (md5, phash); with no `endpoint` and no match it is
  `[]`, an unknown endpoint is a 500.
- Identify (`POST /api/metadata/identify`): `sources` are metadata server
  endpoints. An unknown source is skipped without an error, and the job still
  completes ("Identified 0 of 1 videos, 1 unmatched."). Cove applies a match
  only within `scraping.identifyDefaults` (by default at least 4 fingerprint
  matches and 5 s of duration); the job's `unitsSucceeded` counts identified
  videos. A video already linked is not identified again.
- Scrapers: Cove loads Stash-format YAML scrapers from
  `scraping.scraperDirectories` (`/config/scrapers`). `POST
  /api/system/scrapers/scrape-url-auto {url, entityType:"video"}` tries
  the scrapers whose URL patterns match, in turn, and answers `{scraperId, result}`,
  where `result` has the scraper's own field names (`Title`, `Date`,
  `Studio`, `Performers`, ...), each a string, a list or `{Name}` objects.
  No matching scraper is a 404 `{"error":"No scraper matched this URL"}`, a
  scrape that read nothing a 404 `{"error":"Matching scrapers returned no results"}`,
  or `"Matching scrapers failed or returned no results"`, with the `attempts`.
- Business errors (400, 409, 500) are often plain text, not JSON.
- Request DTOs are positional C# records. The OpenAPI document lists every
  constructor parameter without a default as required, but the JSON reader
  does not enforce it (`RespectRequiredConstructorParameters` is off): a
  missing parameter gets its default, `null`, `false` or `0`. Unknown
  properties are ignored, so a misspelt field is dropped without an error.
- Tag, performer and studio updates store a blank string as given (not as
  `null`); each clears through its own `clearFields` set: tags `sortName`,
  `description`, `color`, `tagGroupId`, `minOccurrenceSec`,
  `minOccurrencePercent`, `showAsSegment`, `segmentColorOverride`,
  `segmentLaneOverride`; performers every optional scalar; studios
  `parentId`, `details`. Bulk updates clear less: tags `tagGroupId`,
  performers `country` and `customFields.<key>`, studios `parentId` and
  `details`; their answer carries no ids.
- Bulk deletes (`DELETE /api/<kind>/bulk`) answer 202 with
  `{jobId, itemCount}` and delete in a job.
- Ratings, favorites, plays, likes and history are per user (the user behind
  the token or session), kept apart from the entity: `GET /api/videos/{id}`
  has no rating, and an update's `rating` goes to the engagement service.
  Ratings clamp to 0..100 (the client refuses others) and have aspects (`overall` by default). The
  `/api/videos/{id}/rating` routes are the same as the generic
  `/api/engagement/video/{id}/rating`.
- `DELETE /api/videos/{id}/play` takes back the latest play and clears
  `lastPlayedAt`, even when an earlier play remains.
- Cuts and conversions (`POST /api/videos/cut`, `POST /api/video-conversion`)
  run as jobs and attach the new file to the video, keeping the original,
  unless `replaceOriginal`. Their request classes have defaults (codec
  `copy`/`hevc`, container `source`/`mp4`, effort `highHardware`) that a
  missing key keeps. Alignment responses are undocumented anonymous objects;
  the client's types follow `VideoAlignmentsController`.
- Saved filters are per user and store their filters as jsonb: the text
  comes back re-spaced. Scrape attempts (`/api/scrape-attempts`) take
  video, audio, text, image, gallery and group only (400 otherwise); one for
  a scraper Cove does not have is kept as `NoMatch`. Applying one with no
  result throws an uncaught `InvalidOperationException`: 500.
- Groups: a group's items and sub-groups share one sequence of places;
  positions past the end are clamped, so a large one appends. `PUT
  /api/groups/{groupId}/items/{id}` replaces the item whole: a missing title
  or notes clears it. Item writes on a dynamic group answer 400 until it is
  snapshotted. Adding a group as a sub-group of itself, or of a group it
  contains (one level), answers 400; adding it twice, 409. Built-in groups
  (Save for Later, Watch History, Continue Watching) cannot be deleted (409).
- Metadata-server batch matching (`POST /api/<kind>/metadata-server/batch-tag`)
  refuses an endpoint Cove is not configured for with 400 (1.8.0 accepted it
  and failed in the job). It ignores `sources`, which only the research runs
  (`POST /api/<kind>/research`) read.
- A performer scrape that finds nothing, including one with no scraper for
  the site, is a 404 `{"error":"Scrape returned no performer metadata."}`.
- Images, galleries, audios and texts: `PUT` is partial as for videos. Strings
  and the date clear with `""`; `clearFields` clears the studio, and the date of
  images and galleries only. Bulk updates clear all but the title through
  `clearFields`. Groups are sent as `groupIds`, a list of `{groupId, videoIndex}`.
- `GET /api/galleries/{id}/cover` redirects to the uploaded cover, or to the
  thumbnail of the chosen or first image. Setting or resetting the cover deletes
  an uploaded one.
- `PUT /api/videos/{id}/segments/{id}` replaces the segment whole: a field left
  out becomes null. A segment of kind `tag` needs a tag (400), and
  `bulk/remove-tag` deletes such segments. Times past the video's end are
  accepted.
- The built-in default segment display profile drops spans under 10 s and joins
  gaps of up to 8 s; the built-in "Raw" one does neither. `spans/search` takes at
  most 100 a page.
- File health: a fix that fails answers 200 with the issue in neither `applied`
  nor `skipped`; the reason is in the issue's `lastFix`. Relinking wants a file of
  the same size and content inside the library.
- Unknown ids in `DELETE /api/content-rules/{id}`, `/overrides/{id}` and
  `/api/share-links/{id}` answer 204. A used or expired invitation is a 410.
- Changing or resetting a password through `/api/auth/change-password` ends the
  user's sessions; an administrator's `/api/users/{id}/password` does not.
- The logo, favicon and background uploads are documented as URL-encoded forms but
  take a multipart `file`.
- `POST /api/database/restore` drops the schema, then runs the dump. In the 1.9.0
  Docker image the `cove` role is not a superuser and the dump's `CREATE EXTENSION
  vector` fails: 500, with the tables gone. `dev/reset.sh` makes it one.
- `POST /api/engagement/wipe-all` keeps ratings, likes and favorites.
- Errors also come as `{"error"}` and as problem details whose `detail` says why.
- Downloads go to `_downloads` in the first library folder, so a read-only one
  fails the job.
- Changing users, roles and content rules: a missing id, a duplicate name, a
  short password, an unknown role or permission and a protected account all throw
  uncaught exceptions, so 500 with an empty body. `POST /api/users` saves the
  account before it looks up the roles. A missing studio or tag on a new image or
  gallery is a 500 too; a malformed date is a 400 validation problem.
- `customFields` on any create or update replaces the entity's whole set; an empty
  map, or one with only unknown keys, deletes it. Only the bulk updates with a
  `customFieldMode` merge.
- `groupIds` on images, audios and texts ignores `videoIndex` and re-adds the item
  at the front of each group. Gallery lists leave out URLs, video ids, folder and
  files. `DELETE /api/galleries/{id}/image` clears a chosen cover as well.
- `POST /api/system/downloaders/download-batch` skips a new video, image or gallery
  without `createEntityIfMissing`, and the job still completes.
- `PUT /api/content-rules/{id}` stores a blank `scopeValue` as it is, which is not
  JSON: 500. The create turns it into `{}`.
- The first display profile a user creates becomes their default. A rule preview
  ranks rules without a priority by their order; saved, they all count as 0.
- `POST /api/extensions/registry/install` answers 200 with `requiresDependencies`
  and installs nothing when dependencies are missing; `registry/uninstall` does the
  same with `requiresDependents`. `/{id}/enable` answers 200 with an empty list when
  a dependency is missing. Disabling an extension disables its dependents too.
- `POST /api/extensions/install-from-zip` is documented as a URL-encoded form but
  takes multipart. A manifest whose `dependencies` is null is unpacked, answers 500,
  and from then on every disable fails with a 500 until the folder is removed and
  Cove restarted.
- `POST /api/plugins/{id}/config` replaces all settings. A Python plugin's job
  completes even when its script failed or has no such task.
- With activity tracking off, a playback report answers 204 and saves nothing. An
  unknown playback state counts as active.
- A video's screenshot falls back to a sprite frame or the cover. Media URLs also
  take `?access_token=`, which HLS playlists repeat in their lines.
- Updating or replacing an extension disables everything that depends on it and
  does not enable it again. `/{id}/enable` answers 200 with an extension's id in the
  list even when it failed to start; only `enabled` in the list of extensions tells.
- `/api/plugins/settings` keeps its own list of what is disabled, and also really
  disables an extension with its dependents, or enables it with its dependencies.
- Renaming a built-in segment display profile makes Cove add a new one under the old
  name, a second shared default that cannot be deleted.
- `..` in a path is resolved before routing, so an id of `..` reaches another endpoint.
- A transcode with an unknown `resolution` comes at full size, and one whose encoder
  fails partway ends like a whole one.
- Deleting a tag clears it from segment display rules, which then match any tag;
  the rules are cached, so that shows minutes later or at the next rule change.
- The occurrence editing calls under `/api/faces/{id}` answer 501 without an extension
  for it; the assignment and held-face reviews answer 403. Suggestions are just empty.
- `POST /api/faces/{id}/move-appearances` and the `/api/faces/batch` links answer 200
  whatever happened to each item. Merging into a missing face is a 400, not a 404.
- `GET /api/faces/{id}/appearances` makes appearances up from detections when none are
  recorded; the faces of a video or image come only from recorded ones.
- A merged face stays readable by id, but no filter finds it, `isMerged` included.
- `GET /api/faces/{id}/similar` answers an empty page for a face that does not exist.
- `POST /api/ai-data/purge` with faces in scope deletes each face that has one matching
  row, with all its data from every source and item; purging tag applications removes the
  tags. For an `ext:` source that has no runs, it deletes the finished runs of every
  source that left nothing, whatever the `kinds`.
- Deleting or merging a face looks only at recorded appearances when it takes the
  performer off videos and images, while linking falls back to detections.
- `GET /api/embeddings` sorts by creation time alone, which rows saved together share.
- An embedding search only compares vectors of the same length and does not say when
  there are none.
