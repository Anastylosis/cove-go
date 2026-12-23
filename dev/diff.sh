#!/bin/sh
# Print what differs, in the API cove-go uses, between the saved OpenAPI
# document and the one of the Cove the rig runs.
set -eu
cd "$(dirname "$0")/.."
. dev/credentials.env
new=$(mktemp)
trap 'rm -f "$new"' EXIT
curl -sSf -H "Authorization: Bearer $COVE_API_TOKEN" "$COVE_URL/openapi/v1.json" >"$new"
go run ./internal/cmd/specdiff openapi/v*.json "$new"
