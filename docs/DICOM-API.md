---
title: "Medical Imaging API"
slug: "docs/dicom-api"
description: "REST and MCP reference of the MDDB dicom module: timeline, images in three planes, measurements, masks, comparison across dates, 3D surfaces and machine-written descriptions, with a request and an answer for each."
status: publish
---

# Medical Imaging API

Reference of the routes and MCP tools of the `dicom` module. How to switch it
on, import studies and read the results is in [DICOM.md](DICOM.md); every
field is in [openapi.yaml](openapi.yaml).

## Common rules

- `POST /v1/dicom/segment`, `POST /v1/dicom/mask` and
  `POST /v1/dicom/describe` need `write` on the collection, and the other routes
  need `read`.
- A series is named by its key, `dicom/{studyUid}/{seriesUid}`, as the timeline
  returns it.
- Slices, rows and columns count from 0. A range `{"start": 100, "end": 140}`
  includes 100 and leaves out 140.
- Answers carry `Cache-Control: no-store`.
- Requests count towards the limit on heavy queries,
  `MDDB_SEARCH_MAX_CONCURRENT`, until their answer is ready to be sent.
  `/v1/dicom/segment` has [limits of its own](DICOM.md#large-series) instead,
  and so has [`/v1/dicom/describe`](#post-v1dicomdescribe).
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
made again. `descriptions` holds objects like the answer of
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

With `label`, the measures of a point are `volumeMm3` (the volume of the mask),
`scalar:meanHu`, and one `fraction:` per range, relative to all voxels of the
mask. A series without a usable mask has a point without measures, and a
caveat says so. When a series has several masks with the label, the one with
the last key is used. The check `maskMethod` withholds candidates when the
masks were made in different ways
([Comparing one structure](DICOM.md#comparing-one-structure)).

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
[shows a head or a face](DICOM.md#heads-and-faces). `asset.extras` in the file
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

## POST /v1/dicom/segment

Grows a region from points in a calibrated CT series, measures it and stores
it as a mask. How to choose the values is in
[Marking a structure](DICOM.md#marking-a-structure), with a complete request
and answer. The answer has the status `201`.

| Field | Default | Meaning |
|---|---|---|
| `collection`, `key` | | Required. `key` is the key of the series |
| `label` | | Required. Name of the structure, cut to 64 bytes |
| `name` | the label | Last part of the key of the mask, at most 64 bytes |
| `seeds` | | Required. 1 to 16 points `{"slice", "row", "column"}` inside the structure |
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
| `method` | `regionGrow`, or `imported` for a mask from `/v1/dicom/mask` |
| `voxelCount`, `volumeMm3` | Size. `volumeMm3` is absent when the size of a voxel is not known, and a lower bound when slices are missing |
| `meanHu`, `sdHu`, `minHu`, `maxHu` | Values inside the mask |
| `bounds` | The smallest `slices`, `rows` and `columns` that hold the mask |
| `report` | How the region grew, see below. Absent for an imported mask |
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
[what to change](DICOM.md#when-the-region-is-not-bounded). The other reasons for
`409` have no `report`: the series cannot be used, it is
[too large](DICOM.md#large-series), the work took longer than 60 seconds, or
another request changed the same mask meanwhile.

`503` means that two regions are being grown already, or that no memory is
left for another. `Retry-After` gives the seconds to wait.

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

## MCP tools

The five tools form the `imaging` toolset. They are listed while the module is
on and take the parameters of the routes.

| Tool | Route | Difference |
|---|---|---|
| `dicom_timeline` | `GET /v1/dicom/timeline` | |
| `dicom_image` | `GET /v1/dicom/image` | Returns the PNG as an image item with a text that holds the values of the headers; `maxSize` is at most 1536 |
| `dicom_measure` | `POST /v1/dicom/measure` | |
| `dicom_compare` | `POST /v1/dicom/compare` | |
| `dicom_segment` | `POST /v1/dicom/segment` | Stores a mask, so it needs `write` |

```json
{"name": "dicom_image", "arguments": {"collection": "imaging", "key": "dicom/2.25.1001/2.25.2001", "index": 120, "center": 40, "width": 400}}
```

An MCP key [limited to one collection](MCP.md#scoped-keys-collections-read-only-a-chat-scenario-v2199)
and to the `imaging` toolset keeps a client away from everything else. Patient
names, IDs and birth dates are left out of what MCP clients get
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
