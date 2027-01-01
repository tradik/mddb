---
title: "Medical Imaging API"
slug: "docs/dicom-api"
description: "REST and MCP reference of the MDDB dicom module: timeline, images in three planes, measurements, masks, comparison across dates, analyses of the spine, the aorta, the body, the abdominal wall, the bowel, the vessels, the appendix and the attachments of tendons, 3D surfaces and machine-written descriptions, with a request and an answer for each."
status: publish
---

# Medical Imaging API

Reference of the routes and MCP tools of the `dicom` module. How to switch it
on, import studies and read the results is in [DICOM.md](DICOM.md); every
field is in [openapi.yaml](/docs/api/openapi.yaml).

## Common rules

- `POST /v1/dicom/segment`, `POST /v1/dicom/organs`, `POST /v1/dicom/mask`, `POST /v1/dicom/mask/current`,
  `POST /v1/dicom/segmenter/run` and `/cancel`, `POST /v1/dicom/describe`,
  `POST /v1/dicom/explain`, `POST /v1/dicom/explain/approve` and the changes of
  [clinical events](#clinical-events) need `write` on the collection, and the other routes
  need `read`. The [analyses of a whole series](#post-v1dicomspine) need `write` only to store masks,
  and the [comparison of explanations](#post-v1dicomhypotheses) only to store a calculation.
- A series is named by its key, `dicom/{studyUid}/{seriesUid}`, as the timeline
  returns it.
- Slices, rows and columns count from 0. A range `{"start": 100, "end": 140}`
  includes 100 and leaves out 140.
- Answers carry `Cache-Control: no-store`.
- Requests count towards the limit on heavy queries,
  `MDDB_SEARCH_MAX_CONCURRENT`, until their answer is ready to be sent.
  `/v1/dicom/segment`, `/v1/dicom/organs`, `/v1/dicom/review` and the [analyses of a whole series](#post-v1dicomspine)
  have [limits of their own](DICOM.md#large-series) instead,
  and so have [`/v1/dicom/describe`](#post-v1dicomdescribe),
  [`/v1/dicom/explain`](#post-v1dicomexplain), [`/v1/dicom/report`](#get-v1dicomreport)
  and [`/v1/dicom/hypotheses`](#post-v1dicomhypotheses).
- The server closes the connection when a client takes more than 30 seconds
  for 256 KiB of an answer. Surfaces have [further limits](#large-surfaces).

| Status | Reason |
|---|---|
| `400` | A parameter is missing or wrong, or a slice or box lies beyond the series |
| `401` | No valid credentials |
| `403` | No permission, or a server without authentication |
| `404` | No such series or mask, or the module is off (`{"error":"feature disabled","feature":"dicom"}`) |
| `409` | The series or the mask cannot be used: the import is not finished, there are no stored pixels, the values are not calibrated, or the series changed after the mask was made. The message says which |
| `429` | Rate limit. `Retry-After` gives the seconds to wait |
| `500` | The stored pixels or the stored mask are [damaged](DICOM.md#damaged-pixels) |
| `503` | Too many heavy queries at once. `Retry-After` gives the seconds to wait |

Errors are JSON: `{"error": "this series has no stored pixels"}`. Statuses that
only one route gives are listed with that route.

## GET /v1/dicom/collections

The collections that hold imaging studies and that the caller may read, in order
of name. Any signed-in user may ask; a collection the caller may not read is
left out, and without any the answer is `[]`.

```bash
curl -s http://localhost:11023/v1/dicom/collections -H "Authorization: Bearer $TOKEN"
```

```json
[{ "name": "imaging", "studies": 12, "canWrite": true }]
```

`canWrite` is false when the caller may only read, when the collection is
read-only, and on a read-only server.

## GET /v1/dicom/timeline

The studies of one subject, oldest first, with their series, findings, masks
and descriptions.

| Parameter | Meaning |
|---|---|
| `collection`, `subjectId` | Required |
| `bodyPart` | Only studies of this body part, as stored |
| `modality` | Only this modality, for example `CT` or `DX` |

```bash
curl -s 'http://localhost:11023/v1/dicom/timeline?collection=imaging&subjectId=SUBJ-001&bodyPart=CHEST' \
  -H "Authorization: Bearer $TOKEN"
```

```json
{
  "collection": "imaging",
  "subjectId": "SUBJ-001",
  "total": 1,
  "truncated": false,
  "studies": [
    {
      "key": "dicom/2.25.1001",
      "studyInstanceUid": "2.25.1001",
      "studyDate": "2025-01-10",
      "modality": "CT",
      "bodyPart": "CHEST",
      "series": [
        {
          "key": "dicom/2.25.1001/2.25.2001",
          "seriesInstanceUid": "2.25.2001",
          "modality": "CT",
          "bodyPart": "CHEST",
          "frameOfReferenceUid": "2.25.3001",
          "sliceCount": 300,
          "sliceThickness": 1,
          "pixelSpacing": [0.8, 0.8],
          "coverageMm": 300,
          "orientation": [1, 0, 0, 0, 1, 0],
          "kernel": "K40",
          "kvp": 120,
          "contrast": "no",
          "burnedIn": "unknown",
          "recognizable": "unknown",
          "calibrated": true,
          "geometryIssues": [],
          "hasPixels": true,
          "importState": "complete",
          "findings": [
            {
              "key": "dicom/2.25.1001/2.25.2001/findings/slice-120",
              "sliceIndex": 120,
              "source": "agent",
              "reviewStatus": "candidate",
              "text": "Values in slice 120 differ from the slices around it."
            }
          ],
          "masks": [
            {
              "key": "dicom/2.25.1001/2.25.2001/masks/trachea",
              "label": "Trachea",
              "method": "regionGrow",
              "voxelCount": 62500,
              "volumeMm3": 40000,
              "meanHu": -985.2,
              "reviewStatus": "candidate",
              "huMin": -1024,
              "huMax": -900,
              "openingRadius": 1,
              "stale": false
            }
          ],
          "descriptions": []
        }
      ]
    }
  ]
}
```

At most 500 studies are returned. With more, `truncated` is `true`, `total`
gives their number, and the oldest are left out. An unknown subject gives an
empty list.

`huMin`, `huMax` and `openingRadius` are absent for an imported mask. A mask
with `stale: true` was made before slices of the series changed and has to be
made again. `organ`, `located: "automatic"` and `confidence` are
set for an organ [the server found](DICOM.md#finding-an-organ), with
`incomplete: true` when the scan ends inside it. `sizeMm` is the extent of the
mask along the columns, rows and slices. `focus` describes a
[dense focus](DICOM.md#extracting-a-dense-focus) stored as a mask. `source` says where a mask
comes from: `builtin` for the rules of the server, `seeds`, `imported`, or `segmenter` for a
[segmentation model](DICOM.md#using-a-segmentation-model), which adds `model` and `structure`.
`current: false` marks an outline that [another one stands in for](DICOM.md#which-outline-counts),
and `currentSince` is the time a person chose one. A study has
`patientSex`, `patientAgeBand`, `patientWeightKg` and `patientHeightM` when they are
[stored](DICOM.md#facts-about-the-patient). `uncertainty` of a mask holds the
[errors](DICOM.md#measurement-error) of `volumeMm3`, `meanHu` and, for a dense
focus, `maxDiameterMm`.
`descriptions` holds objects like the answer of
[`/v1/dicom/describe`](#post-v1dicomdescribe), without `seriesKey` and `warning`,
oldest first.

## GET /v1/dicom/image

One slice, or a coronal or sagittal image through all slices, as an 8-bit grey
PNG.

| Parameter | Default | Meaning |
|---|---|---|
| `collection`, `key` | | Required |
| `plane` | `axial` | `axial` is the stored slice; `coronal` runs from side to side of the patient, `sagittal` from front to back |
| `index` | `0` | The image in that plane: the slice for `axial`, the row for `coronal`, the column for `sagittal`. Row and column are exchanged for a patient lying on the side |
| `center`, `width` | window of the series | Which values are drawn from black to white; give both or neither |
| `maxSize` | `1024` | Longest side in pixels, 16 to 2048. A smaller image is not enlarged |
| `mask` | | Key of a mask of this series. Its outline is drawn in white with a black edge |

```bash
curl -s 'http://localhost:11023/v1/dicom/image?collection=imaging&key=dicom/2.25.1001/2.25.2001&index=120&center=40&width=400' \
  -H "Authorization: Bearer $TOKEN" -D - -o slice.png
```

```text
HTTP/1.1 200 OK
Content-Type: image/png
X-Dicom-Plane: axial
X-Dicom-Index: 120
X-Dicom-Index-Count: 300
X-Dicom-Slice-Count: 300
X-Dicom-Rows: 512
X-Dicom-Columns: 512
X-Dicom-Window-Center: 40
X-Dicom-Window-Width: 400
X-Dicom-Unit: HU
X-Dicom-Slice-Position-Mm: -119.5
X-Dicom-Pixel-Width-Mm: 0.8
X-Dicom-Pixel-Height-Mm: 0.8
X-Dicom-Voxel-Origin: 0,0,120
X-Dicom-Voxel-Step-X: 1,0,0
X-Dicom-Voxel-Step-Y: 0,1,0
X-Dicom-Burned-In: unknown
X-Dicom-Recognizable: unknown
X-Dicom-Warning: The source does not say whether this image contains burned-in text, which may identify a person.
```

| Header | Meaning |
|---|---|
| `X-Dicom-Plane`, `X-Dicom-Index`, `X-Dicom-Index-Count` | The plane, the image shown and the number of images in this plane |
| `X-Dicom-Slice-Count`, `X-Dicom-Rows`, `X-Dicom-Columns` | Size of the stored series, whatever the plane |
| `X-Dicom-Window-Center`, `X-Dicom-Window-Width`, `X-Dicom-Unit` | The window used. The unit is empty for uncalibrated values |
| `X-Dicom-Slice-Position-Mm` | Place of an axial slice along the scan. Absent when the file gives none, and in the other planes |
| `X-Dicom-Pixel-Width-Mm`, `X-Dicom-Pixel-Height-Mm` | Size of a pixel of this PNG in the patient. Absent when the file gives none |
| `X-Dicom-Voxel-Origin`, `X-Dicom-Voxel-Step-X`, `X-Dicom-Voxel-Step-Y` | Column, row and slice of the top left pixel, and the steps to the next pixel to the right and below |
| `X-Dicom-Mask` | With `mask` only: `outline`, or `none` when the mask does not reach this image |
| `X-Dicom-Burned-In`, `X-Dicom-Recognizable` | `yes`, `no` or `unknown`: what is known about burned-in text in the slices the image shows, and about [a head or a face](DICOM.md#heads-and-faces) in the series |
| `X-Dicom-Warning` | One or two sentences to show with the picture. Absent when there is none |

The pixel in column x and line y of the PNG, both counted from 0, shows the
voxel `Origin` + x · `Step-X` + y · `Step-Y`. A whole number is the centre of a
voxel.

`MDDB_DICOM_BURNED_IN=allow` drops the warning about burned-in text. The route
returns the image in every case; `MDDB_DICOM_BURNED_IN` refuses images to MCP
clients only.

### Coronal and sagittal images

```bash
curl -s 'http://localhost:11023/v1/dicom/image?collection=imaging&key=dicom/2.25.1001/2.25.2001&plane=coronal&index=256' \
  -H "Authorization: Bearer $TOKEN" -o coronal.png
```

From left to right the image has the columns or the rows of the slices in the
order they are stored. The end of the scan nearer to the head is at the top.
Values between two voxels are interpolated linearly, and the pixels are square
in millimetres. An axial image is the slice as stored. The server does not turn
images to put the patient's right on the left; the `orientation` in the timeline
tells how the slices lie.

The first image of a series takes longer, because the server
[decodes the whole series](DICOM.md#coronal-and-sagittal-images) and keeps it in
memory for two minutes after the last use.

| Status | Reason |
|---|---|
| `400` | Another value of `plane`, or an `index` that the plane does not have |
| `409` | The series has only one slice, its slices are not axial, are unevenly spaced, missing, doubled or shifted as by a tilted scanner, its place in the patient is not known, or it takes more than 768 MiB decoded. The message says which |
| `429` | The user is already opening 2 series |
| `503` | The server is already decoding 4 series, or has no memory left for this one |

`Retry-After` is 2 seconds for the number of series and 10 for the memory.

## POST /v1/dicom/measure

Statistics of a series, or of the part given by `slices`, `box` and `mask`.

| Field | Meaning |
|---|---|
| `collection`, `key` | Required |
| `slices` | Range of slices; default all |
| `box` | `rows` and `columns` as ranges, in pixels of the source image; default all |
| `mask` | Key of a mask of this series: only its voxels are measured. `slices` and `box` narrow it further |
| `intervals` | Up to 32 value ranges to count, each `min <= value < max` |

Without `intervals`, a calibrated series is counted in the
[seven default ranges](DICOM.md#comparing-studies-over-time), the last of which
includes 3071. An uncalibrated series is counted in none.

```bash
curl -s -X POST http://localhost:11023/v1/dicom/measure \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{
    "collection": "imaging",
    "key": "dicom/2.25.1001/2.25.2001",
    "slices": {"start": 100, "end": 140},
    "box": {"rows": {"start": 200, "end": 260}, "columns": {"start": 180, "end": 240}},
    "intervals": [{"min": -20, "max": 100}]
  }'
```

The answer, with the histogram counts shortened:

```json
{
  "key": "dicom/2.25.1001/2.25.2001",
  "studyDate": "2025-01-10",
  "modality": "CT",
  "unit": "HU",
  "calibrated": true,
  "slices": {"start": 100, "end": 140},
  "box": {"rows": {"start": 200, "end": 260}, "columns": {"start": 180, "end": 240}},
  "voxels": 144000,
  "padding": 0,
  "voxelVolumeMm3": 0.64,
  "statistics": {
    "min": -80,
    "max": 120,
    "mean": 32.5,
    "stdDev": 18.2,
    "histogram": {"low": -80, "high": 121, "binWidth": 1, "counts": [2, 1, 4, "..."]},
    "percentiles": {"p1": -9, "p5": 4, "p25": 21, "p50": 33, "p75": 45, "p95": 61, "p99": 78}
  },
  "intervals": [
    {"min": -20, "max": 100, "voxels": 143280, "fraction": 0.995, "volumeMm3": 91699.2}
  ],
  "geometryIssues": []
}
```

- `padding` counts pixels that the file marks as outside the image. They are
  not part of `voxels`.
- The histogram has at most 256 bins. Percentiles are exact to one bin.
- With `mask`, the answer also has a `mask` object with `key`, `label`,
  `method`, `voxelCount`, `volumeMm3` and `reviewStatus` of the whole mask.
- `voxelVolumeMm3` and `volumeMm3` are absent when the size of a voxel is not
  known, as for an X-ray image. When `geometryIssues` holds `sliceGap`, the
  volumes are lower bounds.
- One request reads at most 536,870,912 values, for example 2048 slices of
  512 × 512. Slices are read whole, so a smaller box does not lower the count.

## POST /v1/dicom/compare

The values of one subject's series across dates. The rules are explained in
[Comparing studies over time](DICOM.md#comparing-studies-over-time).

| Field | Default | Meaning |
|---|---|---|
| `collection` | | Required |
| `subjectId`, `bodyPart`, `modality` | | Select one series per study; all three are needed |
| `series` | | Instead of the three: 2 to 64 series keys of one subject |
| `baseline` | first usable series | Series key or study date to compare with |
| `intervals` | the seven default ranges | Up to 32 value ranges |
| `regions` | | Per series: `key` with `slices` and `box`, to measure only that part |
| `label` | | Compare the masks with exactly this label. Not together with `regions` |
| `minChangePercent` | `20` | Change that makes a candidate while the history is short; above 0, at most 10000 |

```bash
curl -s -X POST http://localhost:11023/v1/dicom/compare \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{
    "collection": "imaging",
    "subjectId": "SUBJ-001",
    "bodyPart": "CHEST",
    "modality": "CT",
    "intervals": [{"min": -20, "max": 100}]
  }'
```

The answer holds a `summary` and one entry in `points` per series. Shortened to
the second date and one of its two values:

```json
{
  "summary": {
    "statement": "2 candidates for review; 2 of 2 points comparable, 0 shown without flags, 0 left out.",
    "points": 2,
    "comparable": 2,
    "flagSuppressed": 0,
    "leftOut": [],
    "valuesCompared": true,
    "baseline": {"studyDate": "2025-01-10", "seriesKey": "dicom/2.25.1001/2.25.2001"},
    "rules": {"minChangePercent": 20, "maxZ": 3.5, "minHistory": 4, "madFloorPercent": 1},
    "caveats": [
      "The studies are not aligned to each other: whole-series values are compared, not positions."
    ]
  },
  "points": [
    {
      "studyDate": "2025-07-09",
      "seriesKey": "dicom/2.25.1002/2.25.2002",
      "baseline": false,
      "status": "comparable",
      "statement": "Comparable with the baseline.",
      "comparability": [
        {
          "code": "frameOfReference",
          "outcome": "note",
          "reference": "2.25.3001",
          "value": "2.25.3002",
          "statement": "The series do not share a recorded frame of reference, so positions cannot be matched."
        }
      ],
      "checksPassed": ["modality", "bodyPart", "calibration", "sliceGaps", "kernel"],
      "measures": [
        {
          "measure": "fraction:-20..100",
          "kind": "fraction",
          "interval": {"min": -20, "max": 100},
          "value": 0.27,
          "previous": {
            "studyDate": "2025-01-10",
            "seriesKey": "dicom/2.25.1001/2.25.2001",
            "value": 0.2,
            "difference": 0.07,
            "percent": 35
          },
          "reviewCandidate": true,
          "basis": "threshold",
          "threshold": {"changePercent": 35, "limitPercent": 20},
          "statement": "The fraction of voxels in -20..100 HU changed by +35 % since 2025-01-10, more than the limit of 20 %. The history is too short for a statistical band. It is a candidate for review."
        }
      ]
    }
  ]
}
```

`summary.candidates` repeats every value with `reviewCandidate: true`, and
`fromBaseline` gives the change against the baseline in the form of `previous`.
Show `caveats` with the result.

| `status` of a point | Meaning |
|---|---|
| `comparable` | Compared in full |
| `flagSuppressed` | Values are shown without candidates |
| `leftOut` | Not compared; `comparability` says why |
| `technicalOnly` | X-ray: technical differences without numbers |

`basis` is `history` with a `band`, `threshold` with a `threshold`, or `none`.
When a check withheld a candidate, `suppressedBy` names it.

With `label`, the volume and the mean have an `uncertainty`, and so have
`previous` and `fromBaseline`, where `beyondMeasurementError` says whether the change
is larger. One that is not has `withinMeasurementError: true` and is no candidate.

With `label`, the measures of a point are `volumeMm3` (the volume of the mask),
`scalar:meanHu`, and one `fraction:` per range, relative to all voxels of the
mask. A series without a usable mask has a point without measures, and a
caveat says so. When a series has several masks with the label, the one with
the last key is used. The check `maskMethod` withholds candidates when the
masks were made in different ways
([Comparing one structure](DICOM.md#comparing-one-structure)).

With `label`, a point also has the following. They are absent where the masks
could not be laid on each other, and `caveats` says why.

| Field | Meaning |
|---|---|
| `registration` | How the mask was [laid on that of the baseline](#laying-an-organ-on-another-date) |
| `outline` | `dice`, the overlap of the two from 0 to 1, and `grown` and `shrunk`, each with `volumeMl`, `maxMm` and the largest `places` in the axes of the baseline |
| `focus` | For the mask of a [dense focus](DICOM.md#extracting-a-dense-focus): `sizeMm`, `maxDiameterMm`, `maxHu`, `coreHu`, and `displacementMm` from its place in the organ at the baseline, with `uncertainty` and `beyondMeasurementError` |

`409` is the answer when no series can be compared, when fewer than two series
have a usable mask with the label, or when the baseline has none.

A comparison by subject takes at most 64 studies; list the series of a longer
history. Studies without a finished import or stored pixels are skipped, and a
caveat gives their number. One request reads at most 2,147,483,648 voxels; a
series whose stored histogram already gives the exact counts is not read and
does not count.

## GET /v1/dicom/surface

A triangle surface around the voxels from `huMin` to `huMax`, both included, or
around a mask, as a binary glTF 2.0 file (GLB).

| Parameter | Default | Meaning |
|---|---|---|
| `collection`, `key` | | Required |
| `huMin`, `huMax` | | Whole numbers from -32768 to 32767. Required without `mask` |
| `mask` | | Key of a mask of this series, in place of `huMin` and `huMax` |
| `reference` | | With `mask`: key of a mask of the same organ and subject on another date. The surface is [moved onto it](#laying-an-organ-on-another-date) |
| `box` | whole volume | `sliceStart,sliceEnd,rowStart,rowEnd,columnStart,columnEnd` |
| `maxTriangles` | `300000` | 1000 to 1,000,000. Coarser samples are used to stay below it |

```bash
curl -s 'http://localhost:11023/v1/dicom/surface?collection=imaging&key=dicom/2.25.1001/2.25.2001&huMin=300&huMax=3071' \
  -H "Authorization: Bearer $TOKEN" -o surface.glb
```

The answer has the type `model/gltf-binary`. The file is in metres, in the
coordinates of the scanner, with the z axis towards the head. Slices are
sampled at no more than 256 × 256 points; for a mask, the box around it is
sampled at up to 512 points per side. Missing slices are left open. The
headers `X-Dicom-Recognizable` and `X-Dicom-Warning` say when the series
[shows a head or a face](DICOM.md#heads-and-faces). With `reference`,
`X-Dicom-Registration` and `X-Dicom-Transform` say how the surface was moved, as for
[`region`](#get-v1dicomregion), and `referenceMaskKey` in the file names the
reference. `asset.extras` in the file
describes the surface:

```json
{
  "units": "metres; 1 unit is 1000 mm",
  "axes": "patient frame of the scanner, right-handed: +x left, +y back, +z head",
  "alignment": "not aligned with other studies",
  "intervalMin": 300,
  "intervalMax": 3071,
  "seriesKey": "dicom/2.25.1001/2.25.2001",
  "studyDate": "2025-01-10",
  "frameOfReferenceUid": "2.25.3001",
  "recognizable": "unknown",
  "report": {
    "triangles": 4832,
    "vertices": 2416,
    "slicesUsed": 6,
    "inPlaneFactor": 1,
    "sliceFactor": 1,
    "triangleLimitActed": false,
    "meshVolumeMm3": 3367.9,
    "voxels": 2928,
    "voxelVolumeMm3": 3747.8,
    "areaMm2": 2459.8,
    "open": true
  }
}
```

The surface of a mask has `maskKey` and `maskLabel` in place of `intervalMin`
and `intervalMax`. `voxelVolumeMm3` is the volume of all voxels in the range or
the mask at full resolution, and `meshVolumeMm3` is what the triangles enclose.
`open` is `true` when the surface is cut at the edge of the volume, of the box
or of a gap, and the volumes are then lower bounds. When no voxel lies in the
range, the file is valid and holds no mesh.

`409` is the answer for a series that is uncalibrated, has fewer than two slice
positions, was scanned with a tilted gantry or lacks too many slices, and for a
surface that stays above `maxTriangles` at the coarsest sampling.

### Large surfaces

A file of 1 MiB or more has to be read at 128 KiB per second on average, with
30 seconds to spare, or the server closes the connection. A file of 24 MiB may
take 222 seconds.

The server sends 8 such files at the same time and answers `503` to further
requests. One user can receive 4 of them and gets `429` for the next.
`Retry-After` gives the seconds to wait.

## GET /v1/dicom/region

A box around a mask, 15 mm larger than it on every side, sampled in cubes of
equal size along the axes of the patient. With `reference`, a mask of the same
organ and subject on another date, the box is that of the reference, and the
series is sampled where the organ lies there. Regions of several studies with
the same `reference`, `spacing` and `size` then match sample by sample, so one
index shows the same place on every date.

| Parameter | Default | Meaning |
|---|---|---|
| `collection`, `key`, `mask` | | Required. `mask` is the key of a mask of this series |
| `reference` | | Key of a mask of the same organ and subject, whose box is used |
| `spacing` | `1` | Side of a sample in mm, 0.5 to 5 |
| `size` | `160` | Most samples along one side, 16 to 160. A longer box is sampled more coarsely |
| `content` | `hu` | `hu` for the values, `mask` for the mask itself |

```bash
curl -s 'http://localhost:11023/v1/dicom/region?collection=imaging&key=dicom/2.25.1003/2.25.2003&mask=dicom/2.25.1003/2.25.2003/masks/left-kidney' \
  -H "Authorization: Bearer $TOKEN" -D - -o region.raw
```

The body holds the samples along x (to the left of the patient) first, then y
(to the back), then z (to the head): signed 16-bit little-endian numbers in HU,
or one byte per sample for the mask, 1 inside it. A place outside the scan is
-1024.

| Header | Meaning |
|---|---|
| `X-Dicom-Dimensions` | Samples along x, y and z |
| `X-Dicom-Spacing-Mm` | Side of a sample as used |
| `X-Dicom-Origin-Mm` | Centre of the first sample in the axes of the reference |
| `X-Dicom-Registration` | JSON that says how the organ was [laid on the reference](#laying-an-organ-on-another-date) |
| `X-Dicom-Transform` | The movement from the reference to this scan: a 4 × 4 matrix, row by row, in mm |
| `X-Dicom-Recognizable`, `X-Dicom-Warning` | As for [`surface`](#get-v1dicomsurface) |

`409` is also the answer for masks of two subjects.

### Laying an organ on another date

`region`, `surface`, `review` and `compare` with `label` lay an organ on that
of another date. The organ is moved and turned as a rigid body until the
outlines fit best. The result is described by these fields:

| Field | Meaning |
|---|---|
| `status` | `identity` for the reference itself, `registered`, or `unreliable` |
| `meanMm`, `p95Mm` | Mean distance left between the two surfaces, and the distance that 95 % of the surface stays below |
| `rotationDegrees`, `translationMm` | How far the organ was turned and moved |

Do not compare places between the dates when the status is `unreliable`. The
outlines then differ too much, for example because one scan ends inside the
organ or the organ changed its shape.

## POST /v1/dicom/segment

Marks a structure in a calibrated CT series, measures it and stores it as a
mask. The request names an `organ` for the server to find, a dense `focus` to
extract, or `seeds` with values to grow a region from. How to choose the values is in
[Marking a structure](DICOM.md#marking-a-structure), with a complete request
and answer. The answer has the status `201`.

| Field | Default | Meaning |
|---|---|---|
| `collection`, `key` | | Required. `key` is the key of the series |
| `organ` | | Name of a structure, such as `leftKidney`: [the server finds it](DICOM.md#finding-an-organ). Only `label` and `name` go with it |
| `focus` | | [A dense focus](DICOM.md#extracting-a-dense-focus): `mask`, the key of the mask of the organ, and `centre`; optionally `organ`, `denseMinHu` and `denseMinVoxels` as in the [review](#post-v1dicomreview). Only `label` and `name` go with it |
| `prefer` | `builtin` | With `organ`: `segmenter` takes the stored outline of the [segmentation model](DICOM.md#which-outline-counts) and looks for the organ only when there is none |
| `label` | | Name of the structure, cut to 64 bytes. Required with `seeds` |
| `name` | the label | Last part of the key of the mask, at most 64 bytes |
| `seeds` | | 1 to 16 points `{"slice", "row", "column"}` inside the structure |
| `huMin`, `huMax` | | Range of values, both included |
| `tolerance` | | Instead of the two: 1 to 32767, around the mean of the 3 × 3 × 3 voxels at each point |
| `slices`, `box` | whole volume | Where the region may grow, in the form of [`measure`](#post-v1dicommeasure) |
| `openingRadius` | `0` | 0 to 3. Cuts bridges thinner than about twice this many voxels |
| `maxVoxels` | `16777216` | Size at which the region is refused, 1 to 16,777,216 |

Voxels belong together when they share a face. Pixels that the file marks as
outside the image never belong to a region.

| Field of the answer | Meaning |
|---|---|
| `key`, `seriesKey`, `studyDate`, `label` | The mask and its series. The key is `{seriesKey}/masks/{name}` |
| `method` | `regionGrow`, or `imported` for a mask from `/v1/dicom/mask`, or `spineAnalysis`, `aortaAnalysis`, `bodyAnalysis`, `wallAnalysis`, `bowelAnalysis` and `vesselsAnalysis` for the masks of [the analyses](#post-v1dicomspine) |
| `voxelCount`, `volumeMm3` | Size. `volumeMm3` is absent when the size of a voxel is not known, and a lower bound when slices are missing |
| `meanHu`, `sdHu`, `minHu`, `maxHu` | Values inside the mask |
| `bounds` | The smallest `slices`, `rows` and `columns` that hold the mask |
| `sizeMm` | Extent along the columns, rows and slices |
| `uncertainty` | [Errors](DICOM.md#measurement-error) of `volumeMm3`, `meanHu` and, for a dense focus, `maxDiameterMm` |
| `organ`, `located`, `confidence`, `incomplete`, `checks`, `seeds` | For an organ the server found: how well it fits, whether the scan ends inside it, the tests it passed, and the point the region was grown from |
| `focus` | For a dense focus: `parentMask`, `centreMm`, `maxDiameterMm`, `maxHu`, `coreHu`, `position`, `suggestion` and `confidence` |
| `source`, `model`, `structure` | Where the outline comes from, as in the [timeline](#get-v1dicomtimeline) |
| `fallback` | With `prefer: segmenter`, why the server looked itself: `reason` is `notConfigured`, `notRun`, `notInResult` or `unusable`, with a `message`. It is also in the `409` when the server did not find the organ either |
| `report` | How the region grew, see below. Absent for an imported mask and a dense focus |
| `reviewStatus`, `caveats` | Always `candidate`, and statements to show with the result |

| Field of `report` | Meaning |
|---|---|
| `min`, `max` | The range used. It shows what `tolerance` came to |
| `voxels`, `limitReached`, `workLimitReached` | Size of the region, and whether growth stopped at `maxVoxels` or at a limit on the work, which is derived from `maxVoxels` |
| `surfaceVoxels`, `borderVoxels`, `borderFraction` | Voxels on the surface, how many of them lie on the border of the volume or of `slices` and `box`, and their share |
| `removedComponents`, `removedVoxels` | Pieces that `openingRadius` cut off, and their size. `removedLimited: true` marks both as lower bounds |
| `paddingExcluded` | `true` when pixels outside the image had values in the range |

`400` is also the answer when a point lies outside the volume or the box, when
its value is outside the range, or when `openingRadius` removes the structure
at a point.

A region that reaches `maxVoxels`, or has more than 25 % of its surface on a
border, is not stored. The answer is `409` with the `report` beside `error`:
[what to change](DICOM.md#when-the-region-is-not-bounded). An organ or a focus
that was not found gives `409` with a [`reason`](DICOM.md#finding-an-organ), and
for an organ with `checks`. The other reasons for
`409` have no `report`: the series cannot be used, it is
[too large](DICOM.md#large-series), the work took longer than 60 seconds, or
another request changed the same mask meanwhile.

`503` means that two regions or reviews are being worked on already, or that no memory is
left for another. `Retry-After` gives the seconds to wait.

## POST /v1/dicom/organs

Looks for all organs the server can find in a CT series and stores a mask of each,
as `/v1/dicom/segment` does for one. What each answer means is in
[Finding all organs](DICOM.md#finding-all-organs). The answer has the status `200`,
also when no organ was found.

| Field | Default | Meaning |
|---|---|---|
| `collection`, `key` | | Required. `key` is the key of the series |
| `organs` | all | The [organs](DICOM.md#finding-an-organ) to look for |
| `prefer` | `builtin` | As in `/v1/dicom/segment` |
| `replace` | `false` | Makes masks that are there already again |

```json
{
  "collection": "imaging",
  "key": "dicom/2.25.1003/2.25.2003",
  "organs": [
    {
      "organ": "spleen",
      "label": "Spleen",
      "status": "found",
      "confidence": 0.86,
      "maskKey": "dicom/2.25.1003/2.25.2003/masks/spleen",
      "source": "builtin",
      "volumeMl": 210.4,
      "meanHu": 48.2,
      "uncertainty": {"volumeMl": {"plusMinus": 9.1, "low": 201.3, "high": 219.5, "sources": []}}
    },
    {
      "organ": "gallbladder",
      "label": "Gallbladder",
      "status": "notFound",
      "reason": "notFound",
      "message": "nothing in the usual place looks like the organ"
    }
  ],
  "notLocated": [{"structure": "duodenum", "reason": "without contrast agent it cannot be told from the head of the pancreas and other loops of bowel"}],
  "caveats": ["An organ that was not found can still be there. Nothing here says that an organ is healthy."],
  "disclaimer": "Measurements for review by a clinician, not a diagnosis."
}
```

| Field of `organs` | Meaning |
|---|---|
| `status` | `found`, `notFound` or `notAssessable` |
| `reason`, `message` | Why there is no mask |
| `confidence`, `checks` | How well the organ passed the checks of the algorithm. Not a probability |
| `maskKey`, `source`, `incomplete` | The mask, where its outline comes from, and whether the scan ends inside the organ |
| `kept` | `true` when the mask was there before the request |
| `volumeMl`, `meanHu`, `uncertainty` | Size and density with their errors |
| `fallback` | Why the server found the organ although `prefer` asked for a model |
| `caveats` | What the mask of this organ leaves out |

The work ends after five minutes, and that on one organ after 60 seconds. Organs that
were not searched in that time have the reason `tooLong`. One that could not be searched
or stored for another cause has the reason `failed`, and the others are searched all the
same. The answer therefore lists every mask that was stored. Send the request again to
search the missing ones. It takes one of the two places of `segment`, and `503` means the same.

## POST /v1/dicom/review

Measures a mask and lists places in it for a clinician to look at. What each
list means and what it cannot show is in
[Reviewing a structure](DICOM.md#reviewing-a-structure). The request stores no
document.

| Field | Default | Meaning |
|---|---|---|
| `collection`, `key`, `mask` | | Required. `mask` is the key of a mask of the series `key` |
| `reference` | | Mask of the same structure on another date. Places are then also given in its axes, as `referenceMm` |
| `organ` | | What the mask shows: an organ of [`segment`](#post-v1dicomsegment), or `other`. Needed only when the server did not find the organ itself and the label is not its name |
| `minZ` | `3` | List parts from this many robust standard deviations on, 1 to 20 |
| `minVolumeMl` | `0.2` | Least volume of such a part, 0.01 to 1000 |
| `minVolumeChangePercent`, `minMeanChangeHu` | `10`, `10` | Flag a change between two dates from here on, 0.1 to 1000 |
| `denseMinHu`, `denseMinVoxels` | `130`, `2` | Lowest value, 50 to 3000, and least size, 1 to 10,000, of a dense focus |
| `raisedMinZ`, `raisedMinDifferenceHu` | `3`, `20` | From when on the [place of a focus](DICOM.md#the-place-of-a-focus-on-other-dates) on another date counts as raised: robust standard deviations, 1 to 20, and HU, 1 to 1000 |
| `liverMinMeanHu` | `40` | Suggest a low density for a liver whose mean is below this, -100 to 200 |
| `liverMaxBelowSpleenHu` | `10` | Suggest it for a liver more than this below the spleen, 0 to 200 |
| `liverMinPartDifferenceHu` | `10` | Suggest it for a part of the liver this far below the others, 1 to 200 |
| `novelty` | | Object that asks for [unusual regions](DICOM.md#unusual-regions). `{}` takes the defaults |
| `stoneFacts` | | Object with the marks and models for [possible stones](DICOM.md#measurements-of-a-stone) in a kidney |
| `references` | `true` | [Published reference values](DICOM.md#published-reference-values) beside the measurements: `true`, `false`, or a list of ids from [`references`](#get-v1dicomreferences) |

| Field of `stoneFacts` | Default | Meaning |
|---|---|---|
| `sizeMarksMm` | `[10, 20]` | Diameters to compare with, rising |
| `densityMarkHu` | `1000` | Density to compare with |
| `skinDistanceMarkMm` | `100` | Distance to the skin to compare with |
| `positionMark` | `lower` | Third of the kidney to point out: `upper`, `middle` or `lower` |
| `models` | all | Ids of published models. `[]` for none |

| Field of `novelty` | Default | Meaning |
|---|---|---|
| `sets` | all that exist | `self`, `prior`, `contralateral`, `reference` |
| `minZ` | `5` | List regions from this score on, 2 to 50 |
| `referenceCollection` | | Collection with studies of other subjects, on which you need `read`. Required for `reference` |
| `matchDemographics` | `true` | Use only subjects of the same sex and a near age band, where the studies state both |
| `similarTo` | | Voxel `{"slice", "row", "column"}`. The answer lists the 10 most similar places |
| `space` | `builtin` | `segmenter` compares the [vectors of the segmentation model](DICOM.md#vectors-of-the-model). A mask without them gives `409` with `reason: noModelVectors` |

Shortened to one dense focus:

```json
{
  "collection": "imaging",
  "key": "dicom/2.25.1003/2.25.2003",
  "studyDate": "2025-03-04",
  "organ": "leftKidney",
  "candidates": [],
  "candidatesTotal": 0,
  "contrastLimitsDenseFoci": false,
  "denseFoci": [
    {
      "centre": {"slice": 140, "row": 296, "column": 361},
      "centreMm": [62.4, 38.1, -101],
      "sizeMm": [4.7, 5.5, 5],
      "maxDiameterMm": 6.1,
      "volumeMm3": 58,
      "voxels": 95,
      "maxHu": 742,
      "meanHu": 455,
      "coreHu": 640,
      "densityBand": "intermediate",
      "position": {"region": "collectingSystem", "third": "lower"},
      "suggestion": "possibleStone",
      "confidence": 0.9,
      "reasons": ["it lies in or next to the collecting system", "it is compact and as dense as calcium"]
    }
  ],
  "caveats": ["A suggestion follows from the place, density and shape of the focus. A clinician has to confirm it."],
  "disclaimer": "Measurements for review by a clinician, not a diagnosis."
}
```

| Field of the answer | Meaning |
|---|---|
| `mask`, `organ` | The mask, and what it was taken for. `organ` is absent for another structure |
| `density` | Values in the mask: `voxels`, `mean`, `sd`, `median`, `robustSd`, `percentiles`, `iqr`, `min`, `max`, `cv`, `skewness`, and `meanCi95`, the 95 % confidence interval of the mean |
| `noise` | `sdHu`, the noise of the scan, measured in `blocks` of 8 mm of the structure |
| `shape`, `filledVolumeMl` | `extentMm`, `surfaceMm2`, `sphericity` (1 for a ball), and the volume with holes and hollows filled |
| `uncertainty` | Errors of `volumeMm3` of the mask and of the mean. Every part of the answer that holds measurements has its own, with one entry for each value of the same name ([Measurement error](DICOM.md#measurement-error)) |
| `registration` | How the mask was [laid on](#laying-an-organ-on-another-date) `reference` |
| `candidates`, `candidatesTotal` | Parts with another density: `direction` (`lower`, `higher`), `volumeMl`, `meanHu`, `differenceHu`, `z`, `density`, `deviation`, and the place. The largest 100 are listed |
| `denseFoci` | Dense foci of a kidney, the gallbladder, the urinary bladder or the pancreas. `coreHu` is the mean of the densest part. `region` is `collectingSystem`, `hilum`, `parenchyma`, `lumen` (gallbladder and urinary bladder) or `undetermined`. `deviation` has `zRobust`, `zClassic`, `surroundMeanHu` and `cnr`. `maskKey` is set when the focus was stored as a mask |
| `contrastLimitsDenseFoci`, `contrastReason` | `true` when contrast agent makes dense foci unreadable. `denseFoci` is empty then |
| `focusHistory` | For each dense focus its `state` on every date: `present`, `absent`, `ambiguous` or `notAssessed`, with `displacementMm` and the `change` since it was last seen. `classification`, `reason` and `place` say [what lies at its place](DICOM.md#the-place-of-a-focus-on-other-dates) |
| `dates`, `changes` | The masks with the same label, and the differences from one to the next with `flagged`, `limits`, `beyondMeasurementError` by name, and `withinMeasurementError`, the names of the values that did not change by more than their error |
| `liverDensity` | For a liver of sufficient size, see below |
| `pancreasDensity` | For a mask of the [pancreas](DICOM.md#the-pancreas): `bodyThicknessMm`, `tailThicknessMm`, `meanHu`, and with a mask of the spleen `spleenMaskKey`, `spleenMeanHu` and `pancreasMinusSpleenHu`, with `uncertainty`, `beyondMeasurementError` and `caveats` |
| `novelty` | When asked for, see below |
| `rules`, `caveats`, `disclaimer` | The numbers used, and the sentences to show with the result |
| `references` | [Reference values](#reference-values) for the volume of the organ and the density of a liver. Absent when there are none |

| Field of `denseFoci[].stoneFacts` | Meaning |
|---|---|
| `side`, `centre` | Side of the body, and the middle of the focus |
| `size` | `largestDiameterMm` with `endsMm`, `principal` (three diameters along the axes of the focus, the longest first), `patientAxes`, `volumeMm3`, `ellipsoidVolumeMm3`, `sphericity` |
| `density` | `meanHu`, `medianHu`, `maxHu`, `sdHu`, `coreHu`, `bias`, `meanReliable`, and `contrastLimits` when contrast agent hides the density |
| `skinDistance` | `rays` with `distanceMm`, what each passes, and `crossesBone`; `meanMm` and `spreadMm`, the longest less the shortest |
| `position` | `third`, `thirdsPossible`, `along` the kidney from 0 at the lower end to 1 at the upper |
| `planningFactors` | `name`, `value` or `text`, the `references` it is set against, `relation` (`below`, `between`, `above`, `same`, `other`, `notMeasured`) and `withinError` |
| `outcomeEstimates` | A [published model](DICOM.md#published-rates-of-success) each: `applicable` with `reasons`, `inputs`, `estimate`, `possible`, `lowPercent`, `highPercent`, `population`, `citation`, `checkedAgainst` |
| `statement` | The sentence to show with the factors and estimates |

A measured value is an object with `value` and `uncertainty`, which has `low` and `high`.
`stoneFactsReason` takes the place of `stoneFacts` when the focus was not measured. `history`
of an entry of `focusHistory` has `dates`, `intervals` with the `changes` between two
dates, and `overall` from the first to the last date.

```json
{
  "name": "largestDiameter",
  "value": {"value": 6.1, "uncertainty": {"low": 5.1, "high": 7.2, "sources": []}},
  "unit": "mm",
  "references": [10, 20],
  "relation": "below",
  "withinError": false
}
```

| Field of `liverDensity` | Meaning |
|---|---|
| `meanHu`, `medianHu`, `volumeMl` | Tissue of the liver without vessels and foci, and how much of it was measured |
| `spleen` | The same with `maskKey` for the spleen. Absent without a usable mask of it in the series |
| `liverMinusSpleenHu`, `liverToSpleenRatio` | Difference and ratio of the two means |
| `kvp`, `contrast` | Tube voltage, and `yes`, `no` or `unknown` |
| `contrastLimitsDensity`, `contrastReason` | `true` when contrast agent was used or may have been. `suggestions` is empty then |
| `parts`, `partSpreadHu` | The same values for `upperRight`, `upperLeft`, `lowerRight` and `lowerLeft`, by the sides of the patient, and the difference between the highest and the lowest median |
| `suggestions` | `lowLiverDensity` with `reasons`, and `part` when it is about one part. `beyondMeasurementError` is `true` when a reason holds by more than the error |
| `dates`, `changes` | The values on each date and their differences, with `uncertainty` and `beyondMeasurementError`. `kvpDiffers` is `true` when the tube voltages differ or one is unknown |
| `rules` | The limits used |

| Field of `novelty` | Meaning |
|---|---|
| `sets` | What was compared with: `referenceSize` in cubes, `masks`, and `insufficientReference` with a `reason` when it was too little. `demographics` says how `reference` was filtered: `filter` (`sexAndAgeBand` or `none`), `leftOut` and `unknown`. `expectedFalseMarkRate` is the share of cubes of the set itself that reach `minZ` |
| `regions`, `regionsTotal` | The most unusual regions, 100 at most: place, `volumeMl`, `score`, `flaggedBy`, `density`, `deviation`, `percentiles` of the score among the cubes of each set, and `evidence` with the most similar place of each set |
| `similar` | The places most like `similarTo`, by `distance` |
| `grid` | Scores of every cube for drawing a map: `originMm`, `stepMm`, `dimensions`, and in `scores` one base64 string per set with a byte for each place along x, then y, then z. 0 means no score, and any other byte is 1 plus the score times `scoreSteps` |
| `cubes`, `cubeMm`, `stepMm`, `minZ`, `descriptorVersion` | How the structure was divided and compared |
| `space` | The vectors that were compared: `source` (`builtin` or `segmenter`), `dimension`, and for a model `model` and `modelVersion` |
| `sets[].structureDistances` | For vectors of a model: how far the structure as a whole is from that of each mask, 0 for equal ones |

`403` is also the answer without `read` on `referenceCollection`. The work ends
after 60 seconds with `409`. Reviews share their two places with
[`segment`](#post-v1dicomsegment); `503` means that both are taken or that no
memory is free.

### Reference values

`references` of a review, an analysis or a report has an entry for each measurement
that a published study has values for:

| Field | Meaning |
|---|---|
| `measurement` | `name`, `place` and `value` |
| `results` | One for each entry of the table, also those that do not apply |
| `agreement` | With two studies or more: the `lowest` and `highest` percentile, and `differ` |
| `statement` | The sentence to show with the values |
| `outsideWindow`, `warning` | Present when the comparison uses a weight or a height taken [too long before or after the scan](DICOM.md#which-value-is-used) |

| Field of `results` | Meaning |
|---|---|
| `entryId`, `study` | The entry, and the study with `population`, `citation` and `checkedAgainst` |
| `applicable`, `reasons`, `missingFacts` | Whether the study fits the patient and the scan, and why not |
| `definition`, `definitionMatch`, `definitionDifference` | How the study measured, and what differs |
| `compared`, `unit` | The value in the form of the study, for example per square metre of height |
| `group` | The part of the study group it was set against, by sex and age, with `n` |
| `expected`, `zScore`, `percentile` | The mean or median of the group, and where the value lies in it. Each has `low` and `high` from the error of the measurement |
| `range` | The group between two percentiles, and the `side` of the value: `below`, `within` or `above` |
| `cutOffs` | Published limits with `side`, and `derivedAgainst`, what the study set them against |
| `notes` | What to keep in mind |

## GET /v1/dicom/references

Lists the table: `entries` with `id`, `measurement`, `place`, `unit`, `definition`,
`study` and the numbers, and the `statement`. It takes no parameters, and every
user who is logged in gets the same list.

## POST /v1/dicom/spine

Measures the thoracic and lumbar spine of a CT series. What is measured, the
defaults of the `options` and the limits are in
[Spine, aorta and body](DICOM.md#spine-aorta-and-body), which holds for the next
three sections as well.

| Field | Default | Meaning |
|---|---|---|
| `collection`, `key` | | Required. `key` is the key of the series |
| `options` | see [Spine](DICOM.md#spine) | What to mark. An option you leave out has its default |
| `storeMasks` | `false` | Store every vertebral body as a mask. Needs `write` |
| `references` | `true` | [Reference values](#reference-values) beside the measurements: `true`, `false`, or a list of ids |

Shortened to one of each:

```json
{
  "collection": "imaging",
  "key": "dicom/2.25.1003/2.25.2003",
  "studyDate": "2025-03-04",
  "spine": {
    "labelsCertain": true,
    "labelBasis": "ribsAndSacrum",
    "confidence": 0.75,
    "sliceMm": 1,
    "warnings": [],
    "vertebrae": [
      {
        "level": 3, "label": "L1",
        "centre": {"voxel": {"slice": 62, "row": 257, "column": 260}, "mm": [0.1, 20.2, 168.5]},
        "heights": {"anteriorMm": 26.1, "middleMm": 25.8, "posteriorMm": 27.4},
        "wedgeRatio": 0.95, "biconcavityRatio": 0.94, "heightRatio": 0.99,
        "trabecularHu": 148, "canalMm": 16.4, "metal": false
      }
    ],
    "discs": [
      {"upperLevel": 2, "lowerLevel": 3, "label": "T12/L1", "heights": {"anteriorMm": 5.2, "middleMm": 5.6, "posteriorMm": 4.9}, "heightRatio": 0.62, "wedgeDegrees": 0.8, "meanHu": 78, "gasMl": 0, "calciumMl": 0}
    ],
    "alignments": [{"upperLevel": 2, "lowerLevel": 3, "label": "T12/L1", "sagittalMm": 0.6, "sagittalPercent": 2, "coronalMm": 0.2, "coronalPercent": 0}],
    "curvatures": [{"kind": "visible", "fromLevel": 1, "toLevel": 7, "from": "T11", "to": "L5", "sagittalDegrees": -31.5, "coronalDegrees": 2.1}],
    "levelsToReview": [
      {"kind": "disc", "level": 2, "label": "T12/L1", "measurement": "discHeight", "value": 5.2, "unit": "mm", "comparison": 8.4, "threshold": 0.7, "reason": "The mean height of the disc space is low against the adjacent ones."}
    ]
  },
  "disclaimer": "Measurements and marks for a clinician to assess, no diagnosis. An empty list does not mean that nothing is there."
}
```

| Field of `spine` | Meaning |
|---|---|
| `labelsCertain`, `labelBasis` | Whether the names are anatomical, and what they follow from |
| `centreline` | The line through the middle of the bodies, for drawing |
| `vertebrae` | From the top: `heights`, `depthMm`, `widthMm`, `volumeMl`, both endplates, `trabecularHu` (the density inside), `canalMm` (the depth of the canal), and `upperRim` and `lowerRim`, the bone beyond the expected outline. `wedgeRatio` is the height in front divided by that at the back, `biconcavityRatio` the height in the middle divided by the mean of those two, `heightRatio` the mean height divided by that of the neighbours. `trabecularHu` and `canalMm` are `null` when they do not show |
| `discs` | `heights`, the angle `wedgeDegrees`, `meanHu`, `gasMl` and `calciumMl`, which is `null` when the slices are more than 1.5 mm apart. Levels 0 and one past the last vertebra are the bodies that the scan shows in part |
| `alignments` | How far the upper body stands forward (`sagittalMm`) or to the side (`coronalMm`) of the lower one, also as percent of the depth of the lower one |
| `curvatures` | Angles between two levels. `kind` is `visible` for the whole column in the scan, `lumbar` for L1 to L5, `largestCoronal` for the pair with the largest angle to the side, and `requested` for a pair from `options.curves` |
| `reducedResolution` | Only when the series was [too large to be measured in all voxels](DICOM.md#large-series-in-an-analysis): `factorInPlane` and `factorSlices`, `voxelMm`, `reason`, and `limit` with `setting`, `limitBytes` and `neededBytes`. The results of the aorta, the body, the abdominal wall and the bowel have it too. A comparison has `beforeReducedResolution` and `afterReducedResolution` |
| `levelsToReview` | Marks: `kind` (`vertebra`, `disc`, `alignment`), what was measured, the value next to it (`comparison`), the `threshold`, a `reason` in words, and the place as `centre` and `box` |
| `options` | The options used |

A place has `voxel`, the slice, row and column, and `mm`, the position in the axes
of the patient. `masks` lists the stored masks with `level`, `label` and `key`.
`references` has the [reference values](#reference-values).

The statuses are those of the [common rules](#common-rules) and:

| Status | `reason` | Meaning |
|---|---|---|
| `409` | | The series is not calibrated, or measuring took longer than a minute |
| `409` | `noMatch` | `compare` only: the two series cannot be matched |
| `409` | `phase` | `vessels/compare` only: the scans were made at different phases of the contrast agent |
| `413` | `tooLarge` | The series does not fit into the memory of an analysis, [also at reduced resolution](DICOM.md#large-series-in-an-analysis). `limit` has `setting`, `limitBytes` and `neededBytes`, and `operator` says the same in a sentence. Both are absent when only the masks are too large to be stored |
| `422` | [the reasons](DICOM.md#when-a-series-is-refused) | The series does not allow a reliable measurement |
| `503` | | Both places for work on masks are taken, or no memory is free. `Retry-After` is 10 seconds |

The result is [stored](DICOM.md#stored-results) with the series, and the next request
with the same `options` is answered from it.

`message` has the same text as `error` when there is a `reason`.

## POST /v1/dicom/aorta

Measures the aorta and the common iliac arteries. The fields of the request are
those of [`spine`](#post-v1dicomspine), with the [options of the aorta](DICOM.md#aorta).
The answer has the measurements in `aorta`, and `spineUsed`, which is `true` when
the parts of the aorta were named after the vertebrae of a kept spine result.

| Field of `aorta` | Meaning |
|---|---|
| `contrast`, `lumenHu`, `noiseHu` | Whether the blood holds contrast agent, its density, and the noise of the scan |
| `zonesCertain`, `zoneBasis` | Whether the parts of the aorta follow from the vertebrae |
| `stations` | Cross-sections every 5 mm from the top, with the way along the vessel in `distanceMm`: `maxMm`, `minMm`, `equivalentMm` (of a circle of the same area), `areaMm2`, `zone`, `level`, `calciumMm3`, `calciumShare` of the circumference, and `outline`, 24 points for drawing. `boundaryClear` is `false` where the edge does not show. `layer`, `secondChannel`, `denseLayer` and `gas` are `null` when there is none |
| `bifurcation` | Where the aorta divides, with a cross-section of `leftIliac` and `rightIliac`. `null` when it is not in the scan |
| `summary` | `lengthMm`, `straightMm` and their ratio `tortuosity`, `clearMm` (the length on which the edge shows), `maxMm`, `maxWideningRatio`, `taperMmPer100Mm`, and the largest diameter of each part in `zones` |
| `calcium` | `volumeMm3` above `thresholdHu`, and `score`, or `noScoreReason` |
| `placesToReview` | Marks: `kind` (`diameter`, `iliacDiameter`, `widening`, `layer`, `secondChannel`, `denseLayer`, `gas`, `calcium`, `boundaryUnclear`), the stations it covers, `value`, `threshold`, `uncertainty`, `beyondMeasurementError`, `reason` and the place |

An error is an object `{"plusMinus": 2.1, "basis": [{"source": "voxelSize", "plusMinus": 2}]}`
next to its value, as `uncertainty`, or under the name of the value, such as
`lengthUncertainty`. `masks` has the keys of `vessel` and, when there is calcium,
`calcium`.

## POST /v1/dicom/body

Measures circumference, fat and muscles of the trunk. The fields of the request
are those of [`spine`](#post-v1dicomspine), with the [options of the body](DICOM.md#body).
`spineUsed` is `true` when the level comes from a kept spine result.

| Field of the answer | Meaning |
|---|---|
| `body.reference` | `level`, `levelCertain`, `basis`, the `slice`, and the values at the level itself (`atLevel`) and as means around it (`slab`) |
| `body.totals` | `bodyMl`, `subcutaneousFatMl` and `visceralFatMl` of the abdomen between `upperZMm` and `lowerZMm`, without the chest and the legs |
| `body.profile` | The areas from step to step of `stepMm`, from the top, without errors. `counted` tells which steps are in the totals |
| `body.position`, `armsBeside`, `contrastAgent`, `outlineCut` | How the patient lay, whether the arms lie beside the trunk, whether the scan has contrast agent, and whether the trunk reaches beyond the scanned field |
| `stated` | `weightKg` and `heightM` [at the study](DICOM.md#which-value-is-used), and in `facts` for each its `source`, `date`, `measuredDaysFromStudy` and, when it was taken too long before or after, `outsideWindow` and `warning` |
| `masks` | The keys of the stored masks by tissue |

`atLevel` and `slab` have `bodyAreaCm2`, `circumferenceMm`, `anteroposteriorMm`,
`transverseMm`, `subcutaneousFatCm2`, `visceralFatCm2`, `visceralToSubcutaneous`,
`intermuscularFatCm2`, `muscleCm2` and `muscleHu`. Each is an object:

```json
{"value": 100.6, "uncertainty": {"low": 93.8, "high": 107.5, "sources": [{"basis": "half a cell at the edges between tissues", "minus": 6.9, "plus": 6.9}]}}
```

`lowerBound: true` is added when a part of the trunk was not seen. The real value is
then at least `value`, and `high` is no limit.

## POST /v1/dicom/wall

Looks for places in the [abdominal wall](DICOM.md#the-abdominal-wall) to review. The
fields of the request are those of [`spine`](#post-v1dicomspine), with the options of
the wall. `spineUsed` is `true` when the vertebrae name the heights.

| Field of `wall` | Meaning |
|---|---|
| `placesToReview` | `kind` (`possibleWallDefect`, `possibleGroinProtrusion`, `possibleHiatusProtrusion`, `midlineSeparation`), `location`, `side`, `level`, `clock`, `centre`, `box`, `measurements` by name, `contents` by density, `midlineSegment` for a `midlineSeparation`, `reasons`, `confidence` and its `checks` |
| `unclearPlaces`, `stomaLike` | Places that are no suggestions |
| `umbilicus`, `xiphoid` | The landmarks: `centre` or `tip`, `certain`, `confidence` and `checks`. `null` when not found, with the reason in `umbilicusReason` or `xiphoidReason`. A doubtful umbilicus of a patient who lies on the front has a `reason` |
| `midline` | [Distance between the rectus muscles](DICOM.md#distance-between-the-rectus-muscles): `widest`, `widestAt`, `widestLocation`, `medianWidthMm`, `aboveReference`, `standardPlaces` and `profile` |
| `groin` | `calibreMm`, `areaCm2`, `volumeMl` and `gasMl` of `left` and `right`, and `asymmetryMl`, left less right. `calibreMm` is `null` with a `reason` when no structure was found or it is too small to measure |
| `hiatus` | `level`, `aboveMm` and `widthMm` |
| `assessedShare`, `notAssessed` | The part of the front and side wall between `fromZMm` and `toZMm` that was looked at, and the rest as arcs with a `reason` |
| `contour` | The outer side of the muscles at each height, for drawing. `seen` is `false` for points drawn between their neighbours. `slice` is `null` when the slices cut through the contour, as in a coronal series; `contourSliceReason` says so, and the points have their own slice |
| `warnings`, `limits` | What makes this result less certain, and what the method cannot see |

```json
{
  "midline": {
    "assessable": true,
    "widest": {"value": 27.5, "unit": "mm", "uncertainty": {"plusMinus": 3.6, "basis": [{"source": "method", "plusMinus": 3}]}},
    "widestLocation": {
      "zMm": 182, "slice": 143, "level": "L1",
      "fromUmbilicusMm": {"value": 74, "uncertainty": {"plusMinus": 12, "basis": [{"source": "method", "plusMinus": 11.18}]}, "certain": true},
      "fromXiphoidMm": {"value": null, "uncertainty": null, "certain": false, "reason": "the lower chest is not in the scan"},
      "nearCostalMargin": false, "costalMarginMm": null
    },
    "aboveReference": [
      {"topZMm": 214, "bottomZMm": 150, "topLevel": "T12", "bottomLevel": "L2", "lengthMm": {"value": 64, "unit": "mm", "uncertainty": {"plusMinus": 9, "basis": []}}, "widestMm": 27.5, "beyondMeasurementError": true, "atLeast": false}
    ],
    "standardPlaces": [
      {"place": "aboveUmbilicus", "fromUmbilicusMm": 30, "zMm": 138, "level": "L3", "widthMm": {"value": 18.2, "unit": "mm", "uncertainty": {"plusMinus": 3.4, "basis": []}}, "certain": true}
    ]
  }
}
```

`masks` has the `place`, a number in `placesToReview` counted from 0, and the `key`.

## POST /v1/dicom/bowel

[Reviews the bowel](DICOM.md#reviewing-the-bowel). The fields of the request are those
of [`spine`](#post-v1dicomspine), with the options of the bowel. `spineUsed`,
`wallUsed` and `organsUsed` say what the analysis could build on.

| Field of `bowel` | Meaning |
|---|---|
| `coverage` | How much of what may be bowel was followed, as numbers and as a `statement`. Read it first |
| `placesToReview` | Suggestions with `kind`, `segment`, `class`, `quadrant`, `centre`, `measurements`, `reasons` and `confidence` |
| `contents`, `regions` | `gasMl`, `fluidMl`, `denseMl`, `stoolMl` and `contrastMl`, for the abdomen and for its parts |
| `segments` | The parts that were followed, with `class` and `classBasis`, calibre, wall, length and `centreline` |
| `widest`, `levels` | The widest place of each class, and the gas-fluid levels |
| `gasOutsideBowel`, `gasUnclear` | Pockets of gas outside bowel, and those that may be a loop, which are no suggestion |
| `outpouchings`, `outpouchingsByQuadrant`, `outpouchingsAssessed` | Small bulges, their number by quadrant, and the part of the length on which they were looked for |
| `warnings`, `limits` | What makes this result less certain, and what the method cannot see |

Values have an `uncertainty` like those of the [body](#post-v1dicombody). `masks` has the
keys of `gas`, `gasOutsideBowel` and `outpouchings`, and of the `segments`.

## POST /v1/dicom/vessels

Follows the [vessels](DICOM.md#vessels) of the abdomen and the chest. The fields of the
request are those of [`spine`](#post-v1dicomspine), with the options of the vessels.
`spineUsed` and `organsUsed` say what gave the vessels their names.

| Field of `vessels` | Meaning |
|---|---|
| `contrast` | `state` (`none`, `arterial`, `venous`, `delayed`, `mixed`) and the density of the blood |
| `treeAvailable`, `treeReason`, `treeStatement` | Whether branches were followed, and why not: `noContrast`, `weakContrast`, `otherPhase`, `noAnchor`, `notFound` or `thickSlices` |
| `smallestCalibreMm` | The smallest diameter the scan can support |
| `systems` | `arterial`, `venous` and `portal`, each with `available`, `nodes`, `segments` with their `stations`, `vessels` by name, and `coverage` with the `unresolved` places |
| `venaCava` | Cross-sections of the vena cava. `approximate` is `true` when the outline does not show |
| `calcium` | Calcium in the walls of vessels other than the aorta |
| `placesToReview` | Suggestions: `kind` (`narrowing`, `widening`, `contrastStop`, `fillingDefect`, `heavyCalcium`), `name`, `distanceMm` from the beginning of the vessel, `value`, `comparison`, `threshold`, `reasons`, `confidence` and `checks` |
| `warnings`, `limits` | What makes this result less certain, and what the method cannot see |

`masks` has the keys of `arterial`, `venous`, `portal`, `venaCava` and `calcium`, and of the
`places`. A series too large to be measured in all voxels is refused with `413` and
`tooLarge`.

## POST /v1/dicom/appendix

Looks for the [appendix](DICOM.md#the-appendix). The fields of the request are those of
[`spine`](#post-v1dicomspine) without `storeMasks`, with the options of the appendix.
`bowelUsed` and `spineUsed` say what the analysis could build on.

| Field of `appendix` | Meaning |
|---|---|
| `status`, `statement`, `reasons` | `found`, `uncertain`, `notFound` or `notAssessable`, in words, and what kept the answer from being better. `code` is `caecumNotFound`, `scanTooCoarse`, `noContrastAgent`, `contrastAgentNotStated`, `littleFatAroundCaecum` or `scanEndsAtCaecum` |
| `confidence`, `checks`, `otherCandidates` | The part of the checks that passed, the checks, and how many other tubes look about as much like an appendix |
| `caecum` | The `lowest` place of the caecum, with `contentMl` and `fatShare`, the part of its surroundings that is fat. `null` when it was not found |
| `base`, `tip`, `centreline` | Beginning and end of the tube, and a cross-section about every 2 mm with `diameterMm`, `wallMm` and `content` |
| `lengthMm`, `largestDiameterMm`, `largestAt` | Length and largest outer diameter |
| `wall` | `thicknessMm`, or `null` with a `reason`: `noLumenSeen`, `thinnerThanTheScanResolves`, `noFatOutside` or `noAppendix` |
| `content` | The parts of the length with gas, fluid, dense content, and soft tissue or a collapsed lumen |
| `denseContent` | Dense objects: `kind` (`possibleAppendicolith` or `denseContent`), `diametersMm`, `volumeMm3`, `meanHu`, `maxHu` and `alongMm`, the way from the caecum |
| `fat` | `aroundHu`, `referenceHu`, `differenceHu`, and `raised` when the difference is larger than its error |
| `freeFluid` | `pockets` of fluid without a wall near the tube, and `fluidInAWall`, the number of those in bowel or the bladder |
| `position` | `name`: `retrocaecal`, `subcaecal` or `pelvic`, or `null` with a `reason` |
| `placesToReview` | Suggestions: `kind` (`possibleAppendicolith`, `largeDiameter`, `fatDensityRaised`, `possibleFreeFluid`), `centre`, `measurements`, `reasons` and `confidence` |
| `notAssessed`, `warnings`, `limits` | What was not looked at, what makes this result less certain, and what the method cannot see |

## POST /v1/dicom/entheses

Looks for calcium at the [attachments of tendons](DICOM.md#attachments-of-tendons). The
fields of the request are those of [`spine`](#post-v1dicomspine) without `storeMasks`,
with the options of the attachments. `vesselsUsed` is `true` when the vessels of the
series were followed before, which tells their calcium apart.

| Field of `entheses` | Meaning |
|---|---|
| `status`, `statement`, `reasons` | `assessed`, `partlyAssessed` or `notAssessable`, in words, and why. `code` is `pelvisNotFound` or `scanTooCoarse` |
| `sites` | Every site with `name`, `side`, `assessed` and, when it was not, the `reason` |
| `foci` | Dense foci near the sites: `kind`, `site`, `side`, `diametersMm`, `volumeMm3`, `meanHu`, `maxHu`, `siteDistanceMm`, `distanceToBoneMm`, `separateFromBoneConfidence`, `confidence` and `reasons` |
| `placesToReview` | The foci of the kinds `possibleTendonCalcification` and `continuousWithBone` |
| `denseObjectsBesideGas` | Dense objects left out as content of the bowel |
| `iliopsoas` | `areaCm2` and `meanHu` of `right` and `left` at the height in `level`, with `areaDifferenceCm2` and `densityDifferenceHu`, left less right |
| `thresholdHu`, `softTissueHu`, `noiseHu` | The density from which something counted as dense, and what it was taken from |
| `notAssessed`, `warnings`, `limits` | What was not looked at, what makes this result less certain, and what the method cannot see |

Both routes give values with an `uncertainty` like those of the [body](#post-v1dicombody),
and refuse a series too large to be measured in all voxels with `413` and `tooLarge`.

## POST /v1/dicom/{analysis}/compare

`/v1/dicom/spine/compare`, `/aorta/compare`, `/body/compare`, `/wall/compare`,
`/bowel/compare`, `/vessels/compare`, `/appendix/compare` and `/entheses/compare`
measure two series of one subject and compare them. Results the server keeps are used.

| Field | Meaning |
|---|---|
| `collection`, `beforeKey`, `afterKey` | Required. The keys of two series of one subject, the earlier study first |
| `options` | Options of the analysis, used for both series |
| `compareOptions` | From when on a change is listed ([Two dates](DICOM.md#two-dates), [vessels](DICOM.md#vessels)). For the spine, the aorta and the vessels |

```json
{
  "collection": "imaging",
  "beforeKey": "dicom/2.25.1001/2.25.2001",
  "afterKey": "dicom/2.25.1003/2.25.2003",
  "beforeDate": "2024-03-04",
  "afterDate": "2025-03-04",
  "comparison": {
    "matchedBy": "bifurcation",
    "maximum": [
      {
        "segment": -1, "measurement": "maxMm", "unit": "mm",
        "before": 31.2, "after": 36.4, "change": 5.2, "changePercent": 17,
        "uncertainty": {"plusMinus": 1.9, "basis": [{"source": "before", "plusMinus": 1.3}, {"source": "after", "plusMinus": 1.4}]},
        "beyondMeasurementError": true,
        "perYear": {"value": 5.2, "plusMinus": 1.9, "low": 3.3, "high": 7.1},
        "threshold": 3, "marked": true
      }
    ],
    "segments": [], "changesToReview": [], "warnings": []
  },
  "disclaimer": "Measurements and marks for a clinician to assess, no diagnosis. An empty list does not mean that nothing is there."
}
```

| Field of `comparison` | Analysis | Meaning |
|---|---|---|
| `matchedBy` | spine, aorta, body | What the two scans were laid on each other by |
| `alignedBy`, `shiftMm` | wall, bowel | The same, and how far the earlier scan was moved |
| `levels` | spine | The `changes` of every vertebra, disc space, offset and angle, with the place on both dates |
| `segments`, `maximum`, `calcium` | aorta | The `changes` of every part of 20 mm, and those of the whole vessel, whose `segment` is -1 |
| `changesToReview` | spine, aorta, vessels | The changes that reached their limit |
| `atLevel`, `overRange` | body | The changes of the values at the level, and of the volumes over the part of the abdomen in both scans |
| `notes` | body | What differs between the two scans and limits the comparison |
| `places` | wall | The places of both dates with their `changes`. `status` is `both`, `onlyBefore` or `onlyAfter` |
| `midline` | wall | The change of the largest distance between the rectus muscles |
| `contents`, `widest`, `levels`, `gasOutsideBowelMl` | bowel | Changes that are given as numbers and never flagged |
| `outpouchings`, `calibreChanges` | bowel | The kinds that are matched between the dates |
| `phase` | vessels | The phase of both scans |
| `vessels`, `calcium` | vessels | The `changes` of every vessel both scans show, and of the calcium. `onlyBefore` and `onlyAfter` name the others |
| `status`, `statusBefore`, `statusAfter` | appendix | On which dates a tube was measured, and the status of each date |
| `largestDiameterMm`, `lengthMm`, `wallMm`, `fatDifferenceHu`, `possibleAppendicoliths` | appendix | The changes of the tube. They have `notJudged` instead of a verdict unless the appendix was `found` on both dates |
| `foci` | entheses | The foci of both dates with the changes of `longestMm` and `volumeMm3`. `status` is `both`, `onlyBefore`, `onlyAfter`, or `notComparable` when the site was not assessed on the other date |
| `iliopsoas` | entheses | The changes of area and density of both muscles |

`body/compare` also gives `sideBySide`: the values of both dates in rows, with the
stated weight and height first, and the `days` between them. `statedBefore` and
`statedAfter` are the `stated` of each date. The statuses are those of [`spine`](#post-v1dicomspine).

## GET /v1/dicom/report

Everything stored and measured about a study. What it holds is in
[Study report](DICOM.md#study-report). Only `measureMissing` makes the request store
something: the results of the analyses it runs.

| Parameter | Default | Meaning |
|---|---|---|
| `collection`, `study` | | Required. `study` is the key of the study, `dicom/{studyUid}` |
| `format` | `json` | `json` or `text` |
| `deidentify` | `false` | `true` leaves out keys, the subject and dates |
| `referenceCollection` | | Collection with studies of other subjects to compare the organs with, on which you need `read` |
| `references` | `true` | [Reference values](#reference-values) beside the measurements: `true`, `false`, or ids with commas between them |
| `measureMissing` | `false` | `true` first makes the [analyses of a whole series](DICOM.md#spine-aorta-and-body) in every study of the subject up to this one that has no result, for up to 5 minutes |

Shortened to one organ with one measure:

```json
{
  "schemaVersion": 1,
  "generatedAt": "2025-03-05T09:30:00Z",
  "software": "mddbd 2.19.16",
  "deidentified": false,
  "study": {"key": "dicom/2.25.1003", "subjectId": "SUBJ-001", "studyDate": "2025-03-04", "modality": "CT"},
  "series": [
    {"ref": "series1", "key": "dicom/2.25.1003/2.25.2003", "kernel": "K40", "patientPosition": "HFS", "contrastStated": "no", "contrastSeen": false, "measures": []}
  ],
  "organs": [
    {
      "organ": "left kidney",
      "seriesRef": "series1",
      "maskKey": "dicom/2.25.1003/2.25.2003/masks/left-kidney",
      "method": "regionGrow",
      "located": true,
      "confidence": 0.8,
      "incomplete": false,
      "measures": [
        {
          "name": "volumeMl",
          "value": 160.2,
          "unit": "ml",
          "uncertainty": {"plusMinus": 5.9, "basis": [{"source": "voxelSize", "plusMinus": 5.2}, {"source": "threshold", "plusMinus": 2.8}]}
        }
      ],
      "overTime": {"dates": [], "changes": [], "trends": [], "trendNote": "A trend needs values from at least 3 dates; there are 1."},
      "notes": []
    }
  ],
  "notReviewed": [],
  "kidneyAsymmetry": [],
  "findings": {"confirmed": [], "unconfirmed": [], "rejected": [], "seenBeforeOnly": []},
  "referenceSets": [],
  "glossary": [{"term": "volumeMl", "meaning": "Volume of the voxels inside the outline."}],
  "limits": ["Only organs with a mask are measured, and the spine, the aorta, the body, the abdominal wall, the bowel, the vessels, the appendix and the attachments of tendons when they have a section. Everything outside them, and every organ that is not listed, was not looked at."],
  "disclaimer": "Decision support for a clinician. The report contains measurements and suggestions and is no diagnosis."
}
```

Every number is a measure with `name`, `value` and `unit`, and where they apply
`uncertainty`, `ci95` and `comparedWith`, the limit it was set against. The names
are listed under [Measures](DICOM.md#measures). `at` says where a value was measured
when a name has several places, such as `L3` or `left common iliac artery`.

| Field | Meaning |
|---|---|
| `source`, `model`, `otherOutlines` of an organ | Where its outline comes from, and the outlines of the same organ that were [not used](DICOM.md#which-outline-counts) |
| `notReviewed` | Organs whose mask could not be used, with the `reason` |
| Entry of `findings` | `id`, `organ`, `kind` (`denseFocus`, `densityArea`, `unusualRegion`, `liverDensity`), `suggestion`, `meaning` in words, `reasons`, `confidence`, `place`, `measures` and `overTime`. A decided one has `decidedAt`, `decidedBy` and `decisionKey`, an unusual region `unlikeSets` and `percentiles` |
| `overTime.dates` | `studyDate`, `daysBefore` the study, `when` in words, `measures`, and for a dense focus `classification`, `reason`, `place` and `expectedFalseMarkRate` |
| `overTime.changes` | `days` between two dates and `differences`: `difference`, `percent` and `perYear`, each with `value` and `uncertainty`, and `beyondMeasurementError` |
| `overTime.trends` | `slopePerYear` with `standardError`, `ci95` and the number of `points` |
| `spine`, `aorta`, `body`, `wall`, `bowel`, `vessels`, `appendix`, `entheses` | `measures`, `notes`, `overTime` and, for all but `body`, the `decisions` of a clinician about the places to review, of an [analysis](#post-v1dicomspine). Absent when no date was measured. `measures` is empty when only earlier dates were |
| `stoneFacts` | The dense foci of the kidneys [measured as possible stones](DICOM.md#measurements-of-a-stone): the ID of the `finding`, `organ`, `measures`, `third`, `planningFactors`, `outcomeEstimates`, `history` and `statement`. Absent when there are none |
| `references` of an organ, `spine`, `aorta` and `body` | [Reference values](#reference-values). Absent when there are none |
| `patient` | `facts`, the [facts](DICOM.md#patient-facts) that hold at the study with `source`, `measuredDaysFromStudy`, `outsideWindow` and `warning` for one taken [too long before or after](DICOM.md#which-value-is-used) and, when the files say otherwise, `statedInFiles`. `derived`, the [calculated values](DICOM.md#calculated-values) with `formula`, `inputs`, `uncertainty` and `lowerBound`, which is `true` when a part of what was measured lay outside the scan. `missing`, the facts that are not known with the `values` each would give. The `study` has the same sex, age band, weight and height |
| `entered` | Notes, results and laboratory values a clinician entered for the study, or for an `organ` or a `finding` of the report: `kind`, `date`, `daysFromStudy`, `examination`, `items`, `conclusion`, `note`, `enteredBy`, `attachmentCount` |
| `referenceSets` | What each organ was compared with: `set`, `referenceSize`, `insufficientReference`, `demographics` and `expectedFalseMarkRate` |

In the sections of the analyses `overTime` has more:

| Field | Meaning |
|---|---|
| `dates[].seriesKey` | The series that was measured, or that can be |
| `dates[].notMeasured` | Why a date has no measures |
| `dates[].toReview`, `dates[].limits` | What reached a limit at this date, and what makes its measurements less certain |
| `dates[].notes` | Where something was measured, such as the widest place between the rectus muscles |
| `changes[].overall` | `true` for the change from the first to the last date, which follows the changes from date to date when there are three or more |
| `changes[].differences[]` | Also `at`, `before`, `after` and `flagged`, which is `true` when the change is one to review. `beyondMeasurementError` is absent when the change cannot be held against its error |
| `trends[].at` | The place the line is of |

`schemaVersion` grows when a field is removed or changes its meaning. New fields do
not change it, so ignore those you do not know.

| Status | Meaning |
|---|---|
| `403` | No `read` on the collection or on `referenceCollection` |
| `404` | There is no such study |
| `409` | `reason: nothingMeasured`: no organ of the study has a usable mask, and there is no analysis of a whole series, neither of this study nor of an earlier one. Without a `reason`, measuring took longer than a minute |
| `503` | Another report is being made, or both places for reviews are taken. `Retry-After` is 10 seconds |

## POST /v1/dicom/mask

Stores one mask per label of a label volume made by another program. The
layout of the volume and an example are in
[Importing a mask](DICOM.md#importing-a-mask).

The request is a multipart form. Send each field once, with `volume` last:

| Field | Meaning |
|---|---|
| `collection`, `key` | Required. `key` is the key of the series |
| `labels` | Required. JSON object from value, `"1"` to `"255"`, to label |
| `volume` | Required. One byte per voxel, raw or gzip |

The answer has the status `201`. `masks` holds an object like the answer of
`/v1/dicom/segment` for each stored mask, without `report`. `problems` lists
the labels without a mask:

```json
{"masks": [], "problems": [{"value": 2, "label": "Spleen", "message": "the volume has no voxel with this value"}]}
```

| Status | Reason |
|---|---|
| `400` | A field is missing, repeated or after `volume`; two labels give the same key; the volume is damaged or has another length than slices × rows × columns |
| `408` | The body arrives at less than 16 KiB per second |
| `409` | The series is not calibrated or not completely imported, or the masks take [too much memory](DICOM.md#importing-a-mask) |
| `413` | The volume is larger than one byte per voxel, or the other fields are larger than 256 KiB |
| `429` | Rate limit, or the user is already sending 4 [large uploads](DICOM.md#limits) |
| `503` | Two imports, of images or masks, are already running, the server is receiving 16 large uploads, or no memory is left for more masks |

The server looks for a free place among the imports when it has received the
volume, so this `503` can come after the whole transfer.

There is no MCP tool for this route.

## Segmentation model

These routes use the [segmentation model](DICOM.md#using-a-segmentation-model) the operator
connected. Without one they answer `409` with `reason: notConfigured`. On a server without
authentication the answer is `403` with `reason: noAuth`.

| Route | Needs | Parameters |
|---|---|---|
| `GET /v1/dicom/segmenter` | `read` | `collection`. Describes the model and lists the jobs of the collection, the latest first |
| `POST /v1/dicom/segmenter/run` | `write` | `collection`, and `key` of a series or `study`. `allowRecognizable: true` also sends a series that shows a head or face |
| `GET /v1/dicom/segmenter/job` | `read` | `collection`, `id` |
| `POST /v1/dicom/segmenter/cancel` | `write` | `collection`, `id`. Masks that were stored stay |

`GET /v1/dicom/segmenter` answers also when the service cannot be reached; `problem` then says so:

```json
{
  "contractVersion": 1,
  "model": {"id": "threshold-example", "version": "1"},
  "ready": true,
  "structures": [{"name": "kidney_left", "organ": "leftKidney", "stored": true}, {"name": "dense", "stored": true}],
  "embeddingDimension": 0,
  "maxJobs": 1,
  "jobs": []
}
```

`run` answers `202` with a job, and `job` and `cancel` with its present state:

```json
{
  "id": "0f8e5c1b7a9d4e6f8a0b2c3d4e5f6071",
  "collection": "imaging",
  "state": "done",
  "startedAt": "2025-03-05T09:30:00Z",
  "finishedAt": "2025-03-05T09:34:10Z",
  "series": [
    {
      "key": "dicom/2.25.1003/2.25.2003",
      "state": "done",
      "model": {"id": "threshold-example", "version": "1"},
      "masks": [
        {
          "key": "dicom/2.25.1003/2.25.2003/masks/threshold-example-1-leftkidney",
          "label": "Left kidney",
          "structure": "leftKidney",
          "organ": "leftKidney",
          "voxelCount": 91234,
          "volumeMm3": 160200,
          "confidence": 0.93
        }
      ],
      "notStored": [{"name": "spleen", "reason": "empty", "message": "the model found no voxel of it"}]
    }
  ]
}
```

| Field | Values |
|---|---|
| `state` of the job | `running`, `done` when at least one series was, `failed`, `cancelled` |
| `state` of a series | `waiting`, `sending`, `queued`, `running`, `storing`, `done`, `failed`, `cancelled`, `skipped`. `progress` from 0 to 1 is there when the model gives it |
| `reason` of a series | Skipped: a reason of the table below. Failed: `busy`, `failed` or `lost` by the service, `invalidAnswer`, `refused` by the service, `timeout`, `unreachable`, `internal` |
| `reason` in `notStored` | `empty`, `leftOut` by the operator, `decided`: a person confirmed, rejected or chose the stored mask of this model |

The server keeps the last 100 finished jobs until it restarts.

| Status of `run` | `reason` |
|---|---|
| `409` | `notCT`, `geometry`, `burnedIn` or `recognizable`: [the series must not be sent](DICOM.md#sending-a-series). `noSeries`: no series of the study can be, with the causes in `messages`. `running`: a job has the series already, `job` is its ID |
| `503` | `busy`: as many jobs run as the server allows. `Retry-After` is 60 seconds |

### POST /v1/dicom/mask/current

Chooses which of several outlines of an organ [counts](DICOM.md#which-outline-counts). Needs
`write` and takes `collection` and `mask`, the key of the mask.

```json
{
  "collection": "imaging",
  "seriesKey": "dicom/2.25.1003/2.25.2003",
  "organ": "leftKidney",
  "outlines": [
    {"maskKey": "dicom/2.25.1003/2.25.2003/masks/threshold-example-1-leftkidney", "label": "Left kidney", "source": "segmenter", "model": {"id": "threshold-example", "version": "1"}, "reviewStatus": "candidate", "current": true, "currentSince": "2025-03-05T10:00:00Z"},
    {"maskKey": "dicom/2.25.1003/2.25.2003/masks/left-kidney", "label": "Left kidney", "source": "builtin", "reviewStatus": "candidate", "current": false}
  ]
}
```

`409` has the reason `noOrgan` for a mask that shows no organ of the server, and `rejected`
for one a person rejected. A mask that is out of date gets `409` without a reason. There is no MCP tool for this route.

### The segmentation service

This section is for people who write the service that `MDDB_DICOM_SEGMENTER_URL` points to.
[`examples/dicom-segmenter`](https://github.com/tradik/mddb/tree/main/examples/dicom-segmenter)
is one in Python, with an `openapi.yaml` of the interface. It describes version 1 of the
contract.

Every request has `Authorization: Bearer` with the configured token. MDDB follows no redirects.

| Request | Answer |
|---|---|
| `GET /v1/info` | `200` with JSON, within 5 seconds |
| `POST /v1/jobs` | `202` when the job is taken, `429` or `503` when it cannot be now |
| `GET /v1/jobs/{jobId}` | `200` with `{"state": "running", "progress": 0.4}`. States: `queued`, `running`, `done`, `failed`. `progress` is optional |
| `GET /v1/jobs/{jobId}/result` | `200` with the result once the state is `done` |
| `DELETE /v1/jobs/{jobId}` | `204`. Sent after every job, also one that failed or was cancelled: stop the work and delete the volume and the result |

If the server stops, no `DELETE` comes. Drop a job that nobody has asked about for about 10 minutes.

`/v1/info`:

```json
{
  "contractVersion": 1,
  "model": {"id": "threshold-example", "version": "1"},
  "ready": true,
  "structures": ["liver", "kidney_left"],
  "embeddingDimension": 0
}
```

Change `version` whenever the results change. MDDB keeps the masks of each version apart and
compares vectors only within one.

#### The volume

The body of `POST /v1/jobs` is `application/gzip`, sent in chunks. Unpacked, it is one line of
JSON, a line feed, and one signed 16-bit little-endian number per voxel. The columns of a row come
first, then the rows, then the slices.

```json
{"contractVersion":1,"jobId":"5b1f0c9e7d3a4f62b8e0a1c4d7f92e36","unit":"HU","dataType":"int16","grid":{"slices":300,"rows":512,"columns":512,"originMm":[-200,-180,-900],"columnStepMm":[0.8,0,0],"rowStepMm":[0,0.8,0],"sliceStepMm":[0,0,1]}}
```

`originMm` is the centre of the first voxel; the three steps lead to the
next column, row and slice. All are in mm on the axes of the patient: x grows to the left, y to the
back and z to the head. The steps need not lie along the axes, and the slices can run either way.
Pixels outside the image are −1024. `jobId` is random and says nothing about the series.

#### The result

The body is `application/gzip` of the same form: a line of JSON, a line feed, then the numbers.

```json
{"contractVersion":1,"jobId":"5b1f0c9e7d3a4f62b8e0a1c4d7f92e36","model":{"id":"threshold-example","version":"1"},"grid":{"slices":300,"rows":512,"columns":512,"originMm":[-200,-180,-900],"columnStepMm":[0.8,0,0],"rowStepMm":[0,0.8,0],"sliceStepMm":[0,0,1]},"structures":[{"label":1,"name":"liver","confidence":0.97}],"embeddings":{"dimension":128,"structures":[1],"patches":{"originMm":[-190,-170,-890],"stepMm":8,"sizeMm":16,"dimensions":[48,48,36],"count":5120}}}
```

After the line follow, without gaps:

1. The labels: one byte per voxel, in the order of the volume. 0 is the background.
2. For each label in `embeddings.structures`, a vector of `dimension` little-endian 32-bit floats
   for the structure as a whole.
3. For each of the `count` patches, three unsigned 16-bit little-endian numbers, its position along x, y and z
   in the grid of the patches, and its vector.

`embeddings` can be left out, and so can `structures` or `patches` in it. The patches lie on a grid
along the axes of the patient: `originMm` is the centre of the first place, `stepMm` the distance
between two and `sizeMm` the side of the cube that a vector describes. Send only places that matter,
such as those inside a structure.

MDDB refuses the whole result as `invalidAnswer` when:

- the contract version, `jobId` or `grid` is not that of the request;
- the labels hold a value that `structures` does not list, or a label is listed twice;
- a name is empty, longer than 128 bytes, or more than one line of printable text;
- a confidence is not between 0 and 1, or a vector holds a number that is not finite;
- there are fewer or more bytes than the first line announces;
- it exceeds a limit:

| Limit | Value |
|---|---|
| Result as sent | 128 MiB |
| First line | 1 MiB |
| Structures | 255 |
| Length of a vector | 2048 |
| All vectors | 64 MiB |
| Patches | 65,536, on at most 1024 places along an axis |
| `stepMm`, `sizeMm` | 1 to 200 |

## POST /v1/dicom/describe

Sends slices of a series as images to the configured language model, which is
usually a service outside the server, and stores the text it writes under the
series. The route is off by default. What is sent, how to switch it on and which
images are refused is in
[Machine-written descriptions](DICOM.md#machine-written-descriptions).

| Field | Default | Meaning |
|---|---|---|
| `collection`, `key` | | Required. `key` is the key of the series |
| `slices` | | 1 to 16 different slices to send. Not together with `count` or `mask` |
| `count` | `8` | How many slices to send, 1 to 16, spread evenly over the series |
| `mask` | | Key of a mask of this series: `count` is spread over the slices it reaches |
| `window` | window of the series | `center` and `width`, both needed. All images are drawn with the same window |
| `language` | `en` | BCP 47 tag of the language to write in, such as `pt-BR` |
| `focus` | | What to pay attention to, at most 500 characters. Sent as typed, so it must not identify a person |
| `allowRecognizable` | `false` | Send images of a series that shows a head or a face |

```bash
curl -s -X POST http://localhost:11023/v1/dicom/describe \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"collection": "imaging", "key": "dicom/2.25.1001/2.25.2001", "slices": [100, 120, 140], "language": "en"}'
```

```json
{
  "description": {
    "key": "dicom/2.25.1001/2.25.2001/descriptions/1767139200000-k3v9q2xa",
    "text": "Slice 101 shows both lungs and the trachea. ...",
    "model": "model-that-accepts-images",
    "sliceIndexes": [100, 120, 140],
    "window": {"center": 40, "width": 400},
    "createdAt": 1767139200,
    "language": "en",
    "orientation": "standard",
    "reviewStatus": "candidate",
    "disclaimer": "Written by a language model from selected images. A draft for review by a qualified person; not a diagnosis.",
    "stale": false,
    "seriesKey": "dicom/2.25.1001/2.25.2001",
    "warning": "The source does not say whether this image contains burned-in text, which may identify a person."
  }
}
```

Show `disclaimer` with the text, and the text as plain text. The text counts
slices from 1, `sliceIndexes` from 0. With `orientation: unknown`,
[left and right in the text are not reliable](DICOM.md#left-and-right). The text
is cut to 16 KiB. `warning` is present when the file does not say whether the
images contain burned-in text.

| Status | `reason` | Meaning |
|---|---|---|
| `403` | `off` | `MDDB_DICOM_DESCRIBE` is not `true` |
| `403` | `noAuth` | The server runs without authentication |
| `409` | `notConfigured` | The URL, the key or the name of the describing model is missing, or the server may not call the URL |
| `409` | `burnedIn` | The series is marked as containing burned-in text, or does not say so under `MDDB_DICOM_BURNED_IN=strict` |
| `409` | `recognizable` | The series shows a head or a face and the request has no `allowRecognizable: true` |
| `502` | | The model could not be reached, refused the request, did not answer in time or returned no text. Nothing is stored, but the images may have been sent. `providerStatus` gives the HTTP status when the model's service answered with an error |
| `503` | | Another description is being made. `Retry-After` is 15 seconds |
| `507` | | A quota of the collection is used up |

`403` without a `reason` means that the caller has no `write` permission. There
is no MCP tool for this route.

## POST /v1/dicom/explain

Has the configured language model explain the results of a study to the patient,
and stores the text as a draft. What is sent and what the text may be used for is in
[Explanation for the patient](DICOM.md#explanation-for-the-patient). The route is off
by default and shares the settings of [`describe`](#post-v1dicomdescribe).

| Field | Default | Meaning |
|---|---|---|
| `collection`, `key` | | Required. `key` is the key of the study |
| `language` | `en` | BCP 47 tag of the language to write in |
| `readingLevel` | `standard` | `standard` or `simple` |
| `focus` | | What to explain in more detail, at most 500 characters |
| `includeOutcomeEstimates` | `false` | Also send the [published rates of success](DICOM.md#published-rates-of-success) and the reference points of the stones a clinician confirmed |

```json
{
  "explanation": {
    "key": "dicom/2.25.1003/explanations/1767139200000-k3v9q2xa",
    "studyKey": "dicom/2.25.1003",
    "status": "draft",
    "text": "The scan shows a small stone in your left kidney. ...",
    "language": "en",
    "readingLevel": "simple",
    "model": "model-name",
    "createdAt": 1767139200,
    "sent": {"instructions": "You explain the results of a CT scan ...", "message": "Write in the language ..."},
    "disclaimer": "Written with a language model from the results of your study and checked by your clinician. ...",
    "notice": "This text is not approved. Do not give it to the patient before a clinician has checked and approved it."
  },
  "notIncluded": []
}
```

`text` is plain text without links. Show `notice` with every text that has one, and
`disclaimer` with an approved one. `notIncluded` has the keys of confirmed findings
that were not sent.

| Status | `reason` | Meaning |
|---|---|---|
| `400` | | A field is wrong, or `focus` holds the ID, the name or a date of the patient |
| `403` | `off`, `noAuth` | As for `describe` |
| `404` | | There is no such study |
| `409` | `notConfigured` | The describing model is not set up |
| `409` | `nothingMeasured` | The study has nothing to [report](#get-v1dicomreport) |
| `502` | | The model did not give a text. Nothing is stored, but the results may have been sent |
| `503` | | Another description or explanation is being made. `Retry-After` is 15 seconds |

There is no MCP tool for the three routes about explanations.

## POST /v1/dicom/explain/approve

Stores the text a clinician releases for the patient. The draft stays as it is.

| Field | Meaning |
|---|---|
| `collection`, `key` | Required. `key` is the key of the draft |
| `text` | Required. The text as the patient gets it, at most 16 KiB. Markup is removed |

The answer has the form of `explain`. `explanation` has `status: approved`,
`draftKey`, `approvedBy` and `approvedAt`, and no `notice`. Approving the same draft
again replaces the approved text. The user is always the one signed in, so a server
without authentication answers `403` with `reason: noAuth`.

## GET /v1/dicom/explanations

The explanations of a study, oldest first, as a list of the objects above. The
parameters are `collection` and `key`, the key of the study. Callers without `write`
get approved ones only. `status` is `draft`, `approved`, or `altered` for a text that
was changed after it was stored.

## Clinical events

What clinicians enter about a subject ([Clinical events](DICOM.md#clinical-events)).
All but the first route need `write`.

| Route | Fields |
|---|---|
| `GET /v1/dicom/events` | `collection`, `subjectId`; `kind` lists one kind only, and `history=true` adds the earlier versions of each event under `versions` |
| `POST /v1/dicom/events/add` | `collection`, `subjectId` and the fields below. Answers `201` with the event |
| `POST /v1/dicom/events/update` | `collection`, `key` and all fields below: one that is left out is emptied. `revision`, optional, refuses the change when somebody else changed the event since |
| `POST /v1/dicom/events/delete` | `collection`, `key`. Deletes the event with its earlier versions and answers `{"deleted": "<key>"}` |

| Field | Meaning |
|---|---|
| `date` | Required. `YYYY-MM-DD`, `YYYY-MM` or `YYYY`, not in the future |
| `kind` | Required. One of the [kinds](DICOM.md#clinical-events) |
| `side` | `left`, `right` or `both` |
| `organ` | An organ the server finds, such as `leftKidney`, or `kidney`, `ureter`, `bladder`, `aorta`, `spine`, `lung`, `heart`, `pancreas`, `bowel`, `other` |
| `finding` | Key of the finding or the mask the event belongs to |
| `clearedConfirmedByImaging` | `yes`, `no` or `unknown`, for a treatment or a passage |
| `test`, `value`, `unit` | For `laboratory`, which needs `test`. `value` needs `unit`. The allowed tests and units are in [openapi.yaml](/docs/api/openapi.yaml) |
| `study`, `event` | Key of a study, and of an event or a result, of the same subject that the entry belongs to |
| `examination`, `items`, `conclusion` | For `result`, which needs `examination` and `items` or a `conclusion` of at most 5000 characters |
| `note` | Free text, at most 2000 characters. Required for `note` |

An entry of `items`, of which there can be 100:

| Field | Meaning |
|---|---|
| `name` | Required. The name on the result, at most 200 characters |
| `value` or `text` | One of the two is required: a number, or a value in words |
| `unit` | The unit on the result, at most 40 characters |
| `low`, `high`, `rangeText` | The range stated on the result, as numbers or in words |
| `flag` | How the laboratory marked the value: `low`, `normal`, `high` or `unknown` |

```json
{
  "key": "dicom/events/5f1c0a9be2d74c33",
  "subjectId": "SUBJ-001",
  "datePrecision": "day",
  "date": "2023-05-12",
  "kind": "shockWave",
  "side": "left",
  "organ": "kidney",
  "clearedConfirmedByImaging": "unknown",
  "createdBy": "dr.kim",
  "createdAt": 1767000000,
  "revision": "…"
}
```

`createdAt` and `changedAt` are Unix seconds. `404` with `reason: noSubject` means that
the collection has no study of the subject, and `409` with `reason: changed` that the
`revision` is no longer the current one.

### Attached files

[Files](DICOM.md#attached-files) of an event or a result.

| Route | Fields |
|---|---|
| `POST /v1/dicom/attachments/add` | A `multipart/form-data` form with `collection`, `event`, the key of the event, `name`, optional, and last `file`. Needs `write`. Answers `201` with the attachment |
| `GET /v1/dicom/attachments` | `collection`, `key`. Needs `read`. Answers with the file |
| `POST /v1/dicom/attachments/delete` | `collection`, `key`. Needs `write`. Answers `{"deleted": "<key>"}` |

Events list their files under `attachments`:

```json
{
  "key": "dicom/events/5f1c0a9be2d74c33/attachments/9b2e6c1d40aa7f58",
  "name": "blood.pdf",
  "type": "application/pdf",
  "sizeBytes": 48213,
  "sha256": "…",
  "createdBy": "dr.kim",
  "createdAt": 1767000000
}
```

`type` is `application/pdf`, `image/png`, `image/jpeg` or `text/plain; charset=utf-8`. A
download has it as `Content-Type`, with `Content-Disposition: attachment`,
`X-Content-Type-Options: nosniff` and a `Content-Security-Policy` that allows nothing.

`413` means that the file is larger than `MDDB_DICOM_MAX_ATTACHMENT_BYTES`, `415` that it
is of another type, and `409` that the event has 20 files already. `503` means that the
server is receiving as many large uploads as it allows; send the file again later.

## Patient facts

What clinicians enter about a patient ([Patient facts](DICOM.md#patient-facts)). `set`
and `delete` need `write`.

| Route | Fields |
|---|---|
| `GET /v1/dicom/facts` | `collection`, `subjectId`; `history=true` adds the earlier versions of each entered fact under `versions` |
| `GET /v1/dicom/facts/needed` | `collection`, `subjectId`. The missing facts |
| `POST /v1/dicom/facts/set` | `collection`, `subjectId` and `facts`, 1 to 50 entries. Answers with all facts of the subject |
| `POST /v1/dicom/facts/delete` | `collection`, `key`. Deletes an entered fact with its earlier versions and answers `{"deleted": "<key>"}` |

An entry of `facts` has the `fact` and either a `value`, a number, or an `answer`. A
height, a weight or a waist also needs `date`, `YYYY-MM-DD` and not in the future. The
others have no date and may have a `year`, except the sex and the year of birth. A fact
that is there already, for the same `date`, is changed. The facts are stored one after
the other. When one cannot be stored, those before it stay, and the same request can be
sent again.

The answer of `GET /v1/dicom/facts`, shortened to one entry in each list:

```json
{
  "collection": "imaging",
  "subjectId": "SUBJ-001",
  "facts": [
    {"source": "clinician", "key": "dicom/facts/3b0c44298fc1c149afbf4c89/patientHeightM/2024-05-01", "fact": "patientHeightM", "date": "2024-05-01", "value": 1.65, "createdBy": "dr.kim", "createdAt": 1767000000}
  ],
  "kinds": [
    {"fact": "patientHeightM", "question": "Height", "unit": "m", "dated": true, "low": 0.2, "high": 2.6, "hasYear": false, "optional": false}
  ]
}
```

`source` is `clinician`, or `dicom` for a value the files state, which has the
`studyKey` in place of a `key`. `kinds` has every fact that can be entered, with a
question to ask, its unit, the allowed numbers or `answers`, and in `maxDays` how far
from a study a value may lie to be used for it without a warning.

`needed` lists the missing facts in the form of `kinds`, with `unlocks`, the names of the
[values](DICOM.md#calculated-values) that need the fact, and for a dated one `studies`,
those without a value near enough. `references` has the ids of the
[reference values](#reference-values) that wait for the fact. `ofScan` lists facts that
the latest scan does not state, such as the tube voltage (`kvp`), with the `entries`
that wait for each.

`404` with `reason: noSubject` means that the collection has no study of the subject, and
`409` with `reason: changed` that somebody else changed the fact at the same time.

## GET /v1/dicom/history

The [history of a subject](DICOM.md#history-of-a-subject). The parameters are
`collection`, `subjectId` and `deidentify`, `false` by default.

| Field | Meaning |
|---|---|
| `entries` | What happened, oldest first. `type` is `study`, `event`, `decision`, `conclusion`, `explanation` or `calculation`, and the field of that name has the details. `ref` names the entry within the answer |
| `decision` | `status`, `decidedBy`, and `findingRef` with the `ref` of a finding, or `place` with the `analysis` that listed it, its `state` (`listed`, `notListed` or `notAnalysed`) and the `name` of a listed one |
| `daysFromFirst`, `daysSincePrevious` | Days from the first entry and from the one before. An event known by month or year counts from its first day |
| `organs` | For each organ its `volumeMl`, `meanHu` and their errors at every study. `state` is `measured`, `stale` or `notAnalysed` |
| `findings` | For each finding what every study shows at its place. `state` is a [classification](DICOM.md#the-place-of-a-focus-on-other-dates) or `notAnalysed` |
| `patient` | The [facts](DICOM.md#patient-facts) with their sources, and for every study the age band, the calculated values under `derived`, and `missingFacts` |
| `studiesTotal`, `truncated` | Number of studies, and whether the oldest were left out |

Shortened to two entries:

```json
{
  "collection": "imaging",
  "subjectId": "SUBJ-001",
  "deidentified": false,
  "studiesTotal": 2,
  "truncated": false,
  "entries": [
    {"type": "study", "ref": "study1", "date": "2023-03-02", "daysFromFirst": 0, "study": {"key": "dicom/2.25.1001", "modality": "CT", "series": []}},
    {"type": "event", "ref": "event1", "date": "2023-05-12", "datePrecision": "day", "daysFromFirst": 71, "daysSincePrevious": 71, "event": {"key": "dicom/events/5f1c0a9be2d74c33", "kind": "shockWave", "side": "left"}}
  ],
  "organs": [],
  "findings": [],
  "disclaimer": "What is stored and entered about this patient, for a clinician to assess. …"
}
```

`404` with `reason: noSubject` means that the collection has no study of the subject.

## GET /v1/dicom/card

The [patient card](DICOM.md#patient-card). The parameters are those of
[`GET /v1/dicom/history`](#get-v1dicomhistory), and `404` means the same.

| Field | Meaning |
|---|---|
| `facts`, `flags` | The [facts](#patient-facts) with their sources. `flags` are those answered with a word such as `yes` |
| `studies` | The study entries of the history, each with `patientAgeBand`, `derived`, `missingFacts`, `organs`, `findings`, `notes` and `resultRefs`, the refs of the results that belong to it |
| `findings` | Each finding over the dates, as in the history |
| `events` | The other events, each with `notes` and `resultRefs` |
| `results` | One entry for each `examination`: its `entries`, with their notes, and `series` |
| `series` | `name`, `unit` and `points`, each with the `eventRef` of its result, `date`, `daysFromFirst`, `value`, and the `low`, `high` and `flag` of the result |
| `notes` | Notes that belong to no study and no event of the card |
| `decisions`, `conclusions`, `explanations`, `calculations` | The entries of the history of these types |

## POST /v1/dicom/hypotheses

[Compares the explanations](DICOM.md#comparing-explanations) for a dense focus that is
followed over time. It needs `read`, and `write` with `store`.

| Field | Default | Meaning |
|---|---|---|
| `collection`, `subjectId` | | Required |
| `focus` | | Required. `mask` with the key of the mask of the organ and `centre` with a voxel near the focus, `{"slice": 40, "row": 210, "column": 310}`; or `mask` alone with the key of the stored mask of the focus. `organ`, `denseMinHu` and `denseMinVoxels` as in a [review](#post-v1dicomreview) |
| `scenario` | the first | `id` of a scenario |
| `settings.factors` | | The inputs by their `id`: `{"value": …}`, `{"low": …, "high": …}` or all three, as fractions of 1 |
| `text`, `lang` | `false` | Adds the result as plain text. The text is in English |
| `store` | `false` | Stores the calculation under the study of its last scan |
| `deidentify` | `false` | Leaves out keys, the subject and dates |

The answer has `focus`, the `evidence` it used (`dates`, `events` with `used` and the
`reason` when one was left out, and `displacementMm`, the distance between the places
before the treatment and now), your `settings`, the `result`, and `stored` with the key
when it was stored. In `result`:

| Field | Meaning |
|---|---|
| `status` | `calculated`, `needsInput` or `notApplicable`. All three are answers with status `200` |
| `reasons` | Why the scenario does not fit |
| `hypotheses` | The explanations with `value`, `low` and `high` as fractions of 1, and the `classes` of the inputs they rest on. `value` is `null` while an input has none |
| `factors` | The inputs as used, each with its `class`, its `basis` and its `studies` |
| `missing` | The `id` of each input the clinician still has to give |
| `sensitivity`, `assumedShare` | How far each input alone moves the result, and the share of that from assumed inputs |
| `functions` | The result over single inputs, as points for a chart |
| `statement`, `method`, `notes` | Show the statement wherever you show the result |

| Status | `reason` | Meaning |
|---|---|---|
| `400` | `settings` | An input is unknown, measured, out of range, or the priors do not add up to 1 |
| `404` | `noSubject` | The collection has no study of the subject |
| `409` | `notFound` | No dense focus is followed at this place |
| `409` | `laterDate` | There are later masks of the organ than the review reaches, which covers nine dates. Name the focus in the mask of a later date |
| `409` | `otherSubject` | The mask is of another subject |
| `422` | `eventDatePrecision` | A treatment is entered without its day, and a scan was made in the same month or year |
| `422` | `evidence` | The dates of the scans cannot be put in order |
| `503` | | Too many reviews at once. `Retry-After` gives the seconds to wait |

`GET /v1/dicom/hypotheses/stored` takes `collection`, `subjectId` and an optional `key`,
and lists the stored calculations. `outdated` holds `mask`, `laterScan` or `events` for
what has changed since. `recalculated: true` says that the stored result had been altered
and was worked out again from the stored inputs.

`GET /v1/dicom/hypotheses/scenarios` lists the scenarios with their explanations, their
inputs with a `hint` for each assumed one, and the studies. It takes no parameters and
is open to every signed-in user.

## MCP tools

These tools form the `imaging` toolset. They are listed while the module is
on and take the parameters of the routes.

| Tool | Route | Difference |
|---|---|---|
| `dicom_timeline` | `GET /v1/dicom/timeline` | |
| `dicom_image` | `GET /v1/dicom/image` | Returns the PNG as an image item with a text that holds the values of the headers; `maxSize` is at most 1536 |
| `dicom_measure` | `POST /v1/dicom/measure` | |
| `dicom_compare` | `POST /v1/dicom/compare` | |
| `dicom_segment` | `POST /v1/dicom/segment` | Stores a mask, so it needs `write` |
| `dicom_organs` | `POST /v1/dicom/organs` | Stores masks, so it needs `write` |
| `dicom_review` | `POST /v1/dicom/review` | Leaves out `novelty.grid.scores`, and of `stoneFacts` the lines, places and sources of error unless `stoneFacts.full` is `true` |
| `dicom_segmenter`, `dicom_segmenter_job` | `GET /v1/dicom/segmenter`, `/segmenter/job` | |
| `dicom_segmenter_run`, `dicom_segmenter_cancel` | `POST /v1/dicom/segmenter/run`, `/segmenter/cancel` | Need `write`. `dicom_segmenter_run` is there only with `MDDB_DICOM_MCP_SEGMENTER=true`, and so is `prefer` of `dicom_segment` and `dicom_organs`. It has no `allowRecognizable`: only a person can send a head or face |
| `dicom_report` | `GET /v1/dicom/report` | JSON only. `deidentify` is `true` unless the call says `false` |
| `dicom_history` | `GET /v1/dicom/history` | `deidentify` is `true` unless the call says `false`. Notes, results, laboratory values, facts and user names are left out in both cases. With `MDDB_DICOM_MCP_IDENTIFIERS=true` only typed text is |
| `dicom_hypotheses` | `POST /v1/dicom/hypotheses` | Stores nothing. `deidentify` is `true` unless the call says `false` |
| `dicom_spine`, `dicom_aorta`, `dicom_body` | `POST /v1/dicom/spine`, `/aorta`, `/body` | Give the values and the marks. `full: true` adds everything, with outlines and cross-sections. They store no masks |
| `dicom_wall`, `dicom_bowel`, `dicom_vessels` | `POST /v1/dicom/wall`, `/bowel`, `/vessels` | The same. The vessels leave out their cross-sections without `full: true` |
| `dicom_appendix`, `dicom_entheses` | `POST /v1/dicom/appendix`, `/entheses` | The same. The appendix leaves out its cross-sections, and the attachments the foci that are no suggestion, without `full: true` |
| `dicom_wall_compare`, `dicom_bowel_compare`, `dicom_vessels_compare`, `dicom_appendix_compare`, `dicom_entheses_compare` | `POST /v1/dicom/wall/compare`, `/bowel/compare`, `/vessels/compare`, `/appendix/compare`, `/entheses/compare` | Give the changes. `full: true` adds everything |
| `dicom_spine_compare`, `dicom_aorta_compare`, `dicom_body_compare` | `POST /v1/dicom/spine/compare`, `/aorta/compare`, `/body/compare` | Give the changes of the whole and those to review. `full: true` adds every single one. `sideBySide` is left out |

`references` has a shorter form in the tools: `studies` with each citation once,
`measurements` with their `results`, and the `statement`. The results say that the facts
about the patient are withheld, unless `MDDB_DICOM_MCP_IDENTIFIERS=true`.

```json
{"name": "dicom_image", "arguments": {"collection": "imaging", "key": "dicom/2.25.1001/2.25.2001", "index": 120, "center": 40, "width": 400}}
```

An MCP key [limited to one collection](MCP.md#scoped-keys-collections-read-only-a-chat-scenario-v2199)
and to the `imaging` toolset keeps a client away from everything else. Patient
names, IDs, birth dates, sexes, age bands, weights and heights, and what clinicians entered about the patient, are left out of what MCP clients get
([Identifiers and AI clients](DICOM.md#identifiers-and-ai-clients)).

### Images for an AI client

An image given to an MCP client reaches the model behind that client. A picture
can have a name burned into it, and the file may or may not say so.
`MDDB_DICOM_BURNED_IN` decides what is sent:

| The file says | `flagged` (default) | `strict` | `allow` |
|---|---|---|---|
| contains burned-in text | refused | refused | sent |
| nothing about burned-in text | sent with a warning | refused | sent |
| free of burned-in text | sent | sent | sent |
| has recognisable features, such as a face | refused | refused | sent with a warning |

When the files do not mention recognisable features and the body part is the
head, the neck or a part of the face, the image is not refused for that reason
and goes with the warning about faces under every setting.

A coronal or sagittal image goes through all slices, so one slice that is
marked as containing burned-in text is enough to refuse it. It counts as free of
burned-in text only when every slice is declared so.

The server goes by what the file says and does not look for text or faces in
the picture.
