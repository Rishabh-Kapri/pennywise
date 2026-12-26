"""Deterministic unavailable responses; never call real Gmail or AI providers.

Only /api/mcp reaches the real cipher: connected agents need no AI model.
"""
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import urllib.error
import urllib.request


class Handler(BaseHTTPRequestHandler):
    def respond(self):
        body = json.dumps({"error": "This integration is unavailable in the local demo."}).encode()
        self.send_response(503)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def forward(self):
        if self.path != "/api/mcp":
            return self.respond()
        body = self.rfile.read(int(self.headers.get("Content-Length") or 0))
        request = urllib.request.Request("http://cipher:5160/api/mcp", data=body or None, headers=dict(self.headers), method=self.command)
        try:
            answer = urllib.request.urlopen(request, timeout=30)
        except urllib.error.HTTPError as refused:
            answer = refused
        with answer:
            body = answer.read()
            self.send_response(answer.status)
            for name in ("Content-Type", "Content-Encoding", "WWW-Authenticate"):
                if value := answer.headers.get(name):
                    self.send_header(name, value)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    do_GET = forward
    do_POST = forward
    do_PUT = respond
    do_DELETE = respond
    do_PATCH = respond


# Threaded: Go opens spare connections, and one of those would block all others.
ThreadingHTTPServer(("0.0.0.0", 8080), Handler).serve_forever()
