
#!/usr/bin/env python3
"""Local relay: LightVela skill -> POST /cmd -> plugin long-polls /poll -> POST /result.
Stdlib only. Run:  python relay.py [port]   (token via env BRIDGE_TOKEN)"""
import json, os, queue, sys, threading, time, uuid
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

TOKEN = os.environ.get("BRIDGE_TOKEN", "")
PORT = int(sys.argv[1]) if len(sys.argv) > 1 else 8765
cmd_q = queue.Queue()
results = {}
lock = threading.Lock()

class H(BaseHTTPRequestHandler):
    def log_message(self, *a): pass
    def _send(self, code, obj=None):
        body = json.dumps(obj).encode() if obj is not None else b""
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        try: self.wfile.write(body)
        except (ConnectionAbortedError, BrokenPipeError): pass
    def _auth(self):
        return TOKEN and self.headers.get("X-Token") == TOKEN
    def do_GET(self):
        if self.path == "/health": return self._send(200, {"ok": True})
        if self.path != "/poll": return self._send(404)
        if not self._auth(): return self._send(401, {"error": "bad token"})
        try: cmd = cmd_q.get(timeout=25)
        except queue.Empty: return self._send(204)
        self._send(200, cmd)
    def do_POST(self):
        if not self._auth(): return self._send(401, {"error": "bad token"})
        n = int(self.headers.get("Content-Length") or 0)
        data = json.loads(self.rfile.read(n) or b"{}")
        if self.path == "/result":
            with lock: results[data.get("id")] = data
            return self._send(200, {"ok": True})
        if self.path == "/cmd":
            cid = uuid.uuid4().hex
            cmd_q.put({"id": cid, "action": data.get("action"),
                       "params": data.get("params") or {}})
            deadline = time.time() + min(float(data.get("timeout", 60)), 300)
            while time.time() < deadline:
                with lock:
                    if cid in results: return self._send(200, results.pop(cid))
                time.sleep(0.2)
            return self._send(504, {"ok": False, "error": "plugin timeout (offline?)"})
        self._send(404)

if __name__ == "__main__":
    if not TOKEN:
        sys.exit("Set BRIDGE_TOKEN first, e.g.  BRIDGE_TOKEN=your-random-token python relay.py")
    print(f"relay on http://127.0.0.1:{PORT}  (expose via tunnel for LightVela)")
    ThreadingHTTPServer(("127.0.0.1", PORT), H).serve_forever()
