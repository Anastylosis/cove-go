#!/bin/sh
# Rebuild the dev rig from nothing: wipe Cove's data, create the owner, add
# /media (read-only) and /scratch (writable) as libraries, turn auth on, mint an
# API token, scan, and write dev/credentials.env. Everything in dev/_cove-data
# and dev/scratch is lost.
#
#   dev/reset.sh
set -eu

cd "$(dirname "$0")"
URL=http://localhost:5074
CREDS=credentials.env

json() { python3 -I -c "import json,sys; print(json.load(sys.stdin)$1)"; }

docker compose down
# The container owns the data directory, so only a container can empty it.
mkdir -p _cove-data scratch
docker run --rm -v "$PWD/_cove-data:/d" -v "$PWD/scratch:/s" alpine sh -c 'rm -rf /d/* /d/.[!.]* /s/* /s/.[!.]*'
# The tests running as the host user create files here for the container to move.
chmod 777 scratch
docker compose up -d

i=0
until curl -sf -o /dev/null "$URL/health"; do
	i=$((i + 1))
	[ "$i" -lt 90 ] || { echo "Cove did not come up" >&2; exit 1; }
	sleep 2
done

# Cove's image runs PostgreSQL with a user that may not create the "vector"
# extension, so restoring a backup fails halfway, with the tables gone. Let it,
# for the test that restores one.
docker compose exec -T -u postgres cove psql -qc 'ALTER ROLE cove SUPERUSER'

# A Python plugin for the tests to run; Cove has no call to install one.
docker compose exec -T cove sh -c 'mkdir -p /config/plugins/cove-go-it && cd /config/plugins/cove-go-it &&
printf "name: Test plugin\nversion: 1.0.0\nexec:\n  tasks:\n    - name: hello\n      description: Says hello\nsettings:\n  greeting:\n    type: string\n    displayName: Greeting\n" >plugin.yml &&
echo "print(\"hello\")" >main.py'

PW=$(openssl rand -base64 18 | tr -d '/+=')
curl -sf -X POST "$URL/api/auth/bootstrap-owner" -H 'Content-Type: application/json' \
	-d "{\"username\":\"admin\",\"password\":\"$PW\"}" >/dev/null

curl -sf "$URL/api/system/config" |
	python3 -I -c 'import json,sys; c=json.load(sys.stdin); c["covePaths"]=[{"path":"/media"},{"path":"/scratch"}]; c["security"]["enabled"]=True; print(json.dumps(c))' |
	curl -sf -X PUT "$URL/api/system/config" -H 'Content-Type: application/json' --data @- >/dev/null

SESSION=$(curl -sf -X POST "$URL/api/auth/login" -H 'Content-Type: application/json' \
	-d "{\"username\":\"admin\",\"password\":\"$PW\"}" | json '["token"]')
auth() { curl -sf -H "Authorization: Bearer $SESSION" -H 'Content-Type: application/json' "$@"; }

TOKEN=$(auth -X POST "$URL/api/apitokens" -d '{"name":"cove-go-dev"}' | json '["plaintextToken"]')

umask 077
printf 'COVE_URL=%s\nCOVE_USER=admin\nCOVE_PASSWORD=%s\nCOVE_API_TOKEN=%s\n' "$URL" "$PW" "$TOKEN" >"$CREDS"

JOB=$(auth -X POST "$URL/api/metadata/scan" \
	-d '{"paths":["/media","/scratch"],"scanGenerateCovers":true,"scanGeneratePhashes":true,"scanGenerateMd5":true}' | json '["jobId"]')
i=0
while :; do
	STATUS=$(auth "$URL/api/jobs/$JOB" | json '["status"]')
	case "$STATUS" in
	completed) break ;;
	failed | cancelled) echo "scan $STATUS" >&2; exit 1 ;;
	esac
	i=$((i + 1))
	[ "$i" -lt 150 ] || { echo "scan still $STATUS after 5 minutes" >&2; exit 1; }
	sleep 2
done

COUNT=$(auth -X POST "$URL/api/videos/find" -d '{}' | json '["totalCount"]')
echo "rig ready: $COUNT videos, credentials in dev/$CREDS"
