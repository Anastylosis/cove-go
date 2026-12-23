#!/bin/sh
# Run both live suites against the rig that dev/reset.sh built: the
# read-only one, then the one that writes. Extra arguments go to go test.
#
#   dev/test.sh -race
set -eu

cd "$(dirname "$0")/.."
set -a
. dev/credentials.env
set +a

rc=0
go test -tags integration -count=1 "$@" ./... || rc=1
COVE_RIG=1 go test -tags integration_rw -count=1 "$@" ./... || rc=1
exit $rc
