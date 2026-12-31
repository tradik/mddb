---
title: "Medical Imaging (DICOM)"
slug: "docs/dicom"
description: "Import CT and X-ray studies in DICOM format into MDDB, mark structures as masks, measure them, compare one subject's studies over time, and view images in three planes and 3D surfaces over REST, MCP, the CLI and the admin panel."
status: publish
---

# Medical Imaging (DICOM)

The `dicom` module (v2.19.16) reads CT and X-ray studies in DICOM format. It
stores their technical data as documents and their pixels next to them, and
then answers questions about them:

- which studies a subject has, by date, with their series, findings and masks;
- what a slice looks like, or a coronal or sagittal image through all slices,
  as a PNG;
- which values a series or a part of it holds, with volumes in mm³;
- how large a structure is that you mark in a CT series, such as a kidney;
- how those values changed between studies of one subject;
- what the surface of a structure, or around a range of values, looks like in
  3D.

The same functions are open to programs over [REST](DICOM-API.md), to AI
clients over [MCP](DICOM-API.md#mcp-tools), and to people on the panel's
[Imaging page](#the-imaging-page) and in the [MDDB Viewer](VIEWER.md), a separate
web app for clinicians.

One function, off by default, sends images of a patient to a language model
outside the server and stores the text it writes:
[Machine-written descriptions](#machine-written-descriptions).

> The module reports measurements and candidates for a person to review. It
> makes no diagnosis, and it is not a medical device.

## Quick start

The module is off by default and needs a server with
[authentication](AUTHENTICATION.md) on.

1. Set a pseudonym key and restart the server:

   ```bash
   export MDDB_AUTH_ENABLED=true
   export MDDB_DICOM_PSEUDONYM_KEY="$(openssl rand -hex 32)"   # keep this value
   ```

2. Switch the module on, as an administrator, on the panel's *Features* page
   or over REST:

   ```bash
   curl -X PUT http://localhost:11023/v1/features/dicom \
     -H "Authorization: Bearer $TOKEN" -d '{"enabled": true}'
   ```

3. Import a study:

   ```bash
   mddb-cli --api-key "$MDDB_API_KEY" dicom import ./study --collection imaging
   ```

4. Open **Collections → Imaging** in the panel, or ask for the timeline of the
   subject ID that the import printed.

## Settings

The server reads the settings at start, also while the module is off, and
refuses to start when one is invalid.

| Variable | Default | Meaning |
|---|---|---|
| `MDDB_DICOM_PSEUDONYM_KEY` | not set | Secret of at least 32 bytes that turns a patient ID into a subject ID |
| `MDDB_DICOM_KEEP_IDENTIFIERS` | `false` | Store the patient's name, ID and birth date with the study |
| `MDDB_DICOM_KEEP_DESCRIPTIONS` | `false` | Store the free-text study and series descriptions, which can contain names |
| `MDDB_DICOM_MCP_IDENTIFIERS` | `false` | Give stored patient names, IDs and birth dates to MCP clients too ([Identifiers and AI clients](#identifiers-and-ai-clients)) |
| `MDDB_DICOM_BURNED_IN` | `flagged` | Which images MCP clients get: `flagged`, `strict` or `allow` ([MCP tools](DICOM-API.md#images-for-an-ai-client)) |
| `MDDB_DICOM_ALLOW_NO_AUTH` | `false` | Serve the module on a server without authentication |
| `MDDB_DICOM_MAX_UPLOAD_BYTES` | `1073741824` (1 GiB) | Largest DICOM file or ZIP in an upload |
| `MDDB_DICOM_MAX_SERIES_BYTES` | `1073741824` (1 GiB) | Largest series, counted as decoded pixels |
| `MDDB_DICOM_EMBED` | `false` | Send the module's documents to the embedding, reranking and chat providers ([Providers](#embedding-reranking-and-chat-providers)) |
| `MDDB_DICOM_DESCRIBE` | `false` | Let users with `write` send images of a series to a language model, which needs [settings of its own](#switching-it-on) |

While authentication is off, the import, the routes and the tools answer `403`
unless `MDDB_DICOM_ALLOW_NO_AUTH=true`. With authentication on, importing
images, making or importing a mask and requesting a description need `write` on
the collection. Everything else needs `read`.

`MDDB_FEATURES_FORCE_OFF=dicom` keeps the module off whatever the panel says.

### Subject IDs and the pseudonym key

Studies of one person are found by their `subjectId`. It comes from one of two
places:

- the `subjectId` sent with the import, which always wins;
- otherwise the pseudonym key. The server computes an HMAC-SHA-256 of the
  patient ID and its issuer and stores 32 hexadecimal digits of it. The same
  key and patient ID give the same subject ID in every import.

Without a key, an import that names no `subjectId` is refused. The same goes,
file by file, for images that hold no patient ID.

Keep the key apart from the database and its backups. Whoever has it can test
patient IDs against the stored subject IDs. After a change of the key, new
studies of a person get another subject ID than the old ones, and importing a
stored study again is refused, because it now belongs to
[another subject](#importing-again).

## What is stored

| Stored | Not stored |
|---|---|
| Pixels as the file holds them, compressed without loss | The original DICOM file |
| Subject ID, study date, modality, body part | Patient name, ID and birth date, unless `MDDB_DICOM_KEEP_IDENTIFIERS=true` |
| Study, series and frame of reference UIDs | Study and series descriptions, unless `MDDB_DICOM_KEEP_DESCRIPTIONS=true` |
| Slice geometry, kernel, tube voltage, whether a contrast agent was used | Other attributes, such as the institution, the physicians and private tags |
| Metadata and `ttl` sent with the import | File names |

Keep the original files if you need them: an export of the collection cannot
recreate them.

The result is pseudonymised data. It is not anonymous: UIDs and dates lead
back to the source system, a picture can have a name burned into it, and the
images or the surface of a head scan can show a face.

Some of the stored text comes from outside as it is written: the subject ID
and the metadata you send, the names and descriptions kept by the two `KEEP`
settings, the label of a mask, and the text of a machine-written description.
Keep patient data out of the ones you write yourself. The server accepts modality, body part, kernel and UIDs only
in the form DICOM gives them. In a file, an invalid modality becomes `OT`, and
an invalid body part or kernel is left out.

[Privacy](#privacy) describes who gets to see the data, and
[SECURITY.md](SECURITY.md#medical-images) which parts of an encrypted
collection stay readable on disk.

## Importing

### With the CLI

```bash
mddb-cli dicom import ./study --collection imaging
mddb-cli dicom import study.zip --collection imaging --subject SUBJ-001 --body-part CHEST
```

The command takes a directory, a ZIP or a single DICOM file. In a directory it
sends every file that has the DICOM marker (`DICM` at byte 128), whatever its
name, and follows no symbolic links. It splits a large directory into several
requests, and sends neither paths nor file names. When the server is busy and
answers `503`, the command waits as long as the server asks and sends the
request again, at most 6 times. Any other refusal, `429` included, ends it.

`--subject` applies to every file of the run, so import one subject at a time
with it. The command ends with exit code 1 when a series failed or stayed
incomplete, when the server refused files, or when nothing was stored.

### Over REST

DICOM files go to the ordinary upload route. Send `collection` before the
files:

```bash
curl -X POST http://localhost:11023/v1/upload \
  -H "Authorization: Bearer $TOKEN" \
  -F collection=imaging \
  -F subjectId=SUBJ-001 \
  -F bodyPart=CHEST \
  -F 'files[]=@study.zip'
```

| Field | Meaning |
|---|---|
| `collection` | Required, before the first file or in the query string |
| `file`, `files[]` | DICOM files, or ZIPs that hold them; recognised by content |
| `subjectId` | Subject of all files in the request, at most 128 bytes. Required without a pseudonym key |
| `bodyPart` | Body part, replacing the one the files name: up to 16 capital letters, digits, spaces and underscores, such as `CHEST` |
| `meta` | JSON object with further metadata for every document. Keys the import writes itself, such as `studyDate`, are refused; the subject ID goes in `subjectId` |
| `ttl` | Seconds until the documents expire; the pixels go with the series document |

`lang`, `key` and `maxSize` do not apply to DICOM files.

```json
{
  "added": 1,
  "updated": 0,
  "failed": 0,
  "studies": [
    {
      "key": "dicom/2.25.1001",
      "subjectId": "SUBJ-001",
      "series": [
        {
          "key": "dicom/2.25.1001/2.25.2001",
          "sliceCount": 300,
          "importState": "complete",
          "hasPixels": true
        }
      ]
    }
  ],
  "problems": [
    {"file": 1, "entry": 302, "message": "the file holds no image"}
  ],
  "skipped": 1
}
```

`added` and `updated` count series. `problems` names the first 100 DICOM files
that were left out, by number: `entry` is the place in the ZIP that is uploaded
file number `file`, or, without `file`, the place among the uploaded files. An
index (DICOMDIR) or a report has no image and does not count as `failed`.
`skipped` counts ZIP entries that are not DICOM.

The answer is `200` as soon as one series is stored, so check `failed` and the
`error` of each series.

| Status | Reason |
|---|---|
| `400` | No subject ID, an invalid `bodyPart`, a metadata key the import sets, or no image that could be imported |
| `403` | No `write` permission, or a server without authentication. A caller who may not write is refused before the files are read |
| `408` | The body arrives at less than 16 KiB per second, measured over a minute |
| `409` | The study is stored [for another subject](#importing-again), or the images do not match those already stored of the series, for example in size |
| `413` | A [limit](#limits) was passed |
| `429` | A write limit of the key or the tenant was reached, or the user is already sending 4 large uploads |
| `503` | Two imports are already running, or the server is receiving 16 large uploads. `Retry-After` gives the seconds to wait |
| `507` | A [quota](MULTI_TENANCY.md) of the collection is used up |

When a file comes before `collection`, the server cannot check the permission
or the size in time, and the whole request may hold only 101 MiB. If a client
cannot order its fields, put the collection in the query string:
`/v1/upload?collection=imaging`.

### Which files give pixels

| Transfer syntax | UID | Result |
|---|---|---|
| Implicit VR Little Endian | `1.2.840.10008.1.2` | Pixels |
| Explicit VR Little Endian | `1.2.840.10008.1.2.1` | Pixels |
| Deflated Explicit VR Little Endian | `1.2.840.10008.1.2.1.99` | Pixels |
| Explicit VR Big Endian | `1.2.840.10008.1.2.2` | Pixels |
| RLE Lossless | `1.2.840.10008.1.2.5` | Pixels |
| JPEG Lossless | `1.2.840.10008.1.2.4.57`, `1.2.840.10008.1.2.4.70` | Pixels |
| JPEG 2000 Lossless | `1.2.840.10008.1.2.4.90` | Pixels |
| JPEG 2000 | `1.2.840.10008.1.2.4.91` | Pixels when the image is compressed without loss, otherwise metadata only |
| The others under `1.2.840.10008.1.2.4.`, such as baseline JPEG and JPEG-LS | | Metadata only |

Images must be grayscale; colour images are stored without their pixels. A
series with metadata only has `hasPixels: false`, and the answer gives the
`reason`. It appears on the timeline; images, measurements and surfaces of it
answer `409`. Convert such files to a transfer syntax that gives pixels to
import them.

The values of a CT series are Hounsfield units (HU) when the file holds a
rescale slope and intercept. The series is then *calibrated*. X-ray images are
never calibrated.

If a series mixes images of different size or orientation, such as a localizer
among the slices, the largest matching group is stored and the others are
listed in `problems`.

### Limits

| Limit | Value |
|---|---|
| One DICOM file or ZIP | `MDDB_DICOM_MAX_UPLOAD_BYTES` |
| One request | 1000 MiB more than that; 101 MiB when a file comes before `collection` |
| Uploads over 32 MiB, or of unknown length, being received | 16 per server and 4 per user |
| Parts in one request | 1000; send more files as a ZIP or with the CLI |
| Files in one upload, ZIP entries included | 20,000 |
| ZIPs of one upload, unpacked | 8 × `MDDB_DICOM_MAX_UPLOAD_BYTES` |
| Series in one upload | 1000 |
| Slices in one series | 4000 |
| Frames that the files of one series declare | 8000 |
| Pixels of one image | 50,331,648 (rows × columns). A larger image is stored without its pixels |
| Pixels of one series | `MDDB_DICOM_MAX_SERIES_BYTES` |
| Series shown in [other planes](#coronal-and-sagittal-images) | 768 MiB decoded, which is 1536 slices of 512 × 512 |
| Imports at the same time | 2 per server |

While the module is on, the limits on the size of a request, on uploads being
received and on their [speed](#over-rest) apply to every upload, also of other
files. All API keys of a user count as that user.

The server writes an upload to its temporary directory while it reads it, so
that directory needs room for the whole request. `TMPDIR` in the environment of
the server chooses the directory. The temporary files are not encrypted, also
when the collection is, and are removed when the import ends. A reverse proxy
in front of the server must allow the same body size and a long enough upload.

### Importing again

Importing the same files again replaces them. A series may also arrive in
parts: a second upload adds its slices to those already stored, and
`sliceCount` gives the total.

While its pixels are being written, a series has `importState: partial` and
cannot be read. If an import breaks off, the series stays that way until you
import it again.

A study belongs to one subject. An import that would give a stored study
another `subjectId` answers `409`. To move a study to another subject,
[delete it](#deleting) and import it again.

### Other ways in

`/v1/ingest` and the MCP tool `upload_file` refuse DICOM files and point to
the upload route. Three paths turn a DICOM file into text, without its pixels:

- [`/v1/extract/process`](API.md#open-webui-engines-v1web-search-v1rerank-v1extractprocess) returns the technical attributes;
- a DICOM attachment of an imported email becomes a document named
  `dicom-1`, `dicom-2` and so on;
- a [synced source](AUTOMATIONS.md#synced-sources) stores the text under the
  address of the source. If that address holds a name, the document key and
  the `source` metadata hold it too.

The two that store a document give it `kind: dicomFile`.

## Documents and queries

An import writes one document per study and one per series. Each
[mask](#marking-a-structure) and each
[description](#machine-written-descriptions) has a document too. All are stored
under the language `en_US`. A description holds the text of the model, and the
others a text generated from their metadata.

| Document | Key | `kind` |
|---|---|---|
| Study | `dicom/{studyUid}` | `dicomStudy` |
| Series | `dicom/{studyUid}/{seriesUid}` | `dicomSeries` |
| Finding | `{seriesKey}/findings/{name}` | `dicomFinding` |
| Mask | `{seriesKey}/masks/{name}` | `dicomMask` |
| Description | `{seriesKey}/descriptions/{id}` | `dicomDescription` |

Study and series documents have `subjectId`, `studyInstanceUid`, `studyDate`
(`YYYY-MM-DD`), `modality` and `bodyPart`. A study with several modalities or
body parts lists all of them. A series also has:

| Key | Value |
|---|---|
| `parent` | Key of the study document |
| `seriesInstanceUid`, `frameOfReferenceUid` | UIDs from the file |
| `sliceCount`, `sliceThickness`, `coverageMm` | Number of slices, thickness and scanned length in mm |
| `pixelSpacing` | Distance between rows and between columns in mm, as `0.8\0.8` |
| `orientation` | Six direction cosines, joined the same way |
| `kernel`, `kvp`, `contrast` | Reconstruction kernel, tube voltage in kV, and `yes`, `no` or `unknown` |
| `geometryIssues` | `sliceGap`, `irregularSpacing`, `duplicatePosition` |
| `burnedIn` | Whether the file says that text is part of the picture: `yes`, `no` or `unknown` |
| `recognizable` | Whether the series shows a head or a face: `yes`, `no` or `unknown` ([Heads and faces](#heads-and-faces)) |
| `calibrated`, `hasPixels` | `true` or `false` |
| `importState` | `partial` or `complete` |

A value the file does not give is left out.

Studies, series, masks and descriptions can be edited like other documents,
except for the keys that describe the images: `kind`, `subjectId`, `studyDate`,
`modality`, `studyInstanceUid`, the patient's name, ID and birth date, the keys
in the table above, those that say how a mask was made and what it measures,
and those that say what a model got and how it was asked. `bodyPart`,
`description`, `label`, `reviewStatus`, the text and your own keys can be
changed. Only the module can create documents of these four kinds. The `kind`
of a stored finding or `dicomFile` document cannot be changed or removed
either.

A write that changes such a key is refused, and one that leaves it out keeps
its value:

| Write | Answer to a refused change |
|---|---|
| One document | `409` over REST, `FAILED_PRECONDITION` over gRPC, an error over MCP |
| A batch or an ingest over REST | The refused documents are listed in `errors` and the others are written. `409` when none could be written |
| A batch over gRPC | The refused documents are listed in `errors` |
| [Update by filter](API.md#post-v1documentsdeletewhere-v1documentsupdatewhere-v1documentssetttlwhere) | `200` with the refused documents in `errors`, in a dry run too |
| [Elasticsearch-compatible](ELASTICSEARCH-COMPAT.md) `_bulk` | The refused items have the status `409` |

These rules also apply while the module is off. Deleting is always possible.

The ordinary [search](API.md) finds these documents. All chest studies of a
subject by date:

```bash
curl -X POST http://localhost:11023/v1/search \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{
    "collection": "imaging",
    "filterMeta": {"kind": ["dicomStudy"], "subjectId": ["SUBJ-001"], "bodyPart": ["CHEST"]},
    "sort": "meta.studyDate",
    "asc": true
  }'
```

### Findings

A finding is a note about a series, written by a person or a program with the
ordinary [`/v1/add`](API.md#post-v1add):

```bash
curl -X POST http://localhost:11023/v1/add \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{
    "collection": "imaging",
    "key": "dicom/2.25.1001/2.25.2001/findings/slice-120",
    "lang": "en_US",
    "meta": {
      "kind": ["dicomFinding"],
      "parent": ["dicom/2.25.1001/2.25.2001"],
      "subjectId": ["SUBJ-001"],
      "studyInstanceUid": ["2.25.1001"],
      "studyDate": ["2025-01-10"],
      "sliceIndex": ["120"],
      "source": ["agent"],
      "reviewStatus": ["candidate"]
    },
    "contentMd": "Values in slice 120 differ from the slices around it."
  }'
```

`kind` and `parent` put the finding on the timeline and the Imaging page.
`sliceIndex` counts from 0. Without a `reviewStatus`, the timeline shows
`candidate`. `studyInstanceUid` lets a [deletion of the study](#deleting)
include the finding.

## Marking a structure

A mask marks the voxels of one structure in a CT series, for example the left
kidney. The server then measures inside it, draws its outline on the slices,
builds its 3D surface and compares it with the same structure on other dates.

A mask is made in one of two ways:

- You give one or more points inside the structure and a range of values. The
  server collects the voxels around the points that lie in the range and touch
  each other.
- You [import](#importing-a-mask) a label volume made by another program.

The server does not recognise organs. The label is the text you send, and
every mask is a candidate for a person to check against the images.

### Growing a region over REST

First look at the slices and find a point well inside the structure, away from
its edge and from vessels, cysts and stones:

```bash
curl -s 'http://localhost:11023/v1/dicom/image?collection=imaging&key=dicom/2.25.1003/2.25.2003&index=152&center=60&width=400' \
  -H "Authorization: Bearer $TOKEN" -o slice.png
```

The pixel in the PNG gives `row` and `column`, both counted from 0. When the
source image has more than 1024 rows or columns, the PNG is smaller than the
source: multiply by `X-Dicom-Rows` divided by the height of the PNG. In a
[coronal or sagittal image](DICOM-API.md#coronal-and-sagittal-images), the
`X-Dicom-Voxel-*` headers lead from a pixel to the slice, row and column.

Then grow the region:

```bash
curl -s -X POST http://localhost:11023/v1/dicom/segment \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{
    "collection": "imaging",
    "key": "dicom/2.25.1003/2.25.2003",
    "label": "Left kidney",
    "seeds": [{"slice": 152, "row": 290, "column": 368}],
    "tolerance": 60,
    "slices": {"start": 80, "end": 230},
    "openingRadius": 1
  }'
```

```json
{
  "collection": "imaging",
  "key": "dicom/2.25.1003/2.25.2003/masks/left-kidney",
  "seriesKey": "dicom/2.25.1003/2.25.2003",
  "studyDate": "2025-03-04",
  "label": "Left kidney",
  "method": "regionGrow",
  "voxelCount": 250000,
  "volumeMm3": 160000,
  "meanHu": 168.4,
  "sdHu": 21.7,
  "minHu": 110,
  "maxHu": 230,
  "bounds": {
    "slices": {"start": 96, "end": 210},
    "rows": {"start": 252, "end": 331},
    "columns": {"start": 334, "end": 409}
  },
  "report": {
    "min": 110,
    "max": 230,
    "voxels": 250000,
    "limitReached": false,
    "workLimitReached": false,
    "surfaceVoxels": 23800,
    "borderVoxels": 0,
    "borderFraction": 0,
    "removedComponents": 3,
    "removedVoxels": 5400,
    "removedLimited": false,
    "paddingExcluded": false
  },
  "reviewStatus": "candidate",
  "caveats": [
    "The region was grown from the given seeds by value alone. The server does not recognise organs: the label is the caller's, and the region may leave out parts of the structure or include its neighbours.",
    "It is a candidate for review by a person."
  ]
}
```

The volume here is 160 cm³. Every field is described under
[`POST /v1/dicom/segment`](DICOM-API.md#post-v1dicomsegment).

### Choosing the values

Give the range in one of two forms. `tolerance` takes the mean of the voxels
at the points and their direct neighbours, and accepts values up to that far
above and below it. It suits a structure of even density, and it follows the
contrast agent from one study to the next. `huMin` and `huMax` fix the range,
both included. They suit bone or air, whose values you know in advance.

Start narrow. A range that is too narrow leaves noise, cysts and stones as
holes; one that is too wide runs into the neighbours. Up to 16 points can be
given when a structure has several parts or densities, and all parts that hold
a point are kept. Each point must itself lie in the range.

`openingRadius` (0 to 3 voxels, 0 by default) cuts bridges thinner than about
twice the radius, such as a vessel that leads out of an organ. It also removes
details of the same thickness from the structure itself, so the volume gets
smaller. Use the smallest radius that holds, and the same one on every date
you want to compare.

`slices` and `box` keep the region inside a part of the volume. Leave some
space around the structure: a region that lies against these limits is refused.

### When the region is not bounded

The server stores no mask and answers `409` with a `report` when the region
reaches `maxVoxels` (16,777,216 unless you set less), or when more than a
quarter of its surface lies on the border of the volume or of `slices` and
`box`. The region has then usually run into tissue of similar density. Change
one thing at a time:

1. Narrow the range or the tolerance.
2. Raise `openingRadius` by one.
3. Limit `slices` and `box` more closely, still with space around the
   structure.
4. Move the point further inside.

If `borderFraction` is high although the picture looks right, the limits are
too tight, or the scan itself ends inside the structure. A volume that is one
slice, row or column thick is all border, so no region can be grown in it.

### Large series

The server works on one region for at most 60 seconds and gives it at most
1 GiB of memory. It answers `409` without a `report` when either is not enough:

- When the work took too long, limit the region with `slices` and `box`.
- When the series is too large, limit `slices` or lower `openingRadius`. The
  server works out the memory from the number of slices, the size of a slice
  and the radius before it starts, and `box` does not lower it. A series of
  512 × 512 slices fits with every radius.

Two regions are grown at the same time. Another request waits up to 2 seconds
for its turn or for memory and then gets `503` with `Retry-After`.

### In the panel

1. Open **Collections → Imaging**, load a subject and open a CT series with
   **Open in viewer**. Choose the **Masks** tab.
2. Put the crosshair inside the structure, in any plane, and press **Segment
   from this point**. Enter does the same while an image has the focus. Points
   may lie on several slices; *Points* lists them, each with *Remove*.
3. Enter a *Label*.
4. Under *Values that belong to the region*, choose *Close to the value at the
   points* with a tolerance, or *From a lowest to a highest value*.
5. Set *Opening radius, voxels* if needed. *Only in some slices* limits the
   region to a range of slices.
6. Press **Create mask**.

The panel counts slices, rows and columns from 1, and the API counts them from
0. *Masks of this series* lists the result, with *Show outline*, *Measure in
mask*, *Build 3D view of mask* and *Delete*. Go through the slices with the
outline on before you use the volume. The keys and the other tools of the viewer
are in [PANEL.md](PANEL.md#imaging).

### With an AI client

An MCP client looks at slices with `dicom_image` and grows a region with
`dicom_segment`, which takes the same fields as the route and needs `write`:

```json
{"name": "dicom_segment", "arguments": {"collection": "imaging", "key": "dicom/2.25.1003/2.25.2003", "label": "Left kidney", "seeds": [{"slice": 152, "row": 290, "column": 368}], "tolerance": 60, "openingRadius": 1}}
```

The client can then call `dicom_image` with `mask` to see the outline, and
`dicom_measure` or `dicom_compare` for the values. The point comes from the
model's reading of the picture, so a person has to check the outline as for
any other mask. A key that is read-only cannot call `dicom_segment`.

### Importing a mask

`POST /v1/dicom/mask` takes a label volume: one unsigned byte per voxel, 0 for
the background and 1 to 255 for up to 255 structures. The bytes run through
the columns of a row, then the rows, then the slices. The volume covers the
whole series, so its length is slices × rows × columns, and the slices are in
the order in which `/v1/dicom/image` shows them: the first is `index=0`. It
may be compressed with gzip.

With an array `labels` of the shape (slices, rows, columns), Python writes it
like this:

```python
import gzip
import numpy as np

with gzip.open("labels.raw.gz", "wb") as f:
    f.write(np.ascontiguousarray(labels, dtype=np.uint8).tobytes())
```

```bash
curl -s -X POST http://localhost:11023/v1/dicom/mask \
  -H "Authorization: Bearer $TOKEN" \
  -F collection=imaging \
  -F key=dicom/2.25.1003/2.25.2003 \
  -F 'labels={"1":"Left kidney","2":"Spleen"}' \
  -F volume=@labels.raw.gz
```

`volume` must be the last field. The answer holds one mask per label under
`masks`. A label that no voxel has appears under `problems`, and no mask is
stored for it. NIfTI and DICOM SEG files have to be converted to this layout
first.

A stored mask takes one bit per voxel. One mask may take 256 MiB and all masks
of a request together 8 GiB, which is enough for 255 labels in 1000 slices of
512 × 512. Beyond that the answer is `409`; when the total is too large, import
fewer labels at a time. The [limits on uploads](#limits) count a mask import as
a large upload whatever its size.

The server checks the length of the volume and nothing about its orientation.
Many tools order slices from the other end or swap rows and columns, so look
at the outline on a few slices after the import.

### Using a mask

The timeline lists the masks of each series with their keys.

| To | Call |
|---|---|
| See the outline on a slice | [`GET /v1/dicom/image`](DICOM-API.md#get-v1dicomimage) with `mask` |
| Measure inside it | [`POST /v1/dicom/measure`](DICOM-API.md#post-v1dicommeasure) with `mask` |
| Get its surface | [`GET /v1/dicom/surface`](DICOM-API.md#get-v1dicomsurface) with `mask` in place of `huMin` and `huMax` |
| Compare it over time | [`POST /v1/dicom/compare`](DICOM-API.md#post-v1dicomcompare) with `label` ([rules](#comparing-one-structure)) |

### Replacing and deleting masks

The key of a mask ends in its label, in lowercase letters, digits and hyphens:
`Left kidney` becomes `left-kidney`. Send `name` to choose this part yourself.
It is required when the label has no Latin letter or digit. A new mask with
the same key replaces the old one. The old one stays in use until the new one
is stored completely, and is kept if storing fails. If the series is deleted
while a mask of it is being made, the mask is removed too and the answer is
`404`.

A mask belongs to the slices it was made on. When an import adds or changes
slices of the series, the timeline marks the mask `stale`, the panel shows
*Out of date*, and using it answers `409`. Make it again. A mask expires
together with its series.

Delete one mask like any document:

```bash
curl -X POST http://localhost:11023/v1/delete \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"collection": "imaging", "key": "dicom/2.25.1003/2.25.2003/masks/left-kidney", "lang": "en_US"}'
```

### What the method cannot do

Growing by value separates structures only where their values differ or where
the contact is thin. A kidney that touches the psoas muscle, or a spleen next
to the wall of the stomach, can merge with it, above all in a scan without
contrast agent. When a region runs into a neighbour that is itself bounded, the
server does not notice, because little of the surface reaches a border. The
outline shows it.

Masks are made separately on every date. Part of the difference between two
dates can come from another point, another range or another contrast phase.

## Comparing studies over time

A comparison counts, for each series, how many voxels lie in each range of HU
values, and follows those numbers from date to date. Without `intervals` it
uses seven ranges with the bounds -1024, -900, -500, -150, -20, 100, 300 and
3071. Each range gives two values: the volume in mm³, and the fraction of the
voxels of -500 HU and above.

You choose the series in one of two ways:

- Name `subjectId`, `bodyPart` and `modality`. One series per study is then
  compared: the one the request names, or else the one whose technical data
  match the baseline best.
- List 2 to 64 series keys of one subject.

The baseline is the first study that can be used, unless you name another. The
fields of the request and the answer are listed under
[`POST /v1/dicom/compare`](DICOM-API.md#post-v1dicomcompare).

### Which series can be compared

Every series is checked against the baseline series.

| Difference from the baseline | Effect |
|---|---|
| Other modality or body part, values without calibration, missing slices | The series is left out |
| Other kernel or contrast use | Values are shown, and none becomes a candidate |
| Slice thickness or pixel spacing more than 25 % off | Same |
| Scanned length more than 10 % off | Same |
| Orientation more than 5° off | Same |
| Mask made in another way, when structures are compared | Same |
| Uneven or doubled slice positions, other frame of reference | A note |

A property recorded in only one of the two series counts as different. The
answer states the result of every check.

### When a value becomes a candidate

A candidate is a measured difference that a person should look at. Which rule
applies depends on how many other dates can be compared:

- **Four or more other dates (`history`).** The other dates give a normal band:
  their median, plus and minus about five times their typical deviation from
  it. That deviation counts as at least 1 % of the median. A value outside the
  band is a candidate.
- **One to three other dates (`threshold`).** There are too few dates for a
  band. A value is a candidate when it changed by more than
  `minChangePercent` (20 by default) since the previous comparable date.

The studies are not aligned with each other. A value of a whole series depends
on which part of the body was scanned. To measure only a part, give a region
for each series with `regions`, or compare a structure that has a mask on each
date.

### Comparing one structure

With `label`, the comparison follows the masks that have exactly this label,
one per series:

```bash
curl -s -X POST http://localhost:11023/v1/dicom/compare \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{
    "collection": "imaging",
    "subjectId": "SUBJ-001",
    "bodyPart": "ABDOMEN",
    "modality": "CT",
    "label": "Left kidney"
  }'
```

The values are the volume of the mask, its mean HU, and the fraction of the
mask in each range. When a study has several series, one with the mask is
preferred. A series without a usable mask stays in the answer without values.
Fewer than two series with one give `409`, and so does a baseline without one.

The [checks](#which-series-can-be-compared) apply here too, with one more: the
masks must have been made in the same way. If one was grown and the other
imported, or if they were grown with another range or opening radius, the
values are shown and none becomes a candidate. `tolerance` gives another range on each date when the
density at the point differs, so grow the masks with the same `huMin` and
`huMax` if you want candidates.

`label` and `regions` cannot be combined.

### X-ray studies

X-ray values depend on exposure and processing. X-ray studies are listed by
date with their technical differences, without numbers or candidates.

## Machine-written descriptions

A user can have a language model describe slices of a series in words. **This
sends images of a patient to the configured model provider**, which is usually a
service outside the server. The function is off by default. The text comes back
as a draft and is stored under the series.

> The text is written by a language model. It is a draft for review by a
> qualified person and not a diagnosis. Every description carries this
> statement, and a program that shows the text should show it too.

### Switching it on

The function works when all of these hold:

- the module is on, and the server has authentication, also with
  `MDDB_DICOM_ALLOW_NO_AUTH=true`;
- `MDDB_DICOM_DESCRIBE=true`;
- the describing model has its own URL, key and model name.

```bash
export MDDB_DICOM_DESCRIBE=true
export MDDB_DESCRIBE_API_URL=https://models.example.org/v1
export MDDB_DESCRIBE_API_KEY=...
export MDDB_DESCRIBE_MODEL=model-that-accepts-images
```

The server posts to `{MDDB_DESCRIBE_API_URL}/chat/completions` in the
OpenAI-compatible chat format, with each image as a PNG data URI and the key as
a bearer token. The settings of the embedding, reranking and chat providers are
never used for it. A stored default
[model configuration](API.md#get-v1embedding-configs) with `"kind": "describe"`
and `"provider": "http"` takes the place of the three variables. All settings
are in [config.md](config.md#medical-imaging-dicom).

`GET /v1/features` has `dicomDescribe: true` when a description can be
requested.

### What leaves the server

One request sends to the provider:

- the chosen slices as PNG images of at most 512 pixels a side, drawn with the
  chosen window, each with its slice number, counted from 1;
- the modality, the body part and the distance between slices;
- the language of the text and your `focus`, as you typed it;
- fixed instructions: describe what is visible, give no diagnosis or advice, and
  do not identify the person;
- a sentence on the orientation and order of the images, and the model name.

Nothing else is sent: no DICOM file, document key, UID, date, subject ID, name,
study or series description, finding or mask. The server cannot see whether a
picture shows something that identifies the person beyond what the file says
about it. Keep names, numbers and dates out of `focus`.

### Which images are refused

| Series | Answer |
|---|---|
| Marked as containing burned-in text | Refused, whatever `MDDB_DICOM_BURNED_IN` says |
| Does not say whether it contains burned-in text | Sent with a `warning` in the answer under `flagged`, refused under `strict`, sent under `allow` |
| Shows a [head or a face](#heads-and-faces), or the file says that the person can be recognised | Refused unless the request has `allowRecognizable: true` |

One marked slice is enough to refuse the series, also when it is not among the
chosen ones. The caller needs `write` on the collection. There is no MCP tool,
so an AI client cannot send images this way.

### Requesting a description

```bash
curl -s -X POST http://localhost:11023/v1/dicom/describe \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{
    "collection": "imaging",
    "key": "dicom/2.25.1001/2.25.2001",
    "count": 8,
    "window": {"center": 40, "width": 400},
    "language": "en"
  }'
```

The server sends 8 slices spread over the series unless you set `count` or name
the `slices`, 16 at most. The fields, the answer and the statuses are listed
under [`POST /v1/dicom/describe`](DICOM-API.md#post-v1dicomdescribe). In the
panel, use the [Descriptions tab](PANEL.md#imaging).

The server makes one description at a time and answers `503` to a second
request. The model has 60 seconds to answer, or as long as
`MDDB_DESCRIBE_TIMEOUT_MS` allows, at most 120. When the call fails, the answer is
`502` and nothing is stored, but the images may have been sent.

### Left and right

Before sending, the server turns the images into the usual reading layout:
anterior or the head at the top, and the patient's right on the left; in a series
of sagittal images, anterior on the left. It tells the model so, and the
description has `orientation: standard`.

When the series does not state its orientation, or lies more than 10 degrees
off the axes of the body, the images are sent as stored and `orientation` is
`unknown`. The model is then told not to name a side of the body. If the text
names one anyway, left and right in it are not reliable.

### Stored descriptions

The timeline lists the descriptions of each series with the model, the slices,
the window, the language and the time. `stale: true` marks one whose series
changed after it was written. Whoever has `read` on the collection sees them,
and MCP clients get them with `dicom_timeline`, without any
[patient name, ID or birth date](#identifiers-and-ai-clients) stored with them.

A description starts with `reviewStatus: candidate`. The text and the status can
be edited as in any document. Delete one in the panel or with `/v1/delete`, like
[a mask](#replacing-and-deleting-masks). It expires together with its series.
Descriptions are not sent to the
[embedding, reranking and chat providers](#embedding-reranking-and-chat-providers).

## The Imaging page

**Collections → Imaging** in the admin panel lists the studies of one subject
with their findings, compares dates and draws 3D views. **Open in viewer** shows
a series in three linked planes and a 3D pane, or two dates side by side, with
tools for the window, measurements, masks and descriptions. The images are
turned into the usual reading layout, with the patient's right on the left of an
axial or coronal picture. A series scanned at an angle, or without a stated
orientation, is shown as stored, with a note. The controls and keys are in
[PANEL.md](PANEL.md#imaging).

The [MDDB Viewer](VIEWER.md) is a separate app with the same studies and controls,
for people who read studies and do not work in the panel.

The 3D view draws the surface around a range of HU values, one date at a time
or up to four over each other, or the surface of a mask. Each model is shown
in its own scanner's coordinates. An offset between two models is not a
measured change, because the studies are not aligned. *Centre models* moves
them to a common centre on the screen only.

## Privacy

### Identifiers and AI clients

With `MDDB_DICOM_KEEP_IDENTIFIERS=true`, the study document holds
`patientName`, `patientId` and `patientBirthDate`. People and programs with
`read` see them over REST, gRPC and in the panel. MCP clients do not, because
their answers go to a language model: MCP tools and resources leave the three
keys out of DICOM documents, and refuse a call that filters, sorts or counts
by them. A write over MCP keeps the stored values of these keys. Webhooks and
automations made by an MCP client carry `origin: mcp` and send documents without
them, and a backup rule made by one does not run to an S3 bucket while a
collection it covers holds such values. `MDDB_DICOM_MCP_IDENTIFIERS=true` lifts all of this for every MCP
client.

The three values are metadata only and are not part of the document text, so
full-text search does not find a patient by name. Filter on the key instead,
for example with `"filterMeta": {"patientId": ["12345"]}` in
[`POST /v1/search`](API.md#post-v1search).

Subject IDs, dates, UIDs and the descriptions kept by
`MDDB_DICOM_KEEP_DESCRIPTIONS` are given to MCP clients in every case.

### Switching a KEEP setting off

After `MDDB_DICOM_KEEP_IDENTIFIERS` or `MDDB_DICOM_KEEP_DESCRIPTIONS` is
switched off, stored studies keep what they have until they are imported
again. The next import of a study writes its documents without the withheld
values and deletes their earlier revisions. The old values remain in the binlog
until its retention drops them, in backups and exports until you replace them,
and in free pages of the database files of the leader and its followers until
you compact them. Steps 3 to 6 of [Erasing a subject](#erasing-a-subject) deal
with these copies.

### Heads and faces

Slices and surfaces of a head can show who the person is. A series counts as
`recognizable` when its files say so, or when they say nothing and the body
part is the head, neck or a part of the face. The mark stays until the series
is deleted.

Images and surfaces of such a series are served with the warning "This series
shows a head or face and can identify the person.": as a header over REST, in
the text next to the picture over MCP, and as a notice in the panel. They are
not withheld, except from MCP clients when the
[file itself declares recognisable features](DICOM-API.md#images-for-an-ai-client).

### Embedding, reranking and chat providers

Studies, series, findings, masks, descriptions and `dicomFile` documents are not
sent to the embedding provider, so semantic search does not find them. Metadata search and
full-text search do. They are not sent to a reranking provider either
([SEARCH.md](SEARCH.md#documents-that-are-not-sent)), and the
[chat service](chat.md) does not use them in its answers.
`MDDB_DICOM_EMBED=true` treats them like any other document in all three
places. Pixels are never sent to these providers.

Images leave the server only through
[machine-written descriptions](#machine-written-descriptions), to a provider
with settings of its own. `MDDB_DICOM_EMBED` has no effect on that function, and
`MDDB_DICOM_DESCRIBE` none on these three.

The rule follows the document's `kind`. It also applies while the module is
off, and to documents of another origin that use one of these six values.
`GET /v1/features` lists them as `providerExcludedKinds`. The chat service
reads the list from the server, so upgrade both to 2.19.16 together: an older
chat service does not leave the documents out.

An MCP client is a separate path. What its tools return reaches the model
behind it. This includes a chat scenario with an
[external MCP server](chat.md#external-knowledge-over-mcp-2190) that reads the
same database: the chat service leaves imaging documents out of its own
searches, and passes on what that server returns.

### Webhooks, automations and exports

Webhooks, automations, exports and training datasets carry the documents of a
collection by design, with the patient's name, ID and birth date if they are
stored and the webhook or automation was not
[made over MCP](#identifiers-and-ai-clients). Point them at a collection of images only when their
receivers may have the data in it.

### Audit trail

With [`MDDB_AUDIT_ENABLED=true`](SECURITY.md#1-audit-log), every request to
the module is recorded: who asked, from which address, for which collection
and subject, and whether it succeeded. The actions are `dicom.timeline`,
`dicom.image`, `dicom.measure`, `dicom.compare`, `dicom.surface`,
`dicom.segment`, `dicom.mask`, `dicom.describe` and `dicom.import`. An import
gives one event per study. When images were sent to the describing model, its
event also has the number of `images` and the name of the `model`, whether or
not a description came back. The events name the subject by its subject ID and
hold no UIDs and no document keys. Refused requests are recorded too, except those that fail before the
server knows what was asked, such as a malformed body or a call on a read-only
server. While the module is on, any upload that is refused before its files are
read counts as a failed `dicom.import`, because the server cannot tell what it
holds.

Up to 1024 events wait in memory to be written. When they come faster than the
disk takes them, further events are lost, and `dropped` in the answer of
`GET /v1/audit` counts them.

Reading the documents through the ordinary search and document routes is not
recorded.

## Operations

### Collections, backups and encryption

Use a collection of its own for images. Permissions, encryption and deletion
work per collection.

Pixels are part of the database: [backups](BACKUP.md) include them, and they
move with the collection. Pixels and masks do not count towards a collection's
storage quota. In an [encrypted collection](config.md#at-rest-encryption-iso-27001--soc-2)
the documents, the pixels and the masks are encrypted, and a key rotation
covers all of them.

A [corpus pack](CORPUS-PACKS.md) of a collection with stored pixels installs
on servers from 2.19.16.

### Coronal and sagittal images

An image in another plane than the stored one needs a line of every slice. The
first such image of a series therefore waits until the server has decoded the
whole series. The decoded series stays in memory until nobody has asked for an
image of it for two minutes.

Decoded series, growing regions and mask imports share 1 GiB of memory. When a
request needs room, series that no request is reading are dropped, starting
with the one unused for longest. A series that takes more than 768 MiB decoded
(2 bytes per pixel, so 1536 slices of 512 × 512) is not shown in other planes.

The server decodes 4 series at the same time, 2 of one user. Beyond that it
answers `503` or `429`, and `503` when no memory is left, with `Retry-After`.

### Damaged pixels

The import stores a checksum of every slice, and every read of a slice checks
it. When the stored pixels no longer match, images, measurements, surfaces and
masks of the series answer `500` with "the stored pixels of this series are
damaged: delete the series and import it again", and the server logs the
error. A mask is checked in the same way and can be made again.

The checksums have no key. They show damage on the disk; they cannot show a
change made on purpose by someone who can write to an unencrypted database
file.

### Replication

Pixels reach followers through the binlog. One large CT study can fill most of
its default size of 256 MB. A follower that falls behind what the binlog still
holds takes a full snapshot, so raise `MDDB_BINLOG_MAX_SIZE` on a leader that
receives large studies ([REPLICATION.md](REPLICATION.md#retention)).

In a cluster with [collection placement](CLUSTER.md), the node that receives an
upload or a mask import processes it itself. Send both to the leader of the
group that holds the collection; another node cannot store them. The other
REST routes of the module are passed on to the right group.

### Deleting

Deleting a series document deletes its pixels. Its findings, masks and
descriptions stay, and so do the series when you delete a study document. To remove a whole
study, delete by its UID:

```bash
curl -X POST "http://localhost:11023/v1/documents:deleteWhere" \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{
    "collection": "imaging",
    "filterMeta": {"studyInstanceUid": ["2.25.1001"]},
    "dryRun": true
  }'
```

The answer lists what would go; send it again without `dryRun` to delete.
Findings are included when they carry the same metadata. One call deletes at
most `limit` documents, 1000 by default and 10,000 at most.

### Erasing a subject

1. Delete the subject's documents. This includes studies, series with their
   pixels, masks, descriptions, findings that carry the `subjectId`, and all
   revisions of them:

   ```bash
   curl -X POST "http://localhost:11023/v1/documents:deleteWhere" \
     -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
     -d '{"collection": "imaging", "filterMeta": {"subjectId": ["SUBJ-001"]}, "limit": 10000}'
   ```

   Repeat the call until it answers `"matched": 0`.
2. Search for documents that name the subject without the metadata, such as
   findings written without `subjectId`, `dicomFile` documents, and documents
   in other collections.
3. Remove what is left inside the database file. Deleted data stays in free
   pages until they are used again. With the server stopped, write a compact
   copy and put it in the place of the old file:

   ```bash
   mddbd -compact-db mddb.db -compact-to mddb-compact.db
   mv mddb-compact.db mddb.db
   ```

   With `MDDB_STORAGE_LAYOUT=per-collection`, do this for the
   [file of the collection](STORAGE-LAYOUT.md).
4. Followers delete the documents through replication. Their files need the
   same compaction.
5. The binlog holds the earlier writes until its retention drops them:
   `MDDB_BINLOG_MAX_AGE`, 24 hours by default, or later for a follower that
   has not confirmed them.
6. Delete or replace backups, exports and corpus packs made before. Restoring
   one brings the subject back. Audit events keep the subject ID until their
   retention ends. What webhook receivers, MCP clients and the provider of the
   describing model got is outside the server.

While you keep the pseudonym key, a subject ID can be computed again from the
patient ID. Destroying the key cuts this link for all subjects, and new
imports then need another key or a `subjectId`.

## Limits of this release

- The server does not recognise organs or lesions. A structure is marked from
  your points or imported.
- A stored mask cannot be edited, only replaced.
- DICOM SEG and NIfTI files are not read.
- Studies are not registered to each other, and a mask is not carried over to
  another date.
- Coronal and sagittal images need a series of evenly spaced axial slices.
  There are no oblique planes.
- Enhanced multi-frame CT is not read as a volume: its frames can be shown,
  without other planes, volumes in mm³ or a 3D view.
- Pixels compressed with loss, with JPEG-LS or with a video format are not
  decoded, and colour images are not either.
- A series scanned with a tilted gantry has no other planes and no 3D view.
- The module has no gRPC or GraphQL interface. Its documents can be read over
  both like any other.
