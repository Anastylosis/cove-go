# Usage

```go
import cove "github.com/Anastylosis/cove-go"
```

The import path ends in `cove-go`; the package is `cove`. This guide goes by task and
does not name every call: [pkg.go.dev](https://pkg.go.dev/github.com/Anastylosis/cove-go) does.

**Connecting** · [the client](#connecting) · [your HTTP client](#bring-your-own-http-client) · [checking the server](#checking-the-server)

**Videos** · [reading](#reading-videos) · [files and fingerprints](#files-and-fingerprints) · [filtering](#filtering) · [pages, order and search](#pages-order-and-search) · [the whole library](#the-whole-library) · [tags on a list](#tag-names-on-a-list) · [writing](#writing-videos) · [clearing](#clearing-fields) · [tags and performers](#adding-and-removing-tags-and-performers) · [URLs](#urls) · [covers](#covers-and-images) · [creating](#creating-videos-totals-and-covers) · [deleting, merging and splitting](#deleting-merging-and-splitting-videos) · [cutting and converting](#cutting-and-converting)

**Files and library** · [files](#moving-and-deleting-files) · [duplicates](#duplicate-search) · [jobs](#jobs) · [maintenance](#maintenance) · [file health](#file-health)

**Metadata** · [metadata servers](#metadata-servers) · [scraping a page](#scraping-a-page) · [scrape attempts](#scrape-attempts)

**Tags, performers and studios** · [overview](#tags-performers-and-studios) · [finding by name](#finding-by-name) · [find or create](#find-or-create) · [lists](#lists) · [by id](#by-id) · [updating](#updating-and-clearing) · [bulk updates](#bulk-updates) · [merging and aliases](#merging-and-aliases) · [deleting](#deleting)

**Other items** · [images, galleries, audios and texts](#images-galleries-audios-and-texts) · [segments and spans](#segments-and-spans) · [groups](#groups)

**Streaming, faces and AI** · [streaming](#streaming) · [playing in a browser](#playing-in-a-browser-or-player) · [detections, embeddings and AI runs](#detections-embeddings-and-ai-runs) · [faces](#faces)

**Yours to arrange** · [custom fields, tag groups and tag applications](#custom-fields-tag-groups-and-tag-applications) · [saved filters](#saved-filters) · [dashboards](#dashboards) · [ratings, favorites, plays and likes](#ratings-favorites-plays-and-likes)

**The server** · [configuration](#configuration) · [system and backups](#system-backups-and-sidecars) · [accounts and tokens](#accounts-tokens-and-the-server) · [users, roles and sharing](#users-roles-and-sharing) · [extensions and plugins](#extensions-and-plugins) · [running it](#running-the-server)

**The rest** · [errors](#errors) · [retrying](#retrying) · [the dev rig](#the-dev-rig)

---

## Connecting

```go
c := cove.NewClient("http://localhost:5073", cove.WithAPIToken(token))
```

Pass the server root. Omit `WithAPIToken` for a Cove with authentication
disabled; there, every request from the local network runs as the owner. **One
request from outside it, or to a public host name, makes Cove turn authentication on
for good** and answer 403 `AUTH_LOCKDOWN_TRIGGERED`, unless the name is among its
trusted hosts.

A token is made in Cove's settings, or with `POST /api/apitokens` while signed
in; Cove shows its plaintext once. A session token from `/api/auth/login`
works the same way. Both go in `Authorization: Bearer`, which is all the
client sends; Cove rejects `X-Api-Key`, and takes a token
in the address only for [media](#playing-in-a-browser-or-player).

The client is safe for concurrent use: build one and share it.

A client can also sign in as a user instead:

```go
c := cove.NewClient(url, cove.WithLogin("admin", password))
```

`WithLogin` logs in on the first request that needs it, renews the session a minute
before its token expires (after 15 minutes) and logs in again if Cove answers
401. Cove allows ten logins in 15 seconds from one address; past that (429) the
client waits, about a minute in all, so a program that makes many short-lived
clients should keep one instead. **A wrong password is tried once in 15 minutes**, and
the calls in between return the same error: Cove locks an account after 8 wrong
ones, for everything that uses it, API tokens included. The password and the
session tokens are scrubbed from errors.

### Bring your own HTTP client

```go
c := cove.NewClient(url,
    cove.WithAPIToken(token),
    cove.WithHTTPClient(myRetryingClient),
)
```

The default is a plain `http.Client` with a 30 s timeout and no retry. That
timeout caps every context deadline, so for long calls pass a client without
one. `WithMaxResponseBytes` overrides the 50 MiB response cap. Neither applies to
[`OpenMedia`](#streaming).

A write that is redirected fails, with the address in the error, and so does
anything redirected to another host or port, or from https to http: Go would turn the write into a read that
succeeds, or send its body, passwords included, or the token elsewhere. Give `NewClient` the
final address, `https` if a proxy insists on it. A client of yours with its own
`CheckRedirect` keeps it.

### Checking the server

```go
s, err := c.Status(ctx)
if err != nil {
    return fmt.Errorf("cove unreachable: %w", err)
}
if s.Version != cove.TestedCoveVersion {
    log.Printf("Cove %s; this client is tested against %s", s.Version, cove.TestedCoveVersion)
}
if s.AuthEnabled && token == "" {
    return errors.New("cove has authentication on: set a token")
}
```

`Status` needs no token, so it is the reachability check. `MigrationRequired`
says the database waits for `MigrateDatabase`, unless `MigrationStatusUnknown`;
`MigrationInProgress` is set while that runs.

## Reading videos

A Cove *video* is what Stash calls a scene: metadata around one or more
files.

```go
v, err := c.GetVideo(ctx, 42)
if errors.Is(err, cove.ErrNotFound) {
    return nil // no such video
}
if err != nil {
    return err
}
if v.Title != nil {
    fmt.Println(*v.Title, v.URLs)
}
```

Optional scalars are pointers: `nil` means Cove has no value. `Date` is
`YYYY`, `YYYY-MM` or `YYYY-MM-DD`; Cove stores partial dates.

A read always reaches the server. Cove caches `GET` responses for a second
and does not drop them on write; the client defeats that, so a read straight
after a write sees the write.

### Files and fingerprints

```go
if f := v.PrimaryFile(); f != nil { // the one Cove plays; nil without files
    fmt.Println(f.Path, f.Basename, f.Duration, f.Width, f.Height)
    fmt.Println(f.Fingerprint("oshash"), f.Fingerprint("md5"), f.Fingerprint("phash"))
}
```

Paths are as Cove sees them: inside its container (`/media/...`), not the
host's.

```go
v, err := c.FindVideoByPath(ctx, "/media/clip.mp4")
vs, err := c.FindVideosByFingerprint(ctx, "oshash", "3c32468047b3e2ca")
```

Cove keeps byte-identical files as **separate videos**, so a fingerprint
lookup can return several. An empty type or value is refused: Cove would
drop the filter and return the whole library.

A token without permission to read files gets blank paths from Cove;
`FindVideoByPath` then returns `ErrNoFilePaths` rather than a false
`ErrNotFound`.

### Changes since a time

`VideoFilter{UpdatedAfter: t}` keeps videos changed after `t`. Moving,
splitting and assigning files does not change a video's time, so it cannot
find a changed file layout.

### Filtering

```go
unlinked := false
vs, total, err := c.FindVideos(ctx, cove.VideoFilter{
    PathIncludes: "/media/studio-x/",  // substring, case-insensitive
    PerformerIDs: []int{3},            // any of these
    StudioIDs:    []int{7},            // any of these
    HasRemoteID:  &unlinked,           // false: no StashDB (or other) link
}, cove.ListOptions{PerPage: 100})
```

A page is at most `MaxPerPage` (1000) videos, oldest first: see
[pages, order and search](#pages-order-and-search).

Performer and studio filters take ids. To filter by name, look the id up
first ([finding by name](#finding-by-name)): a name that matches nothing
should be an error, not an empty result.

`RemoteIDs` are Cove's counterpart of Stash's stash_ids, each an endpoint
and an id. `HasRemoteID` filters on them; `Video.HasRemoteID()` tests one.

### Pages, order and search

Every list read a page at a time takes a `ListOptions`:

```go
newest := cove.ListOptions{PerPage: 50, Sort: "created_at", Desc: true}
vs, total, err := c.FindVideos(ctx, cove.VideoFilter{}, newest)
best := cove.ListOptions{PerPage: 20, Query: "harbour", Sort: "relevance"}
vs, total, err = c.FindVideos(ctx, cove.VideoFilter{}, best)
```

`Page` counts from 1. Without a `PerPage` you get as many as the list gives at once:
1000 for most, 250 for AI runs, embeddings and what belongs to a performer, 200 for
the audit log and file health issues, 100 for spans and the registry, 25 for face
assignments. Asking for more is refused, as is any option the list does not have.

Without a `Sort`, entities (and spans, by their video) come in the order they were created, which does not shift
while something writes. The keys are Cove's:

| list | `Sort` |
|---|---|
| all of them | `created_at`, `updated_at`, `random`, and `relevance` with a `Query` (not segments and faces) |
| videos | `title`, `date`, `duration`, `rating`, `play_count`, `last_played_at`, `like_counter`, `file_size`, `file_mod_time`, `path`, `resolution`, `bitrate`, `framerate`, `studio`, `code`, `tag_count`, `performer_count`, … |
| tags, performers, studios, groups | `name`, `rating`, `video_count`, `image_count`, `gallery_count`, … |
| images, galleries | `title`, `date`, `rating`, `path`, `file_mod_time`, `tag_count`, `performer_count`, … |
| audios, texts | `title`, `date`, `rating`, `duration` or `words`, `file_size`, `path`, … |
| segments | `start_sec`, `duration`, `title`, `video_title`, `tag_name`, `confidence`, … |
| faces | `label`, `performer_name`, `appearance_count`, `video_count`, … |

**Cove does not refuse a key it does not know**: it sorts by the last update (faces by
appearances, group items by their place), and the client cannot tell. For `random`, pass the same `Seed` with every
page; group items, face reviews and a performer's groups have no random order.

`Query` is Cove's text search, which looks at more than the title. It misses
a word that starts like a number with an exponent, such as `29e1c2`: filter by
name or path for those.

In a `FileHealthFilter` or a `SpanSearch` the text is part of the filter,
because fixing and counting use it too.

### Any criterion

The typed fields cover the common filters. `Criteria` passes any of Cove's
video criteria as they are, keyed by the name in Cove's `VideoFilter`
(`ratingCriterion`, `tagsCriterion`, `durationCriterion`, …):

```go
vs, total, err := c.FindVideos(ctx, cove.VideoFilter{
    PathIncludes: "/media/studio-x/",
    Criteria: map[string]any{
        "ratingCriterion": map[string]any{"value": 60, "modifier": "greaterThan"},
    },
}, cove.ListOptions{PerPage: 100})
```

They are merged in after the typed fields, so a key here replaces the
typed field that sends the same criterion (`PathIncludes` is
`pathCriterion`). The client sends them unchecked. A criterion with a
blank value is dropped by Cove, which then matches the whole library;
build them with values.

### The whole library

```go
all, err := c.FindAllVideos(ctx, cove.VideoFilter{}, func(done, total int) {
    log.Printf("%d/%d", done, total)
})
```

On an error, including a cancelled context, the pages already read come back
with it.

**List results are thinner than `GetVideo`.** Their files carry no
fingerprints, and their `Tags` is empty: only `TagIDs` is filled.

### Tag names on a list

```go
names, err := c.TagNames(ctx) // every tag, one request
for _, v := range all {
    fmt.Println(v.TagNames(names))
}
```

`TagNames` uses the video's `Tags` when it has them (from `GetVideo`) and
the lookup otherwise.

## Writing videos

```go
title, date, yes := "New title", "2024-05-06", true
v, err := c.UpdateVideo(ctx, 42, cove.VideoUpdate{
    Title:     &title,
    Date:      &date,
    StudioID:  &studioID,
    Organized: &yes,
})
```

A `nil` field is left alone. The returned video is what Cove saved, fresh,
so there is no need to read it back.

A list that is set replaces the video's list, and an empty one empties it:
`TagIDs: []int{}` removes every tag, `TagIDs: nil` leaves them. To add or
remove some without replacing the rest, use the calls under
[adding and removing](#adding-and-removing-tags-and-performers), which merge
on the server. `RemoteIDs` has no such call: read `Video.RemoteIDs`, change
the list, write it back. **`CustomFields` replaces all of the entity's custom fields**:
Cove deletes the values of those the map does not name. To change one, take the
map from a fresh `Get`, change it and send it whole.

`Rating` is 0 to 100. `ClipStartSec` and `ClipEndSec` only apply to a
sub-video, a clip Cove cut from another video; on any other video Cove
answers 400.

A blank or whitespace-only string is **refused**: Cove would treat it as
"clear this field", and a scraped `" "` must not wipe a title. Clearing is
explicit:

### Clearing fields

```go
v, err := c.ClearVideoFields(ctx, 42, cove.FieldTitle, cove.FieldDate, cove.FieldStudio)
```

`FieldTitle`, `FieldCode`, `FieldDetails`, `FieldDirector`, `FieldCaptions`,
`FieldDate`, `FieldProductionDate`, `FieldStudio` and `FieldVR` (back to
Cove's own VR detection), in one request. Lists are emptied with an empty
list in `UpdateVideo`.

### Adding and removing tags and performers

```go
err := c.AddVideoTags(ctx, 42, tagA.ID, tagB.ID)
err = c.RemoveVideoTags(ctx, 42, tagA.ID)
err = c.AddVideoPerformers(ctx, 42, perf.ID)
err = c.RemoveVideoPerformers(ctx, 42, perf.ID)
```

These merge on the server: what the video already has is kept, and an add or
remove by someone else at the same moment survives. A missing video is
`ErrNotFound`. There is no "set the whole list" call on purpose; read, then
add and remove the difference.

### URLs

```go
err := c.AddVideoURLs(ctx, 42, "https://example.com/scene/1")
err = c.RemoveVideoURLs(ctx, 42, "https://example.com/scene/1")
```

Cove has no merge operation for URLs, so these read the list and write it
back whole. A URL another client adds in between is lost; if that matters,
read the video afterwards and check.

### Covers and images

```go
if v.ImagePath == nil { // no cover uploaded yet
    err := c.SetEntityImage(ctx, cove.KindVideo, 42, bytes.NewReader(jpeg), "image/jpeg")
}
err = c.DeleteEntityImage(ctx, cove.KindVideo, 42) // back to Cove's generated cover
img, contentType, err := c.EntityImage(ctx, cove.KindVideo, 42, 0) // the cover Cove shows
```

The same calls set, delete and download the image of a performer, studio,
tag, group, gallery, audio, text or segment (`KindPerformer`, …).
`SetEntityImageFrom` (performers, studios, tags, groups and galleries) uses an image already in the
library, one of its images or a video's cover, without uploading:

```go
err = c.SetEntityImageFrom(ctx, cove.KindPerformer, id, cove.ImageSource{VideoID: 42})
```

**An upload deletes the previous upload for good**; nothing restores it.
`ImagePath` is `nil` exactly when no image has been uploaded, so check it
before replacing one you may want back. `DeleteEntityImage` answers `ErrNotFound`
for a missing entity and, for most kinds, for one with no uploaded image.
`EntityImage` with a positive size asks Cove for a smaller copy.

Groups and galleries also have a back image: `SetBackImage`, `BackImage`,
`DeleteBackImage` and, for galleries, `SetGalleryBackImageFrom`.
`SetSegmentImageFromFrame` takes a segment's image from its video.

`SetEntityImage` takes a reader, not a URL: downloading a scraped image needs SSRF
rules and a size cap, which are the caller's.

`ImagePath` comes back with Cove's `access_token` parameter removed. Cove
puts the caller's token in image URLs; the client strips it so it never
reaches a log or a file. Fetching the image needs the token in the
`Authorization` header.

## Moving and deleting files

```go
res, err := c.MoveFiles(ctx, []int{fileID}, "/media/library/studio")
if errors.Is(err, cove.ErrIncomplete) { /* res.Moved == 0 */ }
n, err := c.DeleteFiles(ctx, []int{fileID})
```

File ids come from `Video.Files` (video and file ids are separate
sequences). `MoveFiles` moves into an existing folder and keeps the basename:
Cove has no rename and no call that creates a folder (a missing destination
is a 400 `*HTTPError`). Cove answers 200 with `moved: 0` when the
destination already has a file of that name, when the file is already in
that folder, and when the file is missing on disk; all come back as
`ErrIncomplete`, so look at both folders before concluding which. Cove does not check that the destination is in a
library path, and neither does the client.

`DeleteFiles` always deletes from disk, a few seconds after Cove answers. A
video's primary or only file is a 409 (`ErrConflict`): set another primary, or
use `DeleteVideo`. The only file of an image, audio, text or gallery is deleted
and leaves the item without one.

`Browse(ctx, dir)` lists a folder on the server's disk as it is now. The
library keeps a file deleted or moved behind Cove's back until a clean, so
`Browse` is how to tell whether a file Cove lists is really there.

A subtitle sidecar is a *text* once a library scan has seen it. Its file id
moves like any other; `RescanVideo` then attaches it to the video as a
caption, and drops captions whose file moved away:

```go
tx, err := c.FindTextByPath(ctx, "/media/a/clip.en.srt") // or FindTextsByPath
_, err = c.MoveFiles(ctx, []int{tx.Files[0].ID}, "/media/b")
jobID, err := c.RescanVideo(ctx, videoID)
_, err = c.WaitJob(ctx, jobID, time.Second)
```

## Creating videos, totals and covers

```go
v, err := c.CreateVideoFromFile(ctx, "/media/new/clip.mp4") // imports at once, no scan
v, err = c.CreateVideo(ctx, cove.VideoCreate{Title: "Placeholder"})
totals, err := c.VideoTotals(ctx, cove.VideoFilter{PathIncludes: "/media/x/"}) // count, seconds, bytes
ids, err := c.FindVideoIDs(ctx, filter)                       // every match, one request
jobID, err := c.DeleteVideos(ctx, ids, cove.VideoDeletion{Files: true, Generated: true})
```

`CreateVideoFromFile` takes a path as Cove sees it (inside its container)
and answers 400 for one it cannot see. `CreateVideo` makes a record with no
file, or, with `ParentVideoID` and clip times, a sub-video. `DeleteVideos`
runs as a job; `VideoDeletion` also tells `DeleteVideo` whether files and
generated images go too.

```go
cmp, err := c.CompareVideoCover(ctx, id, scrapedImageURL)
if err == nil && cmp.Verdict == "upgrade" {
    // the same picture, larger
}
at := 12.0
err = c.SetVideoCoverFromFrame(ctx, id, &at)  // replaces an uploaded cover
err = c.GenerateVideoScreenshot(ctx, id, &at) // the generated thumbnail only
```

A comparison is `same`, `upgrade`, `differs`, or `unavailable` when Cove
could not fetch or read an image. Setting the cover from a frame deletes an
uploaded one for good, like `SetEntityImage`, and gives `ErrConflict` if the
cover changed meanwhile.

## Deleting, merging and splitting videos

```go
err := c.DeleteVideo(ctx, id, cove.VideoDeletion{Files: true}) // without Files a scan re-imports them
merged, err := c.MergeVideos(ctx, targetID, []int{sourceID}, cove.MergeOptions{})
err = c.SetPrimaryFile(ctx, videoID, fileID, currentPrimaryFileID)
newVideoID, err := c.SplitFile(ctx, videoID, fileID, cove.SplitOptions{Title: "Bonus"}) // the rest is copied
err = c.AssignFile(ctx, videoID, fileID)
```

A merge deletes the sources and cannot be undone. By default the target keeps
its primary file (a merge never changes it) and gains the sources' files, and metadata combines the way
Cove does: the target wins every non-empty scalar, a source fills the empty
ones, `organized` is OR-ed, and URLs, tags, performers and remote ids are
unioned. `MergeOptions.Metadata` overrides that (`Fields["title"] = "source"`,
or a list that replaces a union, an empty one included; `CustomFields` picks a side
per field, as `Fields`). `FileHandling: cove.MergeRemove` drops the
sources' files instead, and with `DeleteFiles` deletes them from disk.
**`MergeRemove` loses what is timed on the sources' files**: generated segments always,
markers and timed group items unless the files are equivalent. `AssessMerge`
tells both beforehand (`FilesEquivalent`, `TimelineItemCount`).

**Deleting a video deletes the clips cut from it too** (`ChildVideoCount`), here and
when duplicates are resolved. Any change to `VideoUpdate.Groups` makes all the
video's group items anew, without their titles and notes; `AddGroupItem` does not.

`SetPrimaryFile` needs the primary the caller last saw and gets a 409
(`ErrConflict`) if it changed. `AssignFile` and `SplitFile` change a video's
files without changing its `updatedAt`.

## Cutting and converting

```go
p, err := c.PreviewCut(ctx, videoID, false, cove.TimeRange{Start: 10, End: 25})
// p.Kept, p.OutputDuration, p.EstimatedBytes, and p.Items: what happens to each marker, segment and clip
st, err := c.CutVideos(ctx, []cove.VideoCut{{VideoID: videoID, FileID: p.FileID, Remove: ranges}}, cove.EncodeOptions{})
job, err := c.WaitJob(ctx, st.JobID, time.Second)

st, err = c.ConvertVideos(ctx, ids, cove.ConversionOptions{EncodeOptions: cove.EncodeOptions{Codec: "hevc"}})
encoders, err := c.Encoders(ctx) // what each codec would run on this server
```

A lossless cut (codec `copy`, the default) moves each kept part back to the
keyframe at or before its mark; pass `exact` to `PreviewCut`, and a codec to
`CutVideos`, to cut on the marks by re-encoding. Both jobs add the new file to
the video and keep the original, unless `ReplaceOriginal` is set: then the
new file becomes the primary, timed items move with the cut, and the original
is deleted from disk. `FileID` is the primary the times were read against; a
video whose primary changed since is skipped. A conversion skips a file whose
predicted saving is small or negative unless told otherwise.

### Changing the primary file

`SetPrimaryFile` switches files when nothing timed depends on the timeline.
When segments or clips do, check first and move them along:

```go
a, err := c.AssessPrimaryFile(ctx, videoID, fileID) // a.Equivalent: the timeline carries over
if !a.Equivalent && a.DependencyCount > 0 && a.CanAlign {
    pr, err := c.FindAlignment(ctx, videoID, *a.SourceFileID, fileID)
    pv, err := c.PreviewAlignment(ctx, videoID, cove.AlignmentReview{ /* files, durations, pr.Anchors */ })
    // every pv.Items entry needs Mapped, or to be listed in Delete
    _, err = c.ChangePrimaryFile(ctx, videoID, cove.PrimaryFileChange{
        FileID: fileID, ExpectedPrimaryFileID: *a.SourceFileID, Resolution: cove.PrimaryAlign, Anchors: pr.Anchors,
    })
}
```

`PrimaryDirect` keeps timed items where they are, which Cove refuses
when the files differ and items exist; "delete" deletes them all.
`VideoAlignmentFiles` lists the video's files and whether each is on disk.

## Duplicate search

```go
st, err := c.StartDuplicateSearch(ctx, cove.DuplicateSearchOptions{MatchType: cove.MatchPhash, Distance: 4})
_, err = c.WaitJob(ctx, st.JobID, time.Second)
groups, err := c.DuplicateGroups(ctx, st.SearchID, "") // still to resolve
for _, g := range groups { ids := g.VideoIDs() }
```

`MatchFingerprint` groups byte-identical files; `MatchPhash` groups by
perceptual hash within `Distance` bits (at most 16), transitively; `MatchTitle`,
`MatchRemoteID` and `MatchFiles` (files of one video) are the others. Groups
carry full videos (without fingerprints) and the keeper Cove's rules would
pick. `DurationDiff` is the duration difference allowed, in seconds, and is
always sent: 0 means the same length. `DuplicateGroups` returns the groups still to
resolve; name a status (`DuplicateGroupIgnored`, `DuplicateGroupResolved`, `DuplicateGroupAny`, …) for others. Searches expire after seven days;
`DeleteDuplicateSearch` drops one.

### Choosing keepers and resolving

```go
st, err := c.StartDuplicateSearch(ctx, cove.DuplicateSearchOptions{
    MatchType:   cove.MatchPhash,
    KeeperRules: []cove.KeeperRule{{Type: cove.KeepPath, Values: []string{"/media/best/"}}, {Type: cove.KeepResolution}},
})
// after the job, per group:
err = c.SetDuplicateKeepers(ctx, st.SearchID, groupID, cove.DuplicateKeepers{VideoIDs: []int{keepID}})
err = c.IgnoreDuplicateGroup(ctx, st.SearchID, groupID) // RestoreDuplicateGroup undoes it
// or by rules again, over every group:
picked, err := c.SelectDuplicateKeepers(ctx, st.SearchID, cove.KeeperSelection{Rules: rules}) // picked.Changed
// then:
queued, err := c.ResolveDuplicates(ctx, st.SearchID, cove.DuplicateResolution{
    GroupIDs:    groupIDs,
    DeleteFiles: true, // or Action: cove.ResolveMerge, with Metadata as for MergeVideos
}) // wait for queued.JobID
```

Keeper rules apply in order, each breaking the ties of the one before:
`resolution`, `bitrate`, `framerate`, `duration`, `size-largest`,
`size-smallest`, `codec` and `path` (with values in order of preference),
`metadata`, `engagement`, `organized`, `date-oldest`, `date-newest`. Without
any, Cove uses resolution, duration, bitrate, metadata, engagement, oldest.
`SelectDuplicateKeepers` keeps choices made by hand unless
`OverwriteManual` is set. Resolving deletes, or merges into the keeper,
every video of a group not kept, in a job; the search's `Counts` follow each
group from unresolved to resolved. Choices need a finished search; a running
one answers `ErrConflict`. `DuplicateSearches` lists the latest searches.

A merge can keep every file: `FileHandling: cove.MergeAttach` with `Action: cove.ResolveMerge`
moves the other copies' files onto the kept video, which ends up with several
files and nothing removed. It cannot be combined with `DeleteFiles`, and the
client refuses that before sending. Cove deletes the generated files (previews, sprites,
…) of the videos it removes unless `KeepGenerated` is set.

## Jobs

```go
id, err := c.StartScan(ctx, cove.ScanOptions{Paths: []string{"/media/new"}, GeneratePhashes: true})
job, err := c.WaitJob(ctx, id, time.Second) // *cove.JobError if it failed or was cancelled
```

`StartScan`, `StartGenerate`, `StartIdentify` and `StartClean` refuse an empty scope or
a blank path, where Cove would work on the whole library; a scan or a clean of
everything says so with `WholeLibrary: true`. Cove skips a scan path that is outside
the library folders, or does not exist, without a word. `StartIdentify`
refuses a source (`IdentifyOptions.Sources`, metadata server endpoints) Cove
is not configured with, which Cove itself would skip silently; a completed
identify job may still have identified nothing, so read `Job.SubTask` or
`Job.UnitsSucceeded`. `IdentifyOptions.MinConfidence` (a percentage) sets
how sure Cove must be before it applies a candidate, and `DryRun` records what
it would apply without changing a video. `StartMissingVideoPhashes`
hashes every video that has none (and returns a job that ends at once if there
is nothing to do). `WaitJob` polls until the job stops or `ctx` ends; ending
the context does not cancel the job. It rides out a server that does not answer
for two minutes; a job that a restart cut off is `ErrJobLost`. A scan defers files modified in the last
few seconds.

`GenerateOptions` sends every switch, so an unset one is off (Cove's own
default turns thumbnails on). Its scope is server paths, or ids: those limit only
their own kind, so a switch needs ids of its kind (`Phashes` needs `VideoIDs`), and
`GalleryThumbnails` needs paths. Anything wider is refused.
`IdentifyOptions` uses pointers, so `nil` keeps Cove's default, and takes the
same `FieldStrategies` and `PerformerGenders` as a video import.

### Managing jobs

```go
jobs, err := c.Jobs(ctx)          // queued and running
history, err := c.JobHistory(ctx) // the last 100 finished
err = c.CancelJob(ctx, id)        // ErrNotFound once it has finished
err = c.MoveJob(ctx, id, beforeID) // reorder the queue; "" for the end
newID, err := c.RetryJob(ctx, id)  // send the request that started it again
```

`JobRequest` returns that request without sending it.

### Maintenance

```go
id, err := c.StartClean(ctx, cove.CleanOptions{Paths: []string{"/media/new"}, DryRun: true}) // or WholeLibrary
id, err = c.StartCleanGenerated(ctx)
id, err = c.StartGenerateThumbnails(ctx)  // missing thumbnails, whole library
id, err = c.StartMissingImagePhashes(ctx)
id, err = c.StartOptimize(ctx)            // vacuum and analyse the database
est, err := c.EstimateGenerate(ctx, cove.GenerateOptions{Paths: []string{"/media"}})
caseSensitive, err := c.PathsCaseSensitive(ctx)
```

`EstimateGenerate` counts what is missing for every kind of output over the
media its scope reaches; the switches do not narrow it.

```go
id, err = c.StartBackup(ctx)      // in a job; Backup does it while you wait
path, err := c.LatestBackup(ctx)
cfg, err := c.BackupConfig(ctx)   // Cove's configuration, to a file
path, err = c.LatestConfigBackup(ctx)
id, err = c.StartExport(ctx, cove.ExportOptions{SkipGroups: true})
id, err = c.StartImport(ctx, cove.ImportOptions{Path: "/generated/export/cove-export-20260102_030405.json"})
```

Backups, exports and imports work with files on the server; nothing is
downloaded. An export goes to `export/` in Cove's generated folder, and the
job does not say under which name, so find the newest with `Browse`. An
import without `Overwrite` keeps entities that already exist.

`SetFingerprints` stores hashes for a file, replacing those of the same
types; `StartFingerprintSync` copies phashes from another server's
GraphQL endpoint (with no URL, `http://localhost:3000/graphql` as Cove sees it) onto
files of the same oshash. It asks for `findVideos`, so not from a stock Stash. Its API key goes to Cove and that server only.

## Metadata servers

```go
servers, err := c.MetadataServers(ctx)
matches, err := c.SearchVideoMetadataServer(ctx, videoID, cove.MetadataSearch{})
matches, err = c.FetchMetadataServerVideos(ctx, endpoint, []string{uuid})
```

Cove queries its own configured servers (stash-boxes) with its own keys; the
client never sees a key. A search with no `Term` matches the video's
fingerprints (md5, phash). Matches carry the entry's `Duration` and
`Fingerprints`, each with the duration of the file it came from. A lookup by
id leaves out ids the server does not have. With no server configured a
search returns nothing and a lookup is a 500; a server Cove cannot reach is a
500 either way, so check `MetadataServers` before reading "no match" as an
answer.

Tags, performers and studios have the same pair, `SearchTagMetadataServer`
and `FetchMetadataServerTags` and so on. A search with no `Term` uses the
entry the entity is already linked to, else its name; `Strategy` is for
videos only.

### Importing from a metadata server

```go
v, err := c.ImportVideoFromMetadataServer(ctx, videoID, cove.VideoImport{
    Endpoint: endpoint,
    RemoteID: uuid,
    OnlyExistingPerformers: true,
    FieldStrategies: map[string]cove.MetadataStrategy{"title": cove.MetadataOverwrite},
})
p, err := c.ImportPerformerFromMetadataServer(ctx, id, cove.PerformerImport{Endpoint: endpoint, RemoteID: uuid})
s, err := c.ImportStudioFromMetadataServer(ctx, id, cove.StudioImport{Endpoint: endpoint, RemoteID: uuid})
t, err := c.ImportTagFromMetadataServer(ctx, id, cove.TagImport{Endpoint: endpoint, RemoteID: uuid})
```

An import fills the entity from the entry and links it (adds the remote id).
A field is merged unless `FieldStrategies` says otherwise: `MetadataMerge`
fills what is empty, `MetadataOverwrite` replaces, `MetadataIgnore` leaves
it. Tags and studios take the entry's name in any case, a studio unless it is
ignored. The zero `VideoImport` also takes the
cover, tags, performers and studio and creates those the library lacks;
`SkipCover`, `SkipTags`, `SkipPerformers` and `SkipStudio` turn parts off,
the `OnlyExisting…` switches link only what exists, and the overrides decide
one entity at a time. A cover someone chose is kept unless
`OverwriteExplicitCover` is set.

The same entry is often on several servers. `TagImport.AlsoOn`,
`PerformerImport.AlsoOn`, `StudioImport.AlsoOn` and `VideoImport.SameSceneOn` link those entries too
(`MatchServerRecord`: endpoint and remote id). `VideoImport.ReplacesLinks`
removes links to another scene that this entry takes the place of, since a
video is one scene.

### Matching many at once

```go
jobID, err := c.StartPerformerMetadataServerBatch(ctx, cove.MetadataServerBatch{
    Endpoint: endpoint,
    All:      true,
    Criteria: map[string]any{"favorite": true}, // Cove's PerformerFilter
})
```

Also `StartTagMetadataServerBatch` and `StartStudioMetadataServerBatch`
(which creates the parent studios it finds unless `SkipParents` is set). The job
matches each entity by name, links and fills the ones found, and skips those
already linked unless `Refresh` is set; `MinConfidence` (a percentage)
overrides how sure Cove must be before it applies a match. Cove refuses a batch for an endpoint
it does not know with a 400 when it is started; other failures end the job,
so wait for it before trusting it ran.

### Research

Research scores each candidate a metadata server offers for an entity, from
0 to 1, with the evidence behind the score:

```go
p, err := c.ResearchPerformer(ctx, id, cove.ResearchQuery{}) // or Term, Endpoints
for _, m := range p.Candidates {
    if m.Confidence != nil && *m.Confidence < 0.5 {
        err = c.RejectMatch(ctx, cove.KindPerformer, id, m.Endpoint, m.ID) // RestoreMatch undoes it
    }
}
run, err := c.StartPerformerResearch(ctx, cove.MetadataServerBatch{IDs: ids, MinConfidence: &pct})
r, err := c.GetMatchResult(ctx, cove.KindPerformer, id) // nil until researched
```

`ResearchVideo`, `ResearchTag`, `ResearchPerformer` and `ResearchStudio`
preview what a run would find and change nothing; `Threshold` is the
confidence a run applies at, and `SourceErrors` lists the servers that could
not be asked. A run (`StartTagResearch`, `StartPerformerResearch`,
`StartStudioResearch`) applies the best candidate of each entity when it
reaches `MinConfidence` (a percentage; Cove's setting when nil), asking
`Sources` in order, else `Endpoint`, else every configured server; Cove
answers 400 when it names a server Cove does not know or none is configured.
Videos are researched by `StartIdentify`. `GetMatchResult` reads what the last
run found: its `Outcome` (`MatchApplied`, `MatchBelowThreshold`, …) and
candidates. A rejected candidate stays out of later runs and searches.

### Submitting

`SubmitVideoDraft`, `SubmitTagDraft`, `SubmitPerformerDraft` and
`SubmitStudioDraft` send the entity to a server as a draft and return the
draft's id there; `SubmitVideoFingerprints` adds the video's fingerprints to
the entry it is linked to. They publish to a shared database: check the
endpoint before calling them.

### Scraping a page

```go
v, err := c.ScrapeVideoURL(ctx, "https://example.com/scene/1")
if errors.Is(err, cove.ErrNotFound) { /* no scraper for it, or it read nothing */ }
```

Cove picks the first of its video scrapers (Stash-format YAML ones in its
scraper folder included) whose URL patterns match, and fetches the page
itself. A field is read under every name Cove takes for it (`Synopsis` or
`Description` for `Details`, `PerformerNames` for `Performers`); performers or
tags given as one string are split at the commas, as Cove does.


### Scrape attempts

A scrape attempt scrapes one video, audio, text, image, gallery or group with
a scraper and keeps the result, to look at before writing it:

```go
a, err := c.CreateScrapeAttempt(ctx, cove.ScrapeAttemptCreate{
    ScraperID: id, EntityType: cove.KindVideo, EntityID: videoID, URL: pageURL, // or Name, or Fragment
})
if a.Status == "Success" {
    // a.ResultJSON, and for a name search a.CandidateResultsJSON
    a, err = c.ApplyScrapeAttempt(ctx, a.ID, cove.ScrapeAttemptApply{ReplaceFields: []string{"title"}})
}
list, err := c.ScrapeAttempts(ctx, cove.KindVideo, videoID, 10)
rel, err := c.ResolveScrapeRelations(ctx, performerNames, tagNames, studioNames)
```

An attempt is kept whatever happens: `Status` is `Success`, `NoMatch` (also
for a scraper Cove does not have) or `Failure`. The zero `ScrapeAttemptApply`
**writes no title, date or other single field**, not even an empty one: name them in
`ReplaceFields`. It merges tags, performers and URLs, replaces the studio, and
creates what the library lacks; `CollectionModes`, the `Skip…` switches and the
selections change that. Applying an attempt without a result is a 500 from Cove.
`ResolveScrapeRelations` says which scraped names the library already has,
by name or alias.

### Scrapers by hand

```go
scrapers, err := c.Scrapers(ctx)                       // ReloadScrapers rereads the folders
matching, err := c.MatchScrapers(ctx, page, cove.KindVideo)
result, err := c.ScrapeURL(ctx, scraperID, cove.KindVideo, page)
candidates, err := c.ScrapeName(ctx, scraperID, cove.KindPerformer, "Example Performer")
full, err := c.ScrapeFragment(ctx, scraperID, cove.KindPerformer, fragment)
```

These return what the scraper read under its own field names
(`ScrapeResult`, raw JSON per field). Nothing found, including a scraper
that does not exist, is `ErrNotFound`.

## Configuration

```go
cfg, err := c.Config(ctx)
// change what you mean to, keeping the rest:
cfg["maxParallelTasks"] = json.Number("4")
cfg, err = c.SaveConfig(ctx, cfg)
check, err := c.ValidateMetadataServer(ctx, endpoint, apiKey) // before adding it
```

`Config` is the whole configuration as JSON with numbers kept exact. Saving
writes all of it: a field left out is reset, so always start from a fresh
`Config`. It holds the metadata servers' API keys, which the client keeps
out of errors from then on; treat the value as a secret. Downloader site
passwords come back empty and survive a save. Saving a configuration read
unchanged changes nothing. `ValidateMetadataServer` answers `Valid: false`
with a reason (`Status`) for a server that refuses the key or does not
answer.
## System, backups and sidecars

```go
st, err := c.Stats(ctx)                   // counts, sizes, total duration
dirs, err := c.LibraryFolders(ctx, "")    // library roots; pass a path for its children
b, err := c.Backup(ctx)                   // pg_dump on the server
```

`ReadText(ctx, textID)` returns a text's file as stored, such as a
subtitle's bytes.

`Backup` returns the server-side path, size and time of a SQL dump. Cove has
no way to download it, so a remote caller can check that it exists and has a
size, not its content. The dump runs inside the request: use an HTTP client
with a longer timeout than the default 30 seconds for a large library.

## Tags, performers and studios

### Finding by name

```go
t, err := c.FindTagByName(ctx, "Outdoor")
t, err = c.FindTagByAlias(ctx, "outside")
s, err := c.FindStudioByName(ctx, "Example Studio")
s, err = c.FindStudioByAlias(ctx, "ExS")
p, err := c.FindPerformerByName(ctx, "Jo")
```

Exact names, case-insensitively, the way Cove enforces uniqueness; an
exact-case match wins over a folded one. No match is `ErrNotFound`.

Tag names and aliases share one namespace.

Performers are unique by name **plus disambiguation**, and a disambiguated
performer is a different person. `FindPerformerByName` only returns the one
with no disambiguation, so a scraped "Jo" is never linked to "Jo (singer)".
To see them all:

```go
ps, err := c.FindPerformersByName(ctx, "Jo")
for _, p := range ps {
    fmt.Println(p.Name, p.Disambiguation)
}
```

### Find or create

```go
func ensureTag(ctx context.Context, c *cove.Client, name string) (*cove.Tag, error) {
    t, err := c.FindTagByName(ctx, name)
    if !errors.Is(err, cove.ErrNotFound) {
        return t, err
    }
    t, err = c.CreateTag(ctx, cove.TagCreate{Name: name})
    if errors.Is(err, cove.ErrConflict) { // created meanwhile, or taken as an alias
        if t, err := c.FindTagByName(ctx, name); err == nil {
            return t, nil
        }
        return c.FindTagByAlias(ctx, name)
    }
    return t, err
}
```

A create whose name is taken, in any case, is `ErrConflict`; re-find rather
than fail. The same shape works with `CreatePerformer` (name, optional
disambiguation and aliases) and `CreateStudio`.

### Lists

```go
ts, total, err := c.FindTags(ctx, cove.TagFilter{NameIncludes: "out"}, cove.ListOptions{PerPage: 50})
ps, err := c.FindAllPerformers(ctx, cove.PerformerFilter{TagIDs: []int{tagID}})
ss, err := c.FindAllStudios(ctx, cove.StudioFilter{}) // every one
```

A page with `FindTags`, `FindPerformers` and `FindStudios`, or everything with the
`FindAll…` calls, aliases included, oldest first. The filters take any other
criterion through `Criteria`, as for [videos](#any-criterion); for other orders see
[pages, order and search](#pages-order-and-search).

### By id

```go
t, err := c.GetTag(ctx, id)
p, err := c.GetPerformer(ctx, id)
s, err := c.GetStudio(ctx, id)
```

Worth doing before acting on an id recorded earlier: check the name still
matches, since entities can be renamed, merged or deleted in between.

`GetTag` returns the full tag: parents, children, counts, remote ids and
times. A tag from a list, or embedded in a video, performer or studio,
leaves those empty.

### Creating with every field

`TagCreate`, `PerformerCreate` and `StudioCreate` take every field Cove's
create does. An empty field is not sent; `favorite` (and `organized` for a
studio) always is, because Cove requires them.

```go
p, err := c.CreatePerformer(ctx, cove.PerformerCreate{
    Name:      "Example Performer",
    Gender:    cove.GenderFemale,
    Birthdate: "1990-04",          // YYYY, YYYY-MM or YYYY-MM-DD
    HeightCm:  168,
    TagIDs:    []int{tagID},
})
```

### Updating and clearing

`UpdateTag`, `UpdatePerformer` and `UpdateStudio` follow the rules of
[writing videos](#writing-videos): a `nil` field is left alone, a set list
replaces the whole list (an empty one empties it), a blank string is
refused, and clearing is its own call:

```go
country := "XX"
p, err := c.UpdatePerformer(ctx, id, cove.PerformerUpdate{Country: &country, URLs: []string{}})
p, err = c.ClearPerformerFields(ctx, id, cove.PerformerFieldBirthdate, cove.PerformerFieldDetails)
t, err := c.ClearTagFields(ctx, id, cove.TagFieldDescription, cove.TagFieldTagGroup)
s, err := c.ClearStudioFields(ctx, id, cove.StudioFieldParent)
```

Each clear call accepts only the fields Cove can clear for that entity
(`TagField…`, `PerformerField…`, `StudioField…` constants); anything else is
an error before a request is sent. A name another entity already has gives
`ErrConflict`. `Rating` (0 to 100) is the rating of the user behind the token
or login: Cove keeps ratings per user, cannot unset one through an update,
and does not return it with the entity.

### Deleting

```go
err := c.DeleteTag(ctx, id)
err = c.DeletePerformer(ctx, id)
err = c.DeleteStudio(ctx, id)
```

Deleting many runs as a background job:

```go
jobID, err := c.DeleteTags(ctx, []int{4, 5, 6}) // also DeletePerformers, DeleteStudios
_, err = c.WaitJob(ctx, jobID, time.Second)
```

### Bulk updates

```go
yes := true
n, err := c.BulkUpdateTags(ctx, []int{4, 5}, cove.TagBulkUpdate{
    Organized:  &yes,
    ParentIDs:  []int{9},
    ParentMode: cove.BulkSet, // or BulkRemove; unset is BulkAdd
})
n, err = c.BulkUpdatePerformers(ctx, ids, cove.PerformerBulkUpdate{
    TagIDs: []int{3}, TagMode: cove.BulkAdd,
    Clear:  []cove.PerformerField{cove.PerformerFieldCountry},
    ClearCustomFields: []string{"eye_shape"},
})
n, err = c.BulkUpdateVideos(ctx, ids, cove.VideoBulkUpdate{Organized: &yes, TagIDs: []int{3}})
n, err = c.BulkUpdateStudios(ctx, ids, cove.StudioBulkUpdate{Clear: []cove.StudioField{cove.StudioFieldParent}})
```

A bulk update takes fewer fields than a single one, and clears fewer: tags
only their tag group, performers their country and custom fields, studios
their parent and details, videos their studio, date, code, director and custom fields. A clear field outside those, or a blank string,
is an error before anything is sent. Ids that do not exist are skipped; the call
returns how many did. **An unset mode adds**, so emptying a list takes `BulkSet` and
an empty, non-nil list.

### Around a performer or tag

```go
countries, err := c.PerformerCountries(ctx)                 // value, name, how many
coStars, total, err := c.FindPerformersAppearingWith(ctx, id, cove.ListOptions{PerPage: 50})
groups, total, err := c.FindPerformerGroups(ctx, id, cove.ListOptions{})
pairings, err := c.PerformerPairings(ctx, id)               // videos, co-stars, solo years
graph, err := c.TagGraph(ctx, nil)                          // up to 5000 tags and their links
segments, err := c.TagSegments(ctx, tagID, 100)
titles, err := c.SegmentTitles(ctx, "intro", true)          // most used first
```

`TagGraph` takes Cove's tag filter as `criteria`, like `VideoFilter.Criteria`. Image paths in
all of them have the token removed.

### Scraping a performer

```go
scraped, err := c.PreviewPerformerScrape(ctx, id, cove.PerformerScrape{URL: page})
// look at it, edit it, then:
p, err := c.ApplyPerformerScrape(ctx, id, *scraped, cove.ScrapeApply{
    ReplaceFields:   []string{"details"},
    CollectionModes: map[string]cove.CollectionMode{"tags": cove.CollectionReplace},
})
// or in one step, as the zero ScrapeApply:
p, err = c.ScrapePerformer(ctx, id, cove.PerformerScrape{Name: "Example Performer"})
```

A scrape reads a page (`URL`) or searches by `Name`; with neither, it
searches by the performer's name. **Applying overwrites every field the result
has**, the name included, or those in `ReplaceFields` alone, creates missing tags
unless told to skip that, and merges URLs, aliases and tags, except where
`CollectionModes` says otherwise. A scrape that finds nothing, including one with no scraper for
the site, is `ErrNotFound`.

### Merging and aliases

```go
t, err := c.MergeTags(ctx, targetID, []int{sourceID}) // also MergePerformers, MergeStudios
t, err = c.AddTagAlias(ctx, id, "another name")      // also AddStudioAlias
```

A merge deletes the sources and moves what referred to them onto the target;
it cannot be undone. Cove refuses a tag merge with `ErrConflict` while an
extension still refers to a source. Adding an alias appends it on the
server, so an alias another client adds at the same time is kept, which
replacing the whole list through an update would not do.

## Images, galleries, audios and texts

These four work like videos and share one set of calls, shown here for images;
read `Gallery`, `Audio` or `Text` for `Image` in the names.

```go
im, err := c.CreateImageFromFile(ctx, "/media/a.jpg") // at once, without a scan
im, err = c.UpdateImage(ctx, im.ID, cove.ImageUpdate{Title: &title, TagIDs: []int{tagID}})
im, err = c.ClearImageFields(ctx, im.ID, cove.ImageFieldDate, cove.ImageFieldStudio)
ims, total, err := c.FindImages(ctx, cove.ImageFilter{TagIDs: []int{tagID}}, cove.ListOptions{PerPage: 50})
all, err := c.FindAllImages(ctx, cove.ImageFilter{PathIncludes: "/media/trip/"})
tot, err := c.ImageTotals(ctx, cove.ImageFilter{}) // how many, how big
n, err := c.BulkUpdateImages(ctx, ids, cove.ImageBulkUpdate{TagIDs: []int{tagID}, TagMode: cove.BulkAdd})
err = c.DeleteImage(ctx, im.ID, cove.MediaDeletion{Files: true}) // the file too
```

`GetImage`, `CreateImage` (a record without a file), `DeleteImages` and
`RescanImage` (both start a job) complete the set. Updates follow the rules of
[writing videos](#writing-videos): nil leaves a field, a set list replaces it, a
blank string is refused. Filters take any other criterion Cove has through
`Criteria`, as for [videos](#any-criterion). An item from a list has only
`TagIDs`, and one from a `Get` only `Tags`. An audio or text from a list also lacks
its groups and custom fields, and a gallery its `URLs`, `VideoIDs`, `FolderPath` and
`Files`. **Read an item with its `Get` before writing a list back**, or you replace the
list with a part of it. A tag marked `IsDerived` comes from a tag application: leave it
out of the `TagIDs` you write, or it becomes one set by hand.

Setting `Groups` puts an image, audio or text first in each of those groups and
drops its notes there: Cove ignores `Index` for them. Use
[the group calls](#groups) to place one.

- **Images:** `FindImageIDs` returns every matching id in one request.
- **Audios:** `AudioTotals` adds up the length too.
- **Texts:** `ReadText` returns the file as it is, `TextContent` what Cove shows
  for it, `FindTextByPath` the text owning a file.
- **Galleries** cannot be created from a file: a scan makes them from folders
  and archives, `CreateGallery` makes an empty one. `DeleteGallery` keeps the
  images and files.

```go
n, err := c.AddGalleryImages(ctx, g.ID, im1.ID, im2.ID) // how many were new
err = c.SetGalleryCover(ctx, g.ID, im2.ID)              // one of its images; ResetGalleryCover undoes it
ch, err := c.CreateGalleryChapter(ctx, g.ID, "Day two", 40)
```

`GalleryCover` downloads the cover Cove shows, whatever it comes from;
`EntityImage` only an uploaded one. **Choosing or resetting the cover deletes an
uploaded one for good.**

## Streaming

A `Media` names something Cove serves as bytes; `OpenMedia` reads it.

```go
s, err := c.OpenMedia(ctx, cove.MediaVideo(videoID, 0), 0) // 0: the primary file, from the start
if err != nil {
    return err
}
defer s.Close()
_, err = io.Copy(f, s) // s.Size is the bytes to come, -1 when unknown
```

| | |
|---|---|
| `MediaVideo`, `MediaAudio`, `MediaImage` | the file as it is on disk |
| `MediaTranscode` | a video encoded to MP4 while it is read |
| `MediaHLSMaster`, `MediaHLS`, `MediaHLSSegment` | HLS playlists and their pieces |
| `MediaFromPath` | what a playlist line or `ExtensionUI` names by its server path |
| `MediaScreenshot`, `MediaImageThumbnail` | pictures |
| `MediaPreview`, `MediaSprite`, `MediaSpriteVTT`, `MediaVRCard`, `MediaVRPreview` | what `StartGenerate` made; `ErrNotFound` until then |
| `MediaCaption` | a caption file, as WebVTT if you like |
| `MediaDetectionCrop` | the part of a frame around a detection |

To resume a download pass the bytes you have as the offset; with the whole file
already there, Cove answers 416. Transcodes and
playlists have none: a transcode starts at `TranscodeOptions.StartSec`.

The read is not held to the HTTP client's timeout, nor to the response limit;
only `ctx` ends it, so give it a deadline or a cancel. **Close the stream**, also
when you stop early: Cove runs two transcodes at a time, and one left open holds
its place.

`MediaScreenshot` never makes a picture. For a time it has none of, Cove sends
the nearest frame of the sprite, or else the cover, without saying so.

**A transcode that ends cleanly may still be cut short**: Cove does not say when
the encoder fails partway. If it matters, compare the length with the video's.

### Playing in a browser or player

```go
u := c.MediaURL(cove.MediaHLSMaster(videoID, 0))
```

The address carries no credentials, so on its own it gets a 401. A player that
can send headers needs `Authorization: Bearer <token>` with every request. For
one that cannot, add the parameter `share_token` with the token of a
[share link](#users-roles-and-sharing) to the item, and `share_password` if the
link has one. Some addresses have a query already, so add it with `net/url`.
Cove also takes your own token as `access_token`, but then it is in the logs and history of everything on
the way. Neither works for the `MediaExtension…` files. In an HLS playlist Cove repeats the one you used on every address in it.

## Detections, embeddings and AI runs

Cove recognizes nothing by itself. Its extensions do, and other programs can, and
this is where the results are kept.

```go
d, err := c.CreateDetection(ctx, cove.KindVideo, videoID, cove.DetectionDefinition{
    ObservedAtSec: &sec, FrameWidth: 1920, FrameHeight: 1080, Class: "face", Score: 0.93,
    X: 0.4, Y: 0.2, W: 0.1, H: 0.18, // parts of the frame, or pixels
    SourceKey: "my-detector",
})
ds, err := c.Detections(ctx, cove.KindVideo, videoID)
runs, total, err := c.FindAIRuns(ctx, cove.AIRunFilter{Status: cove.AIRunFailed}, cove.ListOptions{PerPage: 50})
near, err := c.SearchEmbeddings(ctx, cove.EmbeddingSearch{Vector: v, HostType: cove.KindImage})
shots, err := c.VideoShots(ctx, videoID, 0) // nil when there are none
```

`UpdateDetection` replaces a detection whole: change what `Detection.Definition`
returns. Give your program its own `SourceKey`, so that its data can be told apart
and removed:

```go
mine := cove.AIDataScope{SourceKey: "my-detector", Kinds: []cove.AIDataKind{cove.AIDetections, cove.AISegments}}
n, err := c.PurgeAIData(ctx, cove.AIDataPurge{AIDataScope: mine, DryRun: true}) // only counts
n, err = c.PurgeAIData(ctx, cove.AIDataPurge{AIDataScope: mine})
```

**A purge cannot be undone, does not spare what people made, and can reach beyond
its scope:**

- A scope that names no source deletes handmade tags, segments, detections and faces
  too.
- `AIFaces` deletes every face that has any data in the scope, with everything it has
  in the whole library, from every source. Purging the faces of one video deletes the
  people in it from all others; so does purging a program that added one detection to
  each of somebody else's faces. To remove only its own detections, name
  `AIDetections`.
- `AITagApplications` takes the tags themselves off, not just the record of who put
  them there.

So a purge has to name its `Kinds`, and a source, run, model or item, unless
`WholeLibrary` is set. The client also refuses an extension's source (`ext:…`) that has
no AI runs: Cove would delete the runs of all the others.

## Faces

A `Face` gathers the detections of one person and can be linked to a performer.
Extensions make them, or your program:

```go
f, err := c.CreateFace(ctx, cove.FaceDefinition{PrimarySourceKey: "my-detector"})
_, err = c.CreateDetection(ctx, cove.KindVideo, videoID, cove.DetectionDefinition{
    Class: "face", RefKind: "face", RefID: int64(f.ID), // … and the box
})
nobody := false
faces, total, err := c.FindFaces(ctx, cove.FaceFilter{Linked: &nobody}, cove.ListOptions{PerPage: 50})
f, err = c.LinkFace(ctx, f.ID, performerID, true) // true: also as the performer's image
```

Linking also puts the performer on every video and image the face appears in, and
`UnlinkFace` takes them off where only the face had put them. Link after adding the
detections: one added later does not count. Before deleting a face that has only
detections, as above, unlink it, or its performer stays on the videos.

`MergeFace` moves a face into another. Cove keeps the merged one, but no list shows
it, and it cannot be linked; `MergedFaces` names what went into a face and
`UndoFaceMerge` brings one back. Deleting a face deletes its detections, embeddings
and segments, and releases the faces merged into it; `FaceDeleteImpact` counts them
first.

`UpdateFace` replaces the whole face, link included: change what `Face.Definition`
returns.

`SimilarFaces` compares face embeddings and is empty without them. `FaceSuggestions`,
`LinkTopSuggestions` and changing which face an appearance belongs to
(`FaceTracks`, `SplitFace`, `FaceNotPresent`, `MoveFaceAppearances`) need an extension.
`FaceCapabilities` tells which of them work for your account; without one the last four give
`errors.ErrUnsupported`, and suggestions are empty.

The calls that take many faces answer for each one: `LinkFaces` and
`LinkTopSuggestions` succeed even when every face was skipped or failed, so read
`Skipped` and `Failed`. `LinkTopSuggestions` takes the first suggestion that is in the
library, which may be a much weaker one than the first. `MoveFaceAppearances` returns
an error when any move failed, with the outcomes.

### Reviewing faces

`UnlinkedFaces` lists the faces most worth naming. `PerformerFaceReview` goes the other
way, from a performer to the faces that may be theirs; send the answers together:

```go
items, total, err := c.PerformerFaceReview(ctx, performerID, cove.FaceReviewReady, cove.FaceReviewFilter{}, cove.ListOptions{PerPage: 18})
res, err := c.LinkFaces(ctx, cove.FaceLinks{
    PerformerID: performerID, FaceIDs: yes, RejectIDs: no, Category: cove.FaceReviewReady,
})
```

Rejections are yours alone, not other users'. With `Category` Cove looks again and
skips the faces whose suggestion changed since you read them.

`FaceAssignments` lists links that look wrong: `KeepFaceAssignment` confirms one,
`MoveFaceAssignment` and `SeparateFaceAssignment` move single appearances, and
`ReassignFace` and `UnassignFace` change the link of the whole face. These and `HeldFaces` need an extension, and Cove
answers 403 without one.

`SetFaceCover` cuts the cover out of one of the face's detections; `SetEntityImage`
with `KindFace` uploads one.

## Segments and spans

A segment marks a stretch of a video, or an instant when it has no end: where a
tag, a performer or a face is, or anything a source of yours records.

```go
s, err := c.CreateSegment(ctx, videoID, cove.SegmentCreate{StartSec: 12, EndSec: &end, Kind: "tag", TagID: tagID})
s, err = c.UpdateSegment(ctx, videoID, s.ID, cove.SegmentUpdate{EndSec: &later})
ss, err := c.VideoSegments(ctx, videoID)
found, total, err := c.FindSegments(ctx, cove.SegmentFilter{TagIDs: []int{tagID}}, cove.ListOptions{PerPage: 50}) // across videos
```

Cove replaces a segment whole when it is changed, so `UpdateSegment` and
`ClearSegmentFields` read it first and send it back with your changes; a change
by someone else in between is lost. `RemoveTagFromSegments` takes a tag off many
segments and **deletes those of kind `"tag"`**, which mark nothing without it.
`SegmentKinds` and `SegmentSources` list the values in use.

Cove shows segments as spans: a display profile hides some and joins
neighbours. **The built-in default profile hides spans under 10 seconds and joins
gaps of up to 8**, so a short segment has no span there; one without an end does.

```go
set, err := c.VideoSpans(ctx, videoID, 0)                // 0: the default profile
d, err := c.GetSpan(ctx, videoID, spanKey, set.ProfileID) // a Span.Key from set.Spans
both, err := c.QueryVideoSpans(ctx, videoID, 0, cove.SpanQuery{
    Operator: cove.SpanIntersection, // or SpanUnion, SpanDifference
    Operands: []cove.SpanOperand{{TagIDs: []int{tagID}}, {Kind: "face"}},
})
page, err := c.FindSpans(ctx, cove.SpanSearch{TagIDs: []int{tagID}}, cove.ListOptions{PerPage: 50}) // across videos; CountSpans counts
```

`SpanPage.TotalCount` is -1 when Cove stopped before counting; `CountSpans`
always counts. A span can be added to a group with
[`AddGroupSpans`](#groups).

### Display profiles

```go
p, err := c.CreateDisplayProfile(ctx, cove.DisplayProfileCreate{Name: "Short ones too"})
gap := 2.0
r, err := c.CreateDisplayRule(ctx, p.ID, cove.DisplayRuleCreate{Kind: "tag", MergeGapSec: &gap})
ss, err := c.PreviewDisplayRules(ctx, videoID, []cove.DisplayRuleCreate{{Kind: "face", Hidden: true}}) // saves nothing
```

A new profile has no rules and hides nothing; it only joins segments of the same
tag and source that touch or overlap. For each segment
the most specific matching rule decides: one naming a tag beats one naming a
kind, which beats one naming a source; the higher `Priority` settles a tie.
Naming a kind beside a tag does not make a rule more specific, so give the
narrower one a `Priority`.
Rules without a `Priority` count as 0 in a saved profile, but a preview ranks
them by their order, so set it when a preview has to match.

**Deleting a tag widens its rules**: they lose the tag and stay, so a rule that hid
only that tag then hides every segment no other rule covers. It shows some minutes
later, or at the next change of a rule. Delete the rules first. Merging tags moves them to the tag that is kept.

Profiles belong to the user who made them, and **a user's first one becomes
their default at once**, for the web UI too. The shared, built-in ones can only
be changed by an admin, for everyone. `UpdateDisplayRule` replaces the rule
whole. To save many edits together, read the profile and its rules and send the
set back; rules you leave out are deleted, and `ErrConflict` means somebody
changed them in between:

```go
p, err := c.GetDisplayProfile(ctx, id) // before the rules, for its Version
rules, err := c.DisplayRules(ctx, id)
var defs []cove.DisplayRuleDefinition
for _, r := range rules {
    defs = append(defs, r.Definition())
}
saved, err := c.ReplaceDisplayRules(ctx, id, p.Version, append(defs, cove.DisplayRuleDefinition{ /* a new one */ }))
```

A rule that another program saved with a blank filter (`""`, not null) matches nothing.
`Definition` cannot tell the two apart, so sending such a rule back makes it match
everything: look for one before replacing rules you did not write.

## Groups

A group is an ordered set of items: whole videos, ranges of a video, and
images, audio, texts, galleries, performers, studios, tags, faces or segments.
A group can also hold other groups. A static group's items are added by
hand; a dynamic group takes them from a query.

```go
g, err := c.CreateGroup(ctx, cove.GroupCreate{Name: "Trip", Date: "2026-03", TagIDs: []int{tagID}})
it, err := c.AddGroupItem(ctx, g.ID, cove.GroupItemCreate{Kind: cove.GroupItemVideo, HostID: videoID})
_, err = c.AddGroupItem(ctx, g.ID, cove.GroupItemCreate{
    Kind: cove.GroupItemVideoRange, HostID: videoID, StartSec: &start, EndSec: &end, Title: "the best part",
})
err = c.AddSubGroup(ctx, g.ID, otherID, cove.SubGroupOptions{})
items, err := c.GroupItems(ctx, g.ID)     // in order; FindGroupItems pages and searches
manifest, err := c.GroupPlaybackManifest(ctx, g.ID) // sub-groups expanded
```

`GetGroup`, `FindGroups` (by name, kind, studios, tags or any `Criteria`),
`FindAllGroups` and `FindGroupByName` read groups. `UpdateGroup`,
`ClearGroupFields`, `BulkUpdateGroups`, `DeleteGroup` and `DeleteGroups` follow
the rules of the other entities. Items and sub-groups share one sequence:
`GroupItemCreate.Position` and `SubGroupOptions.Position` are places in it, and
nil appends. `ReorderGroupContents` orders items and sub-groups together,
`ReorderGroupItems` and `ReorderSubGroups` one kind at a time, and
`ReorderGroups` the groups themselves.

Cove replaces an item whole when it is changed, so `UpdateGroupItem` reads the
item first and sends it back with your changes; `ClearGroupItemFields` empties
its title or notes. `RemoveGroupHosts` removes every item holding given
videos, images or other entities. `AddGroupSpans` adds video ranges, by times
or from a segment span.

`SetGroupQuery` makes a group dynamic, with a source from
`DynamicGroupSources`, and **the snapshot drops the items it had before**; `SnapshotGroup` turns it back into a static group
holding what the query finds now. Cove refuses item changes in a dynamic group
(400). `CreateGroup` and `UpdateGroup` take a query too, with `Kind: GroupDynamic`
beside it; a source Cove does not have is refused everywhere.

## Custom fields, tag groups and tag applications

```go
f, err := c.CreateCustomField(ctx, cove.CustomFieldCreate{
    Label: "Eye shape", Type: cove.CustomFieldTypeEnum, Options: []string{"round", "almond"},
    EntityTypes: []cove.Kind{cove.KindPerformer}, Filterable: true,
})
p, err := c.UpdatePerformer(ctx, id, cove.PerformerUpdate{CustomFields: map[string]any{f.Key: "round"}})
fields, err := c.CustomFields(ctx, cove.KindPerformer) // "" for all
```

A custom field is defined once, then set on entities through their updates'
`CustomFields`, which replace the entity's whole set (values not named are
deleted). `BulkUpdatePerformers` and `BulkUpdateAudios` with `CustomFieldMode`
`BulkAdd` keep the others. Types
are `text`, `longText`, `number`, `boolean`, `date`, `timestamp`, `url`,
`enum`, `json`, `duration`, `percent`, or an entity kind for a reference.
`UpdateCustomField` changes a definition; Cove refuses a new type while
values of the old one exist. `ReplaceCustomFields` sets the whole list at
once and **deletes every field it does not name, with its values**: build
it from `CustomFields` and change that.

```go
g, err := c.CreateTagGroup(ctx, cove.TagGroupCreate{Name: "Setting", Color: "#336699"})
t, err := c.UpdateTag(ctx, tagID, cove.TagUpdate{TagGroupID: &g.ID})
g, err = c.ClearTagGroupFields(ctx, g.ID, cove.TagGroupFieldColor)
```

A tag belongs to at most one group; deleting a group leaves its tags
ungrouped.

```go
a, err := c.CreateTagApplication(ctx, cove.TagApplicationCreate{
    HostType: cove.KindVideo, HostID: videoID, TagID: tagID,
    SourceKey: "my-tagger", Confidence: &confidence,
})
apps, err := c.TagApplications(ctx, cove.TagApplicationFilter{HostType: cove.KindVideo, HostID: videoID})
err = c.RemoveTagFromEntity(ctx, cove.KindVideo, videoID, tagID) // every source's
```

A tag application is a tag on an entity with its provenance: who put it
there (`SourceKey`, `"user"` by default), a model and confidence, and the
part of the media it covers. Creating one tags the entity.
`RemoveTagFromEntity` removes the tag's applications, whatever their source, and
`DeleteTagApplication` one of them. A tag set by an update is a link of its own:
take it off with `RemoveVideoTags` or an update, which in turn leave a tag that an
extension applied.

## Saved filters

```go
f, err := c.CreateSavedFilter(ctx, cove.SavedFilterCreate{Mode: cove.FilterModeVideos, Name: "To sort", ObjectFilter: filterJSON})
fs, err := c.SavedFilters(ctx, cove.FilterModeVideos) // "" for every list
```

Saved filters belong to the user behind the token or login; another user's
are `ErrNotFound`. The filters are JSON text as Cove's interface writes them,
and come back re-spaced. A name the user already has for the list is
`ErrConflict`.

## Dashboards

```go
d, err := c.BootstrapDashboard(ctx, nil) // the default one, made first if there is none
d.Widgets = append(d.Widgets, cove.DashboardWidget{
    InstanceID: "to-sort", Owner: "cove.core", Key: "collection", Label: "To sort",
    Configuration: json.RawMessage(`{"source":"saved","savedFilterId":12}`),
})
d, err = c.SaveDashboard(ctx, *d)
```

Dashboards are the user's own, like saved filters. `SaveDashboard` replaces the
name and all widgets, and gives `ErrConflict` when the dashboard was saved
since you read it: read it again and redo the change. A widget's
`Configuration` is its owner's JSON, which Cove stores without checking; copy
one from a dashboard made in the web UI. The last dashboard cannot be deleted.

## Ratings, favorites, plays and likes

Cove keeps these per user, for the user behind the token or login, and
apart from the entity: a video read does not carry its rating.

```go
e, err := c.Engagement(ctx, cove.KindVideo, id)   // favorite, rating, plays, likes, …
e, err = c.SetRating(ctx, cove.KindPerformer, id, "", 80) // aspect "" is "overall"
e, err = c.ClearRating(ctx, cove.KindPerformer, id, "")
e, err = c.SetFavorite(ctx, cove.KindStudio, id, true)
ratings, err := c.Ratings(ctx, cove.KindVideo, id)  // by aspect
all, err := c.Engagements(ctx, cove.KindVideo, 1, 2, 3)
```

`Kind` names the entity kind (`KindVideo`, `KindPerformer`, `KindTag`, …)
for every call that works across kinds.

```go
err = c.RecordPlay(ctx, videoID)        // RemovePlay (deletes the latest session too), ResetPlays
n, err := c.AddLike(ctx, cove.KindVideo, videoID)
n, err = c.AddLikeAt(ctx, cove.KindVideo, videoID, when) // a past like, for an import
err = c.RemoveLikeAt(ctx, cove.KindVideo, videoID, when) // RemoveLike, ResetLikes
h, err := c.History(ctx, cove.KindVideo, videoID)        // plays, likes, sessions
err = c.ResetActivity(ctx, cove.KindVideo, videoID)      // watching; play counts and likes stay
```

Plays are for videos, activity resets for videos and audios; likes and
history for videos, images, audios and texts. `GalleryLikes` adds up those
of a gallery's images and videos. Taking back the latest play also clears the
last-played time, even if an earlier play remains. `ResetAllActivity`
clears the user's watching on everything (ratings, likes and favorites
stay). `RecordInteraction` and `Interactions` write and read the finer
events Cove's UI records (`"opendetail"`, `"searchquery"`, …).

```go
b, err := c.SetBookmark(ctx, cove.KindVideo, videoID, true)
all, err := c.Bookmarks(ctx)
states, err := c.BookmarkStates(ctx, cove.KindVideo, 1, 2, 3)
```

A player reports what it plays with `RecordPlayback`, every few seconds and once
at the end:

```go
err = c.RecordPlayback(ctx, cove.PlaybackReport{
    HostType: cove.KindVideo, HostID: videoID, MediaDurationSec: 600,
    PositionSec: new(42.0), State: cove.PlaybackActive,
    Intervals: []cove.SpanInterval{{StartSec: 30, EndSec: 42}},
})
```

`PositionSec` becomes the resume time of a video, audio or segment; nil
leaves it. Without
`MediaDurationSec` no video or audio is ever completed. Fields such as `Surface` or
`Context` go into every report: one without them clears them. Only a report that is
`PlaybackEnded` or `PlaybackAbandoned` counts a play or a completion, and only
if enough was watched, by the user's settings. Groups never count a play. Cove answers the same when
the user has tracking turned off and nothing is saved.

## Accounts, tokens and the server

```go
me, err := c.Me(ctx)                 // who the token or login is, and its permissions
tok, err := c.CreateAPIToken(ctx, cove.APITokenCreate{Name: "nightly import"}) // tok.Secret, once
tokens, err := c.APITokens(ctx)      // without secrets
err = c.RevokeAPIToken(ctx, tok.ID)
```

A token belongs to the signed-in user and can do what they can, or less
with a `scope`. Cove shows its secret once; the client remembers it only to
keep it out of error text.

```go
s, err := c.Login(ctx, "admin", password) // s.Token for WithAPIToken
s, err = c.RefreshSession(ctx, s.RefreshToken)
err = c.Logout(ctx, s.RefreshToken)
```

These are for a program that keeps sessions itself; `WithLogin` already
logs in and renews for a client. A refresh ends the old access token too, so make a
new client with the new one. Using a refresh token twice is `ErrConflict` in the
first 10 seconds; later it is a 401 and ends the new session as well.

```go
st, err := c.BootstrapStatus(ctx)     // no authentication needed
if !st.OwnerExists {
    s, err := c.BootstrapOwner(ctx, "admin", password) // a fresh server's first user
}
err = c.Health(ctx)                   // 503, retryable, while the database is down
results, err := c.Search(ctx, "example", 8) // Cove's global search box, by kind
logs, err := c.Logs(ctx, cove.LogWarning, 100) // of exactly this severity
```

### Users, roles and sharing

```go
u, err := c.CreateUser(ctx, cove.UserCreate{Username: "ann", Password: pw, Roles: []string{"Member"}})
u, err = c.SetUserRoles(ctx, u.ID, "Member", "Reviewer") // replaces them; ClearUserRoles
inv, err := c.CreateInvite(ctx, cove.InviteCreate{Roles: []string{"Guest"}}) // pass on inv.URL
role, err := c.CreateRole(ctx, cove.RoleCreate{Name: "Reviewer", Permissions: []string{"videos.read", "tags.read"}}) // keys from Permissions
```

`Users`, `GetUser`, `UpdateUser`, `SetUserPassword`, `UnlockUser` and
`DeleteUser` manage accounts; `Roles`, `UpdateRole` and `DeleteRole` roles. Cove
refuses to disable or delete the owner and to delete a built-in role.

**Cove 1.9.0 answers these refusals with a 500 that does not say why**, and the same
goes for a missing id, a name in use, a short password and an unknown role or
permission; its log has the reason. So check first (`Users`, `Roles`,
`Permissions`) instead of relying on `ErrNotFound` or `ErrConflict`. `CreateUser`
with an unknown role fails *and* leaves the account behind, without roles. Someone
invited uses `InviteInfo` and `RedeemInvite`.

A content rule narrows what a role reaches (`CreateContentRule`, with the
`Effect…`, `Scope…` and `AppliesTo…` constants), and an access override allows or
denies it one entity (`CreateAccessOverride`). Both take effect at once, and a user's
roles are taken together: a denying override goes first, then an allowing one, a
denying rule and an allowing rule. An allowing rule only matters to a role
without the permission to read the kind, which it lets read what matches.

```go
s, err := c.CreateShareLink(ctx, cove.ShareLinkCreate{EntityKind: cove.KindVideo, EntityIDs: []int{42}})
```

`s.Token` opens those entities to anyone, and Cove shows it only once. It goes in
the `X-Share-Token` header; `RevokeShareLink` ends it. `AuditEvents` reads who
did what.

For the signed-in user, `ChangePassword` and `RevokeSessions` end every session,
and `SetUIPreferences` replaces the web UI's preferences. `LoginMethods`,
`RedeemLoginCode` and the `…ExternalLink` calls serve sign-in through an
extension; their codes belong to the browser that began.

### Extensions and plugins

```go
es, err := c.Extensions(ctx, "") // or of one category
found, total, err := c.SearchRegistry(ctx, cove.RegistrySearch{Type: "scraper"}, cove.ListOptions{PerPage: 20})
in, err := c.InstallExtension(ctx, cove.ExtensionInstall{ExtensionID: "some.scraper"}) // the newest that fits
ups, err := c.RegistryUpdates(ctx)                                                      // InstallExtension updates, too
ids, err := c.DisableExtension(ctx, "some.scraper")                                     // and what depends on it
ids, err = c.UninstallExtension(ctx, cove.ExtensionUninstall{ExtensionID: "some.scraper"})
```

**An extension is code that runs inside Cove with all its rights.** Cove asks
callers to confirm that they trust a package from elsewhere;
`InstallExtensionFromURL` and `InstallExtensionFromZIP` give that confirmation,
so call them only with a package you do trust.

Cove answers some requests with success though it did nothing. The client makes
these an error: an `InstallExtension` that lacks other extensions and an uninstall of
one that others need are an `*ExtensionDependencyError` naming them, until
`WithDependencies` or `WithDependents` is set; so is enabling an extension
that then does not start or lacks a dependency. An install from a URL or ZIP does
not check dependencies. An extension whose code could not be loaded has a
`FailureReason` or a `RestartRequiredReason`; one that failed to start is only not
`Enabled`, and Cove's log says why.

**Updating or replacing an extension turns off those that depend on it**, and Cove
leaves them off. `TurnedOff` in the result names them, for `EnableExtension`.

`RunExtensionJob` starts one of an extension's `Jobs`, `ExtensionData` and
`SetExtensionData` reach what it stores, and `ExtensionUI` is what all of them add
to the web UI, whose files are the `MediaExtension…` ones.

`Plugins` lists the older Python plugins, from Cove's `plugins` folder, along with
the extensions. `RunPluginTask` runs a task of one, `SetPluginConfig` replaces its
settings, and `SetPluginsEnabled` turns it on or off; for an extension use `EnableExtension`
and `DisableExtension`, since `SetPluginsEnabled` turns off all that depend on it
without telling. **The job of a Python plugin
completes even if the plugin failed** or has no such task; Cove only logs it.

### File health

Cove checks for missing files, media it cannot read and failed previews.

```go
run, err := c.StartFileHealth(ctx, cove.FileHealthOptions{}) // wait for run.JobID
sum, err := c.FileHealthSummary(ctx)
issues, total, err := c.FileHealthIssues(ctx, cove.FileHealthFilter{CheckID: "missing-files"}, cove.ListOptions{PerPage: 50})
res, err := c.FixFileHealthIssues(ctx, cove.FixReprobe, issueID)
```

`RelinkFileHealthIssue` points a record at its moved file, which must have the
same content; `IgnoreFileHealthIssue` sets an issue aside. **A run does not look for
new unreadable media unless told to**: set `Options` to
`{cove.HealthProbeMode: cove.HealthProbeAll}`, which reads every file. **A fix that fails is not
an error:** the issue is in neither `Applied` nor `Skipped`, and its `LastFix` says
why. `FixRemoveRecord` deletes records from the library;
`FixAllFileHealthIssues` refuses it unless the filter names a check, a code, a
kind, an entity or a text.

### Running the server

- `LogLevel`, `SetLogLevel`, `FFmpegCapabilities`, `HTTPSStatus` and
  `HTTPSAuthority`; `RecomputeDerivedCounts` when counts look wrong.
- `UpdateUIConfig` and `SetUIConfig` change web UI settings for everyone;
  `UploadUIAsset` stores a logo, favicon or background.
- `Downloaders`, `MatchDownloaders`, `CheckDownload`, `StartDownload` and
  `StartDownloads` fetch media from the web into the library.
- `PreviewStashImport` and `StartStashImport` bring in a Stash library;
  `StashImportResult` counts what came. Import once, before Cove scans the same
  media: a scene whose file Cove already has becomes a second video without one. It
  adds Stash's folders and metadata servers to Cove's configuration.
- `UpdateStatus`, `CheckForUpdate`, `SaveUpdateSettings`, `ApplyUpdate` and
  `RevertUpdate` handle Cove's own updates. A container cannot update itself.

**These cannot be taken back:** `RestoreDatabase` and `RestoreConfig` replace what is
there, and `WipeDatabase` deletes the whole library. Cove backs up first, on the
server. A wipe keeps accounts, roles, tokens, share links, custom field definitions
and tag groups, ratings and favorites, and Cove goes on with its configuration until it restarts. A
restore must not be cut off: it is sent without the client's timeout, so give it a
context that will not be cancelled. After a wipe ids start again at 1, so old share links,
ratings and favorites then apply to other items: revoke the links first. `WipeEngagement` deletes, with no backup, what
Cove collected about the user (plays, watch time, visits); ratings, likes and
favorites stay. `Shutdown` stops the server, and `MigrateDatabase` upgrades the
database when `Status.MigrationRequired`.

**`RestoreDatabase` breaks a Cove 1.9.0 run from its own Docker image.** Cove deletes
the tables first and then fails, because its database user may not create the
`vector` extension: the call answers 500 and the library is gone until someone
restores it by hand. Allow it before you need it:

```sh
docker exec -u postgres <container> psql -c 'ALTER ROLE cove SUPERUSER'
```

## Errors

| Error | Meaning |
|---|---|
| `ErrNotFound` | 404, or a lookup matched nothing |
| `ErrConflict` | 409: the name is taken |
| `ErrNoFilePaths` | the token cannot read file paths |
| `ErrIncomplete` | a file move or delete applied to fewer files than asked |
| `*JobError` | `WaitJob` on a job that failed or was cancelled |
| `*HTTPError` | any non-2xx: `StatusCode`, `Code` (e.g. `UNAUTHORIZED`, `STUDIO_NAME_CONFLICT`), `Message` |

Match with `errors.Is` and `errors.As`, not on text:

```go
var he *cove.HTTPError
if errors.As(err, &he) && he.StatusCode == http.StatusUnauthorized {
    return errors.New("cove rejected the token")
}
```

`ErrIncomplete` is the other sentinel: a file move or delete Cove accepted but
applied to fewer files than asked.

The token never appears in error text: it is scrubbed from server messages
and transport errors alike.

### Retrying

The library never retries; `IsRetryable` says whether an error is worth
retrying unchanged:

```go
for attempt := 0; ; attempt++ {
    _, err = c.UpdateVideo(ctx, id, u)
    if err == nil || !cove.IsRetryable(err) || ctx.Err() != nil || attempt == 4 {
        break
    }
    time.Sleep(time.Duration(attempt+1) * time.Second)
}
```

**Repeat only what may happen twice.** A request that timed out may have been carried
out all the same: `Add…`, `Create…`, `Start…`, `Record…` and `Merge…` calls would then
act again, so look before you repeat them. The same goes for an `http.Client` that
retries by itself: have it repeat `GET`s only.

It is true for a timeout (including the HTTP client's own) and for HTTP 429,
502, 503 and 504. It is false for a cancelled context, for any other HTTP
status, and for the sentinels above: a conflict or a missing record does not
change by asking again. Scrubbing a credential from a transport error keeps
the original error underneath, so `errors.Is` and `IsRetryable` still see it.

A timeout from the caller's own context is also reported retryable, because
Go reports it the same way as the HTTP client's; check `ctx.Err()` before
retrying, as above. A login Cove throttles with 429 is already retried by
`WithLogin` itself, for about a minute.

## The dev rig

`dev/` holds a Cove pinned to `TestedCoveVersion` on port 5074, for trying
calls against a real server. See [CONTRIBUTING.md](../CONTRIBUTING.md):
`dev/reset.sh` builds it, `dev/credentials.env` holds its token.
