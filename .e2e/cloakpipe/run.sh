#!/usr/bin/env bash
# Bring up LeadEcho (API only, no crawler) on a throwaway Debian machine and run
# the gate tests against it. Installs packages and DROPS the leadecho_dev database.
# Needs ANTHROPIC_API_KEY for the agent part.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd); root=$(cd "$here/../.." && pwd)
export PATH=$HOME/go-sdk/go/bin:$HOME/go/bin:$PATH DATABASE_URL=postgres://leadecho:leadecho@127.0.0.1:5432/leadecho_dev?sslmode=disable
if ! command -v redis-server >/dev/null || ! ls /usr/lib/postgresql/*/bin/postgres >/dev/null 2>&1; then
  sudo apt-get update -qq
  sudo DEBIAN_FRONTEND=noninteractive apt-get install -y -qq postgresql postgresql-17-pgvector redis-server python3-venv curl >/dev/null
fi
[ -x "$HOME/go-sdk/go/bin/go" ] || { mkdir -p "$HOME/go-sdk"; curl -fsSL https://go.dev/dl/go1.25.7.linux-amd64.tar.gz | tar xz -C "$HOME/go-sdk"; }
[ -x "$HOME/go/bin/goose" ] || go install github.com/pressly/goose/v3/cmd/goose@v3.24.1
[ -x "$HOME/gate016/cloakpipe" ] || { mkdir -p "$HOME/gate016"; curl -fsSL https://github.com/rohansx/cloakpipe/releases/download/v0.16.0/cloakpipe-v0.16.0-x86_64-unknown-linux-musl.tar.gz | tar xz -C "$HOME/gate016"; f=$(find "$HOME/gate016" -name cloakpipe -type f | head -1); [ "$f" = "$HOME/gate016/cloakpipe" ] || ln -sf "$f" "$HOME/gate016/cloakpipe"; }
[ -x "$HOME/venv/bin/python" ] || python3 -m venv "$HOME/venv"
"$HOME/venv/bin/pip" install -q anthropic "psycopg[binary]"

conf=$(ls -d /etc/postgresql/*/main); ver=$(basename "$(dirname "$conf")")
sudo sed -i "s/^ssl = on/ssl = off/" "$conf/postgresql.conf"
sudo pg_ctlcluster "$ver" main start 2>/dev/null || true
for _ in $(seq 40); do sudo -u postgres psql -qc "select 1" >/dev/null 2>&1 && break; sleep .5; done
sudo -u postgres psql -qtc "select 1 from pg_roles where rolname='leadecho'" | grep -q 1 || sudo -u postgres psql -qc "create role leadecho superuser login password 'leadecho'"
sudo -u postgres psql -qc "drop database if exists leadecho_dev" -c "create database leadecho_dev owner leadecho"
(redis-cli ping >/dev/null 2>&1) || redis-server --daemonize yes --save "" >/dev/null
goose -dir "$root/backend/migrations" postgres "$DATABASE_URL" up 2>&1 | tail -1
(cd "$root/backend" && go build -o "$HOME/leadecho-api" ./cmd/api)
REDIS_URL=redis://127.0.0.1:6379/0 PORT=8090 LOG_LEVEL=warn "$HOME/leadecho-api" >"$HOME/api.log" 2>&1 &
api=$!; trap 'kill $api 2>/dev/null || true' EXIT
for _ in $(seq 60); do curl -s -o /dev/null http://127.0.0.1:8090/mcp && break; sleep .5; done
export GATE=$HOME/gate016/cloakpipe GATE_NEXT=$HOME/gate-next/cloakpipe API=$HOME/leadecho-api REDIS_URL=redis://127.0.0.1:6379/0
rc=0
"$HOME/venv/bin/python" "$here/chat_watch_e2e.py" >"$HOME/chat.out" 2>&1 & chat=$!
"$HOME/venv/bin/python" "$here/gate_e2e.py" "$@" || rc=1
wait $chat || rc=1
echo "== the built-in assistant, watched"; tail -40 "$HOME/chat.out"
[ $rc = 0 ] || { grep -v '"level":"info"' "$HOME/api.log" | tail -20 || true; exit $rc; }
