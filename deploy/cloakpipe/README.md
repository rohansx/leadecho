# Tool gate for the assistant

Optional. With `TOOL_GATE_URL` set, the in-app assistant ("Ask LeadEcho") and
automations ask a [CloakPipe](https://github.com/rohansx/cloakpipe) gate about every tool call,
and the gate keeps a signed record. The rules are in
[`leadecho.manifest.yaml`](leadecho.manifest.yaml). MCP and the public
API are not gated. The code is `backend/internal/chat/gate.go`.

| API variable | |
|---|---|
| `TOOL_GATE_URL` | e.g. `http://gate:8900`. Empty: off. |
| `TOOL_GATE_TOKEN` | the content of the gate's token file |
| `TOOL_GATE_MODE` | `watch` (default): every tool runs as without a gate. `enforce`: a tool runs only when the gate allows it. |
| `TOOL_GATE_WORKSPACES` | comma-separated workspace ids to ask about. Empty: all. Whoever runs the gate sees its reports, so list only workspaces whose owners know. |

A call waits at most 500 ms for an answer. After three failures in a row the
gate is left alone for 30 s: `watch` runs tools without asking, `enforce`
refuses them.

## Run the gate

Outside the checkout, so that a deploy does not remove it:

```bash
mkdir -p /srv/cloakpipe && cd /srv/cloakpipe
cp /path/to/leadecho/deploy/cloakpipe/leadecho.manifest.yaml .
(umask 077 && openssl rand -hex 32 > listen.token)      # also TOOL_GATE_TOKEN
echo '{"taskId":"ask-leadecho"}' > task-context.json    # needed to track side effects
```

A service beside the API, in the same compose project:

```yaml
  gate:
    image: ghcr.io/rohansx/cloakpipe:0.16.0
    command: >
      mcp-proxy --decide --mode shadow
      --listen 0.0.0.0:8900 --listen-token-file /etc/cloakpipe/listen.token
      --manifest /etc/cloakpipe/leadecho.manifest.yaml
      --task-context /etc/cloakpipe/task-context.json
      --operations-db /data/operations.db
      --events-log /data/events.jsonl
    volumes:
      - /srv/cloakpipe:/etc/cloakpipe:ro
      - gate-data:/data        # ledger, signing key, operations, events
    restart: unless-stopped
```

Add `gate-data:` under `volumes:`. Publish no port: `/decide` receives tool
arguments, so keep it on the private network, or on `127.0.0.1` when the gate
runs on the API's host. Run one gate per operations database. Do not use
`--capture`: it writes raw arguments to disk.

## Reading what watch finds

Run the gate with `--mode shadow` for `watch`. It then answers a plain `allow`
to a call its rules would refuse, **without the reason**, so those findings are
in the gate's event log and not in the API log:

```bash
docker compose exec gate grep shadow.finding /data/events.jsonl
```

Each line has the tool, the reason and the argument's path, never a value.
`--webhook URL` sends the same events to a URL. The API logs (`tool gate: ...`)
an unreachable gate, and the refusals a shadow gate still makes: a repeat of a
finished side effect (`replay`) or of one with an unknown result
(`reconcile_before_retry`).

## What the gate stores

The ledger holds a keyed fingerprint of the arguments, not the arguments. The
operations database keeps the reported result of a side effect, so the API only
reports a fixed status (`ok`, `failed`, `not run`), never tool output. A call
that was cancelled, timed out or failed with an internal error is reported as
unknown; the gate refuses the same call again until an operator settles it:

```bash
docker compose exec gate cloakpipe operations list --state unknown --operations-db /data/operations.db
```

## Before `enforce`

- Watch until the findings are only calls you want refused.
- `queue_reply` and `push_to_crm` need a signed approval. The user's confirm
  click in the chat is not one: without an approval flow
  (`--approvals`, `--approver-key`) both are always refused.
- Remove `--mode shadow` from the gate, then set `TOOL_GATE_MODE=enforce`. With
  a shadow gate, `enforce` refuses every call.

## An outside agent on MCP

Someone who connects their own agent to `/mcp` can put a gate in between, with
no change to LeadEcho. [`mcp.manifest.yaml`](mcp.manifest.yaml) lets it read and
draft freely, and holds queued replies, CRM pushes, listener changes, word or
domain mutes, and `converted`/`lost` for a signed approval. The agent starts
this command as its MCP server, with `LEADECHO_AUTH="Bearer le_live_..."`:

```bash
cloakpipe mcp-proxy --upstream-url https://api.leadecho.app/mcp \
  --upstream-header 'Authorization: env:LEADECHO_AUTH' \
  --manifest mcp.manifest.yaml --task-context task-context.json \
  --operations-db operations.db --approvals approvals --approver-key approver.pub.json
```

## Tests

`.e2e/cloakpipe/run.sh` starts LeadEcho on a throwaway Debian machine with
made-up data and checks both setups against real gates, including a killed and
a hanging one. It installs packages and recreates the `leadecho_dev` database,
so do not run it on a machine you care about.
