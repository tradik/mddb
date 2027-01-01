---
title: "Medical Imaging (DICOM)"
slug: "docs/dicom"
description: "Store CT and X-ray studies in MDDB, find organs, measure the body with measurement errors, mark places for a clinician to review and follow them over time."
status: publish
---

# Medical Imaging (DICOM)

The `dicom` module (v2.19.16) stores CT and X-ray studies in DICOM format in MDDB. It
finds organs in them, measures the body, marks places for a clinician to look at, and
follows all of it over the studies of one person.

![Reading station of the viewer with three planes, a 3D view of the organs and the list of organs with their volumes](/images/viewer-station.webp)

*A study in the [MDDB Viewer](VIEWER.md). The images on this page and in the viewer's
guide show drawn scans of an invented patient.*

> The module supports the decision of a clinician with measurements and
> suggestions to review. It makes no diagnosis. It has not been assessed for
> conformity as a medical device. An empty list of suggestions does not mean that a
> person is healthy.

## What it offers

| Task | What the module does |
|---|---|
| Store and view | [Imports](#importing) DICOM files, folders and ZIPs, and gives axial, coronal and sagittal images and 3D surfaces |
| Find organs | [Outlines](#finding-an-organ) the solid and hollow organs, lungs, muscles and bones it knows in a CT of the abdomen, with volume and density. Other structures are marked from points you give, [imported as a mask](#importing-a-mask), or outlined by a [segmentation model](#using-a-segmentation-model) that you run |
| Review an organ | Lists [parts of another density](#parts-with-another-density), [dense foci and possible stones](#dense-foci-and-stones), a [low density of the liver](#density-of-the-liver) and [regions unlike the rest](#unusual-regions), each with its size and the reasons |
| Measure a possible stone | [Size, density, distance to the skin and place](#measurements-of-a-stone), marks used in planning, and [published success rates](#published-rates-of-success) |
| Measure the whole series | [Spine](#spine), [aorta](#aorta), [fat and muscles](#body), [abdominal wall](#the-abdominal-wall), [bowel](#reviewing-the-bowel), [blood vessels](#vessels), [appendix](#the-appendix) and [attachments of tendons](#attachments-of-tendons) |
| Follow over time | [Compares the studies](#comparing-studies-over-time) of one person, organ by organ and [focus by focus](#the-place-of-a-focus-on-other-dates), and says whether a change is larger than the [measurement error](#measurement-error) |
| Set beside published values | Shows where a value lies in the [study groups of publications](#published-reference-values), with age and sex taken into account and the source cited |
| Keep the patient's record | [Facts](#patient-facts), [events](#clinical-events), [results of other examinations](#results-of-other-examinations) and [files](#attached-files), on one [patient card](#patient-card) |
| Report | A [report](#study-report) with every measure, its error and its definition, as JSON or text, also without what identifies the patient |
| Weigh explanations | [Calculates](#comparing-explanations) how well several explanations fit a focus seen again after shock wave treatment, from stated inputs |

People use these functions in the [MDDB Viewer](VIEWER.md), a separate web app for
clinicians, or on the [Imaging page](#the-imaging-page) of the panel. Programs use
[REST](DICOM-API.md) or `mddb-cli dicom`, and AI clients use [MCP](DICOM-API.md#mcp-tools).

### What needs contrast agent

Most functions work in a CT without contrast agent. The state of the contrast agent
changes these:

| Function | Without contrast agent | With contrast agent |
|---|---|---|
| Branches of the blood vessels | Not followed. The answer has the aorta, the beginning of the iliac arteries, an approximate vena cava and calcium | Followed where the blood is denser than what lies beside it |
| Aorta | The outer wall is measured, and calcium has a score | Layers and channels inside the vessel can show too. There is no calcium score |
| Appendix | Measured, and reported as uncertain at most | Can be told from vessels and collapsed bowel |
| Possible stones | Suggested | Not suggested, because contrast agent can hide them |
| Density of the liver | Measured, and marked when low | Measured, and never marked |

### Data sent to models

Three functions send patient data to a model outside the server. All are off by default:

- [Machine-written descriptions](#machine-written-descriptions) send images of a patient
  to a language model.
- An [explanation for the patient](#explanation-for-the-patient) sends measured results
  without images.
- A [segmentation model](#using-a-segmentation-model) that you run gets the voxels of a
  CT series.

An AI client connected over MCP is a separate path: the measurements and
[images it asks for](DICOM-API.md#images-for-an-ai-client) reach the model behind it. Give
its account `read` on the collection only if that is intended.

Patient names, IDs, birth dates, sex, weight and height are left out at the import
unless a [`KEEP` setting](#settings) says otherwise. [What is stored](#what-is-stored)
lists the rest, [Privacy](#privacy) says who gets to see it, and the
[limits](#limits-of-this-release) stand at the end of the page.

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
| `MDDB_DICOM_KEEP_DEMOGRAPHICS` | `false` | Store the patient's sex, five-year age band, weight and height with the study ([Facts about the patient](#facts-about-the-patient)) |
| `MDDB_DICOM_MCP_IDENTIFIERS` | `false` | Give stored patient names, IDs, birth dates, sexes, age bands, weights and heights, and entered facts and results without typed text, to MCP clients too ([Identifiers and AI clients](#identifiers-and-ai-clients)) |
| `MDDB_DICOM_BURNED_IN` | `flagged` | Which images MCP clients get: `flagged`, `strict` or `allow` ([MCP tools](DICOM-API.md#images-for-an-ai-client)) |
| `MDDB_DICOM_ALLOW_NO_AUTH` | `false` | Serve the module on a server without authentication |
| `MDDB_DICOM_MAX_UPLOAD_BYTES` | `1073741824` (1 GiB) | Largest DICOM file or ZIP in an upload |
| `MDDB_DICOM_MAX_SERIES_BYTES` | `1073741824` (1 GiB) | Largest series, counted as decoded pixels |
| `MDDB_DICOM_MAX_ANALYSIS_BYTES` | `1073741824` (1 GiB) | Most memory one [analysis](#large-series-in-an-analysis) may take |
| `MDDB_DICOM_MAX_ATTACHMENT_BYTES` | `20971520` (20 MiB) | Largest [file added to a clinical event](#attached-files) |
| `MDDB_DICOM_EMBED` | `false` | Send the module's documents to the embedding, reranking and chat providers ([Providers](#embedding-reranking-and-chat-providers)) |
| `MDDB_DICOM_DESCRIBE` | `false` | Let users with `write` send images of a series to a language model, which needs [settings of its own](#switching-it-on) |
| `MDDB_DICOM_SEGMENTER_*` | not set | Connection to a segmentation model of your own ([Connecting the model](#connecting-the-model)) |
| `MDDB_DICOM_STONE_MODELS` | not set | File with [published models](#published-rates-of-success) for stones, used in place of the table of the server |
| `MDDB_DICOM_REFERENCE_TABLE` | not set | File with [published reference values](#published-reference-values), used in place of the table of the server |

While authentication is off, the import, the routes and the tools answer `403`
unless `MDDB_DICOM_ALLOW_NO_AUTH=true`. With authentication on, importing
images, making, importing or choosing a mask, sending a series to a segmentation model
and requesting a description need `write` on the collection. Everything else needs `read`.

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
| Masks, and the vectors made of them by a review | Patient sex and age band, unless `MDDB_DICOM_KEEP_DEMOGRAPHICS=true`. The exact age is never stored |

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
| Memory of one [analysis](#large-series-in-an-analysis) | `MDDB_DICOM_MAX_ANALYSIS_BYTES`; a series that needs more is measured at reduced resolution |
| [File of a clinical event](#attached-files) | `MDDB_DICOM_MAX_ATTACHMENT_BYTES`, and 20 files for an event |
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

Importing the same files again replaces them and the values read from them. This also
fills in `patientPosition` where a series lacks it although its files state it. When the
position, the slice thickness or the contrast agent of a series changes this way, its
stored [analyses](#stored-results) are removed and measured again when next asked for.

A series may also arrive in parts: a second upload adds its slices to those already stored, and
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
[description](#machine-written-descriptions) has a document too, and so have each
[explanation](#explanation-for-the-patient),
[stored analysis](#stored-results), [clinical event](#clinical-events),
[attached file](#attached-files),
[patient fact](#patient-facts) and [stored calculation](#stored-calculations). All are stored under the language
`en_US`. Descriptions and explanations hold their own text, and the others a text
generated by the server. What a clinician entered is in the metadata key
`clinicalRecord`.

| Document | Key | `kind` |
|---|---|---|
| Study | `dicom/{studyUid}` | `dicomStudy` |
| Series | `dicom/{studyUid}/{seriesUid}` | `dicomSeries` |
| Finding | `{seriesKey}/findings/{name}` | `dicomFinding` |
| Mask | `{seriesKey}/masks/{name}` | `dicomMask` |
| Description | `{seriesKey}/descriptions/{id}` | `dicomDescription` |
| Explanation | `{studyKey}/explanations/{id}`, and the same with `/approved` | `dicomExplanation` |
| Analysis | `{seriesKey}/analyses/{name}`, and the same with `-options` | `dicomAnalysis` |
| Clinical event | `dicom/events/{id}` | `dicomEvent` |
| Attached file | `{eventKey}/attachments/{id}` | `dicomAttachment` |
| Patient fact | `dicom/facts/{id}/{fact}`, with `/{date}` after it for a height, a weight or a waist | `dicomFact` |
| Calculation | `{studyKey}/hypotheses/{id}` | `dicomHypothesis` |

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
| `patientPosition` | How the patient lay in the scanner, such as `HFS` for head first on the back. After `HF` or `FF` stands `S` for the back, `P` for the front, `DL` for the left and `DR` for the right side; other values are left out |
| `kernel`, `kvp`, `contrast` | Reconstruction kernel, tube voltage in kV, and `yes`, `no` or `unknown` |
| `geometryIssues` | `sliceGap`, `irregularSpacing`, `duplicatePosition` |
| `burnedIn` | Whether the file says that text is part of the picture: `yes`, `no` or `unknown` |
| `recognizable` | Whether the series shows a head or a face: `yes`, `no` or `unknown` ([Heads and faces](#heads-and-faces)) |
| `calibrated`, `hasPixels` | `true` or `false` |
| `importState` | `partial` or `complete` |

A value the file does not give is left out.

These documents can be edited like others,
except for the keys that describe the images: `kind`, `subjectId`, `studyDate`,
`modality`, `studyInstanceUid`, the patient's name, ID, birth date, sex, age
band, weight and height, the keys in the table above, those that say how a mask was made and what it measures,
those that say what a model got and how it was asked, and `clinicalRecord`. `bodyPart`,
`description`, `label`, `reviewStatus`, the text and your own keys can be
changed. Only the module can create documents of these kinds, apart from findings. The `kind`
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

A finding can also hold a clinician's decision about an entry of a
[review](#reviewing-a-structure). The [report](#study-report) recognises it by its
key, `{seriesKey}/findings/{kind}-{label}-{slice}-{row}-{column}`, where the
numbers are the `centre` of the entry:

| Entry | `kind` in the key | `reviewStatus` |
|---|---|---|
| `denseFoci` | `focus` | `confirmed` or `rejected` |
| `candidates` | `area` | `relevant` or `notRelevant` |
| `novelty.regions` | `unusual` | `relevant` or `notRelevant` |
| `liverDensity.suggestions` | `density-liver`, followed by the part, such as `-upper-right-part`, and no numbers | `confirmed` or `rejected` |

The key of a decision about a place that the [spine](#spine), the [aorta](#aorta), the
[abdominal wall](#the-abdominal-wall), the [bowel](#reviewing-the-bowel) or the
[vessels](#vessels) list begins with `{seriesKey}/findings/` and `spine-`, `aorta-`,
`wall-`, `bowel-` or `vessels-`, followed by the `kind` of the place in small letters. For
the spine and the aorta the `measurement` comes next, because one place can reach several
limits. The key ends with the `centre`, each number rounded:
`wall-possiblewalldefect-midline-l4-120-88-254`,
`wall-midlineseparation-midlineaboveumbilicus-l2-143-88-254`, `spine-disc-discheight-l4-l5-140-250-256`.
`reviewStatus` is `confirmed` or
`rejected`. The report keeps the place in its list, writes the decision and its date
before it, and has the decisions in `decisions` of the section. A confirmed place that a
later measurement does not list is named, too.

The [MDDB Viewer](VIEWER.md) writes its decisions this way. When a client writes or
changes a decision, as a single document, in a batch or by an update by filter, the
server adds the user name as `decidedBy` and the time in Unix seconds as `decidedAt`. It
replaces what the client sends for these two keys. Both stay when the document is
written again with the same `reviewStatus`. Without authentication there is no
`decidedBy`.

## Marking a structure

A mask marks the voxels of one structure in a CT series, for example the left
kidney. The server then measures inside it, draws its outline on the slices,
builds its 3D surface and compares it with the same structure on other dates.

A mask is made in one of these ways:

- You name an organ and the server [finds it](#finding-an-organ).
- You give one or more points inside the structure and a range of values. The
  server collects the voxels around the points that lie in the range and touch
  each other.
- You name a dense focus from a review, and the server
  [extracts it](#extracting-a-dense-focus).
- You [import](#importing-a-mask) a label volume made by another program.
- You send the series to a [segmentation model](#using-a-segmentation-model) that you run.

Every mask is a candidate for a person to check against the images.

### Finding an organ

In a CT of the abdomen the server finds these structures without a point from
you:

| `organ` | What the mask holds |
|---|---|
| `liver`, `spleen`, `leftKidney`, `rightKidney`, `gallbladder` | The organ |
| `stomach`, `urinaryBladder` | Content and wall together. The volume follows how full it is |
| `pancreas` | The body and the tail, [without the head](#the-pancreas) |
| `leftPsoas`, `rightPsoas` | The muscle from the spine to where it joins the iliacus |
| `leftLung`, `rightLung` | The part of the lung in the scan, with its vessels |
| `leftRibs`, `rightRibs` | The ribs of one side, without the part next to the spine |
| `leftHipBone`, `rightHipBone`, `sacrum` | The bone |
| `leftFemoralHead`, `rightFemoralHead` | The ball that fits the head of the thigh bone best |

To look for one of them:

```bash
curl -s -X POST http://localhost:11023/v1/dicom/segment \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"collection": "imaging", "key": "dicom/2.25.1003/2.25.2003", "organ": "leftKidney"}'
```

With the CLI:

```bash
mddb-cli dicom segment dicom/2.25.1003/2.25.2003 -c imaging --organ leftKidney
```

The mask gets the English name of the organ as its label unless you send a
`label`. Use the same label on every date, because comparisons and reviews
match masks by it.

`mddb-cli dicom organs` and [`POST /v1/dicom/organs`](DICOM-API.md#post-v1dicomorgans)
[look for all of them](#finding-all-organs) in one call.

The search starts from the spine, the lungs and the pelvis and looks for a
region with the usual place, size, shape and density of the organ in an adult.
Bones and lungs are found by the values of bone and air. The `sacrum` is told
from the spine by the lowest lumbar vertebra, so the server measures the
[spine](#spine-aorta-and-body) first when nobody has done so.
It uses fixed rules and no trained model. `checks` in the answer lists what
was tested, and `confidence` how well the region fits. When the scan ends
inside the organ, the mask has `incomplete: true` and its volume is a lower
bound.

The server refuses with `409` when it is not sure, and `reason` says why:

| `reason` | Meaning |
|---|---|
| `notCT` | The values are not Hounsfield units |
| `geometry` | The slices are not one evenly spaced axial stack, or there are too few |
| `notAbdomen` | The scan does not show the abdomen of an adult |
| `outsideRange` | The scan ends before the organ, or too little of it is in the scan |
| `ambiguous` | Nothing fits well enough, or several regions do |
| `notFound` | Nothing in the usual place looks like the organ |
| `noSpine` | For the `sacrum`: the lowest lumbar vertebra was not recognised |

A gallbladder that was removed or is empty gives `notFound`. The rules are made
for adults with organs in their usual place. Do not rely on them for children,
a transplanted kidney, mirrored organs or an organ of very unusual size. An
organ that touches a neighbour of the same density
over a wide area can include a part of it, so check the outline. When the
server refuses, grow the region from a point.

### Finding all organs

One request looks for every structure of the table and stores a mask of each it
finds:

```bash
mddb-cli dicom organs dicom/2.25.1003/2.25.2003 -c imaging
```

The answer has one entry for each organ, with a `status`:

| `status` | Meaning |
|---|---|
| `found` | The mask is stored. `confidence` says how well the organ passed the checks of the algorithm and is not a probability |
| `notFound` | Nothing in the usual place looks like the organ. It can still be there |
| `notAssessable` | The scan or the search does not allow an answer. `reason` is one of the table above, `tooLong` when the time ran out, or `failed` when the server could not finish the work |

An organ that has a mask keeps it, unless you send `replace: true`. A mask you
corrected or imported is therefore safe. `organs` limits the search to some of them.

`notLocated` lists structures the server does not look for, with the reason: the
head of the pancreas, the duodenum, the adrenal glands, the prostate, the uterus and
the ovaries, the heart, and the oesophagus. In a scan without contrast agent they
have the same density as what they touch, or only a small part of them is in a
scan of the abdomen. Mark them from points, or import a mask.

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
    "The region was grown from the given seeds by value alone. The label is the caller's, and the region may leave out parts of the structure or include its neighbours.",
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

Two requests to extract or [review](#reviewing-a-structure) a structure, or to
measure a [whole series](#spine-aorta-and-body), run at the same time. Another one
waits up to 2 seconds for its turn or for memory and then gets `503` with
`Retry-After`.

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

A request with `organ` in place of the points and values makes the server
[find the organ](#finding-an-organ) itself.

### Extracting a dense focus

A dense focus that a [review](#dense-foci-and-stones) lists, such as a possible
stone, can be stored as a mask. Name the mask of the organ and the `centre` of
the focus:

```bash
curl -s -X POST http://localhost:11023/v1/dicom/segment \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{
    "collection": "imaging",
    "key": "dicom/2.25.1003/2.25.2003",
    "focus": {
      "mask": "dicom/2.25.1003/2.25.2003/masks/left-kidney",
      "centre": {"slice": 140, "row": 296, "column": 361}
    }
  }'
```

The centre may be up to 5 mm away. If the review ran with its own
`denseMinHu` or `denseMinVoxels`, send the same values here. The mask holds
the voxels above the middle between the density of the focus and that of the
organ. It has `sizeMm`, the volume in mm³, and `focus` with the largest
diameter, the density, the place and the suggestion of the review. Masks of
the same stone with the same label on several dates can be
[compared](#comparing-one-structure): the answer gives its size on each date
and how far it moved in the organ.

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
| List places in it to look at | [`POST /v1/dicom/review`](DICOM-API.md#post-v1dicomreview) ([what it finds](#reviewing-a-structure)) |
| Get the same box around it from several dates | [`GET /v1/dicom/region`](DICOM-API.md#get-v1dicomregion) with `reference` |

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

## Using a segmentation model

The rules of the server find a small number of organs. If you run a segmentation model of
your own, you can connect it. A clinician then sends a CT series to it, and each structure it
outlines is stored as a mask like any other.

The model is a separate service that you install and run. MDDB contains no model
and downloads none. The service has to speak a [small HTTP contract](DICOM-API.md#the-segmentation-service),
and [`examples/dicom-segmenter`](https://github.com/tradik/mddb/tree/main/examples/dicom-segmenter)
is a Python service with that contract and a marked place for your model.

> You are responsible for the licence of the model, for whether it may be used with
> patients, and for where the images go. What it returns is a suggestion for a clinician
> to check, as are the results of the server itself. It is no diagnosis, and neither MDDB nor
> this connection has been assessed for conformity as a medical device.

### Connecting the model

```bash
export MDDB_DICOM_SEGMENTER_URL=https://segmenter.example.org
export MDDB_DICOM_SEGMENTER_TOKEN="$(cat /run/secrets/segmenter-token)"
```

Nothing is sent while the URL is empty. The server also needs authentication, even with
`MDDB_DICOM_ALLOW_NO_AUTH=true`. `GET /v1/features` has `dicomSegmenter: true` when the
connection can be used.

| Variable | Default | Meaning |
|---|---|---|
| `MDDB_DICOM_SEGMENTER_URL` | not set | Address of the service |
| `MDDB_DICOM_SEGMENTER_TOKEN` | not set | Sent as `Authorization: Bearer` |
| `MDDB_DICOM_SEGMENTER_ALLOW_HTTP` | `false` | Allow an address without TLS other than loopback. Patient images then cross the network unencrypted |
| `MDDB_DICOM_SEGMENTER_TIMEOUT_MS` | `1800000` | Most time for one series, 4 hours at most |
| `MDDB_DICOM_SEGMENTER_MAX_JOBS` | `1` | Jobs at the same time, 1 to 8 |
| `MDDB_DICOM_SEGMENTER_NAMES` | not set | File that says [what the names of the model mean](#names-of-structures) |
| `MDDB_DICOM_MCP_SEGMENTER` | `false` | Let MCP clients send series to the model and ask for its outlines |

To try the connection, start the example on the same machine and set the URL to
`http://127.0.0.1:8900`. It marks every voxel from 300 HU on and says nothing about a patient.
On an address other than loopback the example starts only with a certificate, in
`SEGMENTER_CERT_FILE` and `SEGMENTER_KEY_FILE`, and then speaks TLS:

```bash
cd examples/dicom-segmenter
SEGMENTER_TOKEN="$MDDB_DICOM_SEGMENTER_TOKEN" uv run service.py
```

The address comes only from this setting; no request can name another. A service in a
private network needs [`MDDB_OUTBOUND_ALLOWLIST` or `MDDB_OUTBOUND_ALLOW_PRIVATE`](config.md).
The certificate is always checked. For one from a private authority, point
`SSL_CERT_FILE` at a file with its root certificate.

### Sending a series

```bash
curl -s -X POST http://localhost:11023/v1/dicom/segmenter/run \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"collection": "imaging", "key": "dicom/2.25.1003/2.25.2003"}'
```

This needs `write` on the collection. With `study` in place of `key`, every suitable series
of the study is sent, one after the other. The answer is a job. Ask for it with
[`GET /v1/dicom/segmenter/job`](DICOM-API.md#segmentation-model) until its `state` is no longer
`running`, or let the CLI wait:

```bash
mddb-cli dicom segmenter run dicom/2.25.1003/2.25.2003 -c imaging
```

An AI client can start a job only with `MDDB_DICOM_MCP_SEGMENTER=true`, and never for a head or a face.
Without the setting the tool `dicom_segmenter_run` is not listed and refuses calls, and so does
`prefer: segmenter` in the tools `dicom_segment` and `dicom_organs`. Asking about the model and its
jobs, and ending a job, work in both cases.

Jobs are kept in memory. A restart of the server ends the running ones, and the masks they
had stored stay.

What is sent:

- the Hounsfield units of all voxels, with −1024 for pixels outside the image;
- the number of slices, rows and columns, the size of a voxel, and the position and direction
  of the volume in the scanner;
- a random number for the job.

No DICOM header, name, date, UID, key, subject ID or description is sent. The voxels
themselves are a picture of the body, though, and the surface of a head can show who it
belongs to. Treat them as patient data.

| Series | Answer |
|---|---|
| Not in Hounsfield units, or not one evenly spaced stack | Refused: `notCT`, `geometry` |
| Marked as containing burned-in text | Refused: `burnedIn` |
| Does not say whether it contains burned-in text | Refused with `MDDB_DICOM_BURNED_IN=strict`, sent otherwise |
| Shows a [head or a face](#heads-and-faces) | Refused as `recognizable` unless the request has `allowRecognizable: true` |

In a study such a series is skipped and the job says why.

### Names of structures

A structure whose name is that of an [organ of the server](#finding-an-organ) is stored as
that organ. Upper and lower case, separators and the order of the words do not matter:
`kidney_left`, `Left Kidney` and `leftKidney` are the same. Any other structure keeps the name
the model gave it, and its `structure` is `model:` with that name.

To map other names, or to leave a structure out, write a JSON file and name it in
`MDDB_DICOM_SEGMENTER_NAMES`. An empty text means that no mask is stored:

```json
{"hepar": "liver", "ren_sinister": "leftKidney", "table": ""}
```

The `pancreas` of a model is not taken for that of the server, which is only the body and the
tail, because the two volumes cannot be compared. If your model outlines the same part, map it
in the file.

If two names lead to the same organ, both structures are stored under their own names,
because the server cannot tell which one you want.

### Which outline counts

A series can have an outline the server found and one of the model for the same organ. All of them stay
stored, and reports, reviews and comparisons use one of them, the current one:

1. An outline that is not [out of date](#replacing-and-deleting-masks) before one that is.
2. One that was not rejected before one that was.
3. The one a person chose last.
4. One a person confirmed.
5. The outline of the server, or one a person made, before that of a model.
6. Of several results of models, the newest.

The first line that tells two outlines apart decides.

So a new result of the model changes nothing in a report until a person confirms or
chooses it, unless the organ had no outline before. To choose, take the key of the mask from
the timeline:

```bash
mddb-cli dicom current "$MASK_KEY" -c imaging
```

The timeline marks the `current` outline and names the `source` of each. The report gives the
`source` and the `model` of each organ and lists the others under `otherOutlines`.

When the same version of a model works on a series again, it replaces its own masks, except
those a person confirmed, rejected or chose. Masks of other versions stay. If every outline of
an organ is out of date, the report names the organ under `notReviewed` until one is made again.

A request that [names an organ](#finding-an-organ) can take the outline of the model with
`"prefer": "segmenter"`. It uses a stored result and never sends anything. Without a usable one the server
looks for the organ itself, and `fallback` in the answer says why.

### Vectors of the model

A model can return vectors with the labels, for a whole structure and for single places in it. They
are stored with the masks and deleted with them. A review
compares them with `"novelty": {"space": "segmenter"}` ([Unusual regions](#unusual-regions)).
Vectors are only compared with those of the same version of the same model, so run the
model on the earlier dates and the reference studies too.

## Reviewing a structure

A review measures one mask and lists the places in it that a clinician may
want to look at:

```bash
curl -s -X POST http://localhost:11023/v1/dicom/review \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{
    "collection": "imaging",
    "key": "dicom/2.25.1003/2.25.2003",
    "mask": "dicom/2.25.1003/2.25.2003/masks/left-kidney"
  }'
```

`mddb-cli dicom review`, the MCP tool `dicom_review` and the
[MDDB Viewer](VIEWER.md) give the same results. The fields are listed under
[`POST /v1/dicom/review`](DICOM-API.md#post-v1dicomreview).

Every entry is a suggestion for a clinician to confirm or reject. The answer
is not a diagnosis, and an empty list does not mean that the structure is
healthy. The review applies fixed rules to the values of the scan, and the
answer carries the reasons of each suggestion, the limits as `caveats`, and a
`disclaimer`. Show them with the result.

The review looks only inside the mask. What the mask leaves out is not
reviewed, so check the outline first.

### Parts with another density

`candidates` lists parts of at least 0.2 ml whose mean lies more than three
robust standard deviations from the median of the structure, such as a cyst
or a denser nodule. The values are averaged over about 6 mm, so smaller
details do not appear, and the outer 3.5 mm of the structure are not searched.
In a kidney the hollow with fat, vessels and the collecting system is left
out; a part next to it can belong to it. The stomach, the lungs and the bones are
uneven by nature, so no parts are listed for them, only sizes, density and
changes.

### Dense foci and stones

In a kidney, the gallbladder, the urinary bladder and the pancreas, `denseFoci` lists groups of voxels that are
much denser than the organ: 130 HU or more, and higher in a noisy scan. Each
has its size along three axes, its largest diameter in mm, its volume in mm³,
its density, its place, and a suggestion of what it may be:

| `suggestion` | When |
|---|---|
| `possibleStone` | Compact and as dense as calcium, in or next to the collecting system or in the gallbladder |
| `possibleBladderStone` | The same in the urinary bladder |
| `vesselCalcification` | At the hilum, where the renal vessels enter |
| `parenchymalCalcification` | Surrounded by the tissue of the kidney, away from the collecting system, or in the pancreas |
| `undetermined` | None of these fits clearly |

`confidence` says how clearly the focus meets the rules. It is at most 0.9 and
is not the probability of a finding.

`deviation` sets the density of the focus against the organ, in standard
deviations (`zClassic`) and in robust ones that a few extreme voxels do not
change (`zRobust`), and against the tissue next to it (`cnr`).

What this can and cannot show:

- Only calcium-dense material stands out. A stone that is hardly denser than
  soft tissue is not found, and many gallstones are of that kind.
- Contrast agent in the kidney or the bile hides a stone or looks like one.
  The list is then empty, `contrastLimitsDenseFoci` is `true` and
  `contrastReason` says why. A scan without contrast agent is needed.
- A focus smaller than about two slices is blurred with the tissue around
  it: it looks less dense than it is or disappears. Small stones need thin
  slices. A size measured on a few voxels is uncertain by about one voxel on
  every side.
- `densityBand` places the focus below 400 HU (`lowDensity`), from 400 to
  1000 HU (`intermediate`) or above 1000 HU (`highDensity`). The density in a
  scan at one tube voltage does not tell what a stone is made of.

A dense focus can be stored as a [mask of its own](#extracting-a-dense-focus),
to show it in 3D and follow its size.

### Measurements of a stone

In a kidney, each dense focus is also measured as a possible stone, whatever its
`suggestion` is. `stoneFacts` holds:

| Part | What it has |
|---|---|
| `size` | The largest diameter and where it lies, the diameters along the axes of the stone and of the patient, the volume, and the volume of an ellipsoid with the three diameters of the patient's axes. The largest diameter and the volume are those of the focus in the review, with the same errors |
| `density` | Mean, median, highest value, and the mean of the inner part. `bias: "low"` marks a focus so small that its mean reads too low |
| `skinDistance` | The distance from the focus to the skin along three lines, to the side, obliquely and to the back, with the fat, soft tissue, bone and gas each one passes, and their mean |
| `position` | The third of the kidney. `thirdsPossible` lists two when the focus lies at a border within the error |
| `planningFactors` | Diameter, density, skin distance and position next to reference points |
| `outcomeEstimates` | What [published models](#published-rates-of-success) say about a focus with these measurements |

The reference points are 10 and 20 mm, 1000 HU, 100 mm and the lower third. The
option `stoneFacts` of the request sets others. A reference point is a mark to
compare with. Which treatment suits a stone is for the clinician to decide.

`withinError` is `true` when the reference point lies inside the error of the value,
so that the true value can lie on its other side. A value that could not be measured
is `null` with a `reason`. The distance to the skin is missing when the back or the
side of the patient lies outside the scanned field. The way out of the calyx
(`collectingSystem`) is not measured, because the server has no outline of the calyces.

The 20 dense foci of a kidney with the largest volume are measured on each date. The
others have a `stoneFactsReason` in place of `stoneFacts`. The `caveats` of the review
and the limits of the report say for which date foci were left out, and how many.

`history` of a focus in `focusHistory` has the changes of its size, volume, density
and place from date to date. A rate per year is given when at least 30 days lie
between two dates.

### Published rates of success

`outcomeEstimates` sets a focus against published scores for shock wave
lithotripsy, such as the Triple D score of Tran et al. (2015). Such a score counts how
many criteria a stone meets and gives the share of patients in the study who
were free of stones afterwards.

Each estimate has the criteria with the measured values (`inputs`), the group the
values fall into (`estimate`), and every group they can fall into within their errors
(`possible`), with the lowest and the highest rate of those. It names the study group,
the citation with its DOI, and in `checkedAgainst` whether the numbers were compared
with the `fullText` or the `abstract` of the publication.

A model for stones of another size, or for patients of another age, has
`applicable: false`, its `reasons`, and no estimate. So has a model with a limit that
cannot be checked, with a reason such as `age not known`.

The rates are those of the cited study groups. They carry over to one patient only
approximately and this software has not validated them. Show the `statement` of the
answer with them.

`"stoneFacts": {"models": []}` leaves the estimates out, and a list of ids chooses
some of them. To use other models, set `MDDB_DICOM_STONE_MODELS` to a JSON file in
the form of
[`models.json`](https://github.com/tradik/mddb/blob/main/services/mddbd/internal/stonefacts/models.json).
It replaces the whole table. The server refuses to start with a file it cannot use.

In the urinary bladder a dense focus is suggested as a `possibleBladderStone`. It
can also lie in the wall, or in the end of a ureter. In the pancreas a dense focus is
suggested as a `parenchymalCalcification`; calcium in the wall of the splenic artery,
which runs along the pancreas, looks the same.

### The pancreas

For a mask of the `pancreas`, `pancreasDensity` has the thickness of the body and of
the tail, each as the diameter of the largest ball that fits inside, and the
mean density. When the series has a mask of the spleen, it adds the difference from
the spleen, with its error, and whether it is larger than that error.

What a scan without contrast agent does not show:

- Small focal lesions have the density of the tissue around them and cannot be seen.
  An empty list says nothing about them.
- The head of the pancreas cannot be told from the duodenum, so the mask leaves it out.
  The volume is that of the body and the tail.
- The width of the duct is not measured.

Fat between the lobes lowers the density and makes the outline less certain.

### Density of the liver

For a mask of the liver, `liverDensity` gives the mean and median density of
its tissue. It is measured more than 5 mm below the surface and leaves out
vessels, cysts, calcifications and other foci. When the series has a mask of
the spleen, its tissue is measured the same way, and the answer gives the
difference and the ratio of the two. The liver is also divided into four
parts, because fat can be spread unevenly.

A fatty liver is less dense than usual. In a scan without contrast agent the
review suggests `lowLiverDensity`, with its reasons, when one of these holds:

| Rule | Default | Field |
|---|---|---|
| The mean of the liver is below | 40 HU | `liverMinMeanHu` |
| The liver is below the spleen by more than | 10 HU | `liverMaxBelowSpleenHu` |
| One part of the liver is below the others by at least | 10 HU | `liverMinPartDifferenceHu` |

The suggestion calls for a clinician's assessment. Other conditions lower the
density of a liver too, and iron and some medicines raise it and can hide fat.
Slight fatty change does not reach these limits.

Contrast agent changes all these values. The numbers are then given with
`contrastLimitsDensity: true` and without a suggestion. The review takes the
use of contrast agent from the study and from the density of the kidneys and
the spleen. When neither tells, it also makes no suggestion; a mask of a
kidney in the same series settles the question.

`liverDensity.dates` and `changes` follow the values over the studies of the
subject. The tube voltage changes the density as well: `kvp` is given for each
date, and `kvpDiffers` marks a change measured between two voltages or with
one unknown.

### Changes between dates

`dates` lists the masks with the same label of the same subject, one per study
date and at most nine, and `changes` the difference from each to the next. A
change of the volume or of the mean is flagged from 10 % or 10 HU on, when it is
also larger than its [measurement error](#measurement-error). `limits` says why
two scans compare badly, for example because one ends inside the organ, and then
nothing is flagged that depends on it.

`focusHistory` follows each dense focus over these dates. The organ of each
date is laid on that of the reviewed one, and a focus is taken for the same
one when it lies within 8 mm. Its `state` on another date is `present`,
`absent`, `ambiguous` or `notAssessed`, the last when that scan cannot show
it. A stone can move, so a focus that disappears in one place and appears in
another may be the same one. `change` gives the difference in size and density
from the date the focus was last seen.

### The place of a focus on other dates

A focus can be visible as a slight rise in density before it is dense enough to
be listed. The review therefore measures the place of each focus on every date,
also where no focus was found, and gives `classification`:

| `classification` | Meaning |
|---|---|
| `detected` | A dense focus was found there |
| `raisedDensity` | None was found, and the place is denser than the tissue around it |
| `notRaised` | The place is like the tissue around it |
| `notAssessable` | The scan cannot tell, for the reason in `reason` |

`place` holds the measurements: the values in spheres of 3 and 5 mm around the
place, both enlarged by the error of the place; the highest average over about
2 mm (`peakHu`); the tissue around the spheres; and the brightest group of
voxels with its size. The density counts as raised when the peak lies at least
20 HU (`raisedMinDifferenceHu`) and 3 robust standard deviations (`raisedMinZ`)
above the tissue, and when no more than 5 % of other places in the same organ
are as dense. `expectedFalseMarkRate` gives that share.

`raisedDensity` is a measurement at a place carried over from another date, for a
clinician to look at. It does not say that there was a stone. A vessel or urine
with contrast agent next to the place raises the density too. The place is
`notAssessable` when the two outlines fit worse than 6 mm, or when nothing is
raised and the slices are more than three times as thick as the focus. Thin
slices, of 1 to 2 mm, show small foci earlier.

### Measurement error

Every size and density comes with an `uncertainty`:

```json
{
  "volumeMl": 160.2,
  "uncertainty": {
    "volumeMl": {
      "plusMinus": 5.9,
      "basis": [
        {"source": "voxelSize", "plusMinus": 5.2},
        {"source": "threshold", "plusMinus": 2.8}
      ]
    }
  }
}
```

The true value is expected within `plusMinus` of the measured one. `basis` names
the sources, which add up by their squares:

| `source` | What it is |
|---|---|
| `voxelSize` | The outline may lie half a voxel off: for a volume, half a voxel over the whole surface; for a diameter, about one voxel |
| `threshold` | How much the result changes when the outline is drawn with a slightly higher or lower limit |
| `noise` | The 95 % confidence interval of a mean, from the spread between blocks of 8 mm. Neighbouring voxels are alike, so counting each of them would make the error look too small |
| `method` | The known error of an estimate, such as that of a surface |
| `registration` | What is left between two outlines after one was laid on the other |
| `calibration` | 4 HU for a mean compared between two scans, whose scales can differ by that much |
| `before`, `after` | The errors of the two values of a change |
| `first`, `second` | The errors of two values from the same scan |

A small focus is blurred with its surroundings, so its density is more likely too
low than too high. Its `coreHu` then has an `interval` that reaches further up,
and `bias: "valueTooLow"`.

A change between two dates carries the errors of both.
`beyondMeasurementError` is `true` when the change is larger than that. A
smaller one is listed under `withinMeasurementError` and is not flagged: the scans
cannot tell it from no change at all. `rules.measurementErrorFactor` is the
multiple of the error a change has to exceed, which is 1.

These errors are worked out from the scan. They cover neither an outline that is
wrong as a whole, nor a patient who breathed or lay differently, nor contrast
agent. A mask made before 2.19.16, or on a series without a known voxel size, has no
`uncertainty`, and its changes are not flagged. Make the mask again to get one.

The module gives no probability of a disease. The only rate it states is
`expectedFalseMarkRate`: how many comparable places without a finding would be
marked in the same way. `rate` is the share that was counted among `trials`
places, and `upper95` the highest rate that fits the count.

### Unusual regions

With `"novelty": {}` the review also looks for regions that are unlike what
they are compared with, in density or in texture. The structure is divided
into overlapping cubes of 16 mm, and each cube is described by a vector of 26
numbers: its values, their spread, edges, texture and place. The vectors of a
mask are kept with it, so the next review is faster, and they go when the mask
goes. They are made in the server, without a model. `space: segmenter` compares the vectors
of your own [segmentation model](#vectors-of-the-model) instead, and `space` in the answer says
which were used.

Each cube is compared with the most similar ones of up to four sets:

| Set | Cubes of |
|---|---|
| `self` | The rest of the same structure |
| `prior` | The same structure at up to three earlier dates |
| `contralateral` | The other kidney of the same series |
| `reference` | The same structure of up to 20 other subjects in `referenceCollection` |

A region is listed when its distance is at least 5 robust standard deviations
above what is usual in the structure (`minZ`). `evidence` gives the most
similar place in each set, so a person can put the two side by side, and
`similarTo` returns the places most like a voxel you choose. A set with fewer
than 40 cubes is marked `insufficientReference` and gives no scores.

A high score means unlike, not ill. Vessels, the hollow of a kidney, contrast
agent and an outline that includes a neighbour score high too, and a change
that resembles normal tissue does not.

The masks of the reference collection must have the same label as the reviewed
one. Fill it with studies that a qualified person has judged, made with a
similar technique. You need `read` on it.

### Age and sex

The measurements are the same for every patient, although sizes and densities of
organs depend on age, sex and size. For some of them the server gives
[published reference values](#published-reference-values) for people like the
patient, and the [report](#patient-facts) gives sizes per height and body surface.

The sex and the age band of a patient are known when a clinician
[entered](#patient-facts) the sex and the year of birth, or when studies are imported with
[`MDDB_DICOM_KEEP_DEMOGRAPHICS=true`](#facts-about-the-patient). The set `reference`
then takes only subjects of the same sex and of the same or the next age band. Masks of a
patient for whom both are not known are used and counted as `unknown`.
`matchDemographics: false` switches the filter off, and
`demographics` in the answer says what was applied. Weight and height are not used
for this.

## Spine, aorta and body

These analyses measure a whole CT series, without a mask and without a point from
you:

| Analysis | What it measures |
|---|---|
| [Spine](#spine) | Vertebral bodies, disc spaces, their alignment and the depth of the spinal canal |
| [Aorta](#aorta) | Diameters, length and calcium of the aorta and the common iliac arteries |
| [Body](#body) | Circumference, fat and muscles of the trunk |

The [abdominal wall](#the-abdominal-wall), the [bowel](#reviewing-the-bowel), the
[vessels](#vessels), the [appendix](#the-appendix) and the
[attachments of tendons](#attachments-of-tendons) have analyses of the same kind. The sections below on stored
results, masks, refusals and large series hold for them too.

```bash
curl -s -X POST http://localhost:11023/v1/dicom/spine \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"collection": "imaging", "key": "dicom/2.25.1003/2.25.2003"}'
```

`mddb-cli dicom spine`, `aorta` and `body` and the MCP tools `dicom_spine`,
`dicom_aorta` and `dicom_body` give the same results. The fields are listed under
[`POST /v1/dicom/spine`](DICOM-API.md#post-v1dicomspine).

The analyses follow fixed rules, so the same series always gives the same result.
A measurement that reaches a limit is marked with its place and a reason. The marks
are for a clinician to assess. They are not a diagnosis, they name no condition,
and an empty list does not mean that the person is healthy.

Run the spine first. Its vertebrae give the parts of the aorta their names and the
body its level.

### Stored results

The server stores each result as a document of the series and answers the next
request with the same `options` from it. The [report](#study-report) of a study shows
the stored results of all its dates. For each analysis of a series there are two: the
one with the default options, and the last one with others. A result is measured
again when the slices of the series changed or a new version of the server measures
differently. It is deleted with the series.

Measuring needs `read`, and the result of a user who may only read is stored as well.
A server in read mode and a replica measure without storing: they keep the 64 results
used last in memory until they restart.

### Spine

The analysis finds the vertebral bodies of the thoracic and lumbar spine and
gives for each its heights in front, in the middle and at the back, its size, the
density inside, and the depth of the canal behind it. For each disc space it
gives the heights, the angle and the density, and for each pair of vertebrae how
far one stands forward, back or to the side of the other. `curvatures` has the
angles of the whole column.

The vertebrae get their anatomical names when the lowest ribs or the sacrum are in
the scan (`labelsCertain`). Otherwise they are counted from the top of the scan as
`level 1` and so on. In a person with 11 or 13 pairs of ribs, or with 4 or 6 lumbar
vertebrae, the names can be off by one.

These `options` decide what is marked in `levelsToReview`. A ratio compares a level
with the ones next to it:

| Option | Default | Marked is |
|---|---|---|
| `minDiscHeightRatio` | 0.7 | A disc space lower than this part of its neighbours |
| `minBodyHeightRatio` | 0.8 | A vertebral body lower than this part of its neighbours, lower in front than at the back, or lower in the middle than at its edges |
| `maxOffsetMm` | 3 | A vertebral body offset against the one below by this much or more |
| `minGasMl`, `minCalciumMl` | 0.05, 0.1 | Gas or calcium in a disc space from this volume on |
| `maxRimMm` and `minRimMl` | 4 and 0.1 | Bone beyond the expected outline at an endplate, past both limits |
| `minDensityRatio` and `minDensityDropHu` | 0.7 and 30 | A density inside a body below that of its neighbours, by both limits |
| `minCanalRatio` | 0.7 | A canal shallower than this part of that at the neighbouring levels |

`maxSliceMm` (3, which is also the highest value) is the largest distance and
thickness of slices the server measures. `curves` asks for the angle between more
pairs of levels.

The values of the spine carry no measurement error. On artificial spines of a known
size, heights are within 1 mm of the truth with slices of 1 mm, and within 1.5 mm
with slices of 3 mm.

### Aorta

The analysis follows the aorta from the upper end of the scan, or from the heart,
to where it divides, and measures a cross-section every 5 mm at right angles to the
vessel. `stations` has the largest, smallest and mean diameter of each, with the
wall, and the calcium in it. `summary` has the largest diameter of each part of the
aorta, the length and the tortuosity. The common iliac arteries are measured where
they show.

A calcium score is given only for a scan without contrast agent. `noScoreReason`
says why there is none.

These `options` decide what is marked in `placesToReview`:

| Option | Default | Marked is |
|---|---|---|
| `maxAbdominalMm` | 30 | A diameter of the abdominal aorta from here on |
| `maxThoracicMm` | 40 | A diameter of the thoracic aorta from here on |
| `maxIliacMm` | 18 | A diameter of a common iliac artery from here on |
| `maxWideningRatio` | 1.5 | A diameter from this multiple of the vessel next to it on |
| `minLayerMm` and `minLayerShare` | 4 and 0.15 | A layer inside the wall that takes up no contrast agent, of this thickness and over this part of the circumference |
| `minChannelMm2` | 20 | A second channel of this area |
| `minDenseHu` and `minDenseShare` | 15 and 0.2 | A wall denser than the blood by this much, in a scan without contrast agent |
| `minGasMm2` | 2 | Gas of this area |
| `minCalciumShare` | 0.5 | Calcium over this part of the circumference |
| `minUnclearMm` | 20 | A length on which the edge of the vessel does not show |

`maxSliceMm` (5, which is also the highest value) is the largest distance and
thickness of slices the server measures.

Every value has its `uncertainty`, and `beyondMeasurementError` says whether a
marked value reaches the limit even at the lower end of it.

### Body

The analysis measures the trunk at the middle of vertebra L3 and gives the means
over 10 mm to each side of it in `reference.slab`: the circumference, the area of
the trunk, the fat under the skin, the fat inside the abdomen, the fat between the
muscles, and the area and density of the muscles. `totals` has the volumes over the
part of the abdomen in the scan, and `profile` the areas from step to step.

`reference.basis` says what the level comes from. Without certain names for the
vertebrae it is a rule: the lower ends of the kidneys when both have a
[mask](#finding-an-organ), then the iliac crest, then the middle of the scanned
abdomen. `levelCertain` is `false` for all three.

| Option | Default | Meaning |
|---|---|---|
| `fatHu` | -190 to -30 | The values that count as fat, as `{"min": -190, "max": -30}` |
| `muscleHu` | -29 to 150 | The values that count as muscle |
| `boneHu` | 200 | The value from which on something counts as bone |
| `level` | `L3` | The vertebra to measure at |
| `slabMm` | 10 | How far to each side of the level the means reach |
| `densityAccuracyHu` | 5 | How far the values of two scans may lie apart, part of the error of a density |
| `factor` | 1 | How many times its error a change must exceed |

Every value has its `uncertainty`. When the body reaches beyond the scanned field,
`lowerBound` is `true` and the real value is larger. The bands are for adults and a
scan without contrast agent, which raises the density of muscle.

`stated` has the weight and the height written down with the scan, when the server
[stores them](#facts-about-the-patient). The analysis does not estimate a weight.

### Two dates

`/v1/dicom/spine/compare`, `/v1/dicom/aorta/compare` and `/v1/dicom/body/compare`
take two series of one subject, the earlier one first:

```bash
mddb-cli dicom aorta-compare dicom/2.25.1001/2.25.2001 dicom/2.25.1003/2.25.2003 -c imaging
```

Both series are measured with the same `options`. The spine is compared level by
level, and the aorta in parts of 20 mm. `changesToReview` lists the changes that
reach a limit of `compareOptions`:

| Analysis | Option | Default |
|---|---|---|
| Spine | `bodyHeightChangeMm`, `discHeightChangeMm` | 2, 1.5 |
| Spine | `offsetChangeMm`, `rimChangeMm`, `canalChangeMm` | 2 each |
| Spine | `densityChangeHu` | 30 |
| Spine | `discVolumeChangeMl` | 0.1 |
| Spine | `angleChangeDegrees` | 5 |
| Aorta | `diameterChangeMm` | 3 |
| Aorta | `calciumChangeMm3` | 100 |

A change of the aorta is listed only when it is also larger than its error, and has
the rate per year when both dates are known. The body has no such limits:
`beyondMeasurementError` says which changes are larger than their error, and
`sideBySide` puts them next to the stated weight and height.

Run the spine on both series before you compare the body. The two scans are matched
by their vertebrae. Without them, both levels have to come from the kidneys, or both
from the iliac crest.

### Storing the structures as masks

With `"storeMasks": true` the server stores what it outlined as
[masks](#using-a-mask) of the series: every vertebral body, the aorta and its
calcium, the classes of tissue at the level, or what the sections on the wall, the
bowel and the vessels name. It needs `write`. The keys start with `analysis-`, such as
`masks/analysis-spine-l3` or `masks/analysis-aorta-vessel`, and measuring again
replaces them. A mask of the wall, the bowel or the vessels that a clinician confirmed
or rejected stays. The MCP tools store no masks.

### When a series is refused

A series that does not allow a reliable measurement is answered with `422` and a
`reason`, and no numbers:

| `reason` | The series |
|---|---|
| `notCt` | is not a CT |
| `geometry` | is not one evenly spaced stack of slices whose place in the patient is known |
| `thickSlices` | has slices that are too thick or too far apart |
| `metal` | has metal along most of the spine or the aorta |
| `noSpine`, `tooFewVertebrae` | shows no vertebral column, or fewer than three complete vertebral bodies of an adult |
| `notInView`, `boundaryUnclear` | shows less than 60 mm of the aorta, or no edge of it along most of its length |
| `noBody` | shows no trunk |
| `noLayer` | has muscles around the abdomen that cannot be told from the fat |
| `notAbdomen` | shows too little of the abdomen |
| `cavityCutOff` | shows an abdomen that reaches beyond the scanned field |

Two series that cannot be matched answer `409` with `noMatch`, and two scans of the
vessels at different phases of the contrast agent `409` with `phase`. A series that is too
large to be measured even at reduced resolution answers `413` with `tooLarge`.

### Large series in an analysis

One analysis may take the memory that `MDDB_DICOM_MAX_ANALYSIS_BYTES` allows, 1 GiB by
default. That is enough for all voxels of a trunk in 2000 slices of 512 × 512, 0.7 mm
apart. A wider field of view needs more.

When a series needs more than the limit, the server averages neighbouring voxels and
measures the smaller volume. It averages 2, 3 or 4 voxels along the rows and columns,
and neighbouring slices only when that is not enough, and takes the least reduction
that fits. No averaged voxel is wider than 2.5 mm. The result then has
`reducedResolution` with the factors, the size of the voxels, a sentence for the
reader, and in `limit` the setting, its value and the memory all voxels would need.
The first of the `warnings` says it too, so it is also in the study report.

Positions, boxes and stored masks refer to the slices, rows and columns of the
original series. A mask has the coarser edge of the averaged voxels. Measurement
errors that follow from the voxel size grow with it.

| Analysis | At reduced resolution |
|---|---|
| Spine | Heights, angles and widths have no error of their own; their precision is that of the averaged voxels |
| Aorta | Small deposits of calcium are averaged away, so do not compare the calcium with a result in all voxels |
| Body | Thin layers of fat between muscles are counted less exactly |
| Abdominal wall | Openings of a few millimetres may be missed |
| Bowel | Small bubbles of gas and small outpouchings may be missed |
| Vessels | Not made. The branches to the organs are a few voxels wide, and their widths and narrowings would be wrong |
| Appendix, attachments of tendons | Not made. The appendix and the foci are a few voxels wide and would be averaged away |

A refusal with `tooLarge` has the setting, its value and the memory needed in `limit`,
and as a sentence in `operator`. With a higher setting, restart the server: results
at reduced resolution are then measured again on the next request. The memory comes
out of what [decoded series, growing regions and imports share](#coronal-and-sagittal-images).
A setting above 1 GiB raises that amount to the same size, so give the server at least
twice the setting as memory.

### What the analyses cannot do

- The cervical spine is not measured, and vertebrae that have grown together are not
  told apart.
- Offsets and angles of the spine depend on how the patient lay. They are smaller
  lying down than standing.
- Without contrast agent only the outer wall of the aorta shows. Tissue of the same
  density that lies evenly around it is measured as part of it, and the errors do
  not cover that.
- Calcium is not counted where bone or another vessel with contrast agent touches
  the wall. The diameter close to the heart is not reliable, because the heart moves.
- An aorta that runs down on the right side is not found.
- Bowel against the wall of the abdomen can count as muscle, and fat in the bowel as
  fat of the abdomen.

## The abdominal wall

This analysis follows the layer of muscle and fascia around the front and the sides
of the abdomen in a CT series. It lists places where contents of the abdomen may lie
beyond that layer, and measures the distance between the rectus muscles, the groins
and the opening of the diaphragm for the oesophagus:

```bash
curl -s -X POST http://localhost:11023/v1/dicom/wall \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"collection": "imaging", "key": "dicom/2.25.1003/2.25.2003"}'
```

`mddb-cli dicom wall` and the MCP tool `dicom_wall` give the same results. The fields
are listed under [`POST /v1/dicom/wall`](DICOM-API.md#post-v1dicomwall). The server
measures the [spine](#spine) first when that was not done. The vertebrae give the
heights their names, and without them the opening of the diaphragm is not assessed.

| Field | What it holds |
|---|---|
| `placesToReview` | Places suggested for review: an opening in the wall, a protrusion in a groin or one above the diaphragm, and a part of the midline over which the rectus muscles are too far apart, with their sizes and the reasons |
| `unclearPlaces` | Places where the layer cannot be followed and nothing with a border of its own lies beyond it. They are no suggestions, and there are nearly always some: the line between the rectus muscles is often thinner than a voxel |
| `stomaLike` | Places where contents with gas reach the skin through the wall, as at a stoma |
| `midline` | The [distance between the rectus muscles](#distance-between-the-rectus-muscles) |
| `groin` | The thickest structure in front of the pubic bone on each side, and the difference between the sides. `calibreMm` is `null` with a `reason` when no structure was found |
| `hiatus` | How far something reaches above the opening of the diaphragm, and its width |
| `assessedShare`, `notAssessed` | How much of the front and side wall was looked at, and the parts that were not, with the reason |

`midline`, `groin` and `hiatus` have `assessable`, and a `reason` when it is `false`. A
direction on the wall is given as on a clock seen from the feet: 12 is the front and
3 the left side of the patient.

These `options` decide what is suggested. The defaults are starting points and were
not validated as cut-offs:

| Option | Default | Suggested is |
|---|---|---|
| `minOpeningMm` | 8 | An opening at least this wide and this long |
| `minProtrusionMl` and `minProtrusionMm` | 1 and 8 | With an opening: contents beyond it of this volume and this height, both |
| `minGrooveCalibreMm` | 25 | A structure in the groin of this diameter |
| `minGrooveExcessMl` | 10 | A groin that holds this much more than the other |
| `minHiatusGasMm` and `minHiatusFatCm2` | 18 and 8 | Gas of this diameter or fat of this area behind the heart |
| `minHiatusExtentMm` | 20 | The gas or the fat has to be there over this height |
| `midlineReferenceMm` | 20 | A part of the midline whose largest distance between the rectus muscles is above this by more than its error |

`maxSliceMm` (5, at most 10) is the largest distance and thickness of slices the server
measures.

`confidence` says how clearly the pictures show a place. It is not a probability.

What the analysis cannot do:

- An empty list does not mean that there is no hernia. The scan was made at rest, and
  a defect that opens when the person strains or stands can be missed.
- The back wall, hernias inside the abdomen and herniated spinal discs are not
  covered.
- Fat beyond the wall without a border of its own looks like the fat under the skin,
  and bowel full of fluid like a bulging muscle. Such places are in `unclearPlaces`.
- Bowel that fills an opening hides its real width.

`/v1/dicom/wall/compare` lays two series of one subject on each other by the
vertebrae, or else by the umbilicus. It matches the places of both dates and gives
the change of their sizes and of the largest distance between the rectus muscles. Parts
of the midline are matched by the heights they share.
`beyondMeasurementError` says whether a change is larger than its error. A warning says when that distance was measured at different heights. A place that is
found at one date only can be missing at the other because of the scan.

`storeMasks` stores what lies beyond the wall at every place to review. A part of the
midline has no mask.

### Distance between the rectus muscles

`midline.widest` is the largest distance, as the median over 20 mm of height, and
`medianWidthMm` the usual one. `widestLocation` says where the largest distance is:

| Field | Meaning |
|---|---|
| `zMm`, `slice` | The height in the axes of the patient, and the slice the place lies in |
| `level` | The vertebra at that height. `levelUnknown` has the reason when there is none |
| `fromUmbilicusMm`, `fromXiphoidMm` | The height over the umbilicus and over the lower end of the sternum, positive towards the head. `value` is `null` with a `reason` when the landmark was not found or lies outside the scan |
| `nearCostalMargin` | `true` when a rib lies within 10 mm of the space between the muscles. There the muscles run apart along the ribs in everyone, so a large distance says little |
| `costalMarginMm` | The distance to the nearest rib, `null` when none shows within 40 mm |

Rib cartilage can be as dense as muscle, so `nearCostalMargin: false` does not rule out
that the place is beside the ribs. Look at the slice there: bowel that lies on the thin
layer between the muscles can also make the distance too small, and a tendinous band
across a muscle too large.

`umbilicus` and `xiphoid` hold the landmarks with the `checks` they went through. When
one check failed, `certain` is `false` there and in every distance taken from the
landmark. In a patient who lies on the front the umbilicus is pressed flat; when it is
doubtful for that, `umbilicus.reason` says so. How the patient lay comes from
`patientPosition`, and from the pictures when the scan does not state it. The sternum is followed to where its bone
ends; a tip of cartilage does not show.

`aboveReference` lists the parts of the midline over which the muscles are farther
apart than `midlineReferenceMm`, with the length and its error and the vertebrae at
both ends. `atLeast` is `true` when a part goes on where the distance could not be
measured. The reference is an option with a default of 20 mm, the distance above which
the guideline of the European Hernia Society of 2021
([doi:10.1093/bjs/znab128](https://doi.org/10.1093/bjs/znab128)) speaks of a rectus
diastasis.

Where `beyondMeasurementError` of a part is `true`, its largest distance is above the
reference by more than the error, and `placesToReview` lists the part with the `kind`
`midlineSeparation`. It has the largest distance and the length in `measurements`, the
part itself in `midlineSegment`, and in `reasons` what else can explain the distance: a
rib or an opening in the wall beside it. Look at the slices to see whether the muscles
are this far apart or the outline of a muscle is wrong.

`standardPlaces` has the distance at the umbilicus, 30 mm above it and 20 mm below it.
These are the places at which Beer et al. measured the linea alba in 2009
([doi:10.1002/ca.20836](https://doi.org/10.1002/ca.20836)). They are a convention for
where to measure, so that two scans can be set side by side. What is normal there
depends on the person, and the server gives no limit for it.

`profile` has the distance with its error every 10 mm from the head to the feet, for
drawing. `widthMm` is `null` where an edge of the muscles does not show.

## Reviewing the bowel

This analysis looks at the bowel in a CT series of the abdomen. It measures gas, fluid
and dense content, follows the parts whose lumen shows, measures their calibre and
wall, and lists places to review:

```bash
curl -s -X POST http://localhost:11023/v1/dicom/bowel \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"collection": "imaging", "key": "dicom/2.25.1003/2.25.2003"}'
```

`mddb-cli dicom bowel` and the MCP tool `dicom_bowel` give the same results. The fields
are listed under [`POST /v1/dicom/bowel`](DICOM-API.md#post-v1dicombowel).

Fluid collects on the lower side, so the analysis has to know how the patient lay.
`gravityBasis` says from where: `patientPosition` is what the scan states. Without it
the direction is taken from the pictures, and a warning says that the position is not
stated ([Importing again](#importing-again)).

Read `coverage` first. It says how much of what may be bowel was followed. That can
be a small part, and nothing is known about the rest. Collapsed bowel and loops with
fluid only are neither followed nor measured.

The server measures the [spine](#spine) and the [abdominal wall](#the-abdominal-wall)
first when that was not done. Extract the liver, the spleen and the kidneys
[as masks](#finding-an-organ) before you run it: organs with a mask are not taken for
bowel. `spineUsed`, `wallUsed` and `organsUsed` say what there was.

These `options` decide what is suggested in `placesToReview`. The defaults are common
starting points in radiology and were not validated as cut-offs:

| Option | Default | Suggested is |
|---|---|---|
| `smallBowelCalibreMm` | 30 | A part like small bowel with this inner diameter |
| `largeBowelCalibreMm` | 60 | A part like large bowel, or of undetermined class, with this inner diameter |
| `caecumCalibreMm` | 90 | The same in the lower right of the abdomen |
| `calibreRatio` | 2 | An abrupt change of the calibre by this factor, whose wide side also reaches the calibre of its class |
| `minLevels` and `minLevelWidthMm` | 3 and 25 | This many gas-fluid levels of this width outside the stomach and the large bowel |
| `minOutsideGasMl` | 0.1 | A pocket of gas of this volume outside bowel |
| `minOutpouchings` | 3 | This many small bulges on one part like large bowel |
| `wallThicknessMm` | 5 | A wall of this median thickness over at least 20 mm of a wide part |
| `fatDensityRiseHu` | 25 | Fat around a part that is denser by this than the fat elsewhere in the same person |

`denseHu` (150) is the value from which content counts as contrast agent, `maxSliceMm`
(5, which is also the highest value) the largest distance and thickness of slices the
server measures, and `factor` (1) how many times its error a change must exceed.

`confidence` says how clearly the pictures show a place. It is not a probability.

What the analysis cannot do:

- Inflammation, polyps and tumours are not assessed. They need contrast agent and a
  reader, and CT colonography is an examination of its own.
- An empty list does not mean that the bowel is normal.
- The classes, such as `largeBowelLike` and `smallBowelLike`, are coarse. They rest on
  place, calibre, folds and content, which `classBasis` names.
- The wall of a wide loop is often thinner than the scan resolves. A round pocket of
  gas without a visible wall is therefore in `gasUnclear`, which is no suggestion.
- In parts filled with stool the calibre is too small, and outpouchings are not looked
  for. `outpouchingsAssessed` says over how much of the length they were.

`/v1/dicom/bowel/compare` compares two series of one subject. Gas, fluid, calibre and
levels change from hour to hour. Their changes have `beyondMeasurementError` like all
others, and the report never marks them for review. Only outpouchings and abrupt changes
of the calibre are matched between the dates. `notJudged` says why a change is not held against its error, such as another
position of the patient or another part of the abdomen in the scan.

`storeMasks` stores the gas, the gas outside bowel, the outpouchings and the lumen of
every part that was followed.

## Vessels

This analysis follows the branches of the aorta, the vena cava with its branches and
the portal system in a CT series, names those the anatomy makes certain, and measures
them every 2.5 mm:

```bash
curl -s -X POST http://localhost:11023/v1/dicom/vessels \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"collection": "imaging", "key": "dicom/2.25.1003/2.25.2003"}'
```

`mddb-cli dicom vessels` and the MCP tool `dicom_vessels` give the same results. The
fields are listed under [`POST /v1/dicom/vessels`](DICOM-API.md#post-v1dicomvessels).

Following the branches has not been validated on scans of patients. Check each branch
in the images.

`contrast` says where the contrast agent was at the time of the scan, and everything
else depends on it:

| `contrast.state` | What is followed |
|---|---|
| `arterial` | The arteries |
| `venous`, `delayed`, `mixed` | The systems whose blood is denser than what lies beside it. Arteries and veins of the same density cannot be told apart at the aorta |
| `none` | No branches. The answer has the aorta, an approximate vena cava, and calcium beside the known courses of the vessels |

A scan without contrast agent, or with slices too far apart for branches, is a normal
answer: `treeAvailable` is `false`, `treeReason` has the reason and `treeStatement` the
same in words. Each of the `systems` (`arterial`, `venous`, `portal`) also says whether
it was followed, and `coverage` how far.

`smallestCalibreMm` is the smallest diameter the scan can support, three times the
longest side of a voxel. Thinner vessels are given with their error and are never
marked as narrower. Where a vessel gets thinner than that between two wider parts, the
place is in `coverage.unresolved`, without a number.

The server measures the [spine](#spine) first when that was not done, and the aorta as
a part of this analysis. Extract the kidneys, the liver and the spleen
[as masks](#finding-an-organ) before you run it: they give branches their names.
`organsUsed` says which there were. A branch without a certain name is `unnamed`.

These `options` decide what is suggested in `placesToReview`. The defaults are starting
points and were not validated as cut-offs:

| Option | Default | Suggested is |
|---|---|---|
| `minNarrowingPercent` | 50 | A diameter smaller by this than that of the same vessel before and behind |
| `maxWideningRatio` | 1.5 | A diameter of this multiple of that before and behind |
| `minCalciumShare` | 0.5 | Calcium over this part of the circumference |
| `minDefectMm3` | 40 | A part of this volume without contrast agent, with contrast agent all around it |

A place where the contrast agent stops at full width is suggested as well. Three more
options say what is followed:

| Option | Default | Meaning |
|---|---|---|
| `maxGapMm` | 25 | The longest part without contrast agent across which a vessel is looked for on the other side |
| `minEnhancementHu` | 80 | How much denser than soft tissue the blood has to be |
| `maxSliceMm` | 3, at most 5 | The largest distance and thickness of slices for branches |

`confidence` is the part of the `checks` that passed. It is not a probability.

What the analysis cannot do:

- An empty list does not mean that the vessels are healthy.
- Without contrast agent the lumen does not show, so narrower parts, ends of the
  contrast agent and parts without it cannot be seen.
- Where a vessel touches bone, bowel with contrast agent or another vessel of the same
  density, it can be lost or joined to it.
- Calcium looks larger than it is, which makes the lumen beside it look narrower.
- Vessels near the heart move with it. They are measured and not marked.

`/v1/dicom/vessels/compare` compares the vessels that have the same name in two series
of one subject. Both have to be at the same phase of the contrast agent, otherwise the
answer is `409` with `phase`. Two scans without contrast agent are compared by their
calcium only. These `compareOptions` decide what `changesToReview` lists, when the
change is also larger than its error:

| Option | Default |
|---|---|
| `calibreChangeMm` | 1.5 |
| `narrowingChangePercent` | 20, in percentage points |
| `calciumChangeMm3` | 50 |

`storeMasks` stores the branches of each system, the vena cava, the calcium and every
place to review. The aorta has its mask in [its own analysis](#aorta).

## The appendix

This analysis looks for the appendix in a CT of the abdomen. It starts at the caecum,
follows a thin tube from it to its end and measures it:

```bash
curl -s -X POST http://localhost:11023/v1/dicom/appendix \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"collection": "imaging", "key": "dicom/2.25.1003/2.25.2003"}'
```

`mddb-cli dicom appendix` and the MCP tool `dicom_appendix` give the same results. The
fields are listed under [`POST /v1/dicom/appendix`](DICOM-API.md#post-v1dicomappendix).
The server measures the [bowel](#reviewing-the-bowel) first when that was not done,
because the caecum comes from it.

Read `status` before anything else:

| `status` | What it means |
|---|---|
| `found` | A thin tube leaves the caecum and ends blind. The measurements are about this tube |
| `uncertain` | The tube may be the appendix, a vessel or a collapsed loop of bowel. This is the most a scan without contrast agent gets |
| `notFound` | The scan would show a tube a few millimetres wide, and there was none like the appendix |
| `notAssessable` | The scan allows no answer, and `reasons` says why: the caecum was not found, the slices are too thick, the scan ends near the caecum, or no tube was seen and there is no contrast agent or too little fat to rule one out |

None of them says that the appendix is healthy, inflamed or missing.

| Field | What it holds |
|---|---|
| `largestDiameterMm`, `lengthMm` | The largest outer diameter, and the length as far as the tube was followed |
| `wall` | The thickness of the wall, where the scan can resolve it, or the reason why there is none |
| `content`, `denseContent` | What the tube holds by density, and dense objects in it. A compact one as dense as calcium is a possible appendicolith |
| `fat` | The density of the fat around the tube against fat elsewhere in the same scan. `raised` is `true` when the difference is larger than its error |
| `freeFluid` | Fluid without a wall within 30 mm of the tube |
| `position` | Behind or below the caecum, or down into the pelvis, when that is clear |
| `placesToReview` | Dense objects, denser fat, fluid, and a diameter from your own limit on, each with its reasons |

| Option | Default | Meaning |
|---|---|---|
| `reviewDiameterMm` | none | Outer diameter from which the tube is listed for review. The server has no limit of its own |
| `maxDiameterMm` | 20 | The widest tube that is followed |
| `denseHu` | 200 | Density from which content counts as dense |
| `maxSliceMm`, `maxInPlaneMm` | 3 and 1.2, which are also the highest values | The largest distance of slices, and the largest pixel, that are measured |
| `factor` | 1 | How many times its error a change must exceed in a comparison |

`confidence` is the part of the `checks` that passed. It is not a probability.

What the analysis cannot do:

- The method was not validated in patients.
- Without contrast agent the followed tube is at most `uncertain`, however well it fits.
- Inflammation, tumours and perforation are not assessed.
- When the bowel analysis took another loop for the caecum, the search was in the wrong
  place.
- Small vessels, a collapsed end of the small bowel and an ovary can look like a part of
  the appendix.
- Where the tube touches bowel or muscle its edge does not show, and its end can be
  missed.

`/v1/dicom/appendix/compare` compares two series of one subject. The differences are held
against their error only when the appendix was `found` on both dates. It moves and fills
from hour to hour, so a difference need not mean anything for its health.

## Attachments of tendons

This analysis looks for calcium where tendons are attached to the pelvis and the upper
thigh: at the iliac crest, both front iliac spines, the ischial tuberosity, the greater
and the lesser trochanter, the pubic symphysis and along the iliopsoas tendon. It also
measures the iliopsoas muscle on both sides.

CT does not show tears or inflammation of tendons, and this analysis says nothing about
them.

```bash
curl -s -X POST http://localhost:11023/v1/dicom/entheses \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"collection": "imaging", "key": "dicom/2.25.1003/2.25.2003"}'
```

`mddb-cli dicom entheses` and the MCP tool `dicom_entheses` give the same results. The
fields are listed under [`POST /v1/dicom/entheses`](DICOM-API.md#post-v1dicomentheses).
The scan has to show both hip joints, the pubic bones and the front iliac spines. `sites`
says which places were looked at: a tendon outside the scan is listed as not assessed.

Every focus in `foci` has its size, volume, density, its distance to the bone and one of
these kinds:

| `kind` | Meaning | Suggested for review |
|---|---|---|
| `possibleTendonCalcification` | Lies in soft tissue, apart from the bone | yes |
| `continuousWithBone` | An outgrowth of the bone, or calcium so close to it that the two cannot be told apart | yes |
| `mayBeVascular` | Lies where large vessels run, or at the wall of one that was followed | no |
| `possiblePhlebolith` | Small and round, among the veins of the pelvis | no |

Dense tissue inside the outline of a bone is part of the bone and is not listed. The same
goes for dense tissue 30 mm long or longer that runs along a bone, so a strip of calcium of
that length beside a bone is missed.

Run `/v1/dicom/vessels` on the same series first to tell more calcium of the vessels
apart. `separateFromBoneConfidence` says how clearly a gap shows between the focus and the
bone. This value and `confidence` are not probabilities.

`iliopsoas` has the cross-section and the mean density of both muscles, 60 mm above the
femoral heads or 10 mm below the iliac spine where that is lower, and the difference
between the sides with its error. The area depends on how far the hip is bent.

| Option | Default | Meaning |
|---|---|---|
| `denseHu` | from the scan | Density from which something counts as dense. By default 130 HU or 10 times the noise above soft tissue, and at least 350 HU when contrast agent was given or the scan does not say |
| `leastVolumeMm3` | 10 | The least volume of a focus |
| `maxDistanceMm` | 20, at most 40 | How far from a site a focus may lie |
| `maxSliceMm`, `maxInPlaneMm` | 3 and 1.5, which are also the highest values | The largest distance of slices, and the largest pixel, that are measured |
| `factor` | 1 | How many times its error a difference must exceed |

What the analysis cannot do:

- A list without foci does not mean that the tendons are healthy.
- A focus near a site can also lie in a bursa, a muscle, a vessel or the capsule of the
  hip joint.
- The back of the iliac crest, the sacrum, and tendons of the knee, foot and shoulder are
  not looked at.
- The sites are found by their usual position against the femoral head. The method was
  not validated in patients.

`/v1/dicom/entheses/compare` matches the foci of two series by their place against the
femoral head and gives the changes of their size and of both muscles.

## Published reference values

A review, the analyses of the spine, the aorta and the body, and the
[report](#study-report) set some measurements beside values from published studies,
under `references`:

| Measurement | Where |
|---|---|
| Volume | Liver, spleen and kidney, when the scan holds the whole organ |
| Density | Liver, also less that of the spleen |
| Density inside the vertebral body | L1 |
| Height of the disc space | L1/L2 to L5/S1 |
| Diameter of the aorta | 50 mm and 5 mm above where it divides |
| Area of muscle, fat under the skin and fat inside the abdomen, density of muscle | L3 |

A measurement is compared only when its place is certain: at a named vertebra, or
where the aorta is seen to divide.

Each result belongs to one study and has, as far as the study allows, the
`percentile` of the value in its group, the `range` of the group and on which side of
it the value lies, and published limits (`cutOffs`). All of them take in the error of the
measurement. `agreement` says how far the studies are apart when there are two or more.

The answer does not call a value normal or abnormal. The values come from the study groups
that are named with them. They differ between populations and scanners and
this software has not validated them. The clinician decides what a value means for
the patient. Show the `statement` with the values.

With each result come the study group, the citation with its DOI, whether the
numbers were checked against the full text or the abstract, and how the study defined the
measurement. `definitionMatch` is `same`, `close` or `different`, and
`definitionDifference` says what differs from the measurement of this server.

A study that does not fit has `applicable: false` and its `reasons`: the patient is
older or younger than the people in the study, the scan was made with contrast agent and
theirs without, or a fact is not known. The sex, age, height and weight come
from the [patient facts](#patient-facts). `GET /v1/dicom/facts/needed` names under
`references` the entries that wait for each fact, and under `ofScan` those that wait
for something the scan does not state.

`"references": false` leaves the comparison out, and a list of ids of entries or
studies chooses some. The ids are listed by `GET /v1/dicom/references` and

```bash
mddb-cli dicom references list
```

To use another table, set `MDDB_DICOM_REFERENCE_TABLE` to a JSON file in the form of
[`entries.json`](https://github.com/tradik/mddb/blob/main/services/mddbd/internal/reference/entries.json).
It replaces the whole table. The server refuses to start with a file it cannot use.

MCP clients get results only with `MDDB_DICOM_MCP_IDENTIFIERS=true`. A percentile tells
something about the age and sex of the patient, so without the setting each entry says that
the facts are withheld.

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

The values of whole series are compared without aligning the studies, so they
depend on which part of the body was scanned. To measure only a part, give a region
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
`huMax` if you want candidates. Masks of an [organ the server
found](#finding-an-organ) count as made in the same way.

Each point also has an `outline`: the mask is moved and turned onto that of the
baseline, and the answer says where the structure grew or shrank, by how many
ml and how many mm. `registration` says how well the two fit. With the status
`unreliable` they do not, which happens with a liver that is cut off in one
scan or changed its shape with the breath, and no places are given. The latest
12 masks are compared this way.

`label` and `regions` cannot be combined.

### X-ray studies

X-ray values depend on exposure and processing. X-ray studies are listed by
date with their technical differences, without numbers or candidates.

## Study report

A report puts everything stored and measured about one study into one answer, for
a person to file or for a language model to describe:

```bash
curl -s 'http://localhost:11023/v1/dicom/report?collection=imaging&study=dicom/2.25.1003&format=text' \
  -H "Authorization: Bearer $TOKEN"
```

`mddb-cli dicom report` and the MCP tool `dicom_report` give the same report.
`format=json`, the default, has the [fields listed here](DICOM-API.md#get-v1dicomreport),
and `format=text` the same content as plain text.

The server [reviews](#reviewing-a-structure) every organ that has a mask, with the
default limits, and compares it by [vectors](#unusual-regions) with itself, with
earlier dates and with the other kidney. Organs without a mask are not in the
report, so [find them](#finding-an-organ) first. The analyses of the spine, the
aorta, the body, the abdominal wall, the bowel, the vessels, the appendix and the
attachments of tendons are in it [as far as they were made](#spine-aorta-and-body-over-time). The report has:

- how the scan was made, and whether contrast agent was stated or is visible;
- for each organ its size, density and shape, how it was outlined, and its values
  at the earlier dates;
- the left kidney against the right one, when the scan holds both whole;
- the findings in four lists: `confirmed` and `rejected` by a
  [clinician's decision](#findings), `unconfirmed`, and `seenBeforeOnly` for a focus
  that only an earlier scan shows;
- the [spine, the aorta and the body](#spine-aorta-and-body), the
  [abdominal wall](#the-abdominal-wall), the [bowel](#reviewing-the-bowel), the
  [vessels](#vessels), the [appendix](#the-appendix) and the
  [attachments of tendons](#attachments-of-tendons), with the marked places as notes, what was not assessed, and
  their history;
- the dense foci of the kidneys [measured as possible stones](#measurements-of-a-stone),
  with reference points, published rates and their changes over time, under `stoneFacts`,
  without those a clinician rejected;
- [published reference values](#published-reference-values) beside the measurements of
  organs, spine, aorta and body;
- the [facts about the patient](#patient-facts) that hold at the study, and what is
  calculated from them, under `patient`, with the facts that are missing for the rest;
- the latest [stored calculation](#stored-calculations) about each focus, under
  `hypotheses`;
- [notes and results of other examinations](#patient-card) a clinician entered for the
  study or for something in it, under `entered`;
- the sets the organs were compared with, a `glossary` of the measures it uses, and
  the `limits` of all of it.

The text writes an error as `5.2 mm +/- 0.8`. A length, an area or a volume cannot be
below 0. When its error reaches there, the text gives the upper end: `up to 3.4 mm` for
a value of 0, and `2 mm (up to 5.4 mm)` for one of 2 mm. Densities, angles, offsets and
differences, such as the left less the right side, can be below 0. They always have the
value and its error: `-2 cm2 +/- 3`. The JSON form has the value and its error for every
measure, and `"signed": true` for those that can be below 0.

Entries under `unconfirmed` are suggestions that nobody has checked. A confirmed
finding that no longer fits anything in the scan is not in the report.

Each change over time has the difference, its percentage where that has a meaning,
and the rate per year when at least 30 days lie between the scans, each with its
[error](#measurement-error). From three dates on, `trends` has the slope of a
straight line with its standard error and 95 % confidence interval. With three
dates that interval is wide. With fewer, `trendNote` says that there are too few.
Studies later than the reported one are left out.

`deidentify=true` leaves out keys, the subject and all dates, and says how long
before the study something was, as in `about 6 months before this scan`. The sex, the
age band, the weight and the height stay when they are
[stored](#facts-about-the-patient) or [entered](#patient-facts). The exact days between the scans stay too. Read
the report before you give it to somebody else, because a rare finding can also
point to a person.

### Spine, aorta and body over time

The sections `spine`, `aorta`, `body`, `wall`, `bowel`, `vessels`, `appendix` and
`entheses` show the study and, under `overTime`, every earlier study of the subject that has a CT series:

- `dates` has the measurements of each date: for the spine the heights, the density
  and the canal of every vertebra, the disc spaces and the offsets; for the aorta its
  largest diameter and that of each part, the length and the calcium; for the body the
  areas, the circumference, the density of the muscles and the volumes; for the wall the
  sizes of the places, the midline and the groins; for the bowel the contents, the
  calibres and the outpouchings; for the vessels the diameters and the calcium; for the
  appendix the status and the size of the tube; for the attachments of tendons the foci
  and the iliopsoas muscles.
- `changes` compares each measured date with the one before, and the last with the
  first, in the way of [Two dates](#two-dates). Each difference has the values of both
  dates. When two scans cannot be matched, `limits` says why.
- `trends` has a line for each measurement with values from three or more dates,
  except the volumes and the size of bone, gas and calcium at the discs. The
  spine has none when the names of its vertebrae are uncertain at one date, and the
  body has none when its level is. The density of the muscles is left out when only
  some of the scans were made with contrast agent, and the circumference when the
  patient lay differently. The vessels have none when the scans were made at different
  phases of the contrast agent, the wall only one, for the largest distance between the
  rectus muscles, and the bowel and the appendix none, because their
  content changes from hour to hour. The attachments of tendons have one for the area of
  each iliopsoas muscle.

A date that was never measured stays in the list with `notMeasured`. The report does
not measure it unless you ask for that:

```bash
mddb-cli dicom report dicom/2.25.1003 -c imaging --measure-missing
```

Over HTTP that is `measureMissing=true`. The server then runs the missing analyses
with their default options, one after the other, for up to 5 minutes, and stores the
results. `notMeasured` gives the reason for a series that was refused. When it says
that there was no time or memory, ask again and the report goes on from there.

A study with several CT series shows the results of the one that covers most of the
body, and of the thinnest slices among those. If that one has no result, the next one
is used. The values of the spine have no error, so for them only the
[limits of a comparison](#two-dates) decide what is flagged.

### Measures

| Name | Meaning |
|---|---|
| `sliceCount` | Number of slices of the series. |
| `sliceSpacingMm` | Distance between the centres of two slices. |
| `sliceThicknessMm` | Thickness of a slice as the scanner states it. |
| `pixelRowsMm` | Distance between two rows of pixels. |
| `pixelColumnsMm` | Distance between two columns of pixels. |
| `tubeVoltageKv` | Peak voltage of the X-ray tube. The density of tissue depends on it. |
| `noiseSdHu` | Noise of the scan: median standard deviation within blocks of 8 mm of an organ. |
| `voxels` | Number of voxels measured. |
| `volumeMl` | Volume of the voxels inside the outline. |
| `volumeMm3` | Volume of the voxels above the middle between the focus and the organ. |
| `meanHu` | Mean density. 0 HU is water, -1000 HU is air. |
| `sdHu` | Standard deviation of the density. |
| `medianHu` | Median density. |
| `robustSdHu` | 1.4826 times the median distance from the median: a standard deviation that a few extreme voxels do not change. |
| `iqrHu` | Interquartile range: the 75th less the 25th percentile. |
| `p5Hu` | 5th percentile of the density. |
| `p25Hu` | 25th percentile of the density. |
| `p75Hu` | 75th percentile of the density. |
| `p95Hu` | 95th percentile of the density. |
| `minHu` | Lowest density. |
| `maxHu` | Highest density. |
| `cv` | Coefficient of variation: standard deviation over mean. |
| `skewness` | Asymmetry of the distribution of the density. 0 is symmetric, above 0 has a tail to the dense side. |
| `extentColumnsMm` | Extent along the columns, from side to side in an axial scan. |
| `extentRowsMm` | Extent along the rows, from front to back in an axial scan. |
| `extentSlicesMm` | Extent across the slices. |
| `surfaceMm2` | Area of the surface. |
| `sphericity` | Surface of a ball of the same volume over the surface. 1 is a ball. |
| `maxDiameterMm` | Longest diameter in any direction. |
| `coreHu` | Density of the dense part of a focus. A small focus looks less dense than it is. |
| `differenceHu` | Mean of the part less the median of the organ. |
| `zRobust` | Difference from the median of the organ in robust standard deviations. |
| `zClassic` | Difference from the mean of the organ in standard deviations. |
| `zOfArea` | Difference of the averages over 6 mm from those of the organ, in robust standard deviations. |
| `surroundMeanHu` | Mean density of the tissue next to the part. |
| `cnr` | Contrast-to-noise ratio: difference from the tissue next to the part over the noise of the scan. |
| `stoneLargestDiameterMm` | Largest distance between two places of a dense focus of a kidney, measured as a possible stone. |
| `stoneVolumeMm3` | Volume of the focus measured as a possible stone. |
| `stoneEllipsoidVolumeMm3` | Volume of an ellipsoid with the three diameters along the axes of the patient, as published scores use it. |
| `stoneMeanHu` | Mean density of the focus. A small focus reads less dense than it is, which its error allows for. |
| `stoneCoreHu` | Mean density of the focus without its outermost voxels. |
| `stoneMaxHu` | Highest density of the focus. |
| `skinDistanceMm` | Mean distance from the focus to the skin along three lines: to the side, obliquely and to the back. |
| `skinDistanceSpreadMm` | Longest less shortest of these three lines. |
| `noveltyScore` | How unlike the compared cubes a region is, in robust standard deviations of their distances. |
| `liverTissueMeanHu` | Mean density of the liver more than 5 mm below its surface, without vessels and foci. |
| `spleenMeanHu` | Mean density of the spleen, measured like the liver. |
| `liverMinusSpleenHu` | Density of the liver less that of the spleen. Without contrast agent a healthy liver is usually the denser of the two. |
| `liverToSpleenRatio` | Density of the liver over that of the spleen. |
| `pancreasBodyThicknessMm` | Diameter of the largest ball that fits into the half of the outlined pancreas at the middle of the body. |
| `pancreasTailThicknessMm` | Diameter of the largest ball that fits into the half of the outlined pancreas at the side of the body. |
| `pancreasMinusSpleenHu` | Density of the outlined pancreas less that of the spleen in the same series. Fat between the lobes of the pancreas lowers it. |
| `partSpreadHu` | Largest less smallest median of the four parts of the liver. |
| `displacementMm` | Distance from the place at the date before, after the outlines were laid on each other. |
| `placePeakHu` | Highest average over about 2 mm at the place of the focus in this scan. |
| `placeDifferenceHu` | That average less the median of the tissue around the place. |
| `placeZRobust` | The same difference in robust standard deviations of the tissue around the place. |
| `placeCnr` | The same difference over the noise of the scan. |
| `placeRadiusMm` | Radius searched around the place, with the error of the place. |
| `volumeDifferenceMl` | Volume of the left less that of the right kidney. |
| `volumeRatio` | Volume of the left over that of the right kidney. |
| `meanDifferenceHu` | Mean density of the left less that of the right kidney. |
| `vertebraeMeasured` | Number of vertebral bodies measured. |
| `levelsToReview` | Number of measurements of the spine that reached a limit. |
| `vertebraHeightFrontMm` | Height of a vertebral body near its front edge. |
| `vertebraHeightMiddleMm` | Height of a vertebral body in the middle. |
| `vertebraHeightBackMm` | Height of a vertebral body near its back edge. |
| `vertebraDensityHu` | Mean density inside a vertebral body, away from its hard shell. |
| `canalDepthMm` | Depth of the spinal canal from front to back behind a vertebral body, where it is narrowest. |
| `rimUpperMm` | How far bone reaches beyond the expected outline at the upper edge of a vertebral body. |
| `rimLowerMm` | How far bone reaches beyond the expected outline at the lower edge of a vertebral body. |
| `discHeightFrontMm` | Height of a disc space near the front. |
| `discHeightMiddleMm` | Height of a disc space in the middle. |
| `discHeightBackMm` | Height of a disc space near the back. |
| `discGasMl` | Volume of gas in a disc space. |
| `discCalciumMl` | Volume of calcium in a disc space. |
| `offsetForwardMm` | How far a vertebral body lies in front of the one below; below 0 it lies behind it. |
| `offsetSidewaysMm` | How far a vertebral body lies to the left of the one below; below 0 it lies to the right. |
| `curveSagittalDegrees` | Angle between the ends of a part of the spine, seen from the side. |
| `curveCoronalDegrees` | Angle between the ends of a part of the spine, seen from the front. |
| `aortaMaxMm` | Largest diameter of the aorta, across its axis and with its wall. |
| `aortaLengthMm` | Length of the axis of the aorta in the scan. |
| `aortaTortuosity` | Length of the axis of the aorta over the distance between its ends. 1 is straight. |
| `aortaCalciumMm3` | Volume of the calcium in the wall of the aorta. |
| `aortaCalciumScore` | Calcium score of the aorta: area of the calcium weighted by its highest density. |
| `aortaPartMaxMm` | Largest diameter of a part of the aorta. |
| `aortaPartEquivalentMm` | Diameter of a circle with the area of the cross-section of a part of the aorta. |
| `aortaPartCalciumMm3` | Volume of the calcium in the wall of a part of the aorta. |
| `iliacMaxMm` | Largest diameter of a common iliac artery. |
| `bodyAreaCm2` | Area of the trunk in the slice, without the arms. |
| `circumferenceMm` | Circumference of the trunk. |
| `subcutaneousFatCm2` | Area of the fat between the skin and the muscles. |
| `visceralFatCm2` | Area of the fat inside the muscles of the abdomen. |
| `visceralToSubcutaneous` | Area of the visceral fat over that of the subcutaneous fat. |
| `intermuscularFatCm2` | Area of the fat between and in the muscles. |
| `muscleCm2` | Area of the muscles. |
| `muscleMeanHu` | Mean density of the muscles. More fat in a muscle lowers it. |
| `anteroposteriorMm` | Depth of the trunk from front to back. |
| `transverseMm` | Width of the trunk from side to side. |
| `trunkVolumeMl` | Volume of the trunk over the measured part of the abdomen. |
| `subcutaneousFatMl` | Volume of the fat between the skin and the muscles over the same part. |
| `visceralFatMl` | Volume of the fat inside the muscles over the same part. |
| `wallPlacesToReview` | Number of places suggested for review in the abdominal wall. |
| `wallUnclearPlaces` | Number of places where the wall cannot be followed. They are no suggestions. |
| `wallAssessedShare` | Part of the front and the sides of the abdominal wall that was looked at, from 0 to 1. |
| `midlineWidestMm` | Largest distance between the rectus muscles, as the median over 20 mm of height. |
| `midlineMedianMm` | Median distance between the rectus muscles. |
| `groinLeftCalibreMm` | Diameter of the thickest structure in the fat of the left groin. The normal cord counts too. |
| `groinRightCalibreMm` | Diameter of the thickest structure in the fat of the right groin. The normal cord counts too. |
| `groinAsymmetryMl` | Volume of the structures in the left groin less that in the right groin. |
| `openingWidthMm` | Width of an opening in the layer of muscle and fascia. |
| `openingLengthMm` | Length of an opening in the layer of muscle and fascia. |
| `openingAreaCm2` | Area of an opening in the layer of muscle and fascia. |
| `protrusionMl` | Volume of what lies beyond the layer of muscle and fascia at a place. |
| `protrusionHeightMm` | How far it reaches beyond the layer. |
| `protrusionWidthMm` | Width of what lies beyond the layer. |
| `protrusionLengthMm` | Length of what lies beyond the layer. |
| `openingToProtrusion` | Width of an opening over the width of what lies beyond it. |
| `groinCalibreMm` | Diameter of the thickest structure in the fat of a groin at a place to review. |
| `groinExcessMl` | By how much a groin holds more than the other one. |
| `hiatusAboveMm` | How far more gas or fat than usual reaches above the opening of the diaphragm for the oesophagus. |
| `hiatusWidthMm` | Width of the opening of the diaphragm for the oesophagus. |
| `separationWidthMm` | Largest distance between the rectus muscles in a part of the midline to review. |
| `separationLengthMm` | Height of a part of the midline over which the rectus muscles are farther apart than the reference. |
| `bowelTracedShare` | Part of what may be bowel that was followed, from 0 to 1. Nothing is known about the rest. |
| `bowelPlacesToReview` | Number of places suggested for review in the bowel. |
| `bowelGasMl` | Volume of the gas in the bowel. It changes from hour to hour. |
| `bowelFluidMl` | Volume of the fluid below gas in the bowel. Fluid in loops without gas is not counted. |
| `bowelDenseMl` | Volume of stool and contrast agent in the bowel. |
| `gasOutsideBowelMl` | Volume of the gas around which no wall of bowel shows. |
| `gasFluidLevels` | Number of level borders between gas and fluid. |
| `bowelOutpouchings` | Number of small bulges on parts like large bowel. |
| `bowelCalibreMm` | Largest diameter of the lumen, of a circle with the same area. |
| `bowelCalibreRatio` | Calibre of the wide side of an abrupt change over that of the narrow side. |
| `bowelWiderSideMm` | Calibre on the wide side of an abrupt change. |
| `bowelNarrowerSideMm` | Calibre on the narrow side of an abrupt change. |
| `bowelCount` | Number of gas-fluid levels or outpouchings at a place. |
| `bowelWidestLevelMm` | Width of the widest gas-fluid level. |
| `bowelGasPocketMl` | Volume of a pocket of gas without a wall around it. |
| `bowelLargestMm` | Largest extent of a pocket of gas or an outpouching. |
| `bowelWallMm` | Median thickness of the wall of a wide part of the bowel. |
| `bowelFatHu` | Mean density of the fat around a part of the bowel. |
| `bowelFatElsewhereHu` | Mean density of the fat of the same person far from the bowel. |
| `bowelFatRiseHu` | Difference of the two densities. |
| `vesselPlacesToReview` | Number of places suggested for review in the vessels. |
| `vesselSmallestMm` | Smallest diameter the scan can support. A narrowing that leaves less is not measured. |
| `vesselDensityHu` | Mean density of the blood. |
| `vesselCalciumMm3` | Volume of the calcium in the walls of vessels other than the aorta. |
| `vesselFollowedMm` | Length of the vessels that were followed. Smaller vessels, and what lies beyond the ends, were not looked at. |
| `vesselOriginMm` | Usual diameter from 3 to 12 mm behind the origin, of a circle with the same area. |
| `vesselTypicalMm` | Usual diameter of the whole vessel, of a circle with the same area. |
| `vesselNarrowestPercent` | How much smaller the diameter is at the narrowest place than that of the same vessel before and behind. |
| `vesselCalibreMm` | Diameter at a place along the vessel, of a circle with the same area. |
| `appendixDiameterMm` | Largest outer diameter of the tube that may be the appendix, of a circle with the same area. |
| `appendixLengthMm` | Length of the tube along its middle, as far as it was followed. It may go on beyond that. |
| `appendixWallMm` | Thickness of its wall, only where the scan can resolve it. |
| `appendixFatHu` | Mean density of the fat around the tube. |
| `appendixFatDifferenceHu` | Fat around the tube less fat elsewhere in the same scan. |
| `appendixDenseLongestMm` | Longest diameter of a dense object inside the tube. |
| `appendixDenseHu` | Mean density of a dense object inside the tube. |
| `enthesisPlacesToReview` | Number of dense places at the attachments of tendons suggested for review. |
| `enthesisLongestMm` | Longest diameter of a dense focus at an attachment. |
| `enthesisVolumeMm3` | Volume of a dense focus at an attachment. |
| `enthesisMeanHu` | Mean density of a dense focus at an attachment. |
| `enthesisToBoneMm` | Smallest distance between a dense focus and the bone. |
| `iliopsoasAreaCm2` | Cross-section of the iliopsoas muscle at the level the section names. |
| `iliopsoasMeanHu` | Mean density of the iliopsoas muscle at that level. |
| `iliopsoasAreaDifferenceCm2` | Cross-section of the left less the right iliopsoas muscle. |
| `iliopsoasDensityDifferenceHu` | Density of the left less the right iliopsoas muscle. |
| `ageYears` | Age at the study, from the year of birth. Before the birthday the patient is one year younger. |
| `bodyMassIndex` | Weight over the square of the height, both stated. |
| `bodySurfaceAreaM2` | Surface of the body, estimated from the stated height and weight by the formula of Mosteller. |
| `organVolumeIndex` | Volume of an organ over the body surface area. |
| `aortaSurfaceIndex` | Largest diameter of the aorta over the body surface area. |
| `aortaHeightIndex` | Largest diameter of the aorta over the height. |
| `muscleIndex` | Area of the muscles in the slice over the square of the height. |
| `subcutaneousFatIndex` | Area of the subcutaneous fat over the square of the height. |
| `visceralFatIndex` | Area of the visceral fat over the square of the height. |
| `intermuscularFatIndex` | Area of the fat between and in the muscles over the square of the height. |

## History of a subject

`GET /v1/dicom/history` puts everything known about one subject in order of date:
the studies, what clinicians entered, their decisions about findings and
places, their conclusions, approved explanations and stored calculations, with the days between
them. It then lists each organ and each followed finding with what every study
shows of it, and the [facts about the patient](#patient-facts) with what they give
together with the measurements of each study.

```bash
curl -s 'http://localhost:11023/v1/dicom/history?collection=imaging&subjectId=SUBJ-001' \
  -H "Authorization: Bearer $TOKEN"
```

`mddb-cli dicom history` and the MCP tool `dicom_history` give the same history.

The history shows what is stored and what the server still keeps of a
[review](#reviewing-a-structure) or an [analysis](#spine-aorta-and-body). It
measures nothing itself. A study without a measurement has the state
`notAnalysed`, which says nothing about what the scan shows. Run the review of the
organ to fill it in, and run it again after a restart of the server. The results of
the analyses of a whole series are [stored](#stored-results) and stay. An outline
made before the series changed is `stale`.

A decision has the day on which it was made and the [user](#findings) in `decidedBy`. It
is about a finding, or about a `place` that an analysis of a whole series listed, such as
a gap in the abdominal wall. The `state` of the place is `listed`, `notListed` when the
stored result no longer has it, or `notAnalysed` when no result is stored. A conclusion has the day on which it was last written, and its user is in the
[audit log](#audit-trail).

`deidentify=true` leaves out the subject, keys, dates, notes, attached files and user
names, [rounds](#sizes-without-identification) the height, the weight and the waist, and
counts days from the first entry.

### Clinical events

An event is something that happened outside the scans, such as a treatment, a
symptom or a laboratory value. Users with `write` enter it for a subject who has at
least one study:

```bash
curl -s -X POST http://localhost:11023/v1/dicom/events/add \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{
    "collection": "imaging",
    "subjectId": "SUBJ-001",
    "date": "2023-05-12",
    "kind": "shockWave",
    "side": "left",
    "organ": "kidney",
    "clearedConfirmedByImaging": "unknown"
  }'
```

| Kind | Meaning |
|---|---|
| `shockWave`, `ureteroscopy`, `percutaneous` | A treatment of a stone |
| `spontaneousPassage` | A stone passed by itself |
| `none` | No treatment was given |
| `laboratory` | A laboratory value, with `test`, `value` and `unit` |
| `symptom`, `procedure`, `medication`, `diagnosisByClinician`, `other` | Anything else; the `note` says what |
| `note` | What a clinician noted, for example after a scan or a treatment. Needs `note` |
| `result` | The [result of another examination](#results-of-other-examinations) |

When the exact day is not known, enter the month (`2023-05`) or the year (`2023`).
`clearedConfirmedByImaging` says whether a scan after a treatment showed no stone:
`yes`, `no` or `unknown`. `finding` ties an event to one finding or mask, `study` to a
study, and `event` to another event or a result. A note after a treatment has the key
of the treatment in `event`.

The server keeps who entered or changed an event and when, and the earlier
versions, as many as the collection keeps [revisions](API.md). The fields and the
allowed values are in the [API reference](DICOM-API.md#clinical-events).

A `note` can name a person. It is shown to users with `read`, and is left out of
de-identified answers. MCP clients never get it, and no MCP tool changes events.

### Results of other examinations

A blood test, an analysis of a stone or the report of an ultrasound is an event of the
kind `result`:

```bash
curl -s -X POST http://localhost:11023/v1/dicom/events/add \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{
    "collection": "imaging",
    "subjectId": "SUBJ-001",
    "date": "2024-05-02",
    "kind": "result",
    "examination": "blood",
    "items": [
      {"name": "creatinine", "value": 95.5, "unit": "µmol/L", "low": 60, "high": 90, "flag": "high"}
    ]
  }'
```

`examination` is `blood`, `urine`, `urine24h` (collected over 24 hours),
`stoneComposition`, `histology`, `ultrasound`, `xray`, `mri`, `densitometry`,
`endoscopy`, `ecg`, `echocardiography` or `other`. A result has `items`, a `conclusion`
with the text of a report, or both.

The range and the flag of an item are those printed on the result. The server keeps
names, units, ranges and flags as they are entered. It converts no units, has no ranges
of its own for these values and does not say whether one is normal. `mddb-cli dicom
results` lists, adds and removes results.

An entry can have 30,000 bytes in all, which a long conclusion with many items can
exceed. Enter such a result as two.

### Attached files

Users with `write` can add the paper of a laboratory or a picture to an event or a
result:

```bash
curl -s -X POST http://localhost:11023/v1/dicom/attachments/add \
  -H "Authorization: Bearer $TOKEN" \
  -F collection=imaging -F event=dicom/events/5f1c0a9be2d74c33 -F file=@blood.pdf
```

`file` comes last in the form. The server takes PDF, PNG, JPEG and plain text in UTF-8,
and tells the type from the content of the file. A file can have up to
`MDDB_DICOM_MAX_ATTACHMENT_BYTES`, and an event up to 20 files.

`attachments` of an event lists its files with `name`, `type`, `sizeBytes` and the
`sha256` of the content. `GET /v1/dicom/attachments` with the `key` of one downloads it
and needs `read`. The answer tells a browser to save the file and not to display it. The
server does not scan files for malware and does not take out what a file says about the
person.

Files are encrypted when the [collection is](SECURITY.md); their names are metadata,
which is not. They go with their event, or with `POST /v1/dicom/attachments/delete`.
Search does not find their content, no model gets it, and there is no MCP tool for them.
MCP clients and de-identified answers get the number of files in `attachmentCount`, and
no names.

`mddb-cli dicom attachments` adds, downloads and removes files.

### Patient card

`GET /v1/dicom/card` sorts the history by what it is about:

- the [facts about the patient](#patient-facts), with the yes-or-no ones under `flags`;
- each study with the sizes of the organs, the findings, the
  [calculated values](#calculated-values), and the notes and results that belong to it;
- the events, each with the notes and results that belong to it;
- the results by type of examination, with the numbers of the same name and unit over
  the dates as a series for a chart;
- the decisions about findings and places, conclusions, approved explanations and stored
  calculations.

```bash
curl -s 'http://localhost:11023/v1/dicom/card?collection=imaging&subjectId=SUBJ-001' \
  -H "Authorization: Bearer $TOKEN"
```

`mddb-cli dicom card` prints it. Like the history, the card measures nothing. A single
`laboratory` value is listed with the blood or urine results of its test. Values whose
names or units are spelled differently form separate series.

`deidentify=true` leaves out what the history leaves out, and every text of a result:
the conclusion, values and ranges in words, and names and units the server does not
know. Such an item keeps its numbers under the name `other`. There is no MCP tool for
the card.

The [study report](#study-report) lists the notes, results and laboratory values that
belong to the study, or to an organ or a finding it shows, under `entered`. An entry
about a dense focus also appears in the reports of later studies that show the same
focus. The report draws nothing from the entries.

## Patient facts

A volume or a diameter says more next to the size and the age of the patient. A
report therefore uses facts about the patient, such as the height, and works out
[further values](#calculated-values) from them. Files often lack these facts, so users
with `write` can enter them for a subject who has at least one study:

```bash
curl -s -X POST http://localhost:11023/v1/dicom/facts/set \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{
    "collection": "imaging",
    "subjectId": "SUBJ-001",
    "facts": [
      {"fact": "patientBirthYear", "value": 1970},
      {"fact": "patientHeightM", "date": "2024-05-01", "value": 1.65},
      {"fact": "patientWeightKg", "date": "2024-05-01", "value": 62.5},
      {"fact": "spleenRemoved", "answer": "yes", "year": 2015}
    ]
  }'
```

`mddb-cli dicom facts set` does the same, and `mddb-cli dicom facts delete` removes a
fact. No MCP tool changes facts.

| Fact | What to enter |
|---|---|
| `patientSex` | `F`, `M` or `O` |
| `patientBirthYear` | The year only |
| `patientHeightM`, `patientWeightKg`, `patientWaistCm` | The value and the day it was taken. There can be one for each day. The waist is optional and not used in a calculation |
| `singleKidney`, `kidneySurgery`, `gallbladderRemoved`, `spleenRemoved`, `spineSurgery` (an operation or implants), `vascularGraft` (a graft or a stent in the aorta or the iliac arteries), `stoneDisease`, `diabetes`, `longTermSteroids` | `yes`, `no` or `unknown`, and the year if it is known |
| `smoking` | `never`, `former`, `current` or `unknown`, and the year of stopping |

Entering a fact again changes it. The server keeps who entered or changed it and when,
and the earlier versions, as many as the collection keeps [revisions](API.md).

`GET /v1/dicom/facts/needed` lists the facts a subject still lacks, with the values of
a report that each one makes possible. Ask for it before you make a report. The answers
to `yes`, `no` or `unknown` questions make no value possible; the report shows them
to whoever reads the measurements.

### Which value is used

`GET /v1/dicom/facts` lists the entered facts with the source `clinician` and what
the [files of a study](#facts-about-the-patient) state with the source `dicom`. For a
study the server takes the value a clinician entered, and that of the files when there
is none. When both exist and differ, the report shows the other one in `statedInFiles`.

The report, the [body analysis](#body) and its comparison, the
[reference values](#published-reference-values) and the choice of
[comparable subjects](#age-and-sex) all use the value found this way.

Of several values from one source the one taken nearest to the study is used, and
`measuredDaysFromStudy` says how many days lie between them, below 0 for one taken before
the study. A weight or a waist holds for 180 days before and after the day it was taken,
and so does the height of a patient younger than 20 years. The height of an adult holds
at any date.

An entered value outside these 180 days gives way to one from the files inside them. When
there is none, it is still used. It then has `outsideWindow: true` and a `warning`,
which the report repeats under `limits`. A comparison with published values that uses it
has the same two fields. `GET /v1/dicom/facts/needed` keeps asking for a newer value.

### Calculated values

The [report](#study-report) has these under `patient.derived`, and the
[history](#history-of-a-subject) for every study under `patient.studies`:

| Value | Formula | Facts |
|---|---|---|
| `ageYears` | year of the study - year of birth | year of birth |
| `bodyMassIndex` | weight / height² | height, weight |
| `bodySurfaceAreaM2` | square root of (height in cm × weight in kg / 3600), by Mosteller | height, weight |
| `organVolumeIndex` | volume of an organ / body surface area | height, weight |
| `aortaSurfaceIndex` | largest diameter / body surface area, for the aorta and each part of it | height, weight |
| `aortaHeightIndex` | largest diameter / height, for the aorta and each part of it | height |
| `muscleIndex`, `subcutaneousFatIndex`, `visceralFatIndex`, `intermuscularFatIndex` | area in the slice at the third lumbar vertebra / height² | height |

Each value names its formula and its `inputs`. An input is `stated`, by a clinician or by
the files, or `measured` in the scan. The error of the result is that of the measurement
alone, because nobody knows how exact a stated height or weight is. The age has an error
of one year, as the birthday is not known.

The server does not say whether one of these values is high or low. Compare it with the
ranges your institution uses.

An organ that the scan cuts off, or whose outline is older than its series, gives no
`organVolumeIndex`. When a fact is missing, `missing` names it with the values left
out, and so do the `limits` of the report.

### Sizes without identification

De-identified answers keep the sex and the flags. They give the age band in place of the
year of birth and the age, and leave out all dates and years. The height is rounded to
5 cm, the weight to 5 kg and the waist to 5 cm, in a report, a history and a card alike.
The [calculated values](#calculated-values) are worked out from the rounded height and
weight and given with two significant figures, and the comparison with
[published values](#published-reference-values) uses the rounded sizes too. The exact
height and weight cannot be worked out from such an answer.

MCP clients and the
[explanation for the patient](#explanation-for-the-patient) get none of the facts and
none of these values, unless `MDDB_DICOM_MCP_IDENTIFIERS=true` allows it for MCP.

## Comparing explanations

When a dense focus is seen again where a stone was treated, it can be a fragment
that stayed, a new stone, or a calcification the treatment never reached.
`POST /v1/dicom/hypotheses` works out how well each explanation fits what the scans
show, what the clinician entered and what published studies report. The result is a
calculation for a clinician to assess. It is not a diagnosis and says nothing about
treatment. The method has not been validated on patients or assessed for conformity
as a medical device.

This release has one scenario, `focusAtTreatedStone`, for shock wave treatment. It
fits when

- the last treatment entered as an [event](#clinical-events) before the last scan is
  `shockWave`;
- the focus was detected at the last scan before it and at the last scan of all;
- both places lie within the distance at which a review follows a focus as one.

Otherwise the status is `notApplicable`, and `reasons` says what does not fit.

### Where the numbers come from

For each explanation, a probability from before the later scans (the prior) is
multiplied by how likely that explanation makes what was seen. The products are
divided by their sum. Every number that goes in has a class:

| Class | Source |
|---|---|
| `published` | A rate from the studies listed with it, with the number of patients, whom the study included and what it counted |
| `measured` | Worked out from the scans and their [errors](#measurement-error), such as how far the focus lies from its earlier place |
| `assumed` | Entered by the clinician |

Assumed inputs have no default. `GET /v1/dicom/hypotheses/scenarios` lists the
inputs with a hint for each. A published rate can be replaced by your own number and
then counts as assumed. One whose studies do not cover the time since the treatment
has to be entered.

```bash
mddb-cli dicom hypotheses dicom/2.25.1003/2.25.2003/masks/left-kidney -c imaging \
  --subject SUBJ-001 --at 40,210,310
```

Without the assumed inputs the status is `needsInput`: `missing` names them, and the
probabilities are ranges, often wide ones. Give each input as a fraction of 1, as a
value (`--set <factor>=<value>`) or a range (`--set <factor>=<low>..<high>`). The three
priors add up to 1.

### Reading the result

Each explanation has a `value`, once every input has one, and a range from `low` to
`high`. The range holds the lowest and the highest result while every input lies
anywhere in its own range. `sensitivity` lists how far each input alone moves the
result, the strongest first, and `assumedShare` how much of the movement comes from
assumed inputs. A high share means that the result mostly repeats what was entered.

The explanations in the scenario are the only ones considered, and the published
rates come from groups of patients who can differ from yours. The factors are
multiplied as if they were independent.

A treatment entered without its day is counted from the middle of the month or year.
When a scan was made in that same month or year, the server refuses the calculation
until you enter the day, because the order of the two matters.

### Stored calculations

With `store: true`, or `--store`, the calculation is kept with its inputs, the user
and the time. The [report](#study-report) of the study and the
[history](#history-of-a-subject) then show it.
`GET /v1/dicom/hypotheses/stored` lists the calculations of a subject and says under
`outdated` what has changed since: the outline of the organ (`mask`), a later scan
(`laterScan`) or the events (`events`). Make the calculation again in that case.

A stored calculation is not part of what an
[explanation for the patient](#explanation-for-the-patient) sends to a language model.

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

## Explanation for the patient

A user can have a language model explain the results of a study in plain
language. The text is a draft. A patient should only get it after a clinician has
read it, corrected it and approved it.

It needs the same [settings](#switching-it-on) as a description, uses the same
model, and `GET /v1/features` has `dicomExplain: true` when it can be used. A
model that takes only text is enough for it.

```bash
curl -s -X POST http://localhost:11023/v1/dicom/explain \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{
    "collection": "imaging",
    "key": "dicom/2.25.1003",
    "language": "en",
    "readingLevel": "simple"
  }'
```

`readingLevel` is `standard` or `simple`. `focus` names something to explain in
more detail.

The provider gets one request with:

- the [report](#study-report) of the study in its de-identified form, without the
  sex, age band, weight, height and body part, without rejected findings, and with at
  most five undecided parts of another density and five unusual regions per organ. It
  holds what was measured of the spine, the aorta, the body, the wall, the bowel, the
  vessels, the appendix and the attachments of tendons. The published rates of
  success and the reference points of a stone are left out unless the request has
  `"includeOutcomeEstimates": true`;
- the language, the reading level, and your `focus` as you typed it;
- fixed instructions. They tell the model to explain only what a clinician
  confirmed, to say of the rest that the clinician will assess it, and to give no
  diagnosis, prognosis, urgency or advice on treatment.

It gets no image, key, UID, name, subject ID, date, label or note. A `focus` that
holds the ID, the name or a date of the patient is refused. The answer shows under
`sent` exactly what was sent.

Confirm or reject the findings first: with none confirmed, the text has little to
explain. `notIncluded` in the answer lists confirmed findings that were not sent
because nothing in the scan fits them any more, or because the mask is out of date.

A clinician approves the text, corrected where needed, with
[`POST /v1/dicom/explain/approve`](DICOM-API.md#post-v1dicomexplainapprove). The
approved text is stored next to the draft with the user name and the time.
[`GET /v1/dicom/explanations`](DICOM-API.md#get-v1dicomexplanations) lists both.
Users with `read` get approved texts only. If the document of a text is changed any
other way, its status becomes `altered`, and it no longer counts as approved.

A language model can write something that is wrong or was not in the results, whatever
the instructions say. Whoever approves the text answers for it.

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
measured change. *Centre models* moves
them to a common centre on the screen only.

## Privacy

### Identifiers and AI clients

With `MDDB_DICOM_KEEP_IDENTIFIERS=true`, the study document holds
`patientName`, `patientId` and `patientBirthDate`, and with
`MDDB_DICOM_KEEP_DEMOGRAPHICS=true` `patientSex`, `patientAgeBand`,
`patientWeightKg` and `patientHeightM`. People and
programs with `read` see them over REST, gRPC and in the panel. MCP clients do
not, because their answers go to a language model: MCP tools and resources leave
these keys out of DICOM documents, and refuse a call that filters, sorts or counts
by them. A write over MCP keeps the stored values of these keys. Webhooks and
automations made by an MCP client carry `origin: mcp` and send documents without
them, and a backup rule made by one does not run to an S3 bucket while a
collection it covers holds such values. `MDDB_DICOM_MCP_IDENTIFIERS=true` lifts this for every MCP
client.

What clinicians enter as [clinical events](#clinical-events) with their
[files](#attached-files), as [patient facts](#patient-facts) and calculations is in the key `clinicalRecord`, which no MCP client gets, whatever the
setting. The tools `dicom_history` and `dicom_hypotheses` give the events without typed
text and without user names. `dicom_history` and `dicom_report` leave out the facts,
notes, laboratory values and results. With `MDDB_DICOM_MCP_IDENTIFIERS=true` they give
the facts, the numbers and the user names, and still no typed text.

The values are metadata only and are not part of the document text, so
full-text search does not find a patient by name. Filter on the key instead,
for example with `"filterMeta": {"patientId": ["12345"]}` in
[`POST /v1/search`](API.md#post-v1search).

Subject IDs, dates, UIDs and the descriptions kept by
`MDDB_DICOM_KEEP_DESCRIPTIONS` are given to MCP clients in every case.

### Facts about the patient

With `MDDB_DICOM_KEEP_DEMOGRAPHICS=true` an import stores these values with the
study, when the files state them:

| Key | Value |
|---|---|
| `patientSex` | `F`, `M` or `O` |
| `patientAgeBand` | The age on the study date in steps of five years, such as `40-44`, and `90+` for the oldest |
| `patientWeightKg` | The weight at the time of the scan, to 0.1 kg |
| `patientHeightM` | The height, to 0.01 m |

A weight outside 0.3 to 400 kg or a height outside 0.2 to 2.6 m is a typing error
and is left out. Many scanners take both from what the staff typed in, which may be
the patient's own estimate. The exact age and the birth date are not stored by this
setting. The values do not name a person, but
together with a date and a place they narrow down who it can be. Studies
imported before the setting was switched on get them when they are imported
again.

The timeline shows all four, and the [report](#study-report) those for which a clinician
[entered](#patient-facts) no other value.

### Switching a KEEP setting off

After `MDDB_DICOM_KEEP_IDENTIFIERS`, `MDDB_DICOM_KEEP_DESCRIPTIONS` or
`MDDB_DICOM_KEEP_DEMOGRAPHICS` is switched off, stored studies keep what they have until they are imported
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

Studies, series, findings, masks, descriptions, explanations, clinical events, patient facts, calculations and `dicomFile` documents are not
sent to the embedding provider, so semantic search does not find them. Metadata search and
full-text search do. They are not sent to a reranking provider either
([SEARCH.md](SEARCH.md#documents-that-are-not-sent)), and the
[chat service](chat.md) does not use them in its answers.
`MDDB_DICOM_EMBED=true` treats them like any other document in all three
places. Pixels are never sent to these providers.

Images leave the server only through
[machine-written descriptions](#machine-written-descriptions) and to your
[segmentation model](#using-a-segmentation-model), and results through
an [explanation for the patient](#explanation-for-the-patient). Each has settings
of its own. `MDDB_DICOM_EMBED` has no effect on them, and
`MDDB_DICOM_DESCRIBE` none on the embedding, reranking and chat providers.

The rule follows the document's `kind`. It also applies while the module is
off, and to documents of another origin that use one of these values.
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
`dicom.segment`, `dicom.organs`, `dicom.mask`, `dicom.review`, `dicom.region`, `dicom.report`,
`dicom.spine`, `dicom.aorta`, `dicom.body`, `dicom.wall`, `dicom.bowel`,
`dicom.vessels`, `dicom.appendix`, `dicom.entheses`, these eight with `.compare` at the end,
`dicom.collections`, `dicom.describe`, `dicom.explain`, `dicom.explain.approve`,
`dicom.explanations`, `dicom.events`, `dicom.events.add`, `dicom.events.update`,
`dicom.events.delete`, `dicom.attachments`, `dicom.attachments.add`,
`dicom.attachments.delete`, `dicom.facts`, `dicom.facts.needed`, `dicom.facts.set`,
`dicom.facts.delete`, `dicom.references`, `dicom.card`, `dicom.history`, `dicom.hypotheses`,
`dicom.hypotheses.stored`, `dicom.hypotheses.scenarios`, `dicom.segmenter`,
`dicom.segmenter.run`, `dicom.segmenter.send`, `dicom.segmenter.job`, `dicom.segmenter.cancel`,
`dicom.mask.current` and `dicom.import`. An import
gives one event per study. When images were sent to the describing model, its
event also has the number of `images` and the name of the `model`, whether or
not a description came back; for an explanation it has the `model`. `dicom.segmenter.send` is written each time a series is
about to go to the segmentation model, with the `host` and `seriesRef`, the first 16 hexadecimal
digits of the SHA-256 of the collection, a line feed and the key of the series. To find the event of a
series, [work out its reference](#which-series-was-sent). The events name the subject by its subject ID and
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

#### Which series was sent

To learn when a series went to the segmentation model, work out its `seriesRef` and look for it in the
events:

```bash
printf '%s\n%s' imaging dicom/2.25.1003/2.25.2003 | sha256sum | cut -c1-16
```

The way back from an event to a series is to do this for the series of the subject the event
names, which the timeline lists.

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

Decoded series, growing regions, mask imports and analyses share 1 GiB of memory, or
`MDDB_DICOM_MAX_ANALYSIS_BYTES` when that is more. When a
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

Deleting a series document deletes its pixels and its
[stored analyses](#stored-results). Its findings, masks and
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
Findings are included when they carry the same metadata, and so are stored
calculations of the study. Clinical events and patient facts belong to the subject and stay. One call deletes at
most `limit` documents, 1000 by default and 10,000 at most.

### Erasing a subject

1. Delete the subject's documents. This includes studies, series with their
   pixels, masks, descriptions, clinical events and their files, patient facts, calculations, findings that carry
   the `subjectId`, and all revisions of them:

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

- The server finds [organs, muscles and bones](#finding-an-organ) in CT scans of the
  abdomen of adults only. It does not look for the head of the pancreas, the duodenum,
  the adrenal glands, the prostate or the uterus. The [spine and the aorta](#spine-aorta-and-body),
  the [abdominal wall](#the-abdominal-wall), the [bowel](#reviewing-the-bowel), the
  [vessels](#vessels), the [appendix](#the-appendix) and the
  [attachments of tendons](#attachments-of-tendons) have analyses of their own. Other structures are marked from your points,
  imported, or outlined by a [segmentation model](#using-a-segmentation-model) that you run.
- A review suggests places to look at from their density and texture. It does
  not recognise diseases, and it can miss what a clinician would see.
- Measurement errors are worked out from each scan. The values of the spine have
  none. The methods have not been validated in a clinical study.
- The [comparison of explanations](#comparing-explanations) has one scenario, a focus
  at the place of a stone treated with shock waves, and has not been validated on
  patients.
- [Published rates](#published-rates-of-success) and
  [reference values](#published-reference-values) are those of the cited study groups. The
  reference values of the aorta at the pulmonary artery, the coeliac trunk and the renal
  arteries are not used, because the aorta is not measured at those places.
- A stored mask cannot be edited, only replaced.
- DICOM SEG and NIfTI files are not read.
- Studies are laid on each other one organ at a time, as a rigid body and by its
  outline. Whole scans are not registered, and a mask is not carried over to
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
