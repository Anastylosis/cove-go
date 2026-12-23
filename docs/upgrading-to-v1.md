# Upgrading to v1

v1.0.0 freezes the Go API: nothing below changes again within v1. This page
lists every change from v0.3 that can break a caller, by the version it came
in, with the code before and after.

From v0.5.0 the module targets Cove 1.9.0 and sends fields older releases do not
know: upgrade Cove along with it.

## Bumping

```sh
go get github.com/Anastylosis/cove-go@latest
go build ./... && go vet ./...
```

The compiler finds every signature change below. The entries marked
**behaviour** compile unchanged, so search for them by name.

## License

From v0.3.0 the module is MIT-licensed; earlier releases were GPL-3.0.
Nothing to change in code.

## Live tests

From v0.3.0, `COVE_IT_WRITE=1` is gone. The read-only suite is
`-tags integration`; the writing suite is `-tags integration_rw` with
`COVE_RIG=1`, against the dev rig only. See [testing.md](testing.md#live-suites).

## Changes

### `File` is gone; use `VideoFile`

```go
// v0.3
var f cove.File
// v0.4
var f cove.VideoFile
```

`File` was an alias kept from before the type was renamed.

### `SetVideoRemoteIDs` is gone; set `VideoUpdate.RemoteIDs`

```go
// v0.3
_, err = c.SetVideoRemoteIDs(ctx, id, ids)
_, err = c.SetVideoRemoteIDs(ctx, id, nil) // clear
// v0.4
_, err = c.UpdateVideo(ctx, id, cove.VideoUpdate{RemoteIDs: ids})
_, err = c.UpdateVideo(ctx, id, cove.VideoUpdate{RemoteIDs: []cove.RemoteID{}}) // clear
```

`VideoUpdate` now sets every field Cove's update takes, lists included. A
`nil` list is left alone, so clearing takes an empty, non-nil one.

### **Behaviour:** `VideoUpdate` covers lists, and an empty one empties

`VideoUpdate` gained `ProductionDate`, `Captions`, `Rating`, `IsVR`, `VR`,
`ClipStartSec`, `ClipEndSec`, `URLs`, `TagIDs`, `PerformerIDs`,
`GalleryIDs`, `Groups`, `RemoteIDs` and `CustomFields`. Code that names its
fields compiles unchanged; a positional `VideoUpdate{…}` literal does not.

### `TagRef` is gone; `Video.Tags` is `[]Tag`

```go
// v0.3
var refs []cove.TagRef = v.Tags
// v0.4
var tags []cove.Tag = v.Tags
```

Cove embeds the same tag in a video as it lists, so the one `Tag` type
serves both. `ID`, `Name` and `Aliases` are where they were.

### **Behaviour:** `Tag`, `Performer` and `Studio` read every field

They gained the fields Cove returns (`Tag.Description`, `Performer.Gender`,
`Studio.Details`, counts, times, …), and the create types gained every
field Cove's create takes. Code naming its fields compiles unchanged; a
positional literal of any of these types does not.

### `FindVideosByRemoteIDs` is `FetchMetadataServerVideos`; `MetadataServerMatch` is `MetadataServerVideo`

```go
// v0.3
var ms []cove.MetadataServerMatch
ms, err = c.FindVideosByRemoteIDs(ctx, endpoint, ids)
// v0.4
var ms []cove.MetadataServerVideo
ms, err = c.FetchMetadataServerVideos(ctx, endpoint, ids)
```

The old name read as a search of the library; it fetches entries from the
metadata server. Tags, performers and studios have the same call, and their
own entry types (`MetadataServerTag`, …).

### `DeleteVideo` takes a `VideoDeletion`

```go
// v0.3
err = c.DeleteVideo(ctx, id, true)
err = c.DeleteVideo(ctx, id, false)
// v0.4
err = c.DeleteVideo(ctx, id, cove.VideoDeletion{Files: true})
err = c.DeleteVideo(ctx, id, cove.VideoDeletion{})
```

It can now also delete what Cove generated for the video (`Generated`), and
`DeleteVideos` takes the same options for many.

### `SetVideoCover` and `DeleteVideoCover` are `SetEntityImage` and `DeleteEntityImage`

```go
// v0.3
err = c.SetVideoCover(ctx, id, r, "image/jpeg")
err = c.DeleteVideoCover(ctx, id)
// v0.4
err = c.SetImage(ctx, cove.KindVideo, id, r, "image/jpeg")
err = c.DeleteImage(ctx, cove.KindVideo, id)
// v0.6
err = c.SetEntityImage(ctx, cove.KindVideo, id, r, "image/jpeg")
err = c.DeleteEntityImage(ctx, cove.KindVideo, id)
```

The same calls handle the images of every other kind. v0.4 and v0.5 named
them `SetImage`, `SetImageFrom`, `DeleteImage` and `Image`; from v0.6.0 they are
`SetEntityImage`, `SetEntityImageFrom`, `DeleteEntityImage` and `EntityImage`,
because `Image` is now an item of the library and `DeleteImage` deletes one.
The arguments differ, so the compiler finds every old call.

### `Job.StartedAt` and `Job.CompletedAt` are times

```go
// v0.3
var started *string = job.StartedAt
// v0.4
var started *time.Time = job.StartedAt
```

### **Behaviour:** option types send every field Cove takes

`ScanOptions`, `GenerateOptions` and `IdentifyOptions` gained the fields
they lacked. `ScanOptions` no longer sends switches left false, which Cove
reads the same way. `GenerateOptions` accepts image, audio and text ids and
paths as its scope, and still refuses none.

### Renames for consistency

| v0.3 | v0.4 |
|---|---|
| `c.TagLookup(ctx)` | `c.TagNames(ctx)` |
| `c.Job(ctx, id)` | `c.GetJob(ctx, id)` |
| `c.DuplicateSearchInfo(ctx, id)` | `c.GetDuplicateSearch(ctx, id)` |
| `cove.DuplicateSearchInfo` (a search's state) | `cove.DuplicateSearch` |
| `cove.DuplicateSearch` (the request) | `cove.DuplicateSearchOptions` |
| `c.StartMissingPhashes(ctx)` | `c.StartMissingVideoPhashes(ctx)` |

A lookup by id is `GetX`, and a call is named for what it returns. One of
these still compiles after the bump with a different meaning: a
`cove.DuplicateSearch{…}` literal now builds the state type, not the
request, and fails only where it is passed to `StartDuplicateSearch`. Find
the old names with:

```sh
grep -rnwE 'TagLookup|DuplicateSearchInfo|StartMissingPhashes|DuplicateSearch\{' --include='*.go' .
```

### `ImportTagFromMetadataServer` takes a `TagImport`

From v0.5.0 the tag import takes a struct, like the other imports, so it can
carry Cove 1.9.0's `AlsoOn`:

```go
// v0.4
t, err := c.ImportTagFromMetadataServer(ctx, id, endpoint, remoteID)
// v0.5
t, err := c.ImportTagFromMetadataServer(ctx, id, cove.TagImport{Endpoint: endpoint, RemoteID: remoteID})
```

### `DuplicateResolution.DeleteGenerated` is now `KeepGenerated`

Cove deletes the generated files of the videos a resolution removes unless
told not to, and `DeleteGenerated: false` was never sent, so it could not
keep them. From v0.5.0 the field is inverted:

```go
// v0.4: DeleteGenerated: true (the default either way)
cove.DuplicateResolution{GroupIDs: ids}
// v0.5: keep previews, sprites and the rest
cove.DuplicateResolution{GroupIDs: ids, KeepGenerated: true}
```

### `Group.Kind` and `Group.AllowedHostTypes` are typed

From v0.5.0, `Group.Kind` is a `GroupKind` (`GroupStatic`, `GroupDynamic`)
and `Group.AllowedHostTypes` a `[]Kind`, as the new group calls take them.
Comparisons with string constants still compile; a string variable needs
converting:

```go
// v0.4
if g.Kind == kindName { … }
// v0.5
if g.Kind == cove.GroupKind(kindName) { … }
```

### `GroupSpan.DerivedQuery` is a `SpanQuery`

From v0.6.0 the query of a span to add is typed, as `QueryVideoSpans` takes it:

```go
// v0.5
cove.GroupSpan{SpanKey: key, DerivedQuery: map[string]any{"operator": "union", "operands": ops}}
// v0.6
cove.GroupSpan{SpanKey: key, DerivedQuery: &cove.SpanQuery{Operator: cove.SpanUnion, Operands: ops}}
```

### Bulk updates return how many they changed

From v0.6.0 `BulkUpdateTags`, `BulkUpdatePerformers`, `BulkUpdateStudios` and
`BulkUpdateGroups` return the count, as the new ones do:

```go
// v0.5
err = c.BulkUpdateTags(ctx, ids, u)
// v0.6
n, err := c.BulkUpdateTags(ctx, ids, u) // fewer than len(ids): some do not exist
```

The docs up to v0.5 said that an unset mode replaces a list. It adds to it: say
`BulkSet` to replace.

### `MergeMetadata.CustomFields` picks sides

It is a `map[string]string` from v0.6.0, naming `"source"` or `"target"` per custom
field, like `Fields`. Cove refused the values it was documented to take.

### A metadata-server import merges by default

**Behaviour.** Up to v0.5 an import or `StartIdentify` without `FieldStrategies`
overwrote the title, date, details, name and other single fields, though the docs
said it merged them. From v0.6.0 it merges: it fills what is empty. For the old
result name the fields:

```go
FieldStrategies: cove.MetadataStrategies{"title": cove.MetadataOverwrite, "date": cove.MetadataOverwrite}
```

### Calls that could cover the whole library by accident

**Behaviour.** From v0.6.0 these are errors before anything is sent:

- `StartClean` without `Paths`; set `CleanOptions.WholeLibrary`.
- A blank path or `/` in the paths of `StartClean`, `StartScan`, `StartGenerate` and
  `EstimateGenerate`.
- `StartGenerate` with a switch whose kind has no ids, when there are no paths:
  `ImageIDs` with `Phashes` hashed every video.
- `ReplaceCustomFields` with an empty list, which deleted every custom field.
- `SetGroupQuery` with a source Cove does not have, and `AddGroupSpans` without a
  `VideoID`.

### Redirects and refused logins

**Behaviour.** From v0.6.0 a write that is redirected fails with an error; before, Go
repeated it as a read and it seemed to work. Give `NewClient` the address the
redirect leads to. A `WithLogin` client tries a wrong password once in 15 minutes
instead of on every call, and no longer logs in for calls that need no account.

### `CustomFields` in an update replaces them all

**Behaviour, and not new:** the docs up to v0.5 said an update kept the custom fields
it did not name. Cove 1.9.0 deletes their values. If you send only the
fields you change, read the entity first and send the whole map.

### `Me.User.UIPreferences` is a `UIPreferences`

From v0.6.0 the web UI's preferences are a map, as `SetUIPreferences` takes them,
instead of raw JSON:

```go
// v0.5
err = json.Unmarshal(me.User.UIPreferences, &prefs)
// v0.6
prefs := me.User.UIPreferences
```

### Options in place of loose arguments

From v0.6.0 these take a struct, so that they can grow and arguments cannot be
swapped:

| v0.5 | v0.6 |
|---|---|
| `CreateAPIToken(ctx, name, scope, expires)` | `CreateAPIToken(ctx, APITokenCreate{…})` |
| `StartImport(ctx, path, overwrite)` | `StartImport(ctx, ImportOptions{…})` |
| `SplitFile(ctx, videoID, fileID)` | `SplitFile(ctx, videoID, fileID, SplitOptions{})` |
| `SetDuplicateKeepers(ctx, sid, gid, videos, files)` | `SetDuplicateKeepers(ctx, sid, gid, DuplicateKeepers{…})` |
| `StartStudioResearch(ctx, b, skipParents)`, `StartStudioMetadataServerBatch` | `MetadataServerBatch.SkipParents` |
| `FindAllPerformers(ctx)`, `FindAllStudios(ctx)` | `…(ctx, PerformerFilter{})`, `…(ctx, StudioFilter{})`; oldest first, not by id |
| `DeleteTags(ctx, 4, 5)`, `…Performers`, `…Studios`, `…Groups` | `DeleteTags(ctx, []int{4, 5})` |
| `ListOptions.Direction` | `ListOptions.Desc` |

### Every paged list takes `ListOptions`

```go
// v0.7
vs, total, err := c.FindVideos(ctx, f, 2, 50)
items, total, err := c.FindGroupItems(ctx, id, cove.GroupItemQuery{Sort: "title"}, 1, 50)
// v1.0
vs, total, err := c.FindVideos(ctx, f, cove.ListOptions{Page: 2, PerPage: 50})
items, total, err := c.FindGroupItems(ctx, id, cove.ListOptions{PerPage: 50, Sort: "title"})
```

This goes for every call that took `pageNum, perPage`, and gives them a `Sort`, `Desc`
and `Query` where Cove has them. These moved there:

| v0.7 | v1.0 |
|---|---|
| `GroupItemQuery` | gone, `ListOptions` |
| `RegistrySearch.Query`, `.Sort` | `ListOptions.Query`, `.Sort` |
| `SpanSearch.Sort`, `.Desc` | `ListOptions.Sort`, `.Desc` |
| `FaceReviewFilter.Query`, `SimilarFaceFilter.Query`, `VideoListFilter.Q` | `ListOptions.Query` |

**Behaviour.** A page larger than the list gives is refused; it was cut before. Without
a `PerPage` you get the largest page everywhere, also where it was Cove's smaller
default: performers' co-stars and groups, spans, the audit log, file health issues and
the registry. A negative page or size is an error.

### Structs in place of bare results

| v0.7 | v1.0 |
|---|---|
| `updated, changed, err := c.SelectDuplicateKeepers(…)` | `r, err := …`: `r.Updated`, `r.Changed` |
| `queued, jobID, err := c.ResolveDuplicates(…)` | `r, err := …`: `r.Groups`, `r.JobID` |
| `mapped, deleted, err := c.ChangePrimaryFile(…)` | `r, err := …`: `r.Mapped`, `r.Deleted` |
| `runID, jobID, err := c.StartFileHealth(…)` | `r, err := …`: `r.RunID`, `r.JobID` |
| `checks, fixes, err := c.FileHealthChecks(…)` | `r, err := …`: `r.Checks`, `r.Fixes` |

### Arguments that were easy to swap

| v0.7 | v1.0 |
|---|---|
| `ReorderGroupItems(ctx, groupID, start, ids...)` | `ReorderGroupItems(ctx, groupID, ids, start)` |
| `ReorderGroups(ctx, start, ids...)` | `ReorderGroups(ctx, ids, start)` |
| `ReorderSubGroups(ctx, id, subIDs...)` | `ReorderSubGroups(ctx, id, subIDs)` |
| `RemoveSegmentTag(ctx, tagID, segmentIDs...)` | `RemoveTagFromSegments(ctx, tagID, segmentIDs)` |
| `DuplicateGroups(ctx, searchID)` | `DuplicateGroups(ctx, searchID, "")` |

The ids are a slice.

### `PlaybackReport.PositionSec` is a pointer

```go
// v0.7
r.PositionSec = 42
r.PositionSec = -1 // leave the resume time
// v1.0
r.PositionSec = new(42.0)
r.PositionSec = nil
```

A report that said nothing used to send the user back to the start.

### Custom fields

`CustomField.Type` is a `CustomFieldType` and `EntityTypes` a `[]Kind`:

```go
// v0.7
cove.CustomFieldCreate{Label: "Eye shape", Type: "enum", EntityTypes: []string{"performer"}}
// v1.0
cove.CustomFieldCreate{Label: "Eye shape", Type: cove.CustomFieldTypeEnum, EntityTypes: []cove.Kind{cove.KindPerformer}, Filterable: true}
```

**Behaviour.** `Filterable` is always sent. Left out, Cove took it as true, so a new field
was filterable whatever you said, and `ReplaceCustomFields` made every field so. A type or
kind Cove does not know is refused: it made a text field, or dropped the kind. So is no
type at all, for a JSON path too: say `cove.CustomFieldTypeText`.

### Applying a scrape

- `ScrapeApply.CreateMissingTags` is now `SkipCreatingTags`. Cove creates them unless told
  not to, and `CreateMissingTags: false` was never sent.
- `ScrapeApply.ReplaceFields` set to an empty list writes no field. It was dropped, and
  **without it Cove overwrites every field the result has**, the name included.
- `CollectionModes` of `ScrapeApply` and `ScrapeAttemptApply` map to a `CollectionMode`
  (`CollectionMerge`, `CollectionReplace`, `CollectionSkip`), in place of a
  `MetadataStrategy` and a `string`.
- `ScrapeSelection.Action` is a `SelectionAction`, `EntityOverride.Action` an
  `EntityOverrideAction`. An unknown one is refused, and so is a selection without one, which
  Cove dropped.

### More is refused

**Behaviour.** From v1.0.0 these give an error, where Cove did something else and reported
success: a content rule without a scope value unless its scope is all, an access override
without an entity id, a path of nothing but white space of any kind, an update window that
is not two times such as `03:00-05:00`, a fingerprint sync without a source, and more than
50,000 issues for one fix. Also:

- a bulk update that both sets and clears a field;
- an empty, non-nil `KeeperSelection.GroupIDs`, which meant every group: leave it nil;
- a random order for group items, a performer's groups and face reviews, and `Desc` without
  a `Sort` for co-stars: Cove ignores them there;
- a rating below 0 or above 100, wherever one is set: Cove saved 0 or 100;
- a dynamic group with a source Cove does not have, or none, in `CreateGroup` and
  `UpdateGroup` too: it stayed empty. A query needs `Kind: GroupDynamic` beside it, also to
  change the query of a group that is dynamic already: Cove drops a static group's.

### Places in a group

**Behaviour.** `GroupItemUpdate.Position` is the place among the items. Up to v0.7 an item stayed
where it was when that number was already its `OrderIndex`; passing an `OrderIndex` back can
now move the item, because those can skip numbers.

### `FindSpans` starts with the oldest video

**Behaviour.** Without a `Sort` it orders by when the video was created, not updated.

### Numbers in settings

`PluginConfig` and `UIPreferences` give numbers as `json.Number`, not `float64`, which rounds
large ones on their way back.

### `Logs` takes one severity

**Behaviour.** `Logs` gives the lines of exactly the severity asked for, as Cove always did,
not those above it. Its names are the ones of `SetLogLevel`: `cove.LogInfo` where the log
says `Information`, `cove.LogTrace` for `Verbose` and `cove.LogCritical` for `Fatal`, in
`LogEntry.Level` too. The log's own names are refused.

### Redirects stay on the server

**Behaviour.** From v1.0.0 a read redirected to another port, or from https to http, fails
as one to another host does, because the token went with it. From http to https on the
usual ports is still followed.

### More fixed values have types

`Gender` and `Circumcised` of a performer, `VRProjection`, `VRStereoMode`,
`AuditOutcome`, `RegistryType`, `UpdateChannel`, `AutoUpdate`, `DuplicateGroupStatus`,
`FilterMode` and `LogSeverity`, with constants.
Literals still compile; a `string` needs converting, such as `cove.Gender(s)`. A gender or
circumcision Cove does not know is refused: Cove emptied the field and reported success.
Other sources spell them their own way (`NON_BINARY`), so map them first: scraped
and metadata-server performers keep plain strings, which can be anything.

### Named types for fixed values

From v0.6.0 job statuses (`JobStatus`), duplicate match types, keeper rules, resolution
actions, file handling, primary file resolutions and span operators have types and
constants, and scrapers and interactions take a `Kind`. Literals and constants still
compile; a `string` variable needs converting:

```go
// v0.5
opts.MatchType = matchType
// v0.6
opts.MatchType = cove.DuplicateMatch(matchType)
```

`Me.User` is a `MeUser` and `SearchResults.Groups` a `[]SearchGroup`, with the fields they
had.

### Error texts say more

**Behaviour.** From v0.6.0 `HTTPError.Message` also holds what Cove sends as `error` or
`detail` and what is wrong with each field, where it was empty before.
