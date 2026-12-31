"""The messages between MDDB and the service, version 1 of the contract.

A volume arrives as gzip: a line of JSON, then the HU as 16-bit integers, little
endian. The result goes back as gzip: a line of JSON, one byte for each voxel, and
the vectors as 32-bit floats. docs/DICOM-API.md describes both.
"""

from __future__ import annotations

import gzip
import json
import struct
import sys
from array import array
from dataclasses import dataclass, field
from typing import BinaryIO

CONTRACT_VERSION = 1
MAX_LINE_BYTES = 1 << 20
MAX_VOXELS = 1 << 30


class BadRequest(ValueError):
    """The request breaks the contract."""


@dataclass(frozen=True)
class Model:
    id: str
    version: str


@dataclass
class Volume:
    job_id: str
    grid: dict  # slices, rows, columns, originMm, columnStepMm, rowStepMm, sliceStepMm
    values: array


@dataclass
class Structure:
    label: int  # 1 to 255
    name: str
    confidence: float | None = None
    vector: list[float] | None = None


@dataclass
class Patches:
    """Vectors of places on a grid along the axes of the patient, in mm."""

    origin_mm: list[float]  # the centre of the place 0, 0, 0
    step_mm: float
    size_mm: float  # the side of the cube a vector describes
    dimensions: list[int]  # along x, y, z
    vectors: dict[tuple[int, int, int], list[float]] = field(default_factory=dict)


@dataclass
class Segmentation:
    labels: bytes
    structures: list[Structure] = field(default_factory=list)
    patches: Patches | None = None


def read_volume(body: BinaryIO) -> Volume:
    """Read a request. It never unpacks more than the grid needs."""
    try:
        with gzip.GzipFile(fileobj=body) as unpacked:
            line = unpacked.readline(MAX_LINE_BYTES)
            head = json.loads(line)
            if head["contractVersion"] != CONTRACT_VERSION or head["unit"] != "HU" or head["dataType"] != "int16":
                raise BadRequest("another version of the contract")
            grid, job_id = head["grid"], head["jobId"]
            sides = [grid[name] for name in ("slices", "rows", "columns")]
            if not isinstance(job_id, str) or any(type(n) is not int or n < 1 for n in sides):
                raise BadRequest("the first line is not as expected")
            voxels = sides[0] * sides[1] * sides[2]
            if voxels > MAX_VOXELS:
                raise BadRequest("the volume is too large")
            data = unpacked.read(2 * voxels)
            if unpacked.read(1):  # this also checks the sum at the end
                raise BadRequest("the volume is longer than its grid")
    except (OSError, EOFError, KeyError, TypeError, json.JSONDecodeError, UnicodeDecodeError) as err:
        raise BadRequest("the volume cannot be read") from err
    if len(data) != 2 * voxels:
        raise BadRequest("the volume ends too early")
    values = array("h", data)
    if sys.byteorder == "big":
        values.byteswap()
    return Volume(job_id, grid, values)


def write_result(volume: Volume, model: Model, result: Segmentation, dimension: int) -> bytes:
    """Pack a result."""
    head: dict = {
        "contractVersion": CONTRACT_VERSION,
        "jobId": volume.job_id,
        "model": {"id": model.id, "version": model.version},
        "grid": volume.grid,
        "structures": [
            {"label": s.label, "name": s.name} | ({} if s.confidence is None else {"confidence": s.confidence})
            for s in result.structures
        ],
    }
    numbers = [bytes(result.labels)]
    with_vector = [s for s in result.structures if s.vector is not None]
    if dimension and (with_vector or result.patches):
        head["embeddings"] = {"dimension": dimension, "structures": [s.label for s in with_vector]}
        numbers += [_floats(s.vector, dimension) for s in with_vector]
        if p := result.patches:
            head["embeddings"]["patches"] = {
                "originMm": p.origin_mm, "stepMm": p.step_mm, "sizeMm": p.size_mm, "dimensions": p.dimensions, "count": len(p.vectors),
            }
            for place, vector in p.vectors.items():
                numbers += [struct.pack("<3H", *place), _floats(vector, dimension)]
    return gzip.compress(json.dumps(head).encode() + b"\n" + b"".join(numbers), compresslevel=1)


def _floats(vector: list[float], dimension: int) -> bytes:
    if len(vector) != dimension:
        raise ValueError(f"a vector must have {dimension} numbers")
    return struct.pack(f"<{dimension}f", *vector)
