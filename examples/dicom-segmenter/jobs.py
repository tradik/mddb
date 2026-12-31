"""The jobs of the service: one runs, a few wait, and none is kept for long."""

from __future__ import annotations

import logging
import queue
import threading
import time
from collections.abc import Callable
from dataclasses import dataclass, field

from contract import Volume

MAX_WAITING = 2
# A job nobody asks about is forgotten, so that no volume stays when MDDB is gone.
FORGET_SECONDS = 600


class Cancelled(Exception):
    """MDDB does not want the job any more."""


@dataclass
class Job:
    volume: Volume | None
    state: str = "queued"
    progress: float = 0.0
    result: bytes = b""
    asked: float = field(default_factory=time.monotonic)


class Jobs:
    """work turns a volume into a packed result; it runs in one thread."""

    def __init__(self, work: Callable[[Volume, Callable[[float], None]], bytes]) -> None:
        self._work = work
        self._jobs: dict[str, Job] = {}
        self._lock = threading.Lock()
        self._waiting: queue.Queue[str] = queue.Queue()
        threading.Thread(target=self._run, daemon=True).start()

    def busy(self) -> bool:
        with self._lock:
            self._forget()
            return sum(job.state == "queued" for job in self._jobs.values()) >= MAX_WAITING

    def add(self, volume: Volume) -> bool:
        """Take a job in; False when its name is taken."""
        with self._lock:
            if volume.job_id in self._jobs:
                return False
            self._jobs[volume.job_id] = Job(volume)
        self._waiting.put(volume.job_id)
        return True

    def find(self, job_id: str) -> Job | None:
        with self._lock:
            self._forget()
            job = self._jobs.get(job_id)
            if job:
                job.asked = time.monotonic()
            return job

    def drop(self, job_id: str) -> None:
        """Forget a job. One that runs ends at its next report of progress."""
        with self._lock:
            self._jobs.pop(job_id, None)

    def _forget(self) -> None:
        late = time.monotonic() - FORGET_SECONDS
        for job_id in [name for name, job in self._jobs.items() if job.asked < late]:
            del self._jobs[job_id]

    def _run(self) -> None:
        while True:
            self._one(self._waiting.get())

    def _one(self, job_id: str) -> None:
        with self._lock:
            job = self._jobs.get(job_id)
            if job is None:
                return
            job.state, volume, job.volume = "running", job.volume, None

        def progress(share: float) -> None:
            with self._lock:
                self._forget()
                if job_id not in self._jobs:
                    raise Cancelled
                job.progress = min(max(share, 0.0), 1.0)

        try:
            result = self._work(volume, progress)
        except Cancelled:
            return
        except Exception:  # whatever a model raises: the next job must run
            logging.exception("a job failed")
            job.state = "failed"
            return
        job.result, job.state = result, "done"
