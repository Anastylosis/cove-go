## What

<!-- One or two sentences: what does this change do? -->

## Why

<!-- The problem it solves or the behavior it fixes. Link issues. -->

## Checklist

- [ ] `go test ./...` passes with no network (httptest stubs only)
- [ ] `golangci-lint run` clean
- [ ] No new dependency (standard library only)
- [ ] New calls checked on the dev rig, with an integration test, and listed in `openapi/used.txt`
- [ ] Docs updated if the surface changed (README, docs/design.md)
