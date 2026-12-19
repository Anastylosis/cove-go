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
