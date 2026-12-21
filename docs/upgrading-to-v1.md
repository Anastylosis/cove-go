# Upgrading to v1

v1.0.0 freezes the Go API: nothing below changes again within v1. This page
lists every change from v0.3 that can break a caller, in the order the
changes landed, with the code before and after.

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

### `GroupSpan.DerivedQuery` is a `SpanQuery`

From v0.6.0 the query of a span to add is typed, as `QueryVideoSpans` takes it:

```go
// v0.5
cove.GroupSpan{SpanKey: key, DerivedQuery: map[string]any{"operator": "union", "operands": ops}}
// v0.6
cove.GroupSpan{SpanKey: key, DerivedQuery: &cove.SpanQuery{Operator: cove.SpanUnion, Operands: ops}}
```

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
