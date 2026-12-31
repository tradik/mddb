"""The model. Replace the two functions of this file with your own.

What is here is no model: it marks every voxel from 300 HU on, so that the
connection can be tried out. Its result says nothing about a patient.
"""

from __future__ import annotations

from collections.abc import Callable

from contract import Model, Segmentation, Structure, Volume

# YOUR MODEL: change the version with every change that changes results. MDDB
# keeps the masks of each version apart and never compares vectors of two.
MODEL = Model(id="threshold-example", version="1")

DENSE_HU = 300
DENSE = 1


def load() -> None:
    """Called once at the start, before the first job.

    YOUR MODEL: read the weights here.
    """


def structures() -> list[str]:
    """The names of everything the model can find.

    YOUR MODEL: names such as "liver" or "kidney_left" are stored as that organ;
    docs/DICOM.md has the list. Any other name is kept as you write it.
    """
    return ["dense"]


# The length of the vectors below; 0 when the model gives none.
EMBEDDING_DIMENSION = 3


def segment(volume: Volume, progress: Callable[[float], None]) -> Segmentation:
    """Label the voxels of a volume.

    volume.values holds the HU slice by slice and row by row; volume.grid says how
    large a voxel is and how the axes lie. Return one byte for each voxel, in the
    same order and on the same grid: if your model works at another resolution,
    bring its labels back to this one.

    Call progress with 0 to 1 now and then. It ends the job when MDDB has
    cancelled it.

    YOUR MODEL: run it here.
    """
    per_slice = volume.grid["rows"] * volume.grid["columns"]
    labels = bytearray()
    count = total = 0
    for start in range(0, len(volume.values), per_slice):
        progress(start / len(volume.values))
        for hu in volume.values[start : start + per_slice]:
            dense = hu >= DENSE_HU
            labels.append(DENSE if dense else 0)
            if dense:
                count += 1
                total += hu
    if count == 0:
        return Segmentation(labels=bytes(labels))
    # A vector describes the structure as a whole. Leave it out if your model has
    # none; Segmentation.patches takes vectors of single places.
    vector = [count / len(labels), total / count / 1000, 1.0]
    return Segmentation(labels=bytes(labels), structures=[Structure(DENSE, "dense", vector=vector)])
