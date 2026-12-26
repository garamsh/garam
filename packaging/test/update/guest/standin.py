"""The stand-in of a model's provider: it numbers its words, one a second."""

import http.server
import json
import re
import ssl
import time


class Model(http.server.BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, *_):
        pass

    def do_POST(self):
        body = json.loads(self.rfile.read(int(self.headers.get("Content-Length", 0))))
        key = self.headers.get("x-api-key", "") + self.headers.get("authorization", "")
        words = int((re.findall(r"say (\d+)", json.dumps(body)) or ["1"])[-1])
        print("say", words, "key" if "a-key-of-no-account" in key else "NO KEY", flush=True)
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.send_header("Transfer-Encoding", "chunked")
        self.end_headers()
        message = {"id": "msg_1", "type": "message", "role": "assistant", "content": []}
        message |= {"model": body.get("model"), "usage": {"input_tokens": 5, "output_tokens": 1}}
        self.event("message_start", message=message)
        self.event("content_block_start", index=0, content_block={"type": "text", "text": ""})
        for i in range(1, words + 1):
            self.event("content_block_delta", index=0, delta={"type": "text_delta", "text": f"word-{i} "})
            if words > 1:
                time.sleep(1)
        self.event("content_block_stop", index=0)
        self.event("message_delta", delta={"stop_reason": "end_turn"}, usage={"output_tokens": words})
        self.event("message_stop")
        self.wfile.write(b"0\r\n\r\n")

    def event(self, kind, **said):
        said["type"] = kind
        line = f"event: {kind}\ndata: {json.dumps(said)}\n\n".encode()
        self.wfile.write(b"%x\r\n%s\r\n" % (len(line), line))
        self.wfile.flush()


server = http.server.ThreadingHTTPServer(("11.9.0.2", 443), Model)
tls = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
tls.load_cert_chain("/opt/model/cert.pem", "/opt/model/key.pem")
server.socket = tls.wrap_socket(server.socket, server_side=True)
server.serve_forever()
