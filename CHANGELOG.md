# Changelog

What changed in each release of cove-go, newest first. Breaking changes
come with before/after code in the upgrade notes where the repo has them;
how this file is kept is in [CONTRIBUTING.md](CONTRIBUTING.md#cutting-a-release).

## v1.0.0 (2026-12-23) — the API is frozen

Coverage: 592 of the 611 operations in Cove 1.9.0's OpenAPI document; the other
19 are duplicates of these, or retired. From here on nothing breaks a caller
before v2: docs/design.md, "Versioning".

Breaking since v0.7.0, with before and after in docs/upgrading-to-v1.md:
- Every list read a page at a time takes a ListOptions in place of the page and
  its size, and with it an order (Sort, Desc) and a text search (Query) where
  Cove has them. GroupItemQuery is gone, and the search and order fields of some
  filters moved there. A page larger than the list gives is refused, and without
  a size you get the largest one everywhere.
- SelectDuplicateKeepers, ResolveDuplicates, ChangePrimaryFile, StartFileHealth
  and FileHealthChecks return a struct.
- ReorderGroups, ReorderGroupItems, ReorderSubGroups and RemoveTagFromSegments
  (was RemoveSegmentTag) take their ids as a slice, and DuplicateGroups always
  takes a status: swapped arguments compiled before.
- PlaybackReport.PositionSec is a pointer: nil leaves the resume time, where a
  report that said nothing used to reset it.
- Gender, Circumcised, VRProjection, VRStereoMode, AuditOutcome, RegistryType,
  UpdateChannel, AutoUpdate, DuplicateGroupStatus, FilterMode and LogSeverity
  are types with constants. A gender or circumcision Cove does not know is refused; it emptied the field before.
- A bulk update that both sets and clears a field is refused, and so is an empty,
  non-nil KeeperSelection.GroupIDs, which used to mean every group.
- CustomField.EntityTypes is a []Kind and its Type a CustomFieldType; unknown
  ones are refused, and Filterable is always sent.
- ScrapeApply.CreateMissingTags is SkipCreatingTags, and the modes and actions of
  applying a scrape or an import have types.
- PluginConfig and UIPreferences give numbers as json.Number.
- FindSpans without a Sort gives the spans by when their video was created, not
  updated, oldest first, so that paging survives an edit.
- A rating outside 0 to 100 is refused, where Cove saved the nearest end, and so is
  creating or updating a group with a query source Cove does not have, or with a
  query but without Kind GroupDynamic.

Fixed:
- ScrapeVideoURL missed fields a scraper gave under another name Cove takes, such as
  Synopsis, ReleaseDate or PerformerNames, and those given as a number. Performers or
  tags in one string are split at the commas, as Cove does.
- A path of white space that is not plain spaces, such as a lone non-breaking one,
  passed for StartClean, StartScan and StartGenerate, and Cove took it for the
  whole library.
- ReplaceCustomFields made every field filterable, and CreateCustomField could not
  make one that is not.
- An empty, non-nil ScrapeApply.ReplaceFields overwrote every field, and missing
  tags were created whatever CreateMissingTags said.
- UpdateGroupItem left an item where it was when its new Position was the number
  Cove had stored for it.
- ScrapeVideoURL gives ErrNotFound again when the scrapers read nothing.
- A content rule without a scope value, an access override without an entity and an
  update window Cove does not take are refused; Cove saved the first two to no
  effect, so that a denying rule denied nothing, and put its own window in place.
- A fingerprint sync without a source is refused; Cove sent the key to
  localhost:3000. So is a fix of more than 50,000 file health issues, and an
  order a list would ignore.
- The documentation of applying a scrape said fields are filled where empty. They
  are overwritten (ScrapeApply) or left alone (ScrapeAttemptApply). RemovePlay
  deletes the latest watching session too, and deleting a performer's image the
  scraped one: both are documented now.
- Logs found nothing for "Info", "Trace" or "Critical", the names SetLogLevel
  takes, and its documentation promised the levels above as well.
- A read that was redirected to another port of the same host, or from https to
  http, took the token along. It fails now, with the address in the error.

New:
- BulkUpdateVideos.
- MediaFromPath, for the server paths Cove hands out, such as the lines of an
  HLS playlist.
- Provenance on every entity: which scraper, server or extension set a field.
- The default, key, label and scope of an ExtensionSetting.

## v0.7.0 (2026-12-22) — the whole API: streaming, extensions, faces and AI

Coverage: 592 of the 611 operations in Cove 1.9.0's OpenAPI document. The
other 19 are duplicates of these, or retired; openapi/used.txt lists them.

New:
- Streaming: OpenMedia reads a video, audio or image file, a transcode, an HLS
  playlist or segment, a preview, sprite, caption or screenshot, from any
  offset where Cove allows it; MediaURL gives the address for a player.
- Extensions: installing from Cove's registry, a URL or a ZIP, updating,
  enabling, disabling and uninstalling; their data, jobs and additions to the
  web UI; searching the registry. Python plugins: their tasks and settings.
  Where Cove reports success without having done anything, such as an install
  that lacks a dependency, the client returns an error.
  Updating an extension turns off the ones that depend on it; the result names
  them.
- Segment display profiles and their rules, with a preview of what they show.
- Dashboards, bookmarks and playback reports.
- Faces: finding, creating and linking them to performers, one or many at a
  time; merging and undoing it; similar faces, suggestions and the reviews of
  both; covers. Some of it needs an extension.
- Detections in videos and images, shots, embeddings and their search, AI runs,
  and counting or purging what an AI made. Cove's purge can delete faces and
  tags well beyond its scope, so the client wants the kinds named.
- ScanOptions.WholeLibrary, to scan everything on purpose.

Fixed: an id or name of ".." reached another of Cove's calls; it is refused.

Docs corrected where Cove does otherwise: ResetActivity keeps the play and
completion counts (ResetPlays and ResetAllActivity clear them, with everything
ResetActivity removes), and the built-in
display profile does not hide instants.

Nothing breaking since v0.6.0. The minimum Go version is now 1.26.

## v0.6.0 (2026-12-21)

Images, galleries, audios, texts, segments, accounts, file health and server
administration, and fixes from an independent review of the whole library.

Coverage: 455 of the 611 operations in Cove 1.9.0's OpenAPI document. A test
keeps the count honest, another checks every field the client reads against
Cove's response schemas, and a third that every call is tested.

New: images, galleries (images, covers, chapters), audios and texts, with
imports from a file, bulk updates and totals; segments, spans, span queries and
search; images for every kind of entity, back images included; users,
invitations, roles, content rules, access overrides, share links and the audit
log; one's own password, sessions and web UI preferences; file health runs,
issues and fixes; logs, ffmpeg, the web UI's settings and pictures,
downloaders, HTTPS, database restore, migration and wipe, Stash import and
Cove's own updates; filtered, paged lists of tags, performers and studios.

Fixed, some of it already in earlier releases:
- A metadata-server import or identify without FieldStrategies overwrote the
  title, date, details, name and other single fields; it now merges, as the
  docs said.
- A redirected write was repeated by Go as a read and seemed to succeed; it
  is now an error. Nothing is sent to another host on a redirect.
- A WithLogin client with a wrong password tried it on every call until Cove
  locked the account; it now tries once in 15 minutes and renews sessions
  instead of opening new ones.
- Calls that could cover the whole library by accident are refused: a clean
  without paths (set WholeLibrary), a blank or "/" path, generate switches
  whose kind has no ids, an empty ReplaceCustomFields.
- A group item moved when only its title or notes changed.
- WaitJob rides out a restart and reports ErrJobLost for a job it cut off.
- Docs corrected where Cove does otherwise: an update replaces all custom
  fields; an unset bulk mode adds; deleting a video deletes its clips.

Breaking, each with before/after code in docs/upgrading-to-v1.md:
SetImage, SetImageFrom, DeleteImage and Image are SetEntityImage,
SetEntityImageFrom, DeleteEntityImage and EntityImage; bulk updates return how
many they changed; option structs for CreateAPIToken, CreateRole,
CreateAccessOverride, StartImport, SplitFile and SetDuplicateKeepers;
MetadataServerBatch.SkipParents replaces an argument; the bulk deletes take a
slice; FindAllPerformers and FindAllStudios take a filter; named types for job
statuses, match types, keeper rules, resolutions, file handling and span
operators; MergeMetadata.CustomFields picks sides; GroupSpan.DerivedQuery is a
SpanQuery; Me.User and SearchResults.Groups are named types. In behaviour: the
import merge default, StartClean needs paths or WholeLibrary, and
SaveUpdateSettings refuses values Cove would replace with its defaults.

Cove 1.9.0's own Docker image cannot restore a database backup: it drops the
tables and then fails. docs/usage.md says how to allow it beforehand.

## v0.5.0 (2026-12-21)

Cove 1.9.0 support and groups. The client, its request check and the live
suites now target Cove 1.9.0.

Coverage: 252 of the 611 operations in Cove 1.9.0's OpenAPI document. A test
keeps the count honest.

New: research previews for videos, tags, performers and studios, research
runs over tags, performers and studios, and reading, rejecting and restoring
matches; groups with their items, sub-groups, dynamic queries, snapshots and
playback manifests; cutting and converting videos and listing the encoders;
changing a primary file with an assessment, an alignment and a preview;
saved filters; scrape attempts and matching scraped names to the library.

Also new, from Cove 1.9.0: identify's minimum confidence and dry run, file
handling of duplicates, a batch's confidence and sources, import entries on
other servers, and the fields it added to responses.

Breaking, each with before/after code in docs/upgrading-to-v1.md:
ImportTagFromMetadataServer takes a TagImport;
DuplicateResolution.DeleteGenerated is replaced by KeepGenerated, its
inverse; Group.Kind is a GroupKind and Group.AllowedHostTypes a []Kind.

## v0.4.0 (2026-12-20)

The API review before the freeze, and the first new areas, still against
Cove 1.8.0. Every breaking change planned for v1 lands here;
docs/upgrading-to-v1.md lists each one from v0.3 with before/after code.

Coverage: 189 of the 562 operations in Cove 1.8.0's OpenAPI document, and
11 more left out on purpose with their reasons. A test keeps the count
honest.

New: creating and updating tags, performers and studios with every field,
bulk updates, deletes, merges and aliases; metadata-server search, fetch,
import, submit and batch matching; ratings, favorites, likes, plays and
history per user; custom fields, tag groups and tag applications; one set
of image calls for videos, performers, studios and tags; video creation,
totals, id lists and bulk delete; duplicate keepers and resolution; job
listing, cancelling, reordering and retrying, backups, cleans, exports and
imports; the whole configuration, scrapers, sessions, API tokens,
first-owner setup, health, logs and global search; a tag graph, segments
and performer co-stars, groups and pairings; a Criteria passthrough on the
video filter; IsRetryable.

Changed: UpdateVideo sets every field, lists included, and an empty list
empties; Tag, Performer and Studio read every field; Video.Tags is []Tag;
DeleteVideo takes a VideoDeletion; Job times are time.Time; option types
send every field Cove takes; lookups are named by what they return and
lookups by id are GetX.

Removed: File (use VideoFile), SetVideoRemoteIDs (use VideoUpdate.RemoteIDs),
TagRef, SetVideoCover and DeleteVideoCover (use SetImage and DeleteImage).

Every request the tests send is checked against Cove's OpenAPI document,
and a test run fails if any operation the client uses goes unsent.

## v0.3.0 (2026-12-18)

Foundations for 1.0, still against Cove 1.8.0. The library is now MIT
licensed; Cove's OpenAPI document stays AGPL and is no longer part of the
module download.

Fixed: creating a tag, performer or studio now sends favorite (and
organized for a studio), which Cove's create requests require and silently
filled with false.

Every request the tests send, offline and live, is now checked against
Cove's OpenAPI document, including unknown body fields, which Cove would
otherwise ignore without a word.

The live tests are two suites: -tags integration only reads and is safe
against any Cove; -tags integration_rw writes and runs only on the dev rig
(COVE_RIG=1 and the rig's two libraries). COVE_IT_WRITE is gone.
dev/test.sh runs both, locally and in CI.

TagCreate, PerformerCreate and StudioCreate gained fields; code that builds
them with positional struct literals needs field names.

## v0.2.0 (2026-12-17)

For a program that manages a Cove 1.8.0 library rather than only tagging it:
moving and deleting files, merging videos, choosing a primary file, duplicate
searches, jobs (scans, phashes, identify), backups, metadata-server lookups,
sidecar texts, folder browsing, listing performers and studios, scraping by
URL, and session login, which Cove checks far faster than an API token.

Behaviour changes: a duplicate search always sends its duration difference,
so an unset one is strict; an empty list in MergeMetadata now means none
rather than the union.

## v0.1.0 (2026-12-16)

First release, tested against Cove 1.8.0: reading, filtering and paging
videos; updating and clearing their fields; adding and removing tags,
performers and URLs; covers; and finding, creating and deleting tags,
performers and studios.

Cove's API is unversioned. Check Status().Version against TestedCoveVersion.
