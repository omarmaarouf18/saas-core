"""The API as the user check sees it, for hostcheck-local.sh.

usage: fake_api.py <port file> <mode file> <request log>
The mode file holds "ok", a list of <path part>:<status or "slow">, or
"app-check": refuse a request without the probe key.
"""

import json
import sys
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

PORT_FILE, MODE_FILE, LOG = sys.argv[1:]


class Handler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def do_GET(self):
        body = self.rfile.read(int(self.headers.get("Content-Length", 0)))
        signed_in = self.headers.get("Authorization") == "Bearer test.to-ken_1" or "token=test.to-ken_1" in self.path
        with open(LOG, "a") as f:
            f.write(f"{self.command} {self.path.split('?')[0]}\n")
        with open(MODE_FILE) as f:
            rules = f.read().strip()
        status, answer = 200, {}
        if self.headers.get("X-App-Version") != "999.0.0":
            status = 426
        elif rules == "app-check" and self.headers.get("X-App-Check-Probe") != "0123abcd":
            status = 403
        elif "/auth/login" in self.path:
            good = self.command == "POST" and json.loads(body) == {"email": "t@example.com", "password": "test-pass-word"}
            status, answer = (200, {"status": "success", "token": "test.to-ken_1"}) if good else (401, {})
        elif "/services" not in self.path and not signed_in:
            status = 401
        elif "/chat/ws" in self.path:
            status = 101 if self.headers.get("Upgrade") == "websocket" else 400
        for rule in rules.split():
            part, _, what = rule.partition(":")
            if what and part in self.path:
                if what == "slow":
                    time.sleep(0.6)
                elif what == "no-token":
                    answer = {"status": "success", "message": "OTP dispatched"}
                else:
                    status, answer = int(what), {}
        data = b"" if status == 101 else json.dumps(answer, separators=(",", ":")).encode()  # as Go writes it
        self.send_response(status)
        if status != 101:
            self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)
        if status == 101:
            self.wfile.flush()
            time.sleep(3)

    do_POST = do_GET

    def log_message(self, *args):
        pass


server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
with open(PORT_FILE, "w") as f:
    f.write(str(server.server_port))
server.serve_forever()
