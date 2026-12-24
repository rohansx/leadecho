#!/usr/bin/env bash
# Runs one package's test binary against its own copy of the migrated test
# database, so packages can run side by side (some tests change the schema):
#   go test -exec "$PWD/scripts/with-test-db.sh" ./...
# LEADECHO_TEST_DATABASE_URL names the migrated database; its user must be
# allowed to create databases, and nothing else may be connected to it.
set -euo pipefail
base=${LEADECHO_TEST_DATABASE_URL:?set LEADECHO_TEST_DATABASE_URL}
rest=${base#*://*/}
template=${rest%%\?*}
copy="${template}_$$_$RANDOM"
admin="${base%"$rest"}postgres${rest#"$template"}"
psql "$admin" -qc "CREATE DATABASE \"$copy\" TEMPLATE \"$template\""
trap 'psql "$admin" -qc "DROP DATABASE IF EXISTS \"$copy\" WITH (FORCE)"' EXIT
LEADECHO_TEST_DATABASE_URL="${base%"$rest"}$copy${rest#"$template"}" "$@"
