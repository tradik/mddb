"""Tests of the example: python -m unittest."""

import gzip
import http.client
import io
import json
import os
import shutil
import ssl
import subprocess
import tempfile
import struct
import threading
import time
import unittest
from unittest import mock

import contract
import jobs
import model
import service

GRID = {
    "slices": 2, "rows": 2, "columns": 3, "originMm": [0, 0, 0],
    "columnStepMm": [1, 0, 0], "rowStepMm": [0, 1, 0], "sliceStepMm": [0, 0, 2],
}
VALUES = [-1000, 40, 300, 299, 500, 0, 0, 0, 0, 0, 0, 1000]


def packed(values=VALUES, **change) -> bytes:
    head = {"contractVersion": 1, "jobId": "a1", "unit": "HU", "dataType": "int16", "grid": GRID} | change
    return gzip.compress(json.dumps(head).encode() + b"\n" + struct.pack(f"<{len(values)}h", *values))


def unpack(result: bytes) -> tuple[dict, bytes]:
    line, _, numbers = gzip.decompress(result).partition(b"\n")
    return json.loads(line), numbers


def wait(ready) -> None:
    for _ in range(1000):
        if ready():
            return
        time.sleep(0.005)
    raise AssertionError("it did not happen")


class ContractTest(unittest.TestCase):
    def test_a_volume(self):
        volume = contract.read_volume(io.BytesIO(packed()))
        self.assertEqual((volume.job_id, volume.grid, list(volume.values)), ("a1", GRID, VALUES))

    def test_the_other_byte_order(self):
        with mock.patch.object(contract.sys, "byteorder", "big"):
            self.assertEqual(contract.read_volume(io.BytesIO(packed())).values[2], 0x2C01)

    def test_broken_volumes(self):
        for name, data in {
            "no gzip": b"words",
            "no json": gzip.compress(b"words\n"),
            "no object": gzip.compress(b"[]\n"),
            "nothing": b"",
            "another version": packed(contractVersion=2),
            "another unit": packed(unit="raw"),
            "no size": packed(grid={}),
            "a negative size": packed(grid=GRID | {"rows": -1}),
            "too large": packed(grid=GRID | {"rows": 1 << 40}),
            "too short": packed(values=VALUES[1:]),
            "too long": packed(values=[*VALUES, 1]),
            "cut off": packed()[:-9],
            "no name": packed(jobId=7),
        }.items():
            with self.subTest(name), self.assertRaises(contract.BadRequest):
                contract.read_volume(io.BytesIO(data))

    def test_a_result(self):
        volume = contract.read_volume(io.BytesIO(packed()))
        result = contract.Segmentation(
            labels=bytes(12),
            structures=[contract.Structure(1, "liver", 0.5, [1, 2]), contract.Structure(2, "bone")],
            patches=contract.Patches([1, 2, 3], 8, 16, [4, 1, 1], {(3, 0, 0): [5, 6]}),
        )
        head, numbers = unpack(contract.write_result(volume, contract.Model("m", "1"), result, 2))
        self.assertEqual(head["structures"], [{"label": 1, "name": "liver", "confidence": 0.5}, {"label": 2, "name": "bone"}])
        self.assertEqual(head["embeddings"]["structures"], [1])
        self.assertEqual(head["embeddings"]["patches"]["count"], 1)
        self.assertEqual(numbers[12:], struct.pack("<2f3H2f", 1, 2, 3, 0, 0, 5, 6))
        head, numbers = unpack(contract.write_result(volume, contract.Model("m", "1"), result, 0))
        self.assertNotIn("embeddings", head)
        self.assertEqual(len(numbers), 12)
        with self.assertRaises(ValueError):
            contract.write_result(volume, contract.Model("m", "1"), result, 3)

    def test_the_model(self):
        volume = contract.read_volume(io.BytesIO(packed()))
        steps = []
        found = model.segment(volume, steps.append)
        self.assertEqual((list(found.labels), steps), ([0, 0, 1, 0, 1, 0, 0, 0, 0, 0, 0, 1], [0, 0.5]))
        self.assertEqual(found.structures[0].vector, [0.25, 0.6, 1.0])
        volume.values = contract.array("h", [0] * 12)
        self.assertEqual(model.segment(volume, steps.append).structures, [])


class JobsTest(unittest.TestCase):
    def volume(self, name):
        return contract.Volume(name, GRID, contract.array("h"))

    def test_states(self):
        go, asked = threading.Event(), threading.Event()

        def work(volume, progress):
            if volume.job_id == "fails":
                raise RuntimeError("no memory")
            progress(0.5)
            asked.set()
            go.wait(5)
            progress(2)
            return b"result"

        todo = jobs.Jobs(work)
        self.assertTrue(todo.add(self.volume("dropped")))
        self.assertTrue(asked.wait(5))
        self.assertEqual(todo.find("dropped").progress, 0.5)
        self.assertFalse(todo.add(self.volume("dropped")))
        for name in ("never", "fails"):
            todo.add(self.volume(name))
        self.assertTrue(todo.busy())
        todo.drop("dropped")
        todo.drop("never")
        with self.assertLogs(level="ERROR"):
            go.set()
            wait(lambda: todo.find("fails").state == "failed")
        todo.add(self.volume("works"))
        wait(lambda: todo.find("works").state == "done")
        self.assertEqual((todo.find("works").result, todo.find("works").progress, todo.find("works").volume), (b"result", 1, None))
        with mock.patch.object(jobs, "FORGET_SECONDS", -1):
            self.assertIsNone(todo.find("works"))


class ServiceTest(unittest.TestCase):
    def setUp(self):
        self.service = service.Service(("127.0.0.1", 0), "word")
        threading.Thread(target=self.service.serve_forever, daemon=True).start()
        self.addCleanup(self.service.server_close)
        self.addCleanup(self.service.shutdown)

    def call(self, method, path, body=None, token="word", chunked=False):
        connection = http.client.HTTPConnection(*self.service.server_address, timeout=10)
        self.addCleanup(connection.close)
        connection.request(method, path, body, {"Authorization": f"Bearer {token}"}, encode_chunked=chunked)
        answer = connection.getresponse()
        data = answer.read()
        return answer.status, json.loads(data) if answer.getheader("Content-Type") == "application/json" else data

    def test_a_job(self):
        status, info = self.call("GET", "/v1/info")
        self.assertEqual((status, info["contractVersion"], info["ready"], info["structures"]), (200, 1, True, ["dense"]))
        data = packed()
        self.assertEqual(self.call("POST", "/v1/jobs", iter([data[:20], data[20:]]), chunked=True)[0], 202)
        self.assertEqual(self.call("POST", "/v1/jobs", data)[0], 409)
        wait(lambda: self.call("GET", "/v1/jobs/a1")[1]["state"] == "done")
        status, result = self.call("GET", "/v1/jobs/a1/result")
        head, numbers = unpack(result)
        self.assertEqual((status, head["jobId"], head["grid"], sum(numbers[:12])), (200, "a1", GRID, 3))
        self.assertEqual(self.call("DELETE", "/v1/jobs/a1")[0], 204)
        self.assertEqual(self.call("GET", "/v1/jobs/a1")[0], 404)

    def test_refusals(self):
        for method in ("GET", "POST", "DELETE"):
            self.assertEqual(self.call(method, "/v1/jobs", b"" if method == "POST" else None, token="other")[0], 401)
        self.assertEqual(self.call("GET", "/v2/info")[0], 404)
        self.assertEqual(self.call("GET", "/v1/jobs/a1/other")[0], 404)
        self.assertEqual(self.call("POST", "/v2/jobs", packed())[0], 404)
        self.assertEqual(self.call("POST", "/v1/jobs", b"words")[0], 400)
        with mock.patch.object(self.service.jobs, "busy", return_value=True):
            self.assertEqual(self.call("POST", "/v1/jobs", packed())[0], 503)
        self.service.jobs._jobs["slow"] = jobs.Job(None)
        self.assertEqual(self.call("GET", "/v1/jobs/slow/result")[0], 409)

    def test_bodies_that_end_early(self):
        for length, data in ((None, b"5\r\nab"), (None, b"words\r\n"), (7, b"ab")):
            with self.subTest(data), self.assertRaises(EOFError):
                io.BufferedReader(service.Body(io.BytesIO(data), length)).read()
        with mock.patch.object(service, "read_volume", return_value=contract.Volume("cut", GRID, contract.array("h"))):
            connection = http.client.HTTPConnection(*self.service.server_address, timeout=10)
            self.addCleanup(connection.close)
            connection.putrequest("POST", "/v1/jobs")
            connection.putheader("Authorization", "Bearer word")
            connection.putheader("Transfer-Encoding", "chunked")
            connection.endheaders(b"words\r\n")
            with self.assertRaises(http.client.HTTPException):
                connection.getresponse()

    def test_the_start(self):
        with self.assertRaises(SystemExit):
            service.Service(("127.0.0.1", 0), "")
        with self.assertRaises(SystemExit):  # patient images do not cross a network in clear text
            service.Service(("0.0.0.0", 0), "word")
        self.assertEqual([service.is_loopback(h) for h in ("localhost", "::1", "example.org")], [True, True, False])

    def test_tls(self):
        openssl = shutil.which("openssl")
        if not openssl:
            self.skipTest("no openssl to make a certificate")
        with tempfile.TemporaryDirectory() as folder:
            certificate, key = os.path.join(folder, "cert.pem"), os.path.join(folder, "key.pem")
            subprocess.run(
                [openssl, "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "1", "-subj", "/CN=localhost",
                 "-addext", "subjectAltName=IP:127.0.0.1", "-keyout", key, "-out", certificate],
                check=True, capture_output=True,
            )
            secure = service.Service(("127.0.0.1", 0), "word", certificate, key)
            threading.Thread(target=secure.serve_forever, daemon=True).start()
            self.addCleanup(secure.server_close)
            self.addCleanup(secure.shutdown)
            context = ssl.create_default_context(cafile=certificate)
            connection = http.client.HTTPSConnection(*secure.server_address, timeout=10, context=context)
            self.addCleanup(connection.close)
            connection.request("GET", "/v1/info", headers={"Authorization": "Bearer word"})
            self.assertEqual(connection.getresponse().status, 200)
        with (
            mock.patch.dict(os.environ, {"SEGMENTER_TOKEN": "word", "SEGMENTER_PORT": "0"}),
            mock.patch.object(service.Service, "serve_forever", side_effect=KeyboardInterrupt),
        ):
            service.main()


if __name__ == "__main__":
    unittest.main()
