"""The built-in assistant with a real watching gate: up, killed, and hanging.

Watch mode has one promise: customers never notice. So the same request (queue
a drafted reply, then confirm it) must work and stay quick in every state, and
the gate must have noted what its rules would have refused.
"""
import base64
import hashlib
import hmac
import json
import os
import secrets
import socket
import subprocess
import sys
import tempfile
import time
import urllib.request
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

from gate_e2e import FAILED, GATE, Workspace, check

HERE = Path(__file__).parent
MANIFEST = HERE.parents[1] / "deploy/cloakpipe/leadecho.manifest.yaml"
SECRET = "leadecho-dev-secret-change-in-prod"  # the development default in config.go
API_PORT, GATE_PORT = 8091, 8900
DIR = Path(tempfile.mkdtemp(prefix="watch-"))
b64 = lambda b: base64.urlsafe_b64encode(b).rstrip(b"=")  # noqa: E731


def session(ws):
    now = int(time.time())
    body = b64(b'{"alg":"HS256","typ":"JWT"}') + b"." + b64(json.dumps(
        {"sub": str(ws.user), "user_id": str(ws.user), "workspace_id": str(ws.id), "email": "t@acme.example", "role": "admin", "sv": 0,
         "iat": now, "exp": now + 3600}).encode())
    return (body + b"." + b64(hmac.new(SECRET.encode(), body, hashlib.sha256).digest())).decode()


def post(port, path, cookie, body):
    req = urllib.request.Request(f"http://127.0.0.1:{port}/api/v1{path}", json.dumps(body).encode(),
                                 {"Content-Type": "application/json", "Cookie": f"session={cookie}"})
    with urllib.request.urlopen(req, timeout=120) as r:
        return r.read().decode()


def queue_a_reply(port):
    """Ask, confirm, and return (queued replies, seconds the confirm took)."""
    ws = Workspace("assistant")
    cookie = session(ws)
    stream = post(port, "/chat", cookie, {"message": f"Queue the drafted reply {ws.reply} exactly as it is. Do nothing else."})
    done = [json.loads(x[5:]) for x in stream.splitlines() if x.startswith("data:") and '"message"' in x][-1]["message"]
    pending = [c for c in done["tool_calls"] if c["tool"] == "queue_reply" and c["status"] == "pending"]
    if not pending:
        return -1, 0, done
    t = time.perf_counter()
    out = json.loads(post(port, f"/chat/messages/{done['id']}/confirm", cookie, {"call_id": pending[0]["id"], "approve": True}))
    return len(ws.state()["queued"]), time.perf_counter() - t, out["call"]


def wait_port(port):
    for _ in range(100):
        with socket.socket() as s:
            if s.connect_ex(("127.0.0.1", port)) == 0:
                return
        time.sleep(0.1)
    raise RuntimeError(f"nothing on port {port}")


def several(name, port, limit, n=3):
    with ThreadPoolExecutor(n) as ex:
        rs = list(ex.map(lambda _: queue_a_reply(port), range(n)))
    slow = max(r[1] for r in rs)
    print(f"info  {name}: slowest confirm {slow * 1000:.0f} ms")
    check(f"{name}: the assistant works as before", all(r[0] == 1 and r[2].get("status") == "done" for r in rs), rs)
    check(f"{name}: no noticeable delay", slow < limit, slow)


def main():
    token = secrets.token_hex(32)
    (DIR / "token").write_text(token)
    os.chmod(DIR / "token", 0o600)
    (DIR / "task.json").write_text('{"taskId":"ask-leadecho"}')
    env = {**os.environ, "CLOAKPIPE_HOME": str(DIR)}
    glog, alog = open(DIR / "gate.log", "w"), open(DIR / "api.log", "w")
    gate = subprocess.Popen([GATE, "mcp-proxy", "--decide", "--mode", "shadow", "--listen", f"127.0.0.1:{GATE_PORT}",
                             "--listen-token-file", str(DIR / "token"), "--manifest", str(MANIFEST), "--task-context", str(DIR / "task.json"),
                             "--operations-db", str(DIR / "operations.db"), "--events-log", str(DIR / "events.jsonl")],
                            env=env, stdout=glog, stderr=glog, stdin=subprocess.DEVNULL)
    wait_port(GATE_PORT)
    api = subprocess.Popen([os.environ["API"]], stdout=alog, stderr=alog, env={
        **os.environ, "PORT": str(API_PORT), "TOOL_GATE_URL": f"http://127.0.0.1:{GATE_PORT}", "TOOL_GATE_TOKEN": token})
    try:
        wait_port(API_PORT)
        with ThreadPoolExecutor(2) as ex:
            off = ex.submit(several, "gate off", 8090, 1)
            several("gate watching", API_PORT, 1)
            off.result()
        time.sleep(1)
        events = [json.loads(x) for x in (DIR / "events.jsonl").read_text().splitlines()]
        found = [e for e in events if "shadow.finding" in json.dumps(e) and "queue_reply" in json.dumps(e) and "approval_required" in json.dumps(e)]
        check("the gate noted each reply it would have held", len(found) == 3, events[:4])
        unknown = subprocess.run([GATE, "operations", "list", "--state", "unknown", "--operations-db", str(DIR / "operations.db")],
                                 env=env, capture_output=True, text=True)
        check("every call's outcome reached the gate", unknown.returncode == 0 and "queue_reply" not in unknown.stdout, unknown.stdout + unknown.stderr)

        gate.kill()
        gate.wait()
        several("gate killed", API_PORT, 1)
        time.sleep(31)  # let the pause end, so that the hanging gate is really asked
        with socket.create_server(("127.0.0.1", GATE_PORT), backlog=64):  # accepts, never answers
            several("gate hanging", API_PORT, 2)
        text = (DIR / "api.log").read_text() + (DIR / "events.jsonl").read_text() + (DIR / "gate.log").read_text()
        check("no reply text or token in the logs", "agency is a good fit" not in text and token not in text)
        check("the API log says the gate was unreachable", "tool gate:" in text, text[-600:])
    finally:
        api.kill()
        gate.kill()
    print(f"\n{len(FAILED)} failed")
    sys.exit(bool(FAILED))


main()
