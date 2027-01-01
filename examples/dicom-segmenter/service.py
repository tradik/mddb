"""A segmentation service for the DICOM module of MDDB.

    SEGMENTER_TOKEN=... python service.py

It listens on 127.0.0.1:8900. SEGMENTER_HOST and SEGMENTER_PORT change that. On any
address other than loopback it needs a certificate, in SEGMENTER_CERT_FILE and
SEGMENTER_KEY_FILE, and then speaks TLS.
"""

from __future__ import annotations

import hmac
import io
import ipaddress
import json
import logging
import os
import ssl
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

import model
from contract import CONTRACT_VERSION, BadRequest, Volume, read_volume, write_result
from jobs import Jobs

BLOCK = 1 << 16
JOB_PATH = "/v1/jobs/"


class Body(io.RawIOBase):
    """The body of a request. MDDB sends a volume with Transfer-Encoding: chunked."""

    def __init__(self, source: io.BufferedIOBase, length: int | None) -> None:
        self._source = source
        self._chunked = length is None
        self._left = length or 0
        self._ended = False

    def readable(self) -> bool:
        return True

    def readinto(self, buffer: memoryview) -> int:
        if self._left == 0 and self._chunked and not self._ended:
            self._left = self._next_chunk()
            self._ended = self._left == 0
        if self._left == 0:
            return 0
        data = self._source.read(min(len(buffer), self._left))
        if not data:
            raise EOFError("the body is cut off")
        buffer[: len(data)] = data
        self._left -= len(data)
        if self._left == 0 and self._chunked:
            self._source.readline(1024)  # the line end after a chunk
        return len(data)

    def _next_chunk(self) -> int:
        size = self._source.readline(1024).split(b";")[0].strip()
        try:
            return max(int(size, 16), 0)
        except ValueError as err:
            raise EOFError("the body is cut off") from err


class Handler(BaseHTTPRequestHandler):
    """The five calls of the contract."""

    server: "Service"
    timeout = 60

    def do_GET(self) -> None:
        if not self._allowed():
            return
        if self.path == "/v1/info":
            self._answer(200, {
                "contractVersion": CONTRACT_VERSION, "model": {"id": model.MODEL.id, "version": model.MODEL.version},
                "ready": not self.server.jobs.busy(), "structures": model.structures(), "embeddingDimension": model.EMBEDDING_DIMENSION,
            })
            return
        name, _, rest = self.path.removeprefix(JOB_PATH).partition("/")
        job = self.server.jobs.find(name) if self.path.startswith(JOB_PATH) and rest in ("", "result") else None
        if job is None:
            self._answer(404, {"error": "no such job"})
        elif rest == "":
            self._answer(200, {"state": job.state, "progress": job.progress})
        elif job.state == "done":
            self._send(200, "application/gzip", job.result)
        else:
            self._answer(409, {"error": "the job is not done"})

    def do_POST(self) -> None:
        body = io.BufferedReader(self._body(), BLOCK)
        status, answer = self._take(body)
        try:
            while body.read(BLOCK):  # an answer before the end of the body can get lost
                pass
        except (EOFError, OSError):
            return
        self._answer(status, answer)

    def do_DELETE(self) -> None:
        if self._allowed():
            self.server.jobs.drop(self.path.removeprefix(JOB_PATH))
            self._send(204, "", b"")

    def _take(self, body: io.BufferedReader) -> tuple[int, dict]:
        if not self._known():
            return 401, {"error": "wrong token"}
        if self.path != "/v1/jobs":
            return 404, {"error": "no such call"}
        if self.server.jobs.busy():
            return 503, {"error": "too many jobs are waiting"}
        try:
            volume = read_volume(body)
        except BadRequest as err:
            return 400, {"error": str(err)}
        if not self.server.jobs.add(volume):
            return 409, {"error": "there is a job of this name"}
        return 202, {"state": "queued"}

    def _body(self) -> Body:
        length = self.headers.get("Content-Length", "")
        chunked = self.headers.get("Transfer-Encoding", "").lower() == "chunked"
        if chunked:
            return Body(self.rfile, None)
        return Body(self.rfile, int(length) if length.isdecimal() else 0)

    def _known(self) -> bool:
        return hmac.compare_digest(self.headers.get("Authorization", "").encode(), f"Bearer {self.server.token}".encode())

    def _allowed(self) -> bool:
        if self._known():
            return True
        self._answer(401, {"error": "wrong token"})
        return False

    def _answer(self, status: int, answer: dict) -> None:
        self._send(status, "application/json", json.dumps(answer).encode())

    def _send(self, status: int, kind: str, data: bytes) -> None:
        self.send_response(status)
        if kind:
            self.send_header("Content-Type", kind)
            self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def log_message(self, format: str, *args: object) -> None:
        logging.info(format, *args)


def work(volume: Volume, progress) -> bytes:
    result = model.segment(volume, progress)
    return write_result(volume, model.MODEL, result, model.EMBEDDING_DIMENSION)


class Service(ThreadingHTTPServer):
    daemon_threads = True

    def __init__(self, address: tuple[str, int], token: str, certificate: str = "", key: str = "") -> None:
        if not token:
            raise SystemExit("set SEGMENTER_TOKEN, and MDDB_DICOM_SEGMENTER_TOKEN to the same value")
        if not certificate and not is_loopback(address[0]):
            raise SystemExit("set SEGMENTER_CERT_FILE and SEGMENTER_KEY_FILE to listen on an address other than loopback")
        super().__init__(address, Handler)
        self.token, self.jobs = token, Jobs(work)
        if certificate:
            context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
            context.minimum_version = ssl.TLSVersion.TLSv1_2
            context.load_cert_chain(certificate, key or None)
            self.socket = context.wrap_socket(self.socket, server_side=True)


def is_loopback(host: str) -> bool:
    """Whether host is a loopback address, which patient images do not leave."""
    try:
        return ipaddress.ip_address(host).is_loopback
    except ValueError:
        return host == "localhost"


def main() -> None:
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(message)s")
    address = os.environ.get("SEGMENTER_HOST", "127.0.0.1"), int(os.environ.get("SEGMENTER_PORT", "8900"))
    model.load()
    service = Service(
        address,
        os.environ.get("SEGMENTER_TOKEN", ""),
        os.environ.get("SEGMENTER_CERT_FILE", ""),
        os.environ.get("SEGMENTER_KEY_FILE", ""),
    )
    logging.info("listening on %s, port %d", *service.server_address[:2])
    try:
        service.serve_forever()
    except KeyboardInterrupt:
        service.server_close()


if __name__ == "__main__":
    main()
