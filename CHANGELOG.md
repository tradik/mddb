# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [2.19.16] - 2027-01-01

Adds a module for medical images, off by default, and corrects search. Several search answers change because they were wrong; the lists under Fixed and Changed say which.

### Security

- **A caller with access to one collection could reach others over REST.** With authentication on, a request could be checked against one collection and act on another, for searches and for writes. Every collection a request names is now checked. Versions 2.18.10 to 2.19.15 are affected; no setting closes the gap, so upgrade. Servers without authentication check no permissions and are not concerned.
- **A collection given in a place the operation does not read no longer counts**, over REST and MCP, for webhooks, bulk ingest jobs, storage figures, indexing status, curation rules, reference code and the shared spelling dictionary. A caller with rights on that one collection got the answer for all of them, or registered a webhook that receives the events of all of them. Such a request now needs rights on every collection. The same versions are affected. If you give accounts access to single collections, check the list of registered webhooks (`GET /v1/webhooks`) for ones without a collection that you do not know.
- **A caller with access to one collection could create and write to a collection whose name starts with `role:`** by naming both in one request, with authentication on. The same versions are affected. No collection can be created now with such a name or with the name `*`; REST answers `400`. An existing one takes no new documents and is open to global administrators only ([docs/API.md](docs/API.md#reserved-collection-names)).

### Fixed

- **One vector query could have more than one answer.** With the `pq`, `opq`, `sq`, `sq4` and `bq` algorithms, documents whose compressed codes were equal could change places at the edge of the set that is re-ranked, so the last results of a search differed between calls and after a restart. These searches now return the same results every time, and results with equal scores come in document ID order.
- **A document written again without a TTL was deleted at its old deadline.** A document stored with a TTL and then written again without one, or restored from a revision, kept its entry in the expiry index, and the cleanup deleted the live document when the old TTL ran out. A write now updates the document and its expiry entry in one transaction, and the cleanup deletes a document only when the document's own expiry is due. A batch update no longer removes a document's expiry, and a document whose TTL was extended while the cleanup ran is kept. For a document rewritten without a TTL before the upgrade, the old deadline still applies when no revision of it records that TTL; writing the document once more, or `set_ttl` with `0`, clears it.
- **Encryption key rotation skipped image bytes.** Images of an encrypted collection could not be read once the previous key was removed. Rotation now covers them. A document written or deleted while a rotation runs is no longer replaced by its earlier version.
- **Batch delete over gRPC and the MCP `delete_documents_batch` tool left data behind:** full-text entries, vectors, summaries, image bytes, geo points, some revisions and bodies kept in an external backend. They are removed now, and the batch sends the `doc.deleted` webhooks and events that the other deletes send. A document named twice in one batch counts once as deleted and once as not found.
- **Moving a collection with large values** between node groups failed when a message passed the gRPC size limit. Batches are now cut by size as well as by count. A single value above 4 MiB still cannot be moved.
- **`/v1/ingest` with `ttl`:** the expiry is stored in the document (`expiresAt`), so reads and searches stop returning it when it passes instead of at the next cleanup. Documents ingested by earlier releases still expire.
- **Full-text search answers in the same order every time.** Documents with equal scores came in a different order on each call, so `limit` kept different documents for the same query. They are now ordered by document ID. Scores are also summed in a fixed order: a document's score could differ in its last digit between two identical calls and swap two near-equal results. PMISparse keeps the same expansion terms after every training.
- **`lang` in a search request applies to every mode.** Only `bm25f` tokenized the query in the request's language. `bm25`, `tfidf`, `pmisparse`, phrase, proximity, boolean, wildcard and expression queries, and the keyword half of a hybrid search, used the default language's stemmer and stop words and missed documents indexed in another language.
- **Highlights mark inflected words.** A search for `needle` found a document with `needles` and highlighted nothing, because the matched term is a stem. The word is now marked in the form it has in the text. With `fuzzy`, the word that was found is marked (`neddle` marks `needle`), and so is a term PMISparse added to the query.
- **Typo tolerance and `?` count characters.** `fuzzy` measured edit distance in bytes, so one changed non-ASCII letter cost two edits or more: `żółć` did not find `żółw` at `fuzzy: 1`. The wildcard `?` matched one byte and never a non-ASCII letter.
- **`/v1/aggregate` facets:** a metadata value containing `|` is reported whole; it was cut at the first `|`, merged with other values, and missing when a filter was set. Values with equal counts come in alphabetical order, so `maxFacetSize` keeps the same values on every call.
- **Expired documents are not counted.** `/v1/aggregate` counted documents past their TTL and not yet removed, in `totalDocs`, facets and histograms. Full-text search with `facetScope: "all"` counted them in `facets` and `matched`.
- **Vector reindex of a quantized collection:** after `/v1/vector-reindex` on a collection with `quantization` `int8` or `int4` (not disk-only), the next start read nothing from the index checkpoint and built HNSW and the quantized index again. Searches between the reindex and that restart also ran on unrounded vectors and could score differently from the same search after it.
- **Cluster:** a promoted or newly elected leader no longer loses its term to an election timer that fired just before it won, or because the votes took longer than its lease to arrive.
- **Collection aliases in a JSON body sent without `Content-Type: application/json`.** `curl -d '{"collection":"alias"}'` with no header got 403 for a user with access to the alias's target; with authentication off, the write went to a collection named like the alias. The alias is now resolved whatever the header says.
- A chunked request over the body size limit gets 413 also when aliases are in use.
- **Vector search on a follower** indexed every replicated chunk vector under the wrong document, so its vector searches could miss documents.
- The embedding queue no longer keeps a timer running after it was stopped.

### Added

- **Medical imaging: the `dicom` module, off by default.** It reads CT and X-ray studies in DICOM format, measures them and compares the studies of one subject over time. It reports measurements and suggestions for a clinician to review. It makes no diagnosis and has not been assessed for conformity as a medical device. It needs authentication, unless `MDDB_DICOM_ALLOW_NO_AUTH=true`. Setup, settings and limits are in [docs/DICOM.md](docs/DICOM.md).
- **DICOM import.** `/v1/upload` takes DICOM files and ZIPs of them, and `mddb-cli dicom import` a directory, a ZIP or a file. The CLI waits while the server is busy with other imports. Each study and series becomes a document with its technical metadata, and the pixels are stored next to them. Uncompressed, deflated, RLE Lossless, JPEG Lossless and losslessly compressed JPEG 2000 files give pixels. Files compressed with loss or with JPEG-LS, and colour images, give metadata only. The patient's name, ID and birth date are not stored unless `MDDB_DICOM_KEEP_IDENTIFIERS=true`.
- **Imaging over REST and MCP.** Routes under `/v1/dicom` give a subject's timeline, axial, coronal and sagittal images, measurements, comparisons and 3D surfaces ([docs/DICOM-API.md](docs/DICOM-API.md)). Coronal and sagittal images need evenly spaced axial slices; the server keeps the decoded series in memory for two minutes after the last use. The number of large surfaces sent at the same time is limited per server and per user. `GET /v1/dicom/region` gives the same box around an organ from several dates, laid on each other by the outline of the organ, and `GET /v1/dicom/collections` the collections with studies the caller may read. The new MCP toolset `imaging` has `dicom_timeline`, `dicom_image`, `dicom_measure`, `dicom_compare`, `dicom_segment`, `dicom_review` and `dicom_report`.
- **Comparison across dates.** For CT, `/v1/dicom/compare` reports the volume and share of each range of Hounsfield units per date, says which series can be compared and why, and lists changes for a person to review. For one labelled structure it also shows where the outline grew or shrank.
- **Finding organs in a CT of the abdomen.** `POST /v1/dicom/segment` with `organ`, and `mddb-cli dicom segment`, find the liver, spleen, kidneys, gallbladder, stomach, body and tail of the pancreas, urinary bladder, psoas muscles, lungs, ribs, hip bones, sacrum and femoral heads of an adult and store each as a mask. When the scan does not show the organ clearly, the server refuses and says why. `POST /v1/dicom/organs`, the MCP tool `dicom_organs` and `mddb-cli dicom organs` look for all of them in one call and say of each whether it was found. The head of the pancreas, the duodenum, the adrenal glands and the prostate or uterus are not looked for, because a scan without contrast agent does not separate them ([docs/DICOM.md](docs/DICOM.md#finding-an-organ)).
- **Review of a structure.** `POST /v1/dicom/review`, the MCP tool `dicom_review` and `mddb-cli dicom review` list places in a mask for a clinician to look at: parts of another density, dense foci in a kidney, the gallbladder, the urinary bladder or the pancreas with their size and a suggestion such as a possible stone, a low density of the liver, the thickness of the pancreas and its density next to the spleen, and the changes between dates. A dense focus can be stored as a mask of its own. Only calcium-dense material is seen, and contrast agent can hide it; the limits are in [docs/DICOM.md](docs/DICOM.md#reviewing-a-structure).
- **Measurement error.** Volumes, sizes, densities and distances come with the error estimated from the scan and where it comes from. A review flags a change, and a comparison makes it a candidate, only when it is larger than its error. How the errors are estimated is in [docs/DICOM.md](docs/DICOM.md#measurement-error).
- **The place of a focus on other dates.** A review measures the density where a dense focus lies on every other date, so that a scan that shows no focus yet can still show a raised density there.
- **Spine, aorta and body in a whole CT series.** `POST /v1/dicom/spine`, `/v1/dicom/aorta` and `/v1/dicom/body`, the MCP tools `dicom_spine`, `dicom_aorta` and `dicom_body`, and `mddb-cli dicom spine`, `aorta` and `body` measure without a mask: vertebral bodies, disc spaces and alignment; diameters, length and calcium of the aorta; circumference, fat and muscles of the trunk. Measurements that reach a limit are marked for a clinician to assess. `/compare` of each route, the `_compare` tools and the `-compare` commands measure two dates and report what changed. Results are stored with the series, and `GET /v1/dicom/report` shows them at every date with the changes and trends; `measureMissing=true` or `mddb-cli dicom report --measure-missing` measures the dates that are missing. `/v1/features` has the flags `dicomSpine`, `dicomAorta` and `dicomBody` ([docs/DICOM.md](docs/DICOM.md#spine-aorta-and-body)).
- **Abdominal wall, bowel and vessels in a whole CT series.** `POST /v1/dicom/wall`, `/v1/dicom/bowel` and `/v1/dicom/vessels`, the MCP tools `dicom_wall`, `dicom_bowel` and `dicom_vessels`, and `mddb-cli dicom wall`, `bowel` and `vessels` list places for a clinician to review with their measurements and reasons, and say what they could not assess. `dicom wall` covers openings in the wall, the groins, the opening of the diaphragm and the distance between the rectus muscles: where it is largest in relation to the vertebrae, the umbilicus, the sternum and the ribs, over which height it exceeds a reference, and its value at fixed places. Where it exceeds the reference by more than the measurement error, that part of the midline is a place to review. `dicom bowel` measures gas, fluid and calibre of the parts it can follow. `dicom vessels` follows branches in scans with contrast agent; it was tried out on drawn vessels only. Each has `/compare`, stored results, masks on request, a section in the study report with the earlier dates, and a flag in `/v1/features` ([docs/DICOM.md](docs/DICOM.md#the-abdominal-wall)).
- **The appendix in a CT series.** `POST /v1/dicom/appendix`, the MCP tool `dicom_appendix` and `mddb-cli dicom appendix` follow a thin tube from the caecum and measure its diameter, wall, content and dense objects, and the fat and fluid around it. The answer says whether it is found, uncertain, not found or not assessable, and why; without contrast agent it stays uncertain. No answer says that the appendix is healthy ([docs/DICOM.md](docs/DICOM.md#the-appendix)).
- **Calcium at the attachments of tendons.** `POST /v1/dicom/entheses`, the MCP tool `dicom_entheses` and `mddb-cli dicom entheses` list dense foci at the attachments of tendons to the pelvis and the upper thigh, told apart from outgrowths of bone and calcium of vessels, and measure both iliopsoas muscles. CT does not show tears or inflammation of tendons ([docs/DICOM.md](docs/DICOM.md#attachments-of-tendons)). Both analyses have `/compare`, stored results, a section in the study report with the earlier dates, and a flag in `/v1/features`.
- **Large CT series in the analyses.** `MDDB_DICOM_MAX_ANALYSIS_BYTES`, 1 GiB by default, is the most memory one analysis may take. A series that needs more is measured in averaged voxels, and the result says so in `reducedResolution` and its warnings. The analyses of the vessels, the appendix and the attachments of tendons need all voxels and are refused instead ([docs/DICOM.md](docs/DICOM.md#large-series-in-an-analysis)).
- **Study report.** `GET /v1/dicom/report`, the MCP tool `dicom_report` and `mddb-cli dicom report` give everything measured about a study in one answer, as JSON or text: organs, findings with the decisions of the clinician, changes and trends over time, and a glossary. A de-identified form leaves out keys, subject and dates and is the default of the MCP tool. [docs/DICOM.md](docs/DICOM.md#study-report) defines every measure.
- **Clinical events and the history of a subject.** `/v1/dicom/events` keeps treatments, symptoms, laboratory values and other events a clinician enters for a subject, with their author and earlier versions. `GET /v1/dicom/history` puts them in order of date with the studies, the decisions about findings and about the places an analysis lists, and each organ and finding over the studies; `deidentify=true` leaves out keys, the subject, dates, notes and user names. The history is also the MCP tool `dicom_history` and `mddb-cli dicom history`, and `mddb-cli dicom events` lists, adds and removes events. No MCP tool changes events ([docs/DICOM.md](docs/DICOM.md#history-of-a-subject)).
- **Patient card with notes and results of other examinations.** A clinical event can be a `note` that belongs to a study or to another event, or the `result` of another examination: its type, values with their unit, the range and the mark stated on the result, and a conclusion. `GET /v1/dicom/card` and `mddb-cli dicom card` give everything known about a subject sorted by what it is about, with the values of each examination over time. The study report lists what was entered for it under `entered`. The server converts no units and judges no value. `mddb-cli dicom results` lists, adds and removes results ([docs/DICOM.md](docs/DICOM.md#patient-card)).
- **Files of clinical events.** `POST /v1/dicom/attachments/add` adds a PDF, a PNG, a JPEG or a text file to an event or a result, up to `MDDB_DICOM_MAX_ATTACHMENT_BYTES`, 20 MiB by default. Users with `read` download it. MCP clients and de-identified answers get the number of files only. `mddb-cli dicom attachments` adds, downloads and removes them ([docs/DICOM.md](docs/DICOM.md#attached-files)).
- **Decisions about findings name who decided and when.** The server writes `decidedBy` and `decidedAt` with every decision, also in a batch and by an update by filter, and replaces what a client sends for them. The report and the history show both, and de-identified answers leave out the user ([docs/DICOM.md](docs/DICOM.md#findings)).
- **Facts about the patient, and values worked out from them.** `/v1/dicom/facts` keeps the sex, the year of birth, heights, weights and a few yes-or-no facts such as a removed spleen, entered by a clinician, next to what the files state. What the clinician entered is used first. The study report and the history then give the age, the body mass index, the body surface area, organ volumes per body surface, the diameter of the aorta per body surface and height, and muscle and fat areas per squared height, each with its formula and its stated and measured inputs. `GET /v1/dicom/facts/needed` lists the missing facts and what they would allow. The body analysis, the reference values and the choice of comparable subjects use the same facts. A weight or a waist taken more than 180 days from the study is used when there is no nearer one, with a warning. De-identified answers round the height to 5 cm and the weight to 5 kg, and calculate from the rounded sizes. `mddb-cli dicom facts show`, `set` and `delete` do the same from the command line ([docs/DICOM.md](docs/DICOM.md#patient-facts)).
- **Comparison of explanations for a followed focus.** `POST /v1/dicom/hypotheses`, the MCP tool `dicom_hypotheses` and `mddb-cli dicom hypotheses` calculate how well a remaining fragment, a new stone and an untouched calcification fit a dense focus seen again after shock wave treatment. Every input is marked as published with its studies, measured, or assumed; assumed inputs have no default and come from the clinician. The result is a calculation for a clinician to assess. It is not a diagnosis and has not been validated on patients. It can be stored and is then part of the study report ([docs/DICOM.md](docs/DICOM.md#comparing-explanations)).
- **Measurements of possible kidney stones.** A review and the study report give each dense focus of a kidney its diameters, volume, density, distance to the skin and position, next to reference points a clinician can change, and its changes over the dates. Published scores for shock wave treatment add the success rate of the study group the focus falls into, with the citation, or the reason why the study does not fit. `MDDB_DICOM_STONE_MODELS` replaces the table of scores ([docs/DICOM.md](docs/DICOM.md#measurements-of-a-stone)).
- **Published reference values beside measurements.** Organ volumes, the density of the liver, vertebrae, discs, the aorta, muscle and fat are set beside values from published studies for people of the patient's age and sex, each with its study group, citation and how the study measured. The answer does not call a value normal or abnormal. `references: false` leaves them out, `GET /v1/dicom/references` and `mddb-cli dicom references list` show the table, and `MDDB_DICOM_REFERENCE_TABLE` replaces it ([docs/DICOM.md](docs/DICOM.md#published-reference-values)).
- **Unusual regions by vectors.** A review with `novelty` compares small cubes of an organ with the rest of it, earlier dates, the other kidney or a collection of other subjects, and lists the regions that are unlike them with the most similar place of each set.
- **`MDDB_DICOM_KEEP_DEMOGRAPHICS`**, off by default, stores the patient's sex, a five-year age band, weight and height with the study. Reviews use sex and age to choose comparable subjects.
- **Marking any other structure in a CT series.** `POST /v1/dicom/segment` also grows a region from points you give over connected voxels in a range of values, measures it and stores it as a mask. A region that runs into its surroundings is refused with a report. A mask can be measured, outlined on the slices, turned into a 3D surface, and compared with the same structure on other dates by its label.
- **Connection to a segmentation model you run, off by default.** With `MDDB_DICOM_SEGMENTER_URL`, `POST /v1/dicom/segmenter/run`, the MCP tool `dicom_segmenter_run` (only with `MDDB_DICOM_MCP_SEGMENTER=true`) and `mddb-cli dicom segmenter run` send the voxels of a CT series to your service, without names, dates or UIDs, and store what it outlines as masks beside those of the server. `POST /v1/dicom/mask/current` chooses which outline of an organ reports use, `prefer: segmenter` in `/v1/dicom/segment` takes the one of the model, and `novelty.space: segmenter` in a review compares its vectors. You are responsible for the licence of the model and for where the images go. The [contract for the service](docs/DICOM-API.md#the-segmentation-service) comes with an example in `examples/dicom-segmenter`.
- **Import of masks made by another program.** `POST /v1/dicom/mask` takes a label volume with one byte per voxel, raw or gzip, and stores one mask per label.
- **Machine-written descriptions, off by default.** `POST /v1/dicom/describe` and the panel send slices of a series as images to a language model and store the text it writes. Images of a patient then leave the server for the configured provider. It needs authentication, `MDDB_DICOM_DESCRIBE=true` and the settings `MDDB_DESCRIBE_API_URL`, `MDDB_DESCRIBE_API_KEY` and `MDDB_DESCRIBE_MODEL`, or a stored configuration of the new kind `describe`; the settings of other providers are not used. The text is a draft for review by a qualified person and not a diagnosis. [docs/DICOM.md](docs/DICOM.md#machine-written-descriptions) lists what is sent and which images are refused.
- **Explanation for the patient, off by default.** `POST /v1/dicom/explain` sends the measured results of a study to the describing model, without images and without what identifies the patient, and stores a draft in plain words. A clinician edits it and releases it with `/v1/dicom/explain/approve`; accounts that may only read see released texts only. It uses the settings of the machine-written descriptions.
- **Panel: Imaging page** with a subject's studies, findings, the comparison of dates and a 3D view of up to four dates. Its viewer shows a series in three planes with a linked crosshair and a 3D pane, or two dates side by side, and has tools for the window, measurements, masks and descriptions. An account that may only read a collection sees no controls that change it.
- **MDDB Viewer, a web app for clinicians** (`services/mddb-viewer`, port 3200). They sign in with a username and password and see only the studies their account may read. The viewer shows a series in three linked planes and in 3D, and finds the organs, lungs, muscles and bones the server knows with one press; one that is missing has the reason. A segmentation model of the operator can be run on a series or a study from the page, and a clinician chooses which outline of an organ is in use. **Over time**, in the list of studies and in the station, shows the same place on all dates of a patient side by side and in one 3D view: a possible stone, an organ or any place that is clicked. Dates are registered on the organ, and one without a usable outline is placed by another organ and marked as approximate. Two dates can be laid over each other. A date that does not show a stone yet says whether the density at its place was already raised. Possible stones, other dense foci and areas that differ from the rest of an organ are marked for a clinician, who confirms or rejects them and can extract a stone as an outline of its own. Regions unlike the rest of the organ, its earlier dates or a chosen collection of reference studies are listed too, with a score map and a search for similar places. The density of the liver is measured beside the spleen and over time, and a low one is suggested for assessment. The spine, the aorta, the body composition, the abdominal wall, the bowel, the blood vessels, the appendix and the attachments of tendons are measured with one press each: tables of the vertebrae and disc spaces, the diameter along the aorta with its cross-sections, fat and muscle at the third lumbar vertebra, gaps in the abdominal wall, the contents and calibre of the bowel, the vessels followed in a scan with contrast agent, also as tubes in 3D, the diameter along a tube that may be the appendix, dense foci where tendons are attached, places to review, and the changes between two dates. A possible stone has its measurements for planning a treatment: size, density, the ways from the skin drawn on the image, its place in the kidney, and the success rates of published study groups with their sources. Measurements stand beside published values of study groups by age, sex and body size, each study on its own with its publication. A patient card has the facts about a patient, a timeline of studies, events, notes and results of other examinations, the scans on every date, and what clinicians decided. Results are pasted or typed in and shown over time with the range the laboratory stated; notes and results can belong to a study, an event, an organ or a finding and stand beside it, and can have files. The card can be printed, or given to a language model without the patient ID, dates and typed texts. Explanations for a dense focus seen again after a treatment can be compared from inputs the clinician gives. The viewer asks for facts, such as the height, that a report lacks. It needs a server whose `GET /v1/features` has `dicomReview`, `dicomNovelty` for the unusual regions, `dicomSpine`, `dicomAorta`, `dicomBody`, `dicomWall`, `dicomBowel`, `dicomVessels`, `dicomAppendix` and `dicomEntheses` for the measurements in a whole series, `dicomOrgans` for finding all organs at once, `dicomSegmenter` for a segmentation model, `dicomStoneFacts` for the measurements of a stone, `dicomReferences` for the published values, `dicomEvents`, `dicomFacts`, `dicomCard` and `dicomAttachments` for the patient card, and `dicomHypotheses` for the explanations. Sizes and densities stand with their measurement error, and a change within it is marked as such. A sheet of results lists organs, findings with their sizes, these measurements with their history on every date, changes over time and, where the server has `dicomReport`, the statistics of the study. It can be printed, or given to a language model as text or JSON without the patient ID and dates. From it a clinician can have a language model draft an explanation for the patient, which can be printed only after the clinician has approved it; the server says with `dicomExplain` whether it can do this. Accounts with write access add studies from a folder or a ZIP. The viewer signs out after 15 minutes without use and needs a server with authentication. It has not undergone conformity assessment as a medical device. Both compose files start it; [docs/VIEWER.md](docs/VIEWER.md) covers setup, accounts and use.
- **Audit events for medical images.** With `MDDB_AUDIT_ENABLED=true`, every request to the module is recorded as `dicom.<operation>`, reads included, with the user, the collection and the subject ID.
- **`MDDB_DICOM_MCP_IDENTIFIERS`**, off by default, gives stored patient names, IDs, birth dates, sexes, age bands, weights and heights to MCP clients. Without it they are left out of every MCP answer, an MCP call that filters or sorts by them is refused, an MCP write cannot change them, and webhooks and automations made over MCP send documents without them.
- **`providerExcludedKinds`** in `GET /v1/features`, gRPC `ListFeatures` (`provider_excluded_kinds`) and the MCP tool `feature_list` names the kinds of documents a client must not send to a model provider.
- **Sort by a metadata key.** Document search accepts `sort: "meta.<key>"`, for example `meta.publishedAt`, over REST, gRPC, GraphQL and MCP. Numbers sort before text, documents without the key come last, and equal values are ordered by document ID.

### Changed

- **Send `collection` before the files in an upload.** While the `dicom` module is on, a `/v1/upload` request with a file before that field may hold only 101 MiB. The module also limits how many uploads over 32 MiB the server receives at the same time (16, and 4 of one user; `503` and `429`), refuses a caller without `write` before the files are read, and ends an upload slower than 16 KiB per second. With the module off, uploads work as before.
- **Documents whose `kind` is `dicomStudy`, `dicomSeries`, `dicomFinding`, `dicomMask`, `dicomDescription`, `dicomExplanation`, `dicomAnalysis`, `dicomEvent`, `dicomAttachment`, `dicomFact`, `dicomHypothesis` or `dicomFile` stay away from model providers** unless `MDDB_DICOM_EMBED=true`: they are not embedded, not sent to a reranking provider and not used by `mddb-chat`. This also applies while the `dicom` module is off, and to documents you stored with one of these values yourself.
- **The `kind` values `dicomStudy`, `dicomSeries`, `dicomMask`, `dicomDescription`, `dicomExplanation`, `dicomAnalysis`, `dicomEvent`, `dicomAttachment`, `dicomFact` and `dicomHypothesis` are reserved for the imaging module.** An ordinary write cannot create such a document or change the metadata that describes its images, and cannot take the `kind` from a stored `dicomFinding` or `dicomFile` document. The answer is `409` over REST and `FAILED_PRECONDITION` over gRPC; a batch and an update by filter list the refused documents in `errors`. This also applies while the module is off.
- **`mddb-chat` has to be upgraded with the server.** An older one does not know which documents to leave out.
- **Log messages about failed indexing, embedding, replication and expiry** name a document by `docRef` or `keyRef`, a short hash, in place of its ID or key. The status of a key rotation and the errors of a corpus pack do the same. [docs/SECURITY.md](docs/SECURITY.md#log-messages) shows how to find the line of a document.
- **A corpus pack that holds stored DICOM pixels** installs on servers from 2.19.16. Other packs install on older servers as before.
- **401 answers from the authentication layer** are sent as `application/json` instead of `text/plain`. The JSON is the same, without the trailing newline.
- **With authentication on, a request body that is not a single JSON object** (form fields, broken JSON, anything after the object) gets 400 with that reason on routes that take the collection from the body. It used to get 403, or be served when the start of the body was valid JSON.
- **`/es`, `/qdrant` and `/v1/extract/process`:** a top-level `collection` field in the body is left as sent. It used to be replaced when its value was the name of an alias. Both compatibility APIs take the collection from the path and resolve aliases there.
- Search scores right after a vector reindex of a quantized collection can differ slightly from 2.19.15: they now equal the scores after a restart.
- A checkpoint written by an earlier release after such a reindex is still rejected once; those collections build their indexes one last time.

## [2.19.15] - 2026-12-28

Two full-text search defects are repaired, a quantized collection starts without computing its `int8` or `int4` vectors again, and the dependencies with open advisories are updated across the server, the clients and the integrations. Two answers change because they were wrong: a phrase with a stop word matches by the real distance between its words, and a highlight no longer marks a term inside a longer non-ASCII word.

### Added

- **Quantized vectors are read back at start (#487).** The index checkpoint of a collection configured with `quantization` now also holds its `int8` or `int4` vectors, so a start no longer computes them again. Disk-only collections get a checkpoint for the first time; it holds only those vectors. Each one is used only if the stored vector is unchanged and the collection still has the same `quantization`; the others are computed from the store. `/v1/vector-stats` lists the index as `quantized` under `indexPersistence.indexes`, and `/health` counts disk-only collections in `vectorIndexCheckpoints`. There is nothing to configure. After a downgrade to v2.19.8–v2.19.14, the older release logs `section of unknown kind 3` for a quantized collection, builds its indexes from the stored vectors once and writes its own checkpoint.

### Security

- **LangChain integration:** a checkout installed from the lock file no longer contains `orjson`, which has four advisories without a fixed release, among them memory corruption when serializing crafted lists. `wcmatch` moves to 13, which fixes slow matching on hostile paths. An install with pip on Python 3.10 still gets `orjson` through LangChain's own packages; on Python 3.11 or newer it does not.
- **Airbyte destination:** the image no longer installs `orjson` or `nltk`, both with open advisories, and uses `airbyte-cdk` 7.53.0. It is published as `tradik/airbyte-destination-mddb:0.1.2`; it also installs from a lock file with hashes, wheels only.
- **Admin panel:** the HTML parser used to display documents is parse5 8.1.1. A document with certain malformed Unicode characters could make rendering fail (GHSA-wp8c-jm64-5g84).
- **Chat skills imported from a URL:** an address with a `.` or `..` path segment is no longer read as a file in a GitHub repository, and every segment of the address the server then requests is escaped.
- **Documentation site:** the cookie banner and the home page video player no longer interpret text from the page as HTML. The banner's policy link accepts only web addresses, and the player only a valid video id.
- **Build and test tools** of the panel, the Chrome extension, the GitHub Action and the Grafana data source: packages with known vulnerabilities are updated (cross-spawn, glob, minimatch, i18next, parse5, semver, ws, protobufjs).

### Changed

- The server and the CLI are built with Go 1.27.5; their Docker images and the panel's use Alpine 3.25.
- Go, Rust and Python dependencies are current, among them the TLS, HTTP/2 and cryptography libraries.
- **Node.js client:** requires `@grpc/proto-loader` 0.8 and `@grpc/grpc-js` 1.14.7 and installs one copy of proto-loader where it installed two. The client API is unchanged.
- The Airbyte destination image runs Python 3.14, and the Grafana image with the MDDB data source is Grafana 13.4.1. The chat widget is built with TypeScript 7 and the GitHub Action's bundle is rebuilt with current dependencies.
- The development compose file uses Ollama 0.40.26.

### Fixed

- **Phrase search finds phrases that contain a stop word.** `"state of the art"` returned nothing even for a document with exactly that text, because the words around a stop word were expected next to each other. A stop word in a phrase now holds its place and matches any one word there; `"state of the art"` no longer matches `state art`. No re-index is needed.
- **Highlighting works on text in any script.** With `highlight: true`, a document containing certain letters (such as `Ⱥ`) or invalid UTF-8 could make the request fail or mark the wrong words, and fragments of non-ASCII text could begin or end in the middle of a character. Fragments now always break between characters, and a term is no longer marked inside a longer non-ASCII word.
- **Storage engine:** bbolt 1.5.1. Deleting a bucket that holds other buckets no longer skips some of them, and the consistency check covers overflow pages.
- **The documentation site asks before it counts visits** (#477) — `mddb.tradik.com` loaded Google Tag Manager on every page at once, which started Google Analytics 4 and set its cookies before a visitor had been asked anything. The site now carries a consent banner: Tag Manager is not requested until the visitor allows analytics, refusing takes one click, and the choice can be changed from the new [cookie policy](docs/COOKIE-POLICY.md) page (`/cookie-policy/`, linked from every footer). Consent Mode v2 declares every storage type denied until then. The `<noscript>` container iframe is gone, because it loaded the container whenever scripting was off, before any choice.
- **Local builds and the `pages.dev` copy no longer reach analytics or search results** (#477) — the Tag Manager loader runs only on the hostname `mddb.tradik.com`, so a build served from `localhost` or `127.0.0.1` sends no page views. The copy Cloudflare Pages serves at `<project>.pages.dev` answered `200` with the whole site and nothing to tell a crawler it was a duplicate; it now sends `X-Robots-Tag: noindex`.
- **The documentation site deploys again** — the 2.19.14 dependency batch moved the site generator's action to v1.9.15 and left the binary it downloads at v1.9.12, and the template test that keeps the two equal stopped the deploy, so `mddb.tradik.com` still showed 2.19.13. Both pins are now v1.9.20.

## [2.19.14] - 2026-11-30

A client could not tell a collection that does not exist from one where nothing matched, and `/v1/stats` could miss a collection for hours after it was created. This release answers both, names the commit a local `mddb-cli` was built from, and documents the permission every HTTP route needs. One answer changes its status: a search of a collection that does not exist is now `404` (see Changed); the rest is additive.

### Added

- **`collectionExists: false` on MCP search answers (#465).** `full_text_search`, `semantic_search`, `hybrid_search`, `search_documents` and `code_symbol` add the field, in the text and in `structuredContent`, when the collection they were asked about does not exist; their output schemas list it, and answers about existing collections are unchanged. `code_search` and `code_symbol` line answers say `collection "x" does not exist` in one line.
- **`countsPending`, and the age of the counts over MCP (#466).** In `GET /v1/stats` a collection the snapshot has not counted yet carries `countsPending: true`. The MCP `get_stats` tool carries it too, with `statsComputedAt` and `statsAgeSeconds`.
- **`mddb-cli` Dockerfile build arguments `MDDB_VERSION` and `MDDB_COMMIT`**, passed to the binary's `--version`.

### Fixed

- **`GET /v1/stats` lists a new collection as soon as it holds a document (#466).** The list of collections came from the cached snapshot of the counts, which on a large, busy database is `MDDB_STATS_TTL` plus one full count old, so a collection filled by `mddb-cli autoindex` could be missing for hours. The list is now read on every call (one lookup per collection, no document read); the counts stay cached, so a request still never waits for a count. A deleted collection leaves the list at once, and a difference between the list and the snapshot starts a count without waiting for the TTL. gRPC `Stats`, GraphQL `stats` and the MCP `get_stats` tool list collections the same way. With `statsPending` set, collections are now listed (each with `countsPending`) where the list was empty.
- **`mddb-cli --version` names the commit a build came from (#467).** `make build` gives `mddb-cli version 2.19.14 (commit c87c340b9f0d)`, a plain `go build` in a checkout gives `dev (commit c87c340b9f0d-dirty)`, and `dev` alone means the build recorded nothing. The version is still the first word after `version`. `make build` and `make build-windows` pass the commit; `make version` prints it. `mddbd --version` is unchanged.
- **A binlog test raced the periodic flusher** (`TestAWriteOrFlushFailureStopsTheLog`) and failed on two pull requests: the flusher could write the buffered entry out before the test closed the file. The test now buffers under the lock.

### Documentation

- **`docs/AUTHENTICATION.md`: the permission every HTTP route needs (#468)**, and whether a user limited to some collections can call it, with the code endpoints (`/v1/symbol`, `/v1/fts`, `/v1/code-graph` and the searches) one by one, the exact `401` and `403` bodies, and a least-privilege example for code search. A test fails when a route has no row or its row disagrees with the access rules; another pins the answers on `/v1/symbol` and `/v1/fts`. The Permission Types table said statistics need `admin`; `/v1/stats` needs `read` on `*`.
- **`docs/API.md` says when `/v1/fts` answers with `passages` instead of `results`** (the request's `format`, or the collection's retrieval profile, which `mddb-cli autoindex` sets for a collection that is mostly source code), and how the `/v1/stats` counts are cached.
- **`openapi.yaml`**: the `404` for a missing collection, `countsPending`, and the `401`/`403` answers of `/v1/symbol`, `/v1/code-graph` and `/v1/code-languages`.
- **`docs/INSTALLATION.md` and the `mddb-cli` README** no longer name the Makefile targets `build-cli` and `install-all`, which do not exist.

### Dependencies

- Go: `quic-go` 0.66.0, `golang.org/x/net` 0.63.0, `klauspost/compress` 1.20.5, `bits-and-blooms/bloom` 3.7.2, `go-sql-driver/mysql` 1.10.2 (test module).
- Rust (`mddb-chat`): `sha2` 0.11.2, `toml` 1.2.3.
- npm (panel, chat widget, GitHub Action, Chrome extension, Grafana datasource): `vite` 8.4.0, `vitest` 5.1.2, `webpack` 5.113.0, `undici` 8.13.1, `@grafana/*` 13.3.2, `lucide-react` 1.81.0, `autoprefixer` 10.7.0, `@typescript-eslint/*` 8.74.0 and type packages. The GitHub Action's `dist/` is rebuilt.
- Docker: `grafana/grafana` 13.3.2 (Grafana datasource development image).
- GitHub Actions: `actions/setup-go` 7.1.0, `github/codeql-action` 4.39.5, `astral-sh/setup-uv` 10.4.0, `sigstore/cosign-installer` 4.1.4, `SonarSource/sonarqube-scan-action` 8.5.1, `spagu/ssg` 1.9.15.

### Changed

- **Breaking: a search of a collection that does not exist answers `404` (#465).** `/v1/fts`, `/v1/vector-search`, `/v1/hybrid-search` and `/v1/symbol` answered `200` with an empty result, the same as a query that matched nothing, so a typo in a collection name looked like no match. They now answer `404 {"error":"collection not found","collectionExists":false}`. A collection exists when it has a configuration or at least one document; the check reads the store (not the `/v1/stats` snapshot) and only when the answer is empty, so a search with hits costs nothing more. A query that matches nothing in an existing collection is `200` as before. A client that searches a collection before its first write must create it first or treat this `404` as an empty result. `/v1/search`, `/v1/cross-search`, gRPC and GraphQL are unchanged. `docs/API.md` also says when `/v1/fts` answers with `passages` instead of `results`.
- **Documentation no longer says in which release an option appeared, for releases before 2.19.0.** Markers such as `(v2.18.9+)` and `Since v2.18.8`, and sentences that described how older releases behaved, are removed from `docs/` and `README.md`. Headings that carried a version lost it, so their anchors changed (`SEARCH.md#grouping-results-v2188` is now `#grouping-results`); links inside the repository follow. The on-disk format notes for upgrades from 2.18 stay. This changelog keeps the history.
- **Documentation site: a Model Training group** in the sidebar and in the Documentation section of the home page, with the guide and the reference.
- **Documentation site: the sidebar and the home page list the same pages.** The sidebar gains Use Cases, Docker Hub Image, AI Agents, Corpus Packs, Work Tracking, MCP Revisions, Elasticsearch Subset, Qdrant Point Query, Open WebUI Engines, Auth Quick Start, Multi-Tenancy, Security Controls, Cluster, Storage Layout, Storage Tuning and License Audit. The home page gains Installation, Configuration, Features, Embedding Providers, Zero-Shot Classification, Bulk Import, Work Tracking, MCP Revisions, TLS, Security Controls, Admin Panel, Cluster, Deployment, Qdrant Point Query, Open WebUI Engines, REST API Guide, GraphQL, Server-Sent Events, Benchmark, Comparison and Guides.

### Removed

- **`docs/INDEX_AUDIT.md`** (`/docs/index-audit/`): a 2025 audit of the home page, out of date.
- **Four maintainer notes leave the site** (`status: draft`): `AUTH_IMPLEMENTATION_SUMMARY.md`, `DOCKER_HUB_UPDATE.md`, `DOCKER_SETUP.md` and `LISTING.md`. The files stay in the repository; links to them point at the repository.

## [2.19.13] - 2026-11-22

An agent that answers a code question through the MCP tools used more tokens than one using grep, on every question measured (15 pairs, +9% to +13% in total). The cost was in the answers and the schemas: 21-line passages, JSON envelopes with repeated fields, indentation, prose passages of thousands of tokens. This release adds answers shaped like grep's and bounds the JSON ones.

### Added

- **`code_search`** (MCP tool, toolset `code`): one small search tool for agents working on code. Five parameters (`collection`, `query`, `mode`, `path`, `limit`), a schema under 800 bytes, no output schema. It answers in lines, a path once for consecutive hits in one file, and ends with a count that says whether the list is complete (`22 of 22 lines in 14 files`, or `5 hits, more with limit`). `mode: "exact"` lists every line that holds the query as written, ignoring case, each with the definition it sits in: `internal/config/provider.go:39: [Docker] ShmBytes uint64`. It reads the documents under the `path` prefix (up to 5 000, then the count says where it stopped), so it lists what `grep -i` lists. `mode: "words"` (default) is the full-text search and `mode: "meaning"` the hybrid one, five hits by default, each the matching line with two lines of context and the name of the enclosing definition, a line longer than 160 bytes cut around the term that matched; on a server without embeddings `meaning` answers by words and says so. 116 MCP tools.
- **`code_symbol`: `format: "lines"`** (MCP). The same lookup as lines: `path:start-end  kind  Qualified.Name` for definitions, callers, callees, implementations and siblings, `path:line  in Enclosing.Func: text` for references and tests, a count line per relation (`references: 20 of 32, more with limit`), and the target definition on each line when the name has several. The answer for the four implementations of an interface is 299 bytes; the JSON for the same question was 13 354. JSON stays the default.
- **`code_symbol`: `exclude_tests`** (`excludeTests` on `POST /v1/symbol`): leaves out every passage in a test file before the limit is applied.
- **`code_symbol`: `path` may name a directory.** `path: "internal/session"` keeps the definitions under it; it returned nothing before. A file path works as it did.
- **`code_symbol`: `totals`.** When the limit cuts a relation, `totals` holds how many passages it had, per relation, so a caller knows what a second call would bring.
- **`passage_tokens`** (`passageTokens` on REST) on searches with `format: "passages"`: the most tokens one passage may hold, 1 to 8 000.
- **Default MCP instructions for servers that hold code.** When `MDDB_MCP_INSTRUCTIONS` is unset, the request's key is bound to no chat scenario, the `code` toolset is available to it and some collection holds code, `initialize` carries about 120 tokens that say which tool answers which question. A server without code, and a key bound to a scenario, get what they got before. `MDDB_MCP_INSTRUCTIONS=none` turns the default off.
- **A size budget test** (`mcp_budget_test.go`): byte ceilings for the schemas of `code_search` and `code_symbol`, the default instructions, and nine fixed answers over a fixed repository.

### Changed

- **A passage cut around a hit holds at most 500 tokens by default.** `format: "passages"` returned 21 lines around a hit; in prose those are paragraphs, and one hit ran to 2 883 tokens. A passage over the bound loses context lines first, then the end of its hit line (marked ` […]`), and carries `truncated: true`; its `lines` are the lines returned. Raise the bound with `passage_tokens`. Chunks (`retrieval_mode: chunk` or `window`, and vector hits) are bounded by the collection's chunk size as before and are cut only when `passage_tokens` is set. A single line over the bound is cut around the first term that matched, with ` […]` at each cut end, so a hit in a long paragraph shows the sentence that matched.
- **A hit on a Markdown heading returns the text under it.** The passage starts at the heading and runs down, instead of being centred on it: a question about a document got the heading and the end of the section before it.
- **MCP tool answers are compact JSON.** The text content of every tool was indented; indentation was 29% of a `code_symbol` answer. The JSON is the same, without the white space. A client that reads the text as JSON is not affected; one that matches it as a string with `": "` is.

### Fixed

- **`fields` was ignored with `format: "passages"`** on `search_documents`, `full_text_search`, `semantic_search`, `hybrid_search` and `cross_search`: a call that asked for keys alone received every passage in full (29 248 bytes where 2 216 were asked for). With `fields` set, passages now come without their text, unless `include_content: true` is passed, as `fields` drops the body in the results format.

### Notes

- What a client forwards to the model was checked for one client: when a tool answers with `structuredContent`, that client gives the model the structured JSON and not the text. A tool with an output schema must return `structuredContent`, so the line answers are on tools without one.
- `excludeTests`, `totals`, `passageTokens` and `truncated` are on every surface: REST, MCP, gRPC (`CodeSymbolRequest.exclude_tests = 7`, `CodeSymbolResponse.totals = 17`, `Passage.truncated = 16`, `passage_tokens` on the four search requests) and GraphQL (`excludeTests`, `totals { relation total }`, `passageTokens`, `truncated`). The proto change adds fields only.

## [2.19.12] - 2026-11-22

### Fixed

- **MCP tools with an output schema returned no `structuredContent` (#461).** Nine tools declare an `outputSchema` in `tools/list` (`search_documents`, `get_stats`, `aggregate`, `semantic_search`, `vector_stats`, `full_text_search`, `classify_document`, `hybrid_search`, `get_checksum`) and answered `tools/call` with `content` only. The MCP specification requires `structuredContent` that conforms to the declared schema, so a client that checks refused every answer with "Tool X has an output schema but did not return structured content": on 2.19.10 and 2.19.11 no search tool worked in such a client (`code_symbol` and `code_graph` declare no schema and were not affected). Every successful call of a tool with an output schema now returns `structuredContent`, the same JSON object as the text content, on every protocol revision and on plain `POST /tools/call`. The declared schemas now describe what the tools return in each output form (full, `fields` projection, `format: "passages"`, `group_by`, capped limit), with the types on the wire: `aggregate` declared a `total` it never sent (it is `totalDocs`), and `get_stats` `collections` is `null` on a server with no collection. A conformance test checks each tool with a schema against real answers. The text content is unchanged; tools without a schema still return `structuredContent` only for a capped limit or a quota refusal. A field is added and nothing removed, so existing clients keep working.
- **`hybrid_search` over MCP ignored `facet_by` and `facet_max_values`.** Both are in the tool's input schema; the answer now carries `facets` (the results counted per value of each key), as `POST /v1/hybrid-search` returns them. An answer in `format: "passages"` carries none.
- **Output schemas accept `null` where the tools can send it:** `matchedTerms` of a `full_text_search` result and a document's `meta`.

## [2.19.11] - 2026-11-22

### Added

- **Issues and pull requests as a synced source (INT-023).** A cron rule with `sync.source: "issues"` mirrors a repository's issues and pull requests into a collection, read-only: one document per item (`issue-<n>`, `pull-<n>`), comments as sections, and `state`, `labels`, `assignees`, `milestone`, dates, linked items and the file `paths` the text mentions as metadata. Runs are incremental (a cursor and conditional requests), a rate limit ends the run with the reset time and prunes nothing, and the forge's webhook on `/v1/automation/{id}/hook` refreshes one document per event. GitHub (and Enterprise Server), GitLab, Gitea and Forgejo. MDDB never writes to the forge.
- **`sync_refresh`** (MCP tool, `POST /v1/sync/refresh`, `{collection, number?}`): bring a synced collection up to date now: one item, or an incremental run of the rules writing to it. At most once every 30 s per rule. A key whose scope holds the collection may call it, a read-only key included; `run_automation` stays administration. 115 MCP tools.
- **The repository of a collection.** Collection config takes `repository: {url, forge, tokenSecretRef}`. A `git` or `issues` rule may leave out `url` and `tokenSecretRef` and take them from its own collection or from the one named in `repositoryFrom`, so the code collection holds the link once.
- **Default forge tokens** (`GET`/`PUT /v1/forge-tokens`, admin): a stored secret per host, used when neither the rule nor the collection names one. A token goes only to the host it is registered for and is dropped on a redirect to another host; a secret a collection or a default refers to cannot be deleted (`409`, `usedBy`).
- **Panel:** an *Issues* source in the sync form, a *Repository* section in collection settings with a button that creates the issues sync, a *Forge tokens* tab, and a control that picks a stored secret or stores a pasted token as one.
- **MCP keys: `readOnlyCollections` (AGT-007).** A key limited to collections can hold some of them read-only: writes go only to the others. `readOnly: true` keeps its meaning.
- **MCP keys: memory namespaces (AGT-008).** A key limited to collections or a scenario can use the `memory_*` tools inside its own namespace (derived from the key, or the `memoryNamespace` it names, which two keys can share); a read-only key recalls, lists and reads history. Keys without a limit and the main authentication are unchanged. Sessions from before 2.19.11 are in no key's namespace.
- **`mddb-cli plan` (AGT-007):** backlog rows as documents in a `<repo>-work` collection: `plan add`, `next` (takes the first open row with a conditional write, so two callers get different rows), `done`, `list`, `import` and `export` (a Markdown table). No new server surface.
- **Agent instructions:** a *Work tracking* section (next row, recall, issues through the mirror, hand-over) in `AGENTS.md` and the generated skill and rules.
- **Blog:** "MDDB as Your Knowledge Base" — loading folders, sites and repositories, who reads what, and the four ways to connect (MCP, External Knowledge, the web search engine, a scenario as a model), with a measured question: 380 tokens for three passages against about 71,800 for the three documents.
- **Blog:** "Keep Your Agent's Code Index Live" — `autoindex --watch` and `hook install` on a local checkout, a project skill that makes the agent search first, measured delays (1.5–2.1 s from save to searchable, 0.16–0.22 s per commit) and token estimates per lookup.

- **Model training (TRN-001): module `modelTraining`, off by default, admin only.** MDDB builds a training dataset from one or several collections (JSON Lines: `text`, or `pairs` from a template over content and metadata; filter, split, shuffle with a seed, duplicate removal, a licence summary and an acknowledgement for collections with no licence on record) and starts an external trainer command. Commands come only from the operator's file (`MDDB_TRAINERS_CONFIG`): the API and the panel pick a profile by name and set the parameters it declares, never a command or a path; no shell, a job directory nothing leaves, an environment allowlist, timeouts, cancel, an audit entry per start, cancel and download. A trial run on a small sample, and an evaluation before and after through an operator-configured evaluate command, shown side by side. Routes under `/v1/training/`; the panel's **Model Training** page; docs/MODEL-TRAINING.md and a step-by-step guide with a recipes example. MDDB trains nothing itself and gains no dependency. 27 modules.
- **Corpus packs of several collections (FE-022).** `POST /v1/corpus/build` takes `collections` and `name`; pack format 2 holds one file per collection, each with its own licence and checksum, and installs each back under its own name, read-only. A pack of one collection still writes format 1, which servers since 2.18.10 read; a server before 2.19.11 refuses a format-2 pack. `POST /v1/corpus/inspect` shows a pack's manifest and name clashes before an install. `mddb-cli corpus build -c a -c b=LICENSE --name NAME`.
- **Panel: Corpus Packs page** next to the collections: installed packs, upload with a preview before installing, create from one or several collections, download, remove; shortcuts on the collection list.
- **Panel: Backup & Restore and Collection Maintenance pages (FE-023, FE-024)**, moved out of System Info. `GET /v1/backups` lists the backup files in `MDDB_BACKUP_DIR` (name, size, date, whether a checksum file lies beside it) and `GET /v1/backups/{name}/download` serves one; both admin only, confined to backup files in that directory, every download in the audit log.
- **Feature modules have a plain `title` and `summary`** (`GET /v1/features`, gRPC `FeatureProto`), beside the technical `description`.
- **Blog:** "From Collections to a Model File" and "Issues, Plans and Sessions in MDDB", both with figures from a running server.
- **A filter condition may be a bare value or a list**: `"filter": {"state": "open"}` reads as `{"state": {"in": ["open"]}}`. It used to be refused.

### Changed

- **Compatibility floor (VERSIONING.md):** MDDB keeps compatibility with every release from 2.19.0 onward. Behaviour kept only for releases before 2.19.0 may change in a minor release, is kept where that is cheap and safe, and each such change is listed here. Databases from older releases still open, and a security fix may change behaviour of any age.
- **A key limited to collections no longer reaches the memory collections with the document tools**, even when they were listed in its `collections`: its memory is its namespace.
- **Scenario-bound keys** now list and may call `memory_recall`, `memory_list_sessions` and `memory_session_history`, inside their own namespace.

### Fixed

- **mddb-chat: `url` 2.5.9** (RUSTSEC-2026-0592, a stack overflow in `Url::origin()` on nested `blob:` URLs); `form_urlencoded` 1.2.3 with it.
- **Panel: one scroll.** The page no longer shows a second scrollbar or a blank band under the content, and no longer scrolls sideways below 731 px; Client Settings can be scrolled.
- **No issue or ticket numbers in texts a user reads** (feature descriptions, the endpoint catalogue, MCP tool descriptions, panel labels); the technical detail sits behind a help control. Two tests keep them out.
- **`fields: ["meta.title"]`** on the MCP search tools returned no title; the `meta.` prefix the agent instructions use is now read as the metadata key.
- **Cluster tests on Windows runners:** the end-to-end cluster tests ran a 20 ms heartbeat and 150 ms election timeout there too and re-elected over a hundred times in five seconds; on Windows they now run five times longer, and `internal/cluster`'s ten times (it was five), with the waits for a leader scaled to match. Test-only.
- **`mddb-cli autoindex hook run`** wrote the CLI usage text into `.git/mddb-autoindex.log` after an error; the log now holds only the error.

## [2.19.10] - 2026-11-22

### Added

- **Who can read a chat scenario (#441).** `GET /v1/chat/scenarios/{name}/access` (admin on `"*"`) lists every user, by name, with what they can read of the scenario's allowed collections (aliases resolved). `full` means the user can read all of them, so the scenario is offered to them. `via` names the rule that matched: `admin`, `user`, `user:*`, `group:<name>` or `group:<name>:*`; when several groups match, the first by name. A tenant user reads only inside the tenant's namespace, and a disabled user is marked. With authentication off, `users` is empty. A caller without admin gets `403` whether the scenario exists or not; an unknown scenario gives `404`. No password or key hashes are returned. Docs: docs/API.md, docs/AUTHENTICATION.md, openapi.yaml.
- **Panel, Chat → scenario: an *Access* card (#441).** It links to the screens that decide who can use the scenario: *Connect an MCP client*, *MCP API keys* (opens LLM Connections on the API Keys tab), *Users and permissions*, *Groups* and *My API keys*. Each link is shown only when the sidebar shows that page. Below, a table of who can read the saved scenario and through which rule, with a reminder that mddb-chat sees a scenario only through its `[mddb] auth_username` account. With authentication off, or for a user who is not admin on `"*"`, the card says so instead of showing the table. The store gained `openView(mode, target)`, so a link can open a view on a given tab.
- **Open WebUI, External Knowledge, OpenAI-compatible provider (#446).** `GET /v1/vector_stores` lists the collections the caller may read (read permission, tenant namespace and MCP API key scope per collection; `limit`/`after` paging) and `POST /v1/vector_stores/{id}/search` searches one collection or alias (`acme%2Fdocs` included): hybrid search when the collection has embeddings, full text otherwise; passages scored 0–1 with the document's metadata, `collection`, `lang` and `url`. Errors use the OpenAI error object with MDDB's status codes. Module `vectorStores`, off by default. In Open WebUI: provider *OpenAI-compatible*, endpoint `<mddb>/v1`, an `mddb_live_…` key.
- **Open WebUI, External Knowledge, Qdrant provider (#447).** Module `qdrantCompat` (off by default; `MDDB_QDRANT_COMPAT=true` turns it on by default) serves `GET /qdrant` and `POST /qdrant/collections/{name}/points/query`, the requests `qdrant-client`'s `query_points` makes. The vector runs through `/v1/vector-search` (auto, chunk mode); each point is one passage with a stable UUID and MDDB's similarity as `score`. A vector of another dimension is a 400 naming both; `using`, `filter`, `prefetch` and other query kinds are refused by name. The `api-key` header is accepted as an MDDB API key on `/qdrant`. Reported as `qdrantCompat` in `/v1/config`. `test/qdrant-compat` runs the unmodified `qdrant-client` against a built server (`make test-qdrant-compat`, CI `es-compat` job). Endpoint in Open WebUI: `http://<mddb>:11023/qdrant`, with the port. See docs/QDRANT_COMPAT.md.
- **Open WebUI engines (#449, #450, #451).** Each a module, off by default:
  - `POST /v1/web-search` (`webSearch`): Open WebUI's external web search, `{"query","count"}` → `[{"link","title","snippet"}]`, over the collections the caller may read; `?collections=` and `?searchType=hybrid` on the URL, `MDDB_WEBSEARCH_COLLECTIONS` server-wide.
  - `POST /v1/rerank` (`rerankApi`): Open WebUI's external reranker, scored by the configured reranking model (RAG-011), one result per document; 503 without a model.
  - `PUT /v1/extract/process` (`extractApi`): Open WebUI's external document loader; the file is converted to Markdown with the upload converters and nothing is stored; 415 for an unsupported format, 413 past the size limit.
  - Settings and limits: docs/OPENWEBUI.md.
- **mddb-chat: chat scenarios as models for OpenAI-compatible clients (#448).** `[openai_api] enabled = true` (or `MDDB_CHAT_OPENAI_API_ENABLED=true`; off by default) adds `GET /v1/models` and `POST /v1/chat/completions` (whole or streamed). Each enabled scenario the caller's key may read is one model; the key (an mddbd API key or JWT, `Authorization: Bearer`) is checked against mddbd on every request, and the API answers 503 while mddbd authentication is off. Answers run the widget's turn: composed prompt, guardrails, collections, tools, LLM overrides, loop guard, webhooks, turn log. Stateless limits: `maxTurns` over the messages sent, the token budget against the request size, `messagesPerMinute` and `rate_limit_per_minute` per key. Client `max_tokens` only lowers the scenario's; client tools, temperature and system messages are ignored; image parts are 400. In Open WebUI: *Connections → OpenAI API*, `http://<mddb-chat>:11030/v1`.
- **Panel, LLM Connections → VS Code.** A `.vscode/mcp.json` for the chat built into VS Code, with the key asked through a password input VS Code keeps in its secret storage (the file holds no key), and `code --add-mcp '…'` for the user profile.
- **Panel, LLM Connections → Open WebUI** lists every way in, with this server's URLs and the module to switch on: both External Knowledge providers, the function, and the web search, reranker and document loader settings.
- **`mddb-cli autoindex --changed-since`, `--watch` and `autoindex hook` (AGT-006).** `--changed-since REF` sends only the files git reports changed since a commit, plus untracked ones, and with `--prune` deletes the deleted ones. `--watch` indexes, then every `--interval` (2 s) sends the files whose size or modification time changed, by polling (no file-event dependency; works on WSL2 `/mnt/c`, NFS, bind mounts), retrying a pass the server did not get. `autoindex hook install [-- flags]` adds a marked block to `post-commit`, `post-merge`, `post-checkout` and `post-rewrite` (honouring `core.hooksPath`, keeping existing hooks); the hook runs `autoindex hook run` in the background from the commit it last indexed, under a lock, so a commit never waits or fails. `uninstall` and `status` too. Each leaves the documents a full `--prune` run would. Docs: docs/BULK-IMPORT.md.
- **`MDDB_API_KEY`** is the default for `mddb-cli --api-key`, so a git hook needs no key in its file.
- **Blog:** "One Server, a Collection per Project" — a local MDDB, a collection per repository, a scoped MCP key per project, keeping the index fresh, and when it beats grep.

### Changed

- **Panel sidebar:** *LLM Connections* is hidden when the MCP listener is off (`protocols.mcp.enabled: false` in `/v1/config`). An older server that does not report it hides nothing. The sidebar and the Access card read the conditions from one function, `navConditions`.
- **`AuthManager.CheckPermission`:** the grant lookup after the tenant gate and the admin check (own grant, own grant on `"*"`, group, group on `"*"`) is one function, which the new route reuses. Same answers as before; when several groups match, the first by name is now the one checked first.
- **Elasticsearch-compatible subset is a module (`esCompat`).** It is switched on under *System → Features* without a restart; `/es` is always mounted and answers 404 while the module is off. `MDDB_ES_COMPAT=true` still turns it on by default, so a server that used it keeps `/es` after the upgrade; a switch set on the Features page wins. `esCompat.enabled` in `/v1/config` follows the module.
- **New modules that open a way in start off:** `vectorStores`, `esCompat`, `qdrantCompat`, `webSearch`, `rerankApi`, `extractApi`. 26 modules in all.
- **MCP:** an `mcp_` key sent to an MCP listener guarded by the main authentication gets a 401 that names `MDDB_MCP_API_KEY_ENABLED` instead of "invalid token" / "invalid api key" (#445). `POST /v1/mcp/keys` still creates the key and adds a `warning` while the listener does not check MCP keys.
- **Docs deploy:** the ssg action and binary both move to v1.9.12.
- **Docs:** the "What's next" sections (README.md, docs/README.md, docs/ARCHITECTURE.md) and GraphQL's "Future Enhancements" list are gone; shipped work is in this file and requests in the issues.

### Fixed

- **docs/AUTHENTICATION.md** listed the permission lookup order without the group step.
- **Panel handed out `mcp_` keys the server never checks (#445).** With `MDDB_MCP_API_KEY_ENABLED` off, the scenario's *MCP keys* card and the *API Keys* tab now say so, name the setting and disable *Create*.
- **mddb-chat searches named no collection (#448).** The hybrid, full-text and vector search requests to mddbd left `collection` empty, so `search_docs` failed against a real mddbd with "missing required fields: collection, query". The test double now checks the field.
- **Flaky cluster tests on slow runners (#444).** The cluster end-to-end tests wait for a stable leader and term before their setup writes, and follow a leader change during them; failover, partition and quorum assertions are unchanged.
- **SonarCloud security findings on 2.19.9 (`main`).** The mddb-chat Dockerfiles install their packages with `--no-install-recommends`, and the panel's Open WebUI template matches the script's default MCP address with a pattern instead of an `http://` literal.

## [2.19.9] - 2026-11-21

### Added

- **MCP API keys scoped to collections (#439).** A key made with `POST /v1/mcp/keys` takes `collections` (names, aliases or `role:` targets, resolved on every call) and `readOnly`. Such a key calls a collection tool only when every collection the call names is in its scope; a call that names no collection is refused unless the tool's own default (the reference collections of `reference_*`) lies inside the scope; tools that cover every collection, administration tools, the memory store and tools authorized inside their handler are refused. A read-only key is refused every tool read-only mode refuses. The same check applies to `resources/read`, custom tools, `completion/complete`, the `rag-pipeline` prompt, `chat_scenario_list` and `/events` on the MCP listener, and `tools/list` leaves out what the key can never call. The scope applies whether or not the main authentication is on. Static keys: `MDDB_MCP_API_KEYS` entries are `key[:name[:toolsets[:collections[:ro]]]]`, toolsets and collections separated by `|` (`k:bot::docs:ro`). A key without these fields behaves as before. Panel: collection checklist and read-only switch when creating a key, and each key's scope in the list. Docs: docs/MCP.md "Scoped keys", docs/AUTHENTICATION.md.
- **MCP API keys bound to a chat scenario (#439).** A key with `scenario` reaches the scenario's `allowedCollections`, read-only, intersected with the key's own `collections` when both are set; the scenario is read on every call, so editing it changes what the key reaches. `initialize` and `server/discover` return the scenario's composed prompt (the text of `/v1/chat/scenarios/{name}/prompt`) as `instructions`. When the scenario is deleted or disabled, or the `chat` feature is off, every call of the key is refused and the prompt is not returned. A scenario with no `allowedCollections` gives the key no collection. Panel: an "MCP keys" section in *Chat → scenario* to create, disable and delete keys bound to it. Not included: the scenario's external MCP servers' tools are not offered to the key.
- **OAuth tokens carry their key's scope (#439).** A token of the MCP OAuth flow stands for an MCP API key and is checked as that key on every request, so a connector authorized with a scoped key is held to the same collections.
- **How MCP is reached, in `/v1/config` (#440).** `protocols.mcp` reports `publicUrl`, `apiKeyEnabled` and `oauthEnabled` (whether the OAuth server runs, not the raw setting). New `MDDB_MCP_PUBLIC_URL`: the base URL clients dial behind a proxy or tunnel, an absolute `http`/`https` URL; a trailing slash or `/mcp` is removed. Unset, `publicUrl` is the OAuth issuer while OAuth runs, else empty. No key or secret is reported.
- **Panel LLM Connections: the Claude tab connects to the server the panel shows (#440).** The tab (renamed from "Claude Desktop") offers five variants: the `claude mcp add --transport http` command (default), a project `.mcp.json`, the steps for a custom connector (or the settings still missing when OAuth is off), and the two local stdio configurations, which now say that they start a separate local database. An "API key" field, shown when keys are on, puts the typed key into every variant; a key created in *API Keys* during the visit fills it. The key is held in component state only. The command is shell-quoted. *Server Domain* also takes a full URL (`https://host`), the resolved MCP URL is shown under it, and the server's `publicUrl` is used when set. The DeepSeek tab carries the same stdio note; the other tabs produce the same text as in 2.19.8.
- **Removing a permission (#438).** `DELETE /v1/auth/permissions?username=&collection=` and `DELETE /v1/auth/group-permissions?group=&collection=` (admin; `404` when the grant does not exist), GraphQL `deletePermission` and `deleteGroupPermission`, and a remove button with a confirmation on every row of the panel's *Manage Permissions* and *Group Permissions* lists. An administrator removing their own admin grant on `*` gets `409`.
- **Website:** the homepage hero shows the product video "From Code to Intelligence" under the calls to action, up to 1100 px wide. Until the visitor clicks, it is a poster with a play button linking to YouTube; the click loads the player from youtube-nocookie.com, so the page loads no YouTube script or cookie beforehand. The "Powers" strip names a second production deployment, versions.tradik.com (an MCP server tracking 220+ packages); its entries take turns with a cross-fade every 7 s, hold while hovered or focused, and are all listed without JavaScript or with reduced motion. Homepage copy reworded plainly (hero, badges, features, web panel, replication with failover; emoji decoration removed); "What's New" now lists 2.19.8 instead of 2.18.10, and the API reference is no longer described as Swagger UI. The "Community & Support" section, four links to GitHub, is gone; Issues and Discussions moved to the footer next to GitHub and Contributing. Download sizes read ~13MB (2.19.8 archives are 11.8–13.5 MiB; the page still said ~12MB from 2.18.10), and the Docker image ~47MB (2.19.8 amd64: 46.7 MB) in the site, README.md, docs/COMPARISON.md and docs/FEATURES.md; the binary ~36MB (2.19.8 linux/amd64, release flags: 35.5 MiB) in the site, README.md and docs.
- **Blog:** `/blog/` is a blog index rather than a list of links. The newest post is shown large, the rest as a grid of cards with a cover, category, date, reading time and tags, and a topic list with post counts sits at the foot. Every post is filed under one of three categories (Releases, Engineering, Guides), each with an indexable archive at `/category/<slug>/` reached from a category bar on every blog listing; tag archives use the same cards. Each post gets its own 1200×630 social card, drawn at build time (`og_cards`), which is both its `og:image` and its cover on the index. The categories live in `docs/metadata.json`, now committed; the `docs-metadata` Make target and the deploy workflow step that wrote an empty file are gone.
- **Website hero:** the headline reads "Knowledge database and code intelligence", and the word before "intelligence" cycles through code, content, spatial, visual and temporal every 2.5 s (held on hover or focus, still with reduced motion). The HTML holds only "code", so crawlers and readers without JavaScript get one plain heading. The hero and the "Powers" strip share one rotation function (`index-section-rotate.html`).
- **Docs deploy:** the workflow's two ssg pins (the action and the binary it downloads) both move to v1.9.11; the binary had stayed at v1.8.82 behind a v1.9.6 action, so the first deploy of the new blog failed on `og_cards`. A test (`services/ssg-template/ssg-pin.test.mjs`) fails when the two differ.
- **Website SEO:** the homepage title and social title match the new headline ("Knowledge Database and Code Intelligence for AI Agents"); the ignored `<meta name="keywords">` is gone; the hero background is preloaded. Blog posts are `og:type` article with `article:published_time`, `article:tag` and a `BlogPosting` JSON-LD block (headline, dates, card image, publisher); every `og:image` states its 1200×630 size.

### Changed

- **Static MCP key entries with four fields (#439).** An entry of `MDDB_MCP_API_KEYS` with a colon inside its toolsets field (`k:n:search:foo`) was an invalid toolset list and gave the key no tools; it now reads as toolsets `search`, collections `foo`. Entries of one to three fields read as before.
- **Auth handler responses** are written by one helper; JSON bodies of `/v1/auth/*` no longer end with a newline.
- **Panel:** the collection checklist of the scenario form and the permission list of the two permission modals are shared components (`CollectionChecklist`, `PermissionList`); the LLM Connections templates moved to `src/lib/llm-connection-templates.js` and `src/lib/claude-connection.js`.

### Fixed

- **A permission could not be removed (#438).** The only way was to overwrite it with read, write and admin all false, which left an empty row. See "Removing a permission" above.
- **`GET /v1/endpoints`** described `POST /v1/auth/permissions` as "Get user permissions"; it sets one.
- **docs/API.md:** the group-permission example sent `group`; the field is `groupName`.
- **docs/MCP.md, docs/LLM_CONNECTIONS.md:** the HTTP client configuration example uses `"type": "http"`.
- **Panel layout scrolled past the viewport.** The main row had a hard-coded height of `100vh - 64px`, so the compliance banner pushed it below the fold: the page got a second scrollbar and the sidebar scrolled on its own. The shell is now a full-viewport flex column; the banner and header keep their natural height and the sidebar and views take the rest.
- **Secret scan on `main`:** the Open WebUI step of *LLM Connections* showed `llmApiKey=sk-...`, which the secret scanner reads as a key since the templates moved to `src/lib/llm-connection-templates.js`; it now reads `llmApiKey=<your API key>`.

### Security

- **A login token keeps global admin only while its user holds it (#438).** A login JWT records the admin flag at login, and that flag was honoured until the token expired even after the user's admin grant on `*` was removed or switched off. HTTP and gRPC now compare the flag with the user's current grants on every request. The check only takes the flag away; a grant given after login still needs a new login. Collection grants and API keys were already read on every request.

### Documentation

- **API keys, `403` and limits spelled out.** docs/AUTHENTICATION.md and openapi.yaml now state that an API key acts with the permissions of the user who created it and cannot be narrowed to read-only or to chosen collections (a narrower key is a key of a narrower user), and that every collection endpoint answers `403` to a caller without the permission whether or not the collection exists. docs/API.md and openapi.yaml state what `/v1/fts` answers for a collection that does not exist (`200`, no results) and document its `401`/`403`; that `total` in search responses is the number of results returned, not of matches; and that `/v1/symbol`'s `limit` is per relation while `truncated` is one flag for the whole response, with no `total`. No behaviour changed.

## [2.19.8] - 2026-11-16

### Added

- **Leader election and failover (GO-051).** With `MDDB_CLUSTER_PEERS`, nodes elect their leader by term, majority vote and leader lease, and replace a failed one: a new leader takes writes 2.6–3.7 s after `kill -9` of the old one with the default timings. The minority side of a network partition takes no writes. A returning old leader follows the new term; writes no other node received are saved to `rejected-writes-<node>-term<T>-<time>.jsonl` and the node resynchronises. A node that does not lead answers a write with REST `421` + `X-MDDB-Leader`, gRPC ErrorInfo `NOT_LEADER`, or an MCP error naming the leader; during an election `503` / `UNAVAILABLE`. New: `POST /v1/replication/promote` and `/v1/replication/demote`, `mddb-cli replication status|promote [--force]|demote`, `MDDB_REPLICATION_ACK=quorum` (default `async`, as before), opt-in follow-leader in the Go (`WithFollowLeader`), Python (`follow_leader`) and Node (`followLeader`) clients, and term, leader, nodes and actions in the panel's Cluster tab. Settings: `MDDB_CLUSTER_PEERS`, `MDDB_CLUSTER_ADVERTISE_HTTP`, `MDDB_CLUSTER_AUTO_FAILOVER`, `MDDB_CLUSTER_BOOTSTRAP`, `MDDB_CLUSTER_HEARTBEAT`, `MDDB_CLUSTER_ELECTION_TIMEOUT`, `MDDB_CLUSTER_REJECTED_DIR`, `MDDB_REPLICATION_ACK`, `MDDB_REPLICATION_ACK_TIMEOUT`. With fewer than three nodes automatic failover stays off. Docs: docs/CLUSTER.md.
- **Collection placement across node groups (GO-052, stage 1).** With `MDDB_PLACEMENT_GROUPS`, nodes form groups, each a replicated cluster, and every collection lives whole in one group. A meta group holds the versioned placement map and the global settings, which every other group copies. New collections go to a group by consistent hash and are pinned there. Every node routes REST and gRPC requests to the owning group, forwarding them or answering `421` with `X-MDDB-Leader` and `X-MDDB-Group` (`MDDB_PLACEMENT_ROUTE=forward|redirect`). `POST /v1/placement/move` moves a collection while it is read and written without losing an acknowledged write (20,000 documents with vectors in about 8.5 s under load); `GET /v1/placement`, `mddb-cli placement`, and a placement view in the panel's Cluster tab. Cross-search over several groups returns what one node would; `/v1/stats` covers every group. A collection is never split across groups and nothing rebalances automatically.
- **Vector indexes start from disk (SRCH-023).** Each collection's HNSW graph (with tombstones), IVF centroids and assignments, PQ/OPQ codebooks and codes, and SQ/SQ4 parameters are kept in a versioned, CRC-32C-checksummed checkpoint (`<db>.ann/<collection>.ann`, or `<collection>.db.ann` next to the collection file in the per-collection layout), written in the background (`MDDB_VECTOR_INDEX_CHECKPOINT_INTERVAL_SEC`, default 300; `MDDB_VECTOR_INDEX_CHECKPOINT_CHANGES`, default 50000) and at a clean shutdown, atomically. At start it is matched vector by vector against the store and vectors written since are caught up; a damaged file, another format version, model or dimension, or a stale structure is rebuilt as before and never fails the start. 200,000 vectors × 128 dimensions: HNSW ready in 4–10 s instead of 117 s; IVF/PQ/OPQ/SQ/SQ4 in 4–10 s instead of 56 minutes of training. `MDDB_VECTOR_INDEX_PERSIST=false` keeps the previous behaviour. `/v1/vector-stats` reports `indexPersistence` and `hnswTombstones`, `/health` reports `vectorIndexCheckpoints`, metrics `mddb_vector_index_checkpoint_{load_seconds,write_seconds,bytes}`. `POST /v1/vector-compact` rebuilds an HNSW graph without its tombstones while searches and writes continue.
- **Model reranking after retrieval (RAG-011).** An optional stage orders a search's best candidates with a reranking model (`MDDB_RERANK_PROVIDER=http`, `MDDB_RERANK_API_URL`, `_API_KEY`, `_MODEL`, `_TIMEOUT_MS`, `_MAX_CANDIDATES`, `_CACHE_SIZE`, or a stored configuration of `kind: "rerank"` in `/v1/embedding-configs`, whose key is never returned). Request option `rerank: {enabled, candidates, topN, explain}` on `/v1/vector-search`, `/v1/hybrid-search`, `/v1/fts`, `/v1/cross-search`, the matching gRPC calls, the MCP search tools and GraphQL `vectorSearch` / `fullTextSearch`; collection default in `retrieval.rerank`. The model reads passages of at most 2048 characters. A timeout, provider error, unusable answer or spent budget returns the search's own order with `rerankSkipped`; reranking never fails a search. Calls and tokens count against the collection's daily embedding budget. `/v1/eval` compares configurations with and without reranking and reports `p95Ms`; the Search Advisor recommends reranking only when the evaluation set measures a higher nDCG. Off by default: with nothing configured or requested, answers are unchanged.
- **Tenant isolation (GO-054).** Tenant-wide quota (`maxDocuments`, `maxBytes`, `maxVectors`, `maxCollections`, `embeddingCallsPerDay`, `embeddingTokensPerDay`, `vectorRamShare`) summed over the tenant's collections and enforced by the collection quota's write gate (507 / `RESOURCE_EXHAUSTED` with `"tenant"`). Per-tenant and per-API-key read/write rate and concurrency limits on REST, gRPC, MCP and GraphQL (`429 TENANT_LIMIT` + `Retry-After`); per-tenant search slots inside the search concurrency limit. Background index and embedding queues serve tenants in turn (`internal/fairq`). Reindex concurrency limits per tenant and per server; an async job shows `queued` while it waits. `GET /v1/tenants`, `GET/PUT/DELETE /v1/tenants/{id}`, `GET /v1/tenants/{id}/usage`, `mddb_tenant_*` metrics and a panel Tenants page. New settings, all defaulting to no limit: `MDDB_TENANT_READ_RPS`, `MDDB_TENANT_WRITE_RPS`, `MDDB_KEY_READ_RPS`, `MDDB_KEY_WRITE_RPS`, `MDDB_TENANT_MAX_CONCURRENT_SEARCHES`, `MDDB_TENANT_MAX_CONCURRENT_WRITES`, `MDDB_TENANT_MAX_CONCURRENT_REINDEXES`, `MDDB_TENANT_QUEUE_TIMEOUT_MS`, `MDDB_REINDEX_MAX_CONCURRENT`, `MDDB_TENANT_VECTOR_RAM_SHARE`, `MDDB_EMBEDDING_PARK_MAX`.
- **Replication settings (GO-050).** `MDDB_BINLOG_SYNC=interval|commit` (default `interval`), `MDDB_BINLOG_MAX_SIZE`, `MDDB_BINLOG_MAX_AGE`, `MDDB_BINLOG_HARD_MAX_SIZE`, `MDDB_REPLICATION_TLS`, `_CA`, `_CERT`, `_KEY`, `_SERVER_NAME`; a binlog sidecar `<binlog>.meta`; a follower keeps its own copy of the leader's binlog; `protocol_version` and `log_id` in the replication handshake.
- **Reproducible benchmark profile (TEST-005).** `make bench-profile PROFILE=small|full` (`tools/bench/profile`) starts its own servers on a seeded corpus and measures full-text, per-algorithm vector, hybrid and filtered search (p50/p95/p99, QPS, recall@10 against exact search), single and batched ingest, mixed load, restart time to each index answering, peak memory, `kill -9` recovery with every acknowledged write verified, and follower lag and catch-up. Results go to `docs/benchmarks/<version>-<profile>.json`; `docs/BENCHMARK.md` renders its tables from them and a test fails when the two disagree. Recall@10 gates for IVF, PQ, OPQ and BQ join the HNSW and SQ4 ones.
- **`explain` reports the filter strategy (SRCH-024):** `plan.strategy` is `prefilter`, `graph+filter`, `ivf` or `scan+filter`, on REST, MCP, gRPC (`SearchPlan.strategy`) and GraphQL.
- **CI:** the `bench-profile` workflow runs the small profile on pull requests that touch the vector indexes, search, binlog, replication or the harness, and fails on a recall@10 drop over 0.02, a confirmed p95 growth over 15% relative to the run's own mean, a lost write, or a follower that no longer catches up. The `cluster-process` workflow runs a three-process `kill -9` failover test on pull requests that touch replication, cluster or binlog code.

### Changed

- **Filtered vector search walks the HNSW graph with the filter (SRCH-024).** The filter is applied during the walk; excluded nodes are used for navigation but never returned, and the beam (`efSearch × √share`) counts admitted nodes only. A filter admitting too little for the walk to pay is scored exactly over the admitted documents. The whole-collection fallback is gone; a short walk is counted in `mddb_operations_total{operation="vector_filter_fallback"}`. At 200,000 vectors p95 dropped from 29.7 to 1.3 ms at a 10% filter and from 43.6 to 0.64 ms at 25%, with recall@10 of 0.98–1.000. `auto` now compares the measured costs of the exact scan, the HNSW walk and a trained IVF instead of a fixed 5% threshold.
- The embedding queue and the metadata index queue are per tenant (`MDDB_EMBEDDING_QUEUE_SIZE` now bounds each tenant). A full embedding queue parks the job (still pending, retried within a second) instead of dropping it after `MDDB_EMBEDDING_QUEUE_WAIT`.
- `make sonar-local` runs the SonarScanner CLI from `PATH` when Docker is not installed, and its `--dry-run` no longer needs either.
- A follower applies replicated entries in batches of up to 1,024, one transaction per database file, and reloads each in-memory configuration once per batch instead of once per entry.

### Fixed

- **Replication recovers instead of drifting (GO-050).** A follower records the last LSN it applied in the same transaction as the change and resumes from it after a restart. An entry it cannot apply now stops it (`healthy=false`, `last_error`) and it takes a snapshot; it used to log and skip the entry. A leader not stopped cleanly starts a new binlog under a new ID and its followers resynchronise. Binlog retention is enforced and never drops entries a follower has not acknowledged, up to the hard size. Snapshots work in the per-collection layout. The follower dials TLS/mTLS when configured. `AcknowledgeLSN` requires the same authorisation as the streams. `/v1/replication/status` reports measured values (`healthy`, `last_error`, `leader_addr`, `connected`, lag in ms from entry timestamps, `lag_entries`, `log_id`, binlog limits), and the Cluster panel shows them.
- **A follower keeps up on a real disk.** It applied each binlog entry in its own transaction, so a document (dozens of entries) cost dozens of syncs and it managed about 20 documents a second, falling ever further behind under a modest load. With batched applies, at 20 writes a second no probe is late and 5,000 missed documents catch up in under two seconds.
- **Binlog order matches commit order.** Every write now records its binlog entries inside its own transaction (documents, vectors, the metadata index queue, tenant configurations, aliases, module switches, chat scenarios, skills and MCP secrets). Concurrent writes to one key could reach the binlog in the reverse of their commit order, and followers kept the older value. A node that does not lead commits nothing it cannot log.
- **Extreme-mode batches reach followers.** Batches on the extreme-mode path (on whenever HTTP/3 is enabled) were never written to the binlog. A rolled-back batch no longer reports documents as added.
- **`/v1/checksum` detects missing and changed documents** (also the `checksum` in `/v1/stats`, gRPC and MCP). It XORed CRC32 values of each key and the first 64 bytes of each document, so documents with counter-numbered keys cancelled out and a follower missing 1,000 documents reported the leader's checksum. It is now a 64-bit sum of mixed per-document hashes over the whole key and stored document.
- A follower reloads tenant quotas and limits, curation rules, synonyms and stop words, and updates its geo indexes, as it applies the log, without a restart.
- A follower stops replicating before its database closes at shutdown, instead of failing the entry in hand with "database not open".
- **One search concurrency limit on every surface (GO-053).** `MDDB_SEARCH_MAX_CONCURRENT` / `MDDB_SEARCH_QUEUE_TIMEOUT_MS` applied to only some REST routes. They now cover every heavy query on REST (`/v1/search`, `/v1/fts`, `/v1/vector-search`, `/v1/hybrid-search`, `/v1/cross-search`, `/v1/aggregate`, `/v1/code-graph`, `/v1/symbol`, `/v1/eval`, `/v1/find-duplicates`, `/v1/memory/recall`, the compatible `_search` / `_count`) and the same queries over gRPC, GraphQL and MCP; one request holds one slot. Refusals: REST `503` + `Retry-After` + `{"code":"SEARCH_BUSY",…}`, gRPC `RESOURCE_EXHAUSTED`, MCP `structuredContent`, GraphQL `extensions`. Geo search and autocomplete are not counted.
- **IVF no longer loses neighbours behind a selective filter.** A filtered search probes clusters until they are expected to hold 10 × topK admitted vectors: recall@10 went from 0.77 to 1.000 at a 2% filter on the recall gate corpus.
- Data races: an async reindex refused while another ran; the replication client's acknowledgement loop outliving its connection; the replication status reading the replication server while the gRPC listener set it; a cluster node writing its vote file after it was stopped.
- **Docs no longer claim what the code does not do (DOC-020).** The comparison page listed horizontal sharding and a feature page promised sub-100 ms replication lag; replication was described as file-based; tenant quotas were mentioned that did not exist. These pages now describe the code, and a doc test keeps the sharding claim from coming back without code behind it.

### Removed

- `services/mddbd/sharding.go` (`ShardCluster`, never called); its consistent-hash ring lives on in `consistent_hash.go` and serves collection placement.
- `test_replication.sh` (both copies), replaced by Go tests that run in CI.

### Upgrade notes

- **Nothing changes until you configure it:** leader election needs `MDDB_CLUSTER_PEERS`, placement needs `MDDB_PLACEMENT_GROUPS`, reranking needs a provider and a request, tenant limits default to none.
- **Replication:** upgrade followers first, then the leader. Leader and followers must use the same `MDDB_STORAGE_LAYOUT`. An existing binlog is kept and gets a `.meta` sidecar; retention now trims it (defaults 256 MB and 24 h). After any unclean leader stop, every follower takes a full snapshot. A follower no longer opens a local binlog because of `MDDB_BINLOG_ENABLED`; its binlog path holds the copy of the leader's. `AcknowledgeLSN` without a secret, mTLS or auth is now refused. The replication protocol is now 3; 2.19.8 nodes still stream to and from older ones outside a cluster.
- **Cluster:** every node needs 2.19.8, gRPC enabled, the same storage layout and replication credentials. To turn an existing pair into a cluster, stop the followers and then the leader cleanly, add `MDDB_CLUSTER_PEERS`, `MDDB_NODE_ID` and `MDDB_CLUSTER_ADVERTISE_HTTP` to every node, and keep `MDDB_REPLICATION_ROLE=leader` on the old leader for its first start. With two nodes there is no automatic failover; promote by hand and use `force` only when the other node is known to be down. Without `MDDB_REPLICATION_ACK=quorum`, a write acknowledged by a leader that dies before any follower received it is lost.
- **Placement:** every node needs `MDDB_STORAGE_LAYOUT=per-collection` (run `mddbd -split-collections` first), `MDDB_CLUSTER_PEERS` equal to its group and the same `MDDB_PLACEMENT_GROUPS`. Start the meta group first and use `MDDB_REPLICATION_ACK=quorum` there. A dropped source copy does not delete document bodies held in external storage backends.
- **Checksums** are 16 hex digits instead of 8; values from earlier releases are not comparable with new ones.
- **Embedding queue:** documents written into a full queue now get their vectors later instead of never; `MDDB_EMBEDDING_PARK_MAX=0` restores the old drop-when-full behaviour. `MDDB_EMBEDDING_QUEUE_SIZE` bounds each tenant separately, so queued memory can reach (tenants + 1) × the size.
- **Quota refusals** carry `"tenant"`; the `quota.exceeded` report key includes the tenant.

## [2.19.7] - 2026-11-15

### Added

- **Export selected documents (FE-014).** `POST /v1/export` takes an optional `keys` list (`[{"key","lang"}]`) and exports only those documents, in the order listed, each once. A key that names no document is skipped, and an entry without `key` or `lang` is refused with 400. With `filterMeta` as well, only listed documents that also match are exported. Without `keys` the export is unchanged. The MCP tool `export_documents` takes the same `keys`. In the panel, the document list's selection bar (formerly the batch-delete bar) has *Export ZIP* / *Export NDJSON* for the ticked documents, with the file named by the server. Selection and export now also work on read-only collections, where *Delete selected* stays hidden.
- **Panel: what a revision changed (FE-013).** The revision history opens a revision on a *Changes* view — the metadata keys and the content lines that differ from the current version — next to *Restore this version*, so a restore is no longer blind; *Preview* still shows the revision rendered. Very large documents fall back to showing the old part removed and the new part added instead of a line-by-line match.
- **Panel: Compare with… (FE-013).** The document viewer's new *More* menu compares the open document with any other one you can read — another language of the same key, another key or collection — as a metadata and line diff.
- **Panel: Download HTML and Print / PDF (FE-017).** *More → Download HTML* saves the document as a standalone `<key>.<lang>.html`, rendered through the viewer's sanitizer and carrying a Content-Security-Policy that allows no scripts; *More → Print / PDF* opens the browser's print dialog with only the document on the page. No PDF library added.
- **Panel: custom document templates (FE-018).** Templates are ordinary documents in the reserved `_templates` collection (key = name, content = starting Markdown, metadata = default metadata), so they are shared by every panel and get revisions, backups and replication without a new API. *New Document* offers the built-in and custom templates; *More → Save as template* saves the open document there. Read and write permission on `_templates` decide who sees and saves templates; without read permission only the built-in templates are offered. The Elasticsearch-compatible `/es` surface rejects index names starting with `_`, so templates are not reachable there.
- **Panel: editor keyboard shortcuts (FE-016).** In the Markdown editor `Ctrl/Cmd+B`, `I` and `K` apply bold, italic and link — the same actions as the toolbar buttons, whose tooltips now name the key. `Ctrl/Cmd+S` saves the document (or creates it in New Document once a key is set) instead of opening the browser's *Save page*. `Tab` / `Shift+Tab` indent and outdent the selected list items; outside a list `Tab` still moves the focus, so the editor is no keyboard trap. `Esc` leaves fullscreen. Anywhere in the panel, outside form fields, `/` focuses *Search the menu* and `?` opens the list of shortcuts.
- **Panel: drafts of edited documents (FE-019).** The editor keeps unsaved changes as a draft in the browser's `localStorage` (`draft:<panel host>:<collection>:<key>:<lang>`: the Markdown, the metadata, the starting revision and the time — never a token), one second after typing pauses and at once when the editor closes or the page is left. Leaving the page with unsaved changes asks first. A document with a draft says so in the viewer (*Open in editor* / *Discard draft*). The editor offers the draft for restore or discard, with a line diff and a note when the document has a newer revision. A browser that blocks storage simply keeps no drafts.
- **Panel: saves no longer overwrite a newer revision (FE-019).** The editor saves with `expectedRevision` (the revision the edit or restored draft started from). If someone saved the document in the meantime, the server's `409` is shown with both revisions, the text stays in the editor and its draft, and *Save my version anyway* saves conditionally on the revision just reported.
- **Panel: spelling against the collection dictionary in the editor (FE-020).** An opt-in check below the editor (off by default; the browser's spellcheck is unchanged) sends the text's words to `/v1/spell-suggest` after a 1.5 s pause — only words not checked before, at most 200 per request, without code, link targets, tags or URLs. It lists *word → correction* with *Replace*, which replaces every whole-word occurrence and keeps capitals.

### Fixed

- **Documentation site on phones.** Below 768px the docs sidebar no longer appears as a list of about 50 links above every page. It folds into a "Documentation / <current page>" bar under the navbar that stays in view while scrolling. A tap opens the full list as a scrollable overlay; Escape, a tap outside, or picking a page closes it. Without JavaScript the list stays open as before. The wide-screen layout is unchanged.
- **Spelling suggestions and clean-up ignore punctuation around a word.** `/v1/spell-suggest` and `/v1/spell-cleanup` split text on whitespace only, so in prose "document," was reported as a misspelling of "document", and "documnt." was not checked at all. Leading and trailing punctuation and symbols are now set aside before the lookup and put back around the correction (`"(documnt),"` → `"(document),"`); punctuation inside a word (`don't`, `e-mail`) stays part of it.

### Removed

- **Panel roadmap in docs/PANEL.md.** Its "Completed" and "Planned" lists had drifted from the code: half of the planned items (document deletion, bulk delete, full-text search, revision history, login, roles, drag-and-drop import, collection management, settings) had shipped long ago. Planned panel work is now tracked as tasks in the project's issue backlog, not in a hand-kept list.

## [2.19.6] - 2026-11-15

### Added

- **Conditional create (#423).** `POST /v1/add` takes `ifAbsent: true` and writes the document only when it does not exist yet. If it exists, the answer is `409 {"error":"revision conflict","expectedRevision":"","currentRevision":"…"}` and nothing is written. The check runs inside the write's transaction, so two clients creating the same key at once cannot both succeed. A document past its TTL counts as absent. Combining `ifAbsent` with `expectedRevision` is a `400`. The same option exists as gRPC `AddRequest.if_absent` (field 8, `ABORTED`), MCP `add_document` `if_absent` and GraphQL `addDocument(ifAbsent:)`. The Elasticsearch-compatible `_create` now uses this check instead of reading the document before writing it.
- **Conditional delete (#424).** `POST /v1/delete` takes `expectedRevision` and deletes only while the document is at that revision. Otherwise it returns the same `409` as `PATCH /v1/update`; a missing document is a conflict with an empty `currentRevision`. The same option exists as gRPC `DeleteDocumentRequest.expected_revision` (field 4, `ABORTED`), MCP `delete_document` `expected_revision` and GraphQL `deleteDocument(expectedRevision:)`. Requests without it behave as before.
- **Revision in search results (#425).** Every `POST /v1/search` result carries `revision`, the same value `POST /v1/get` returns; gRPC `Search`, MCP `search_documents` and GraphQL `search` carry it too. A client can edit documents from a list with conditional writes without reading each one first.
- **Go client:** `Document.Revision`, `AddRequest.IfAbsent` and `ExpectedRevision`, `DeleteRequest.ExpectedRevision`, `Client.Delete`, and `(*APIError).RevisionConflict()`.
- **MCP API keys by fingerprint.** `DELETE /v1/mcp/keys` and `POST /v1/mcp/keys/disable` also accept `{"fingerprint"}`, which is what the key list shows; if two keys share a fingerprint, the answer is `409` and neither key changes. `{"key"}` works as before.

### Fixed

- **Panel: the sidebar footer shows the panel's real version.** It always read v2.11.4.
- **Panel: the documented "Advanced Filtering" can be reached.** A collection's document list has a "Sort & filter" control: metadata filters, sort by added date, updated date or key, order, and documents per page. The component existed but nothing showed it.
- **Panel: modal backgrounds are translucent again.** Tailwind 4 dropped `bg-opacity-*`, so 17 overlays were solid black.
- **Panel: the document viewer stays inside the window** next to the sidebar. Long keys and metadata wrap, and Markdown is rendered the same way as in the editor preview: headings, links and inline code.
- **Panel: long collection names in the menu end with an ellipsis** instead of running into the document count.
- **Panel: the collection icon placeholder shows 📚**, not the escape code `\u{1F4DA}`.
- **Panel: the cron hint lists the accepted forms.** These are 5 fields, 6 with seconds first, or `@daily` / `@every 1h`; the hint said 6 fields only.
- **Panel: "Run now" explains the 503 it gets when the scheduler is off.** Start the server with `MDDB_CRONS=true`. The docs say so too.
- **Panel: Disable and Delete work for MCP API keys.** They sent the `mcp_` marker instead of the key and always got a 404; keys are now listed and acted on by fingerprint.
- **`GET /v1/mcp/config` and the panel's LLM Connections page put addresses on the server domain.** They use `MDDB_MCP_DOMAIN` or the Server Domain field. A server listening on an explicit address used to produce `localhost127.0.0.1:…`, and `restBaseUrl` ignored the domain.

## [2.19.5] - 2026-11-14

### Added

- **A git repository as a synced source (#421).** A cron rule's `sync` takes `source: "git"`, which keeps a collection in step with a repository:
  - `url` must be https.
  - `ref` is a branch, a tag, or `latest-release`: the forge's latest release, else the highest stable semver tag. An empty `ref` follows the default branch.
  - `include` and `exclude` take the same globs as `mddb-cli autoindex`.
  - `forge` names a self-hosted GitHub, GitLab, Gitea or Forgejo; github.com, gitlab.com and codeberg.org are recognised.

  mddbd needs no git binary. It reads the repository's refs over HTTP, the forge's release API and the commit's tar.gz archive. The archive is streamed with size limits; links are skipped and paths that leave the repository refuse the run.

  Keys are repository-relative paths, with the same metadata `autoindex` writes plus `syncRef` and `syncCommit`. A collection seeded by `autoindex` can be taken over with `adopt: true`, without duplicates.

  When the commit is the one the last run read, the run downloads nothing and `lastResult.upToDate` says so. Otherwise only files whose content changed are written, and `prune` removes deleted ones. `lastResult` reports the `ref`, the `commit` and a link to it.

  Private repositories use a stored, sealed secret (`tokenSecretRef`). `POST /v1/automation/{id}/hook` runs the sync from a signed GitHub, Gitea or Forgejo webhook, or a GitLab token (`hookSecretRef`).

  gRPC adds fields only: `SyncActionProto` 12–18 and `AutomationRunResultProto` 10–13.

  In the panel, the synced-sources form has a new source type, "Git repository": URL, ref, include/exclude, the forge for self-hosted servers, the token and webhook secrets, and adopt. A rule's last run shows the ref and the short commit, linked to the forge, or "up to date". Collection settings list the git source with its URL and ref. Tested by syncing this repository's documentation at its latest release: 65 documents; the next run downloaded nothing.

### Fixed

- **`--compile-commands` reaches a versioned clangd (#420).** With `MDDB_LSP_C=/usr/bin/clangd-22`, which is how Debian and Ubuntu install clangd, autoindex did not recognise the program as clangd. It therefore never passed `--compile-commands-dir`, so an out-of-tree database (`make O=…`, `cmake -B …`) never reached clangd, and the run stopped with advice to generate a database that already existed. Program names with a version suffix (`clangd-22`, `clangd-22.1`) or `.exe` now count as the server in the table and get its arguments. When the command really is another program, the error now names the argument to add to `MDDB_LSP_C`.

## [2.19.4] - 2026-11-14

### Added

- **C and C++ semantic facts through clangd (#418).** `mddb-cli autoindex --semantic` now runs clangd for `c` and `cpp`; `MDDB_LSP_C` and `MDDB_LSP_CPP` replace its command. `code_symbol` then tells apart the many `static` helpers called `init` or `close` across translation units: it returns `ambiguous: true` with one candidate per file, and each candidate keeps only its own references. C++ subclasses and overrides of virtual methods appear under `implementations`. clangd needs the build's `compile_commands.json`. The new `--compile-commands <file-or-dir>` names it; otherwise the root and `<root>/build` are searched. Without one, `auto` warns and those files keep the heuristics, and `--semantic=c` stops before anything is written. If clangd still compiles an indexed file with guessed flags ("clangd fallback"), the run sends no C or C++ facts at all, rather than partial ones. C and C++ indexed together share one clangd, so `.h` headers and `.cpp` files see each other's references. Header prototypes are not counted as definitions. The run waits for clangd's background index, within `--semantic-timeout`. `GET /v1/code-languages` announces `c` and `cpp`, and `mddb-cli diagnose` lists clangd with its version. `code_symbol` also accepts a C++ name written with `::` (`geo::Square::area`). Tested with clangd 23.1.0.
- **Rust semantic facts through rust-analyzer (CODE-018).** `mddb-cli autoindex --semantic` now runs rust-analyzer for Rust; install it with `rustup component add rust-analyzer`, and `MDDB_LSP_RUST` replaces its command. Methods are named after their impl's own type: `impl Shape for Wrapper<T>` gives `Wrapper.area`. Inline modules prefix their items. Traits and trait methods get their implementations, including impls generated by proc-macros such as `#[async_trait]`. The run waits until rust-analyzer reports it is idle. If rust-analyzer cannot load the workspace — `cargo metadata` fails, or there is no `Cargo.toml` in the indexed directory or one level below — Rust gets no facts and the error says why. mddbd announces `rust` in `/v1/code-languages`. On `services/mddb-chat` (118 files): 1,120 definitions, 5,449 reference lines and 19 implementations, in 6–13 seconds at 2.2 GB peak. A monorepo indexed from its root gets no Rust facts unless a crate's `Cargo.toml` is at most one level below that root.

### Changed


- **The Node.js client (`@tradik/mddb-client`) requires Node.js 22 or newer.** It declared `>=20`, but Node.js 20 left support on 30 April 2026 and CI never tested it. Node.js 22 is supported until April 2027. CI now runs the client's tests on Node.js 22, 24 and 26. Installing on Node.js 20 prints an `EBADENGINE` warning and the code still runs, but that version is no longer tested.
- **Five functions from 2.19.3 are simpler, with no change in behaviour (CODE-017).** Each one Sonar flagged for cognitive complexity is now at most 14.

### Notes

- Assembly stays on the heuristic level: the assembly language server resolves definitions and references only within one file, which the scanner already does.

## [2.19.3] - 2026-11-14

### Added

- **Semantic code facts in document meta (CODE-010).** A code document can carry what a language server knows about it, in four meta keys: `symIndex`, `symDefs`, `symRefs` and `symImpls`. `mddb-cli autoindex --semantic` writes them; nothing else changes without it. The format, and the cases mddbd and mddb-cli both test against, are in `testdata/semantic-facts/`. On every write — add, batch, bulk ingest and update, on every transport — mddbd keeps the facts only while `symIndex` carries the hash of the content as stored. An edit to the content, a document that is not code, or another format version drops them all. Malformed values are dropped and the rest kept. No value is longer than 1024 bytes or contains `|`. At most `MDDB_CODE_MAX_FACTS` values are kept (default 4096; at 2048 one generated file of mddbd lost facts in the benchmark): definitions first, then implementations, then references, and `symIndex` then ends in ` truncated`. Search results, curated pins and document listings leave the keys out on REST, gRPC, GraphQL and MCP; reading a single document and exporting return them. `GET /v1/code-languages` gains `semantic` (`{"go":true,"php":true,"python":true}`). No new buckets, endpoints or proto fields; the facts replicate and back up like any other meta.
- **mddb-cli drives a language server headlessly (CODE-009).** The internal package behind `autoindex --semantic` starts gopls (Go), basedpyright or pyrefly (Python), and phpactor or PHPantom (PHP) over stdio on the checkout. It collects definitions, references and implementations as semantic code facts. It refuses to return any facts when the server did not load the workspace: a wrong Go toolchain on `PATH` makes gopls answer with errors or partial results rather than fail. On this repository's server (1332 Go files) a run takes about two minutes and finds 18 210 definitions and 192 implementations; gopls peaks at 4–6 GB of memory.
- **`mddb-cli autoindex --semantic` sends language-server facts with the documents (CODE-011).** The flag runs gopls (Go), basedpyright or else pyrefly (Python), and phpactor or else PHPantom (PHP) over the checkout, one language after another. It sends where each symbol is defined, referenced and implemented as the meta keys above. On its own the flag means `auto`: every language in the tree that the server accepts facts for and that has a language server installed; a missing or failing server is a warning, and those files keep the heuristics. `--semantic=go,python` makes the listed languages required: a missing server, an mddbd older than 2.19.3 or a failing server stops the run before anything is written. `MDDB_LSP_GO`, `MDDB_LSP_PYTHON` and `MDDB_LSP_PHP` replace the server commands. `--semantic-timeout` (default 20m), `--semantic-concurrency` (4) and `--semantic-memory-mb` tune the run, and `--dry-run` runs the servers and only reports. A second run sends only documents whose content or facts changed. It finds them with one facet request over `symIndex`, and facts that changed under unchanged content are written with a meta-only update that re-embeds nothing. The report gives, per language, the server and version, files, definitions, references, implementations, skipped requests, time and peak memory (`--json`: `semantic`). On mddbd's own Go code the first run took about two and a half minutes (1343 files, 18 272 definitions, 192 implementations, gopls at 4–5.5 GB); a second run with nothing changed sent nothing. Python prefers basedpyright, because pyrefly 1.4.1 finds no class implementations. `mddb-cli diagnose` lists the language servers it finds, with their versions. Without `--semantic`, autoindex behaves and prints exactly as in 2.19.2. The flag is not offered over MCP.
- **`code_symbol` answers from semantic facts, with a new `implementations` relation (CODE-012).** In collections indexed with `autoindex --semantic`, `GET/POST /v1/symbol`, MCP `code_symbol`, GraphQL `codeSymbol` and gRPC `CodeSymbol` answer from the language server's facts. They no longer rely only on name matching. Names may be qualified (`Conn.Close`), and a new `path` picks one definition. A name with several definitions returns `ambiguous: true` and `candidates` (path, qualified name, kind). References, callers and callees are grouped per definition (`target` on each passage; definitions also carry `container`), so two `Close` methods on two types no longer share one list. `implementations` lists the types that implement an interface, for Go, Python and PHP. `precision` (`semantic`, `mixed` or `heuristic`) and `semanticSource` (e.g. `gopls/0.24.0`) say where the answer came from. `retrievalMode: graph` accepts `graphKinds: implementations` and expands callers, callees and tests from facts. In passage results, the definition a passage belongs to is named by its qualified name. The panel's Code Symbols page shows the precision, an Implementations option, a definition-file field and a picker for ambiguous names. The Go client gains `CodeSymbol`. Collections without facts answer exactly as before: every new field is omitted from their responses. gRPC adds fields only: `CodeSymbolRequest.path` (6), `CodeSymbolResponse` 12–16, `Passage` 14–15 and the message `SymbolCandidate`.
- **Measured: `code_symbol` from language-server facts (CODE-013).** On 50 random Go symbols in mddbd's own code, references from `autoindex --semantic` were 100% correct, with 93.5% recall. Name matching scored 38.5% and 88.8%; the remaining recall is the 200-per-relation limit. For methods with shared names, such as `Close`, correctness went from 4.4% to 100%. Interface implementations were right for all 50 symbols, against 40. Python and PHP reached 100% on both, on small corpora. The cost on 1,349 Go files: about 2.5 minutes of gopls at 3.3–5.3 GB, 55–65 MB more on disk, and a median of 1.2 KB of facts per document (p99 9.2 KB). Search answers are unchanged. The method and the commands to repeat it are in `docs/BENCHMARK.md`, and the tool in `tools/bench/codesymbol`. The new guide `docs/CODE-INTELLIGENCE.md` covers both levels of precision, the language servers, how to read an answer, and troubleshooting.

### Fixed

- **`MDDB_EMBEDDING_AUTODETECT=false` (also `no`, `off`) disables the startup probe for a local Ollama.** Only `0` did before.

## [2.19.2] - 2026-11-14

### Security

- **minimatch 11.0.8 in the GitHub Action, the Grafana data source and the Chrome extension** (GHSA-g3hv-75wg-m249, denial of service through glob-part amplification; Dependabot alerts 170–172). An npm override lifts every copy in the vulnerable range. One copy stays on 10.x: `@actions/glob` 0.7.0, the newest release, calls `minimatch.matchOne`, which minimatch 11 removed. Its patterns come from the workflow that uses the action, not from outside input. The three integrations now install with npm 11 (Node 24 or newer), which their `engines` already required: npm 10 misreads the range-keyed override, so CI no longer tests them on Node 22.
- **Go:** `golang.org/x/crypto` 0.59.0, `x/sys` 0.50.0, `x/text` 0.44.0, `x/sync` 0.25.0 and `klauspost/compress` 1.20.4 in mddbd; `spf13/pflag` 1.1.0 and the Go client 2.19.1 in mddb-cli. govulncheck reports no reachable vulnerability.
- **mddb-chat:** 122 crates raised to their newest compatible versions, among them `aws-lc-rs` 1.19.0 / `aws-lc-sys` 0.47.0 under rustls. `cargo audit` is clean.
- **Images:** the panel and the chat widget build on `node:26.13-alpine3.24`.

### Added

- **An external MCP server can be told which signed-in user a chat call is for (#414).** Until now mddbd called every server of a scenario with one static credential, so a server whose tools answer about the user's own account (orders, invoices, tickets) could not tell users apart. A server can now set `forwardIdentity: {"secretRef", "header", "ttlSeconds"}`, which is off by default. Each call made for a signed-in chat user then carries, next to the server's credential, a token signed by mddbd for that user: `v1.<payload>.<HMAC-SHA256>` with `aud: "mcp"`, `sub`, scenario, server, `iat` and `exp`, valid for at most 300 seconds (default 120), in `X-MDDB-Chat-Identity` unless another header is set. The signing key is a sealed MCP secret of its own, at least 32 bytes, and a scenario that names the server's credential as the key is refused. `sub` comes only from the verified join token: mddb-chat offers such a server's tools to signed-in sessions only and passes their `sub` in the new `CallChatMcpTool.sub` field (REST `sub`). A tool argument named `sub` changes nothing. mddbd refuses a call without `sub` (`FAILED_PRECONDITION`, REST `403`) before contacting the server. It also requires the caller to have write access to the chat collection, so a user who can only read the scenario cannot name another user. mddbd and mddb-chat log `sub`, scenario, server and tool, and never log the token, the key or the arguments. The panel has a "Forward the user's identity" switch with the key, header and lifetime on each server. docs/API.md documents the token, the order to verify it in and a test vector under "The MCP identity token". Servers without the setting behave exactly as before.
- **mddb-chat stops an answer that has fallen into a repetition loop (#413).** Small models behind Ollama sometimes repeat the same lines until `max_tokens` runs out, and the visitor watched the same paragraph again and again. A new `[llm.loop_guard]` — on by default with conservative values (`ngram = 64` characters, `window = 256`, `ratio = 0.8`, `min_output = 200`, `unit = "chars"` or `"words"`) — keeps a rolling hash of the answer and declares a loop once at least 80% of the last 256 characters repeat what the answer already said. The answer is kept up to where the repetition began, ends with `[Response stopped: repetition detected]`, and the turn finishes normally; a streamed answer's request is cancelled at that point, so the model stops generating and nothing more is charged. Fenced code blocks and Markdown table rows are never counted, and regression fixtures (repeated config lines, a table of identical rows, lists with shared prefixes, prose) prove they are not cut. Each stop is logged (session, scenario, round, position, ratio — never the text), counted at the new `GET /metrics` as `mddb_chat_loop_guard_triggered_total{scenario}`, sent as the opt-in webhook event `message.loop_stopped`, and stored as `loopStopped` on the answer, which the panel's Chat log marks *loop stopped*. A scenario stored in mddbd overrides the guard field by field with `llm.loopGuard` (REST, gRPC `ChatLLMProto.loop_guard`, MCP, and the panel's scenario editor); the CSV export of the log gains a `loopStopped` column. No automatic retry with other settings; `extra_body` penalties remain a complementary measure.

### Fixed

- **An embedding configuration created in the panel no longer mixes two providers (#415).** The form opened as OpenAI with `text-embedding-3-small` and 1536 dimensions. Switching to Ollama filled in `http://localhost:11434` but kept the OpenAI model and dimensions, so the saved configuration sent every query to an Ollama server that does not have that model. Changing the provider now replaces the model, dimensions and API URL with the new provider's defaults, and keeps values the user typed. The Ollama URL field also says that `localhost` is wrong when mddbd runs in a container.
- **`/v1/vector-stats`, the gRPC `VectorStats` and the MCP vector stats report the provider's name (#415).** `provider` repeated the model name, so the panel showed "Text-Embedding-3-Small" as the provider of a configuration that called Ollama. It is now `openai`, `ollama`, `cohere`, `voyage` or `lexical`. The startup log line had the same mistake. *Import Current Config* on the Embedding Models page used this field as the provider and was refused by the server; it works again.
- **The panel's System menu group folds again.** The group of the page on screen ignored clicks on its header, and the panel opens on System Info, so System could not be folded. Every group now folds; reaching a page in a folded group from elsewhere unfolds that group, and a fold is kept across reloads.

## [2.19.1] - 2026-11-11

2.19.0 was tagged, but its release run failed before anything but the panel image was published: no binaries, packages, server image, snaps, Homebrew formula or MCP Registry entry. 2.19.1 is the first published release of everything listed under 2.19.0, plus the fixes below. If you pulled `tradik/mddb-panel:2.19.0`, it is the same code as 2.19.1.

### Security

- **The Airbyte destination's fallback document key is marked as not a security hash.** A record without a usable key field is named by a SHA-1 of its content; it now says `usedforsecurity=False`, which is what it is. The key stays the same, so a re-sync updates the documents written by earlier versions instead of duplicating them (a test pins the value). SonarCloud's quality gate on `main` failed on this line.

### Fixed

- **The release builds its .rpm packages again (#410).** GitHub's `ubuntu-latest` moved to Ubuntu 26.04, whose rpmbuild builds a `-debuginfo` package by default and stops on its empty file list, because the Go binaries are built without symbols. The release turns that package off.
- **The source Dockerfiles build for the platform asked for (#410).** `services/mddbd/Dockerfile` hard-coded `GOARCH=amd64`, so `docker buildx build --platform linux/arm64` produced an arm64 image with an amd64 binary inside. Both it and `services/mddb-cli/Dockerfile` now cross-compile on the build host for `TARGETOS`/`TARGETARCH` (no QEMU). The release images were not affected; they copy the binary built for each architecture.

### Changed

- **Dependencies:** lucide-react 1.70.0, zustand 5.1.0 and @tailwindcss/postcss 4.3.5 in the panel (#408).
- `scripts/check-go-version.sh` reads `FROM --platform=… golang:X` lines and ignores local agent worktrees under `.claude/`.

## [2.19.0] - 2026-11-11

### Security

- **`pulldown-cmark` 0.13.6 in mddb-chat** (RUSTSEC-2026-0433, high: quadratic parsing of nested image wikilinks). `cargo audit` on `main` had been red since 2026-11-09.

- **The access gate reads a JSON body whatever its Content-Type (#371).** The SEC-019 gate read the request body only when `Content-Type` named JSON, while the handlers decode JSON regardless. `curl -d '{…}'` sends `application/x-www-form-urlencoded`, so the gate saw no collection, required `"*"`, and refused a user who has permission on the collection the body names. Only `multipart/*` bodies (uploads, which authorize themselves) are now left to the handler. The gate was stricter than the handler, never looser.
- **mddb-chat: tools accept only the scenario's `allowed_collections` (#396).** `search_docs` and `get_document` took the collection the model named and used it as it was, so a prompt-injected or confused model could read any collection the service account can read. A collection outside the scenario's list (only the default collection when the list is empty) is now refused with an error returned to the model and logged at `warn`, and never reaches mddbd. The tool schema lists the allowed collections as an `enum`.
- **`rustix` 1.1.6 in mddb-chat** (RUSTSEC-2026-0486: xattr functions marked unwritten bytes as initialized; build-time only, via prost-build).
- **WordPress plugin development tools:** PHP_CodeSniffer 3.13.6, WPCS 3.4.1 and PHPCSUtils 1.2.3, past CVE-2026-67434, CVE-2026-45293 and CVE-2026-65954 (code execution through crafted files during a lint run; development only, nothing ships in the plugin).
- **Go 1.27.4** for every module, image and CI job (GO-2026-6859: an HTTP/1 server crash through a `MaxBytesReader` header race in `net/http`, reachable from mddbd and mddb-cli).
- **MCP secrets are never stored in plain text (MCP-005).** Credentials of external MCP servers are stored only sealed with the at-rest key. Without `MDDB_ENCRYPTION_KEY`, setting one is refused (REST 409 naming the variable, gRPC `FAILED_PRECONDITION`, an error from `chat_mcp_secret_put`). A stored value that is not sealed is refused rather than used. The secrets listing reports `encryptionReady`, and while it is false the panel's MCP secrets card disables its form and says which variable to set. Losing the key means setting the secrets again.

### Added

- **Panel tests for `App.jsx`, `Sidebar.jsx` and `DocumentViewer.jsx`** (they had none) and the per-file coverage gate in `vitest.config.js` rises from 97% to 98%; the five files the catch-up touched below that line are at 100%. 65 suites, 929 tests.
- **Panel: the server features of 2.18.2–2.19.0 it had not reached.**
  - New pages:
    - **Collection Aliases** (`/v1/aliases`): list, create or move, and delete.
    - **Retrieval Evaluation** (`/v1/eval`, `/v1/eval-queries`): the stored query set, and a run under fts/bm25, hybrid RRF, hybrid alpha and vector, with recall@k, nDCG@k, MRR, latency and tokens; the best nDCG is marked.
    - **Code Symbols** (`/v1/symbol`, `/v1/code-languages`): definitions, references, callers, callees, tests and siblings as path:line passages.
  - On the System page:
    - **Indexing status** (`/v1/indexing-status`): pending, failed and completed embeddings, images, and training collections; refreshes every 5 s until indexed.
    - **Storage** (`/v1/storage`): bytes per collection and category, buckets, and the space a compaction gives back. It runs on demand and can be cancelled.
  - Collection settings list the syncs and triggers acting on the collection (`GET /v1/automation?collection=`), with each one's last result and Run now.
  - The Vector page reindexes as a background job (`async: true`): optional force, progress, time left, final counts, a 409 for a reindex already running, and a recent-jobs table.
  - An image document (`meta.kind: image`) shows its picture from `/v1/image`.
  - Upload has an *Extract images* option and accepts every format `/v1/upload` converts: xlsx, ods, csv, tsv, pptx, odp, epub, eml, mbox and `.markdown` were missing.

- **MDDB in the official MCP Registry (MKT-001).** `server.json` at the repository root describes the server as `com.tradik/mddb` for registry.modelcontextprotocol.io: one OCI package, `docker.io/tradik/mddb:<version>`, served over stdio with `MDDB_MCP_STDIO=true`, run with `--network host` and a volume on `/app/data`, the same command as the README's MCP snippet. The release workflow's new `publish-mcp-registry` job runs after the Docker image is on Docker Hub: it downloads the pinned `mcp-publisher` (v1.8.9) and checks its Sigstore bundle with `cosign verify-blob`, validates `server.json`, checks that its version and image tag are the tag being released, logs in with the DNS proof for `tradik.com`, publishes and asserts that the registry serves the new version. Until the `mcp-registry` environment holds `MCP_DNS_PRIVATE_KEY`, the job validates and ends with a notice instead of failing the release. Both Dockerfiles and the release workflow label the server image `io.modelcontextprotocol.server.name="com.tradik/mddb"`, which the registry reads to verify that the entry owns the image. `server.json` is a release-version source: `scripts/bump-version.sh` rewrites its `version` and OCI identifier, `scripts/check-version.sh` compares them (17 sources). New guards in `services/mddbd/mcp_registry_doc_test.go`: the entry's name equals the label in both Dockerfiles and release.yml, its version equals `VERSION`, the identifier ends with the version, the description fits the registry's 100 characters and states the tool count from `.ssg.yaml`, and every environment variable it names is a setting the server reads.
- `glama.json` at the repository root names `spagu` as the maintainer, so that Glama's index can be claimed without a form (MKT-003).

- **Synced sources: run now, the sources of a collection, `mddb-cli sync` (#377, INT-022 follow-up).** `POST /v1/automation/{id}/run`, gRPC `RunAutomation` and MCP `run_automation` run a cron rule's sync or backup at once, through the code its schedule fires: logged, announced on the jobs SSE stream, firing `source.synced` / `backup.failed`, setting `lastRun`. The answer is 202 with the run's `jobId`, or 409 / `Aborted` while the previous run is still going. A disabled rule can be run. Global administrator only. `GET /v1/automation?collection=` (gRPC `ListAutomationRequest.collection`, MCP `list_automation` `collection`) lists the rules acting on a collection; every sync and backup carries `lastResult` (status, added/updated/unchanged/deleted/failed, error, duration) from the automation log, never stored, with the S3 secret masked. New `mddb-cli sync create|list [--collection]|run|delete`. The panel's automation rules have a Run now button and show each sync or backup's last result. `test_automation` stays a read-only dry run.

- **Corpus packs over MCP and gRPC (#378, AGT-005 follow-up).** MCP tools in the `admin` toolset: `corpus_list` (read-only, the caller's tenant), `corpus_install` (admin; the server downloads a `.mddbpack` from an `https://` URL through its SSRF guard, a redirect may not leave TLS, capped at `MDDB_CORPUS_MAX_BYTES`, an optional `sha256` checked before anything is installed) and `corpus_remove` (admin, destructive; `MDDB_MCP_CONFIRM_DESTRUCTIVE` asks for the pack's name). gRPC: `ListCorpusPacks`, `InstallCorpusPack` (a client stream of the pack, or an https URL in the first message), `RemoveCorpusPack`, `BuildCorpusPack` (a server stream of 1 MiB chunks). Permissions as `/v1/corpus/*`; REST, MCP and gRPC share one implementation. There is no MCP build tool: a pack is a file a tool answer cannot carry. The server now has 97 built-in MCP tools (93 in 2.18.10).

- `make sonar-local`: the SonarCloud scan and quality gate from this machine before a push (Docker, `SONAR_TOKEN`).
- **mddb-chat: `[mddb] result_max_chars`** sets how many characters of each search result the model sees (default `800`, as before; `0` = the whole chunk) (#398).
- **mddb-chat: webhook events `message`, `answer` and `feedback` (#399)**, opt-in per `[[webhooks]]` entry, with the same envelope and HMAC signature as the session events. `message` carries the sanitized question; `answer` the final text, provider, model, token usage, the tools called (name and collection), latency and the id of the question it answers; `feedback` the rating and the message id it rates. The WebSocket `done` frame now carries `message_id`, and `feedback` accepts an optional `message_id`; older clients are unaffected. A webhook entry without `events` receives `session.start`, `session.end` and `queue.full`, as before, and an unknown event name is reported at startup.
- **Chat scenarios stored in mddbd (#403).** An assistant's prompt, guardrails, off-topic behaviour, allowed collections, skill names, style, LLM parameters and limits are objects under `/v1/chat/scenarios` (list, get, create or replace, delete), with `GET /v1/chat/scenarios/{name}/prompt` for the composed system prompt and `GET /v1/chat/scenarios/version` for a counter that grows on every change and survives restarts. Writes need a global administrator; reading a scenario needs read permission on its collections. Scenarios are in backups and replicate through the binlog. Precedence: per-request value > scenario > MDDB default. The same over gRPC (`ListChatScenarios`, `GetChatScenario`, `PutChatScenario`, `DeleteChatScenario`, `GetChatScenarioPrompt`) and MCP (`chat_scenario_list`, `chat_scenario_get`, `chat_scenario_put`, `chat_scenario_delete` in the `admin` toolset; delete is gated by `MDDB_MCP_CONFIRM_DESTRUCTIVE`). A test writes one scenario over all three and compares.
- **Panel: a Chat page** in the Administration menu: scenario list, editor for every field, the composed prompt as the server builds it, and a "Try it" placeholder until the chat service is connected (#403).
- **mddb-chat: `[llm] extra_body` (#400).** A TOML table merged into every OpenAI-compatible request, e.g. `extra_body = { reasoning_effort = "none" }` for thinking models behind Ollama, which otherwise spend `max_tokens` on reasoning and answer with nothing. The request's own fields win. A reasoning-only answer is explained in the debug log; reasoning is never shown to the visitor.
- **Persistent per-user chat conversations in mddbd (#405).** A host API under `/v1/chat/conversations`: create, list (newest first, cursor), read with the last N messages, append, end, delete, delete everything of one user and export everything of one user (GDPR). Every call names the `sub` of the host's signed join token, and another user's conversation answers 404, never 403. Messages keep role, content, tool calls, model, provider and token usage. Conversations live in a system collection `chat_conversations` (`<tenant>/chat_conversations` for a tenant), are not embedded, full-text indexed or sent to webhooks, and a key with read/write on that one collection is a chat host and nothing else. Retention is per conversation (`retentionDays`, default `MDDB_CHAT_RETENTION_DAYS` = 30), refreshed on every write and enforced by the TTL reaper. The same over gRPC (`CreateChatConversation`, `ListChatConversations`, `GetChatConversation`, `AppendChatMessages`, `EndChatConversation`, `DeleteChatConversation`, `DeleteChatConversationsForUser`, and `ExportChatConversations` as a stream), and read-only over MCP (`chat_conversation_list`, `chat_conversation_get`). The server now has 103 built-in MCP tools and 99 RPCs. `docs/API.md` specifies the join token a host signs and mddb-chat verifies (`v1.<payload>.<HMAC-SHA256>`), with a test vector.
- **mddb-chat loads chat scenarios from mddbd and hot-reloads them (#403).** Once connected it reads every scenario and its server-composed prompt, then checks the store's version every `[scenarios_source] poll_seconds` (default 10, `0` = never read scenarios from mddbd) and reloads when it changes, without a restart or a dropped session; an open session gets an edit at its next message. A reload is all or nothing. A scenario stored in mddbd wins over the TOML one of the same name; the TOML `[scenarios.*]` serve every other name, and every name until mddbd is reached or when mddbd is older than 2.19.0. A stored scenario with `enabled: false` is refused at join and does not fall back. Every stored field applies: the composed prompt, `allowedCollections` through the tool policy, `llm.model`/`temperature`/`maxTokens`, `extraBody` merged over `[llm] extra_body`, `maxTurns`, `tokenBudgetPerSession` and a per-session `rateLimit.messagesPerMinute`. `/health` reports `scenarios_source` and `scenarios_version`, and `/config` lists the scenarios of both sources.
- **Panel: every administrative feature of the server is reachable.** An audit of `docs/openapi.yaml` against the panel found 24 endpoints it never called and 13 client methods no screen used. New pages and tools:
  - **Agent Memory**: sessions, history, add a message, summarize and recall (`/v1/memory/*`).
  - **Collection Schemas**: list, JSON editor with inline parse errors, delete, and validating a document (`/v1/schema/*`, `/v1/validate`).
  - **Import**: from a URL, a Wikipedia dump, or JSON/NDJSON documents at once (`/v1/add-batch`) or as background jobs with progress and cancel (`/v1/bulk-ingest-job*`).
  - **Duplicates**: exact, similar and minhash groups; each document opens in the viewer or is deleted after a confirmation (`/v1/find-duplicates`).
  - **My Account**: the signed-in identity in the header (`/v1/auth/me`) and personal API keys, created with the secret shown once, listed and revoked (`/v1/auth/api-key*`).
  - Document list: a checkbox per document with **Delete selected** (`/v1/delete-batch`) and per-value **Facets** of metadata keys (`/v1/aggregate`).
  - Document viewer: **expiry (TTL)** and **zero-shot classification**.
  - System page: collection **checksum**, **export** (NDJSON or ZIP), **truncate revisions**, **back up now** and **restore**.
  - **Code graph** under Code Symbols; **area search, geohash and index rebuild** in Geo Search; **Document Events** in Temporal Analytics; **Clean up text** in the Spell Checker.
- **Chat skills (#404).** Reusable `SKILL.md` instruction blocks stored in mddbd (`/v1/chat/skills`) and attached to scenarios by name in a chosen order. The composed prompt places them after the operator prompt, guardrails and off-topic clause, under a line saying the guardrails take precedence, so a skill cannot override a guardrail. Every change makes a new version and the last 10 are kept; a skill change bumps the scenario version, so mddb-chat reloads. Admin only, reads included. A skill is imported from an https URL as a preview first (SSRF-guarded, the full text shown, a GitHub URL pinned to a commit), saved by a separate put that keeps its source, and fetched again only through an explicit `update`, which also previews and saves only with `confirm` checked against the previewed sha256. `used-by` lists the scenarios, and deleting a skill in use is refused with 409. The prompt preview returns `bytes`, `approxTokens`, `warning` and `missingSkills`; new limits `MDDB_CHAT_SKILL_MAX_BYTES` (32768) and `MDDB_CHAT_PROMPT_MAX_BYTES` (131072), and a scenario over the prompt cap is refused with 400. The same over gRPC (`ListChatSkills`, `GetChatSkill`, `PutChatSkill`, `DeleteChatSkill`, `ImportChatSkill`, `UpdateChatSkill`, `GetChatSkillUsedBy`) and MCP (`chat_skill_list`, `chat_skill_get`, `chat_skill_put`, `chat_skill_delete`, the last behind the destructive-action confirmation). 107 MCP tools, 106 RPCs. In the panel the Chat page has a Skills tab (list, editor, import, update with a line diff, used by, earlier versions, delete), the scenario editor picks skills in order, and the preview shows the prompt's size.
- **mddb-chat: signed-in users with conversations stored in mddbd (#405).** A host signs a short-lived join token (`[identity] secret` or `MDDB_CHAT_IDENTITY_SECRET`, at least 32 bytes; `[identity] required` refuses unsigned joins). With a valid token the user's conversation is stored in mddbd and resumed with its last `max_history_length` messages on a new socket, another pod or after a restart; restored assistant turns reach the model as untrusted context. `join` gains `token`, `conversation_id` and `new_conversation`; the `session` frame gains `conversation_id`; a `history` frame replays the restored messages; `list_conversations` and `delete_conversations {confirm}` are new. A scenario's `retention_days` sets how long a conversation is kept. Anonymous joins are unchanged. This supersedes the request for history on join (#395).
- **mddb-chat-widget:** `window.MDDB_CHAT_CONFIG.identityToken` is sent in `join`, read again at every join so the host can refresh it, and a rating carries the answer's `message_id`.
- **Features: optional modules can be switched off (GO-049).** An administrator switches chat, geo, temporal, spell, curation, automation, memory, codeIntel, eval, corpus, classify, duplicates and images on or off on the panel's new Features page, `PUT /v1/features/{name}`, gRPC `SetFeature` or MCP `feature_set`. A disabled module's REST routes answer `404 {"error":"feature disabled","feature":…}`, its RPCs `FAILED_PRECONDITION`, its MCP tools leave `tools/list` and are refused, its GraphQL fields fail, and its pages leave the panel's menu (a direct visit shows a notice with a link to Features). The data stays, and switching it back needs no migration. Background engines (automation crons, temporal event recording) keep running; only the interfaces are gated. Everything is on by default except the new `chatExternalMcp`, so a server where nothing was switched behaves as before. `MDDB_FEATURES_FORCE_OFF=geo,chat` keeps modules off whatever the panel says; they show as locked and a change answers 409. Switches are stored with a version counter, replicated and backed up. mddb-chat follows the `chat` switch: while it is off, `join` is refused and `/health` shows `chat_enabled: false`. 109 MCP tools, 108 RPCs.
- **External knowledge over MCP in chat scenarios (MCP-005).** A scenario may name external MCP servers (`mcpServers`: `name`, `url` (https), `enabled`, `secretRef`, `allowedTools`, `timeoutMs` 8000, `resultMaxChars` 4000) whose read-only tools the assistant can call next to its collections. Saving connects to each server (`initialize`, `tools/list`) and refuses, naming the tool, any allowed tool without `readOnlyHint: true`, with `destructiveHint: true`, or not offered; an unreachable server refuses the save unless it is disabled. Connections are https only, through the SSRF guard. Five switches must all be on: the `chat` feature, the scenario, the `chatExternalMcp` feature (off by default), the server and the tool; the prompt preview reports each server's state and the reason a tool is inactive. `POST /v1/chat/mcp/inspect` (admin) lists a server's tools with their annotations. mddb-chat calls a tool through `POST /v1/chat/mcp/call`, where mddbd checks every switch and the read-only annotation again, attaches the credential and cuts the result; an upstream failure comes back as `isError` so the turn goes on. When a server is active the composed prompt ends with a clause marking its results as untrusted data. Credentials are write-only (`/v1/chat/mcp-secrets`): never returned by any API, redacted in errors, sealed with `MDDB_ENCRYPTION_KEY` (required, see Security), and a secret in use cannot be deleted. gRPC `InspectChatMcpServer`, `CallChatMcpTool`, `ListChatMcpSecrets`, `PutChatMcpSecret`, `DeleteChatMcpSecret`; MCP `chat_mcp_secret_list`, `chat_mcp_secret_put`, `chat_mcp_secret_delete`. The panel's scenario editor has an "External knowledge (MCP)" section with Test connection, and the Chat page an "MCP secrets" card. 112 MCP tools, 113 RPCs.
- **mddb-chat offers a scenario's external MCP tools (MCP-005).** Each turn offers the scenario's active tools as `mcp__<server>__<tool>` (from the prompt preview, falling back to the last reload), refuses locally any tool the turn did not offer, and offers none while `chat` or `chatExternalMcp` is off. Calls go only through mddbd's `CallChatMcpTool`, so mddb-chat never sees a credential. Results reach the model framed as third-party data (`<external-data>`, a closing marker inside escaped) and cut to `resultMaxChars` on a character boundary; a refusal or failure becomes one short line and the turn continues. The `answer` webhook lists an external call as `{"name","server"}`; built-in calls are unchanged. Tool descriptions and argument schemas are not stored by mddbd, so the model sees a generic description and a free-form arguments object.
- **Chat conversation log and answer feedback (#406).** A scenario's new `logging {enabled, retentionDays, redact}` (off by default, redaction on) makes mddb-chat record every turn, anonymous sessions included: the question, the answer, the tools called with their queries, result keys and scores, the model, latency, tokens and the outcome (`answered`, `noResults`, `refused`, `error`). Before storage mddbd replaces e-mail addresses, Bearer/Basic credentials, JWTs, common API-key formats, `token=`/`password=` values and card-like digit runs with `[redacted]`. A 👍/👎 with an optional comment (up to 2000 characters) is stored with the answer it rates (`POST /v1/chat/conversations/{id}/feedback`, gRPC `RateChatMessage`); mddb-chat names the answer by the `done` frame's `message_id`, and the widget offers a comment box after a thumbs-down. Global administrators review the log with `GET /v1/chat/log` (filters: scenario, dates, rating, outcome), export it as CSV or JSON (`/v1/chat/log/export`, streamed, guarded against spreadsheet formula injection), and see the **docs gaps** — questions whose searches found nothing or scored below `MDDB_CHAT_GAP_SCORE` (default 0.3), grouped and counted — at `/v1/chat/gaps`. gRPC `ListChatLog`, `ListChatGaps`; MCP `chat_log_list`, `chat_gaps`. The panel's Chat page has a Log tab with filters, expandable turns, export and Docs gaps, and the scenario editor has the logging fields with a privacy note. A stored tool call names its external MCP server in `toolCalls[].server`. 114 MCP tools, 116 RPCs.
- **Features: six more switchable modules (GO-049).** `webhooks`, `schemas` (schema endpoints and `/v1/validate`), `aliases`, `crossSearch`, `searchTuning` (Search Advisor, Vector Space) and `ftsTuning` (synonyms, stop words), on by default. A switch hides a module's management on REST, gRPC, MCP and GraphQL; what is already stored keeps working — registered webhooks are delivered, stored schemas are checked on write, existing aliases resolve, stored synonyms and stop words apply. To stop one from applying, delete it while its module is on. `MDDB_FEATURES_FORCE_OFF` accepts the new names.
- **Panel: the Features page in categories, with Turn on all / Turn off all.** Modules sit under the menu's headings (Search, Data, Chat, Integrations). The bulk buttons work for every module or one category, ask first, name what changes and what is skipped because the operator forced it off, and switch in dependency order.
- **Panel: a grouped, searchable menu.** The sidebar is split into six collapsible groups — Search, Data, Chat, Integrations, Security, System — remembered in the browser. "Search the menu" filters pages by name, ignoring case and accents; the open page's group stays open and empty groups are hidden.

### Changed

- **Licence: the product moves from BSD-3-Clause to the Business Source License 1.1; the libraries stay BSD-3-Clause (LIC-001).** The server `mddbd`, `mddb-cli`, the web panel, the chat service, the scripts, the tests and the documentation are under BUSL-1.1 (`LICENSE`): production use inside your own organisation is allowed by the Additional Use Grant, modification and redistribution too; offering MDDB itself to third parties on a hosted or embedded basis as a paid, competing product needs a commercial licence from Tradik Limited. Each version becomes Apache-2.0 four years after it is published. `clients/`, `integrations/`, `proto/`, `services/php-extension`, `services/python-extension` and `services/mddb-chat-widget` keep the BSD 3-Clause License under their own `LICENSE` files, so a client generated from the `.proto` or vendored from `clients/` carries no restriction. The map, the FAQ and the contact for commercial licences are in `LICENSING.md`; `services/mddbd/license_map_doc_test.go` checks that every package manifest, the Debian and RPM metadata, the Homebrew formulas and the OCI image labels declare the licence of their directory. `CONTRIBUTING.md` states the terms a contribution to the BUSL directories is accepted under. Releases up to and including 2.18.10 were published under BSD-3-Clause and stay so.

- **`mddb-cli add` and `mddb-cli autoindex` read Markdown frontmatter (#373)**, like `/v1/upload` and the folder loader: the keys become meta and the body is stored without the block. `add` merges `-m` over the frontmatter; `autoindex` sends `.md`, `.markdown` and `.mdx` files with `extractFrontmatter`, so the server reads them once with the same parser, and the file meta (`path`, `kind`, ...) wins. `--no-frontmatter` on both stores files as they are. The CLI carries a byte-identical copy of the server's parser, kept in step by a test and by shared fixtures in `testdata/frontmatter/cases.json`. A Markdown file with frontmatter is rewritten once on the next `autoindex` run, as its stored body changes.

- Cognitive-complexity backlog split into named helpers, behaviour unchanged (#379): `handleHybridSearch` 77→11, `handleMemorySessionsList` 53→3, `pptxParagraphs` 35→5, `runFTSSearch` 35→5, `DirectClient.SetCollectionConfig` 28→8, `toolIngest` 27→7, gRPC `ListRevisions` 24→6, `parseESAggs` 21→5, and `triggers` in `scripts/sonar-scan-owner.py`; every new helper is ≤13. REST, gRPC and MCP read revision history through one function instead of three copies.
- **mddb-chat: `session.end` fires when a session ends, not when its socket closes (#402).** Webhook consumers that treated it as "disconnected" now get it on `end` and on TTL expiry only. `/health` counts attached sessions in `active_sessions`, adds `detached_sessions` and `mddb_connected`, and answers 503 with `status: "starting"` until mddbd is connected, so a container is unhealthy until then.
- **mddb-chat handles SIGTERM and Ctrl-C** by shutting down cleanly.
- **A chat message id the client sends is kept** when it matches `[A-Za-z0-9_-]{1,64}`, instead of always being replaced, so a rating can name the answer by the id the visitor saw.
- **Dependencies (the open Dependabot pull requests, cherry-picked):** Go — gRPC 1.85.0, quic-go 0.65.0, gqlgen 0.17.98, gqlparser 2.5.64, goccy/go-json 0.12.0; npm minor and patch updates in the panel, the chat widget, the Chrome extension, the GitHub Action (its `dist/` rebuilt) and the Grafana data source; the WordPress plugin's tests move to PHPUnit 13.
- **WordPress plugin:** static analysis on PHPStan 2.3 with `szepeviktor/phpstan-wordpress` 2.0, still at level 5 with no baseline; its three new findings are fixed in code. The tests accept PHPUnit 11.5, 12.5 or 13.4, whichever the PHP version installs, so the plugin is still tested from PHP 8.2; the error-logging tests now check the logged line.

### Deprecated

- **`not_found` in `/v1/delete-batch` and in the MCP `delete_batch` and `update_batch` answers.** Use `notFound`, added in 2.19.0 so the field is camelCase like the rest of the API. The alias stays for backward compatibility and will be removed in a later minor release. The Go client reads either.

### Fixed

- **Panel upload stored frontmatter lists wrong.** The upload dialog parsed Markdown frontmatter itself, line by line: `tags: [a, b]` became `["[a", "b]"]`, a block list (`tags:` then `- a`) was lost, and a value holding a comma was split. Markdown now goes to `/v1/upload` like every other format, so the server's parser reads it (the one `/v1/ingest`, `mddb-cli` and the folder loader use). A Markdown file keeps the key earlier panels gave it (its name without `.md`), so uploading it again replaces the same document.

- **`scripts/load-md-folder.sh` kept only the first item of a frontmatter list (#372)**: `tags: database, markdown, golang` became `tags=[database]`. The loader no longer parses frontmatter in shell: it stores each file with `mddb-cli add -f`, which reads it, so comma, `[flow]` and `- item` block lists arrive whole. `-s/--server` now reaches the CLI (exported as `MDDB_SERVER`); before, it was only printed. The loader stops with an error on an mddb-cli older than 2.19.0, which would store the block as text. The loader's `source`, `filename` and `-m` meta now win over a frontmatter key of the same name. New test: `make test-load-md-folder`.
- **Frontmatter lists in `/v1/upload`, `/v1/ingest` (`extractFrontmatter`), import-url, MCP upload and sync**: a flow list `tags: [a, b]` was stored as `["[a", "b]"]` and a block list (`tags:` then `- a` lines) was dropped; both are now lists. Quotes are stripped per item, empty items are dropped, and a `- key: value` item (a list of maps, which flat meta cannot hold) is not stored.
- **`mddb-cli self-update` on Windows (#374)**: releases carry no Windows archives, so the command (with `--check` too) now stops at once with a non-zero exit and says to build from source with `make build-windows`, instead of looking for an archive that does not exist.

- Truncate is one function for REST, gRPC and the MCP direct client (#380). gRPC `Truncate` now writes its revision deletions to the binlog, so replicas trim too; a negative `keepRevs` keeps every revision instead of crashing the call; and a document that cannot be decoded fails the truncate, as REST always did. The MCP truncate also writes its deletions to the binlog, and a failed delete is reported instead of ignored.

- **Docs: no `tradik/mddb:cli` image** (#375). README listed a CLI image that no release builds (last pushed 2026-03-04). The row is gone; `mddb-cli` comes from the release archives (`.tar.gz`, `.deb`, `.rpm`), Homebrew (`brew install tradik/tap/mddb-cli`) or snap (`snap install mddb-cli`), or build it with `docker build -f services/mddb-cli/Dockerfile -t mddb-cli .` from the repository root.
- **Site: linux-arm64 `.deb` and `.rpm` on the download card** (#376). Every release published them; the card linked only amd64. `services/ssg-template/download.test.mjs` derives the asset names from release.yml and fails when a published package has no link or a link names no asset.
- **Gain counters: `Stop` reports a failed final write** (#381). A flush takes the pending counts and puts them back when the write fails; a `Stop` that ran during a ticker flush found nothing pending and returned nil. Flushes now run one at a time.
- `TestGain_FlusherAndWindow` waits for ticker flushes on a channel instead of sleeping, and `bulk_ingest_job.go` reaches 98% coverage from tests that call `Stop`, `process`, the status helpers and `fireCallback` directly, so its coverage no longer depends on goroutine timing (#381).

- The release Docker image creates `/data` as `Dockerfile` does (#211): `docker-compose.yml` on the published image started with a root-owned volume and could not open `/data/mddb.db`.
- Site: the download links pointed at `#` (a duplicate `href`); the binary quick start downloaded 2.11.4 and ran a path the archive does not contain; the from-source quick start ran `./bin/mddbd`, which `make build` does not write; the Compose quick start called `make docker-up`, which does not exist; the Docker quick start mounted the volume at `/data` while the image keeps data in `/app/data`; the MCP example set `MDDB_GRPC_ADDRESS` and `MDDB_REST_BASE_URL`, which the server does not read.
- Site: the inline chat widget connected every visitor to their own `localhost:11030` and stayed on "Connecting..."; it now starts only when the page is served locally.
- docs/DOCKER_HUB.md backup and restore passed `cp` to mddbd; they use `--entrypoint cp`.
- **mddb-chat panicked when a search result was cut inside a multi-byte character (#397).** Results were cut at byte 800; Polish, German, emoji or box-drawing text at that position ended the answer with "byte index 800 is not a char boundary". Results and documents are cut on a character boundary and end with `…`.
- **mddb-chat search results lost their code (#398).** Markdown was stripped from the whole result, so fenced blocks, inline code and keys such as `search_top_k` reached the model flattened, and small models invented commands. Markdown is now stripped only from prose; fenced and inline code pass through as written, a cut inside a fence closes it, and a chunk that fits the limit arrives whole.
- **mddb-chat: `resume` never worked (#402).** A closed WebSocket removed the session, so a reconnect after any network blip lost the conversation. The session is now detached: it keeps its history, frees its seat for the queue, and is removed only by `end` or after `session_ttl_minutes` of inactivity. `resume` reattaches it, is rate limited, and refuses a session another live socket holds; when every seat is taken it is refused and the session is kept.
- **mddb-chat exited at startup when mddbd was not reachable yet (#401)**, which crash-looped the pod next to a starting mddbd. It now opens its port at once and retries the gRPC connect and login in the background with exponential backoff, capped at the new `[mddb] connect_retry_max_seconds` (default 30; `0` = fail at once, as before). A message sent before the connection gets "the knowledge base is not connected yet".
- **Panel: Geo Search listed collections as `0`, `1`, … instead of their names**, and its fields had no labels.
- **Panel: collection export never worked.** The client parsed the NDJSON or ZIP answer as JSON; it now downloads the file.
- **mddb-chat logged in to mddbd at the wrong port** whenever `grpc_addr` did not use 11024: the login URL was made by replacing the text "11024" with "11023". The login URL is now `[mddb] http_url`; it is still derived when the gRPC port is exactly 11024, and any other port with credentials stops startup with an error naming the key.
- **`/v1/find-duplicates`: every document in a group carries `lang`** (REST, gRPC and MCP), so the panel no longer parses it out of `docId`. `minhashGroups`, `minhashPairs` and the `minhash` mode are now documented.
- **`/v1/memory/sessions` and MCP `memory_list_sessions` return the session's `title`.** Create never stored it; sessions created before 2.19.0 show the title from their body.
- **`/v1/memory/history` and MCP `memory_session_history` keep the order of messages written in the same second.** They are ordered by creation time to the nanosecond, then by id; older messages keep their order.
- **Switched-off temporal and spell routes answered plain text.** With `MDDB_TEMPORAL` or `MDDB_SPELL` off they now answer 404 `{"error":"feature disabled","feature":"temporal"|"spell"}`, like a module switched off on the Features page; the documented 400 "temporal not available" was wrong. A missing bulk ingest job and a wrong method on it also answer JSON.
- **`/v1/bulk-ingest-jobs` answers `"jobs": []`** instead of `null` when there are none.
- **`/v1/export` names the file** with `Content-Disposition: attachment; filename="<collection>.ndjson|.zip"`, exposed through CORS.
- **`/v1/code-graph` with `direction=both` listed each edge twice** at depth above 1. Each edge is now listed once, with the direction found nearest the root (REST, gRPC, MCP).

### Documentation

- **One description for every catalogue (MKT-005).** `docs/LISTING.md` is the source of the texts MDDB is listed with: the one-liner (under 100 characters, the registry's limit), the long description, a variant without numbers for lists nobody refreshes, the categories (Knowledge & Memory, Databases, Search), the production proof in the README's wording for daemonports.org, a link to the README's install snippet instead of a copy, and a table of where the text has been pasted, when and by whom. `server.json`'s description and `docs/DOCKER_HUB_SHORT.txt` are the one-liner; `docs/DOCKER_HUB.md` opens with the long description. `TestMCPToolCountDocsInSync` and `TestNoStaleCountsAnywhereInDocs` now read `server.json`, `docs/LISTING.md` and `docs/DOCKER_HUB_SHORT.txt`; `TestSiteSizeClaimsInSync` reads the binary size in `docs/LISTING.md` and `docs/DOCKER_HUB.md`.
- `docs/MCP.md`, "MDDB in the MCP Registry": the entry's name, how a host installs from the registry, that the entry is refreshed with every tag, and how the owner sets the DNS TXT record on the apex of `tradik.com` and the `MCP_DNS_PRIVATE_KEY` environment secret. `docs/DOCKER.md` explains the image label.
- `docs/DOCKER_HUB_UPDATE.md` and `docs/DOCKER_SETUP.md` say what the workflow does: the release pushes the image and does not write the Docker Hub description (the push token cannot), so the Hub is refreshed by hand from `docs/DOCKER_HUB.md` and `docs/DOCKER_HUB_SHORT.txt`; the optional step they describe now points at `release.yml`, not a `docker.yml` that does not exist.
- README: an "MCP Registry" badge beside the Docker Hub badges, and a three-line MCP quick start under the introduction that links to the existing "Connect to Claude / Cursor / Windsurf (MCP)" section and `docs/MCP.md`, so the MCP snippet is reachable from the first screen without a second copy of it.
- `.dockerignore` keeps `server.json` and `glama.json` out of image contexts; they are read from the repository.

- The site and docs state what the code has: 93 MCP tools (the site said 81), 8 vector index algorithms (SQ4 was missing) plus `auto`, 8 full-text modes, 17 stemming languages (Tamil was listed but is not registered), 20 upload formats, the lexical embedding provider, HTTP/3, SSE and the `/es` subset. Release binary ~32 MB, download ~12 MB, Docker image ~43 MB compressed (were ~26–28 MB and ~26–33 MB). The JSON-LD no longer lists Windows. "What's New" describes 2.18.10. The landing page mentions the Elasticsearch-compatible subset, corpus packs, synced sources, scheduled backups, quotas, trusted proxies/PROXY protocol and OpenTelemetry. Landing colours meet WCAG 2.2 AA.
- daemonports.org (site and README "Used by"): about 120,000 pages in one collection, public full-text search and autocomplete served by MDDB on FreeBSD with ZFS.
- Guards (`mcp_tool_count_doc_test.go`, `site_claims_doc_test.go`) fail when the MCP tool count, algorithm, language or format counts, or the stated sizes drift from the code or from `.ssg.yaml`.

- The REST spec (`docs/openapi.yaml`) passes Redocly's `recommended-strict` ruleset with no warnings (`make openapi-lint`, pinned `@redocly/cli` 2.72.1). Every operation has a camelCase, verb-first `operationId` (44 added, none renamed) and documents the 4xx it can really return, from shared responses (BadRequest, Unauthorized, Forbidden, NotFound, PayloadTooLarge, RateLimited, ServiceUnavailable, InsufficientStorage, and JSON-RPC variants for the MCP listener). Wrong examples fixed (`bm25B` and the field-weights object were swapped; collection code `role` showed a path list). `servers` defaults to `http://localhost:11023`. Search responses document `highlights`, `signals`/`signalBreakdown` and the `format: passages` response. The lint runs in the Tests workflow and before the docs site is published.
- `docs/openapi.yaml` has real 200 response schemas for geo-search, geo-within, geo-reindex, geo-stats, geo-encode and geo-decode; a test checks every field those handlers write against them.
- `docs/chat.md` "Widget Configuration" documents what the widget really reads: its `data-*` attributes and `window.MDDB_CHAT_CONFIG.identityToken`. The keys it listed before (`serverUrl`, `title`, `primaryColor`, …) were never read.

### Upgrading

- **Nothing changes in how MDDB runs.** Databases, configuration, API, MCP tools and clients from 2.18.x work unchanged; the Change Date and the Additional Use Grant are the only new facts. If you run MDDB for your own organisation, including its affiliates, you need to do nothing. If you sell MDDB to third parties as a hosted service or embedded in a paid product, or sell support for it that competes with Tradik Limited's, you need a commercial licence before upgrading to 2.19.0; 2.18.10 and earlier stay available under BSD-3-Clause. Package metadata now says `BUSL-1.1` for `mddbd`, `mddb-cli` and the panel (deb, rpm, snap store listings, Homebrew, Docker image labels) and `BSD-3-Clause` for every client library and integration, so a licence scanner that allow-lists only OSI licences will flag the server packages and pass the libraries.

- `mddb-cli autoindex` and `mddb-cli add` now read Markdown frontmatter (`--no-frontmatter` keeps the old behaviour). A Markdown file with frontmatter is rewritten once on the next `autoindex` run, as its stored body changes. `scripts/load-md-folder.sh` needs `mddb-cli` 2.19.0.
- gRPC `Truncate` behaves like REST: deletions reach replicas through the binlog, and a document that cannot be decoded fails the call.

## [2.18.10] - 2026-10-30

### Security

- Client IP is no longer taken from `X-Forwarded-For` / `X-Real-IP` sent by anyone (#366). A client could rotate the header to dodge the per-IP rate limit (HTTP, gRPC, MCP) and the SSE per-IP cap, and could record failed logins in the audit log under an IP of its choosing. Forwarding headers now count only when the connecting peer is listed in the new `MDDB_TRUSTED_PROXIES` (comma-separated IPs/CIDRs, empty = trust nobody). The chain is read right to left, skipping trusted proxies, and every value must parse as an IP address. HTTP and gRPC (`x-forwarded-for` / `x-real-ip` metadata) share one implementation.

- **Client IP behind any proxy (#366).** `MDDB_CLIENT_IP_HEADER` names the header a trusted proxy carries the client in: `X-Forwarded-For` (default, with the `X-Real-IP` fallback) and RFC 7239 `Forwarded` are chains read right to left past trusted proxies; any other name (`CF-Connecting-IP`, `X-Real-IP`, `True-Client-IP`, `X-Cluster-Client-Ip`, `Client-IP`) is one address and must be an IP. Every header counts only from a peer in `MDDB_TRUSTED_PROXIES`; gRPC reads the same name from its metadata.
- `MDDB_TRUSTED_PROXIES` containing `0.0.0.0/0` or `::/0` (which trusts every client again) logs a startup warning, and `MDDB_PRODUCTION=true` refuses to start with it.

- **One permission gate on every surface (SEC-019, high).** Each handler used to check permissions itself, and many never did. With auth on, a key or JWT limited to one collection, or to one tenant, could read and sometimes write other collections and other tenants' data through REST (`/v1/fts`, `add-batch`, `ingest`, `bulk-ingest-job(s)`, `vector-search`, `hybrid-search`, `vector-reindex`, `import-url`, `set-ttl`, `geo-*`, `fts-reindex`, `autocomplete`, `synonyms`, `stopwords`, `webhooks`, `schema/*`, `validate`, `memory/*`, `spell-*`), gRPC (synonyms, stopwords, `GeoStats`), every MCP tool and resource, and GraphQL `schema`, `schemas`, `stats` and `vectorStats`. Now every REST route, gRPC method, MCP tool and GraphQL root field has one rule in a table, applied before it runs. A request needs the permission on every collection it names, including each cross-search target and each collection a `role:` target expands to. An unclassified entry point is refused, and tests fail when a new one is added without a rule. `/debug/pprof/*` needs an admin. Behaviour with `MDDB_AUTH_ENABLED=false` is unchanged.
- **Admin on one collection no longer makes a global admin (SEC-020, high).** `IsAdmin` was true for a user with `admin` on any single collection, and that user's login and API-key tokens carried the global `admin` flag, which passes every permission check. Only `admin` on `"*"` is global now.

### Added

- **PROXY protocol v1/v2** (`MDDB_PROXY_PROTOCOL=on`) on the HTTP API, gRPC and MCP listeners, read below TLS: a trusted peer must send a header, an untrusted peer must not; `LOCAL` health-check headers are accepted; header reads are bounded at 10 s per connection, outside the accept loop. Uses `github.com/pires/go-proxyproto` v0.16.0.
- docs/config.md "Proxies and load balancers": one row per product — nginx (HTTP and `stream`), Traefik, Caddy, HAProxy, F5 BIG-IP, Citrix NetScaler, Ivanti/Pulse/Brocade vTM, Cloudflare, cloudflared, AWS ALB and NLB — with what it sends, what to set in mddb, and vendor sources. `docker-compose.yml` and `.env.example` pass the three variables.

- `fts.excludeMetaKeys` in a collection's config (gRPC `CollectionFTSProto.exclude_meta_keys`, MCP `fts.exclude_meta_keys`) keeps meta keys used only as filters out of full-text search. They get no postings, so changing them costs no full-text work; `filterMeta`, `filter` and facets still work on them. Run `fts-reindex` after changing the list.

- **Server-side result cap (#368).** `MDDB_SEARCH_MAX_LIMIT` (default 1000) bounds how many results one search returns, on REST, MCP, gRPC and GraphQL and on every endpoint that takes `limit`, `topK` or `topN`: full-text, document search, autocomplete, vector, hybrid, cross-collection, code symbol, geo radius, memory recall and eval. One public `POST /v1/fts` with `limit: 100000` used to return 21 MB.
  - A collection's retrieval profile can set `maxTopK` to lower the cap for that collection. It never raises it: the server value is the operator's limit, and config write access on one collection must not lift it. Cross-collection search takes the strictest target.
  - A capped response says so: `"limit"` and `"limitCapped": true` in JSON (passages included); `X-Limit-Capped` / `X-Limit` headers on `/v1/search`, whose body is an array; `limit_capped` / `limit` on gRPC responses and `RetrievalProfileProto.max_top_k`; MCP `structuredContent: {"limitCapped": true, "limit": n}`; GraphQL `limitCapped` / `limit` on `fts`, `vectorSearch`, `search`, `codeSymbol`. Under the cap, responses are unchanged.
  - Code symbol lookup (200 per relation) and eval (`k` 100) keep their own bounds, now applied by the same mechanism.
  - Full-text `facetMaxValues` is bounded by the cap; `maxHighlights` by 20 and `fragmentSize` by 1000 characters.

- **Corpus packs: portable read-only collections (AGT-005).**
  - `mddb-cli corpus build <collection> --license … [--version] [--source LICENSE=REPO[@COMMIT]]` saves a consistent snapshot of a collection — documents, full-text index, vectors, geo points — as a `.mddbpack` (tar.zst: `manifest.json` + `collection.db`). Refused without a licence, and for encrypted or S3/memory collections. `POST /v1/corpus/build`.
  - `mddb-cli corpus install <file|https-url> [--sha256]` installs it on any server, read-only, without a restart, re-embedding or reindexing, in both storage layouts. The server takes only an upload (`POST /v1/corpus/install`, multipart) and checks the checksum, the bbolt integrity, the storage format and that every key belongs to the pack's collection. A collection of the same name that holds data answers 409.
  - A pack embedded by another model than the server's is installed with `vectorsDisabled` and a warning; hybrid search on it uses full text.
  - `corpus list` / `corpus remove` (`GET /v1/corpus`, `POST /v1/corpus/remove`).
  - New `readOnly` collection config, enforced by one gate: every write to such a collection is refused with REST 403 `READ_ONLY`, gRPC `PERMISSION_DENIED`, and `READ_ONLY` in MCP structured content and GraphQL extensions. Scheduled syncs (INT-022) into it store nothing.
  - gRPC: `CollectionConfigProto.read_only` (23) and `corpus` (24, `CorpusInfoProto`), output only.
  - Go client: `Client.DoStream` for streamed transfers.
  - `MDDB_CORPUS_MAX_BYTES` (default 64 GiB). See docs/CORPUS-PACKS.md.
  - Limits: collection settings kept in the main file (synonyms, stop words, profiles) do not travel with a pack; a pack's data is not replicated — install it on every server.

- **Query decomposition for questions with several needs (SRCH-020).** `queryDecomposition: "auto"` on vector and hybrid search (REST, MCP `query_decomposition`, gRPC field 28/36, GraphQL `vectorSearch`, `/v1/eval` configs) splits a query at sentence punctuation and at "and" between clauses (at most 4 parts), searches the whole query and each part, and keeps every document's best score. Hybrid search splits the vector half only. `explain` adds `plan.decomposition {parts, texts}`. Each part costs one embedding call; query embeddings stay outside the GO-043 budget. Default `off` answers exactly as before (golden test on every surface). Measured on the MDDB docs with nomic-embed-text: +0.065 nDCG@10 [+0.046, +0.085] on 190 two-topic questions (hybrid +0.047 [+0.030, +0.066]), −0.001 [−0.002, +0.000] on ordinary ones; RRF fusion and a similarity gate between the parts were measured and rejected (docs/BENCHMARK.md).
- `tools/bench/maxsim` measures `queryDecomposition: auto` for vector and hybrid through `/v1/eval`, and compares max and RRF fusion over the whole query and its parts.

- **Elasticsearch-compatible subset (INT-019).** `MDDB_ES_COMPAT=true` (off by default) mounts a subset of the Elasticsearch REST API under `/es`: `GET /es`, `HEAD /es/{index}`, `_search`, `_count`, `_refresh`, `_doc` (index/get/head/delete), `_create`, `_bulk` (index, create, delete). Queries (`match`, `match_phrase`, `multi_match`, `bool`, `term`, `terms`, `range`, `match_all`, top-level `knn`, `sort`, `_source`, `highlight`, `terms` aggregations) are translated onto the existing full-text, vector (`algorithm: auto`), hybrid (`rrf`) and metadata-listing paths; writes go through the normal write and batch paths, so schemas, quotas (507), read-only collections (403 `cluster_block_exception`) and incremental FTS apply. Every unsupported clause, option or action is a `400` naming it. `from+size` obeys `MDDB_SEARCH_MAX_LIMIT` and reports capping with `X-Limit-Capped`/`X-Limit`, `limitCapped`/`limit` and a `Warning` header. Same authentication, collection permissions, rate limiter and body cap as `/v1`; `Authorization: ApiKey <key>` is accepted on `/es` only. Every response carries `X-Elastic-Product: Elasticsearch`, which official clients 8.x/9.x require; `GET /es` says it is a subset, not Elasticsearch. The unmodified `elasticsearch-py` 9.5.1 runs against it in CI (`es-compat` job, `make test-es-compat`). See docs/ELASTICSEARCH-COMPAT.md.

- **Synced sources (INT-022).** A cron automation rule can take a `sync` action instead of `webhookId` or `backup`, keeping a collection in step with a sitemap (or sitemap index, plain or gzipped), a list of URLs, or the objects under an S3-compatible prefix. Each run fetches only what changed: `If-None-Match` / `If-Modified-Since` for pages, the listed ETag for objects, and a sha256 of the content otherwise, so an unchanged source is never written. It converts with the `/v1/upload` converters and writes through the normal write path (schemas, collection quotas, read-only). With `prune: true` it deletes the documents whose source is no longer listed or answers 404/410. Documents carry `syncRule`/`syncSource`/`syncHash` (and `syncEtag`/`syncLastModified`) meta, so a prune is exact and a sync never overwrites a document it did not write. Every request goes through the SSRF guard. robots.txt is honoured for sitemaps, and only the sitemap's own host is followed. An S3 source is only read: a missing bucket fails the run and is never created. Runs are bounded: `maxDocuments` (default 1000, max 50000), `maxBytes` (default 10 MiB, max 100 MiB), 30 s per request, concurrency 2. A listing cut at a bound, or an empty one, prunes nothing. Status goes to the automation log (`action: "sync"` with added/updated/unchanged/deleted/failed counts), the jobs SSE stream, and a new `source.synced` webhook event. Available over REST, gRPC (`AutomationRuleProto.sync`, field 26, `SyncActionProto`) and MCP (the `sync` argument of `create_automation` / `update_automation`). See docs/AUTOMATIONS.md#synced-sources.

- **`brand/` — one source for the MDDB logo (LOGO-000).** `brand/mddb-logo.svg` is the master (byte-identical to `docs/logo.svg`), `brand/mddb-mark.svg` the mark without its tile. `make brand-icons` (`scripts/export-brand.sh`) renders the full size matrix — icons 16/32/48/128/180/192/256/512, a 512 maskable icon, the Chrome Web Store 128 icon (96×96 + 16 px padding), `favicon.ico` (16/32/48), WordPress.org, Open Graph, GitHub social-preview and Chrome Web Store promo banners — with resvg 0.49.0, ImageMagick 7 and oxipng; the output is byte-reproducible and the script refuses to run without its tools. `make test-export-brand` checks every file's exact pixel size, ico frames, opacity, padding, maskable safe zone and byte caps. `brand/USAGE.md` documents variants, clear space, backgrounds and colour tokens with computed WCAG 2.2 contrast ratios; the README links it. brand/ totals 438 KB.

- **`mddb-cli diagnose`: a diagnose bundle without user data (OPS-025).** `GET /v1/admin/diagnose` (admin, read-only; works on a read-only instance and a replication follower) returns a tar.gz to attach to an issue. `MANIFEST.json` lists every file with its size, SHA-256 and the redaction applied; `mddb-cli diagnose --inspect` prints it without writing anything.
  - Always: `build.json`, `config.json`, `env.json`, `stats.json`, `storage.json`, `vector-stats.json`, `indexing.json`, `metrics.prom`, `query-shape.json`, `errors.json` (error class and file:line of the last 200 errors, never the message), and `audit-summary.json` (action × result counts) when the audit log is on.
  - Opt-in: `--profiles` (`runtime.json`: goroutine count, heap and GC counters; stacks and heap profiles come from `/debug/pprof`) and `--integrity` (bbolt's consistency check of every database file, problem counts only).
  - Never in it: document content, metadata values, document IDs, query text, vectors, keys, tokens, headers, actors, IP addresses, paths. Collection names become `c_` + 8 hex digits of their SHA-256, the same in every file, unless `--keep-names`. A canary test seeds unique strings everywhere and fails if any reaches the bundle.
  - The default bundle is under 1 MB; files over 8 MB are left out and the manifest says why. Go client: `Client.Diagnose(ctx, DiagnoseOptions{Profiles, Integrity, KeepNames})`.
- **Query-shape counters on every surface (OPS-025).** REST, gRPC, MCP, GraphQL and `/es` count search mode, the algorithm that ran (and what `auto` chose), filter operators, `limitCapped`, `queryDecomposition`, empty results, and for the code graph the requested depth, clamps to depth 3, truncation, requests without a start document and chains of graph calls. In `/metrics` as `mddb_query_shape_*` (including `mddb_query_shape_graph_depth_clamped_total` and the `mddb_query_shape_graph_chain_length` histogram), and in the bundle as `query-shape.json` with the CODE-006/007 gate thresholds computed. Counting is atomic adds with no allocation (15 ns per search).
- Issue templates: a bug report with a field for the diagnose bundle, and "Code or graph question MDDB did not answer" for `query-shape.json`.

- **Panel: 2.18.9 and 2.18.10 server features.**
  - System page: corpus packs (list with version, licence, document count, read-only and vectors-disabled markers; install a `.mddbpack`; remove; build and download) and the diagnose bundle (profiles, integrity check, keep names).
  - Automations: a cron rule calls a webhook, takes a backup (local or S3, retention, collections) or syncs a sitemap, URL list or S3 prefix (prune, limits). A stored S3 secret is kept when the field is left blank. The log shows backup targets, removed backups and sync counts.
  - Vector, hybrid and cross-collection search: `Auto (server chooses)` index, *Explain plan* (index, filter strategy, candidates, reasons, feedback, query parts), *Split multi-part questions* (`queryDecomposition: "auto"`) and relevance feedback marked on vector results.
  - A notice when the server capped a result list (`limitCapped`, `X-Limit-Capped`).
  - Collection settings: vector index, summary mode and weight, `maxTopK`, `fts.excludeMetaKeys` and quota.
  - Vector Search page: the background index training queue and a per-collection training badge.
  - Search advisor: recommended summary mode, documents with a summary, "Matches by meaning: No" for the lexical provider.
  - Users and groups: admin grants are labelled global (`"*"`) or collection-scoped, and the forms say only admin on `"*"` is server-wide.

- `GET /v1/config` reports the search surface, tracing and proxy settings, through the configuration allowlist (OPS-025): `esCompat {enabled, prefix}`, `searchMaxLimit`, `telemetry {enabled, endpoint}` (the collector's scheme and host only) and `clientAddressing {trustedProxies, header, proxyProtocol}` (a count of trusted proxies, never which). The admin panel shows them on the Config and System pages.
- **Quota usage (GO-043).** `GET /v1/collection-config` returns `usage {documents, bytes, vectors, embeddingCalls, embeddingTokens}` for a collection with a quota — the counts the write gate and the embedding budget check, embedding use counted for today (UTC). gRPC returns the same in `GetCollectionConfigResponse.usage` (`CollectionQuotaUsageProto`). The panel's collection settings draw one bar per limit ("1,234 / 5,000 documents"), each with a text alternative and WCAG 2.2 contrast.

### Changed

- **SonarCloud runs as a scanner in CI (OPS-021).** The project left Automatic Analysis for the sonar-scanner. The scan is the last job of the Tests workflow and receives the Go coverage of the server, CLI and client, lcov from the panel and Node.js client, and `coverage.xml` from the Python client and LangChain adapter, with every path rewritten to the checkout (`scripts/sonar-coverage-paths.py`); `sonarcloud.yml` scans only the changes the Tests workflow does not run for, so every push is scanned once. `sonar-project.properties` excludes what `.sonarcloud.properties` excluded (`.github/workflows/**`, `tools/bench/**`, `**/testdata/**`), and `scripts/check-sonar-exclusions.py` (`make check-sonar-exclusions`) fails the scan if the two lists differ. Code tested only in its own workflow (WordPress plugin, Chrome extension, Grafana, GitHub Action, Airbyte) is excluded from Sonar coverage, with the workflow that enforces its floor named next to it. The helper scripts accept file paths only inside the repository or the working directory (`scripts/safepath.py`).

- **Full-text indexing writes only what an update changed (#367).** The index keeps a signature of each document. A resent document, or a TTL-only update, writes nothing; a metadata-only update rewrites only the `meta.<key>` fields that changed and removes the postings of fields that are gone; new content, `lang` or kind still re-indexes the whole document. Every write path gets this: add/upsert, PATCH, batch, ingest, the scheduled sync, gRPC and MCP. Search results do not change: a property test checks after every step that the index is byte-identical to a full rebuild. Adding one meta key to a document of about 300 words now writes 5 keys and 15 pages, where it used to rewrite 306 keys and 576 pages. Documents indexed by earlier versions are re-indexed in full the first time they are written; `POST /v1/fts-reindex` still rebuilds every document.

- `GET /v1/config` renders values through the same configuration allowlist as the bundle: an embedding or webhook URL is shown without credentials, query or fragment. Every `MDDB_*` variable the server reads is classified; a test fails on an unclassified one.

- Seven long functions are split into named helpers with no change in behaviour: the ODS/ODP/DOCX converters, the search advisor's rules, the vector reindex, the MCP POST handler and the upload path (`go:S3776`). DOCX conversion and the advisor rules have their own files. Constants replace duplicated literals for the image MIME types, "automation not initialized" and the restore description (`go:S1192`).

- SonarCloud configuration (`.sonarcloud.properties` and `sonar-project.properties`) excludes generated code (gqlgen `generated.go` / `models_gen.go`, protobuf `*.pb.go`) and the WordPress API test stubs, which must keep WordPress's function names. Ten MEDIUM and ten LOW findings sampled from the new-code period are fixed across the Go server and client, the Node client, the Python LangChain integration, the WordPress plugin and the panel (the audit log keys rows by event, not by position).

- Panel: a 403 says which permission the request needed (a request naming no collection needs `"*"`; server-wide operations need admin on `"*"`); a `READ_ONLY` refusal shows the server's message. A read-only collection is marked in its document list and settings, with Upload and delete off.

- SonarCloud findings on the release's own code: every HIGH (50), MEDIUM (17) and LOW (3) finding of the pull request is fixed. Long functions (the MCP vector search, the Elasticsearch bulk and highlight parsers, query-shape reports, collection-config validation and others) are split into named helpers with no change in behaviour, functions with eight or nine parameters take small structs, and long tests are split into helpers without dropping an assertion. The MCP vector search lives in `mcp_direct_vector.go`.

### Fixed

- The SSE handler and the rest of the server disagreed on the client IP (only SSE read `X-Real-IP`); there is now one `ClientIP`.
- gRPC rate-limit keys for IPv6 peers no longer keep the brackets (`[::1]` → `::1`); IPv4-mapped peers are keyed by their IPv4 address.
- The HTTP access log (`MDDB_ACCESS_LOG`) records `client`, the address `ClientIP` resolves, next to `remote`, the transport peer; behind a proxy the log used to show only the proxy.

- gRPC `UpdateBatch` and MCP `update_batch` did not re-index full text or drop cached searches: search kept matching the old content and metadata until an fts-reindex.

- Facet buckets were sorted with an insertion sort: a key with 200,000 distinct values (`facetScope: "all"` over an id-like field) took 11 s to sort. They now sort in O(n log n).

- docs/openapi.yaml validates again: four descriptions in flow maps contained unquoted commas.

- **A collection is searchable as soon as its vectors are loaded; IVF, PQ, OPQ, SQ and SQ4 train in the background (GO-047).** At startup every trainable index was trained on a collection before the collection could answer. Flat and HNSW, which never use that training, waited too: 1000 vectors of 768 dimensions answered "vector index loading 0%" for 1 m 39 s, and every later collection waited for the training of the ones before it. Flat, HNSW and BQ now answer after 0.12 s on the same data. One background goroutine then trains the collections in turn. Until it has trained a collection, a search naming `ivf`, `pq`, `opq`, `sq` or `sq4` gets `503` with `Retry-After` and `"training": true`, or `UNAVAILABLE` over gRPC, naming the index and the collection (before, the same window answered "loading" for every algorithm). `algorithm: "auto"` does not pick an index still training, and `explain` says `ivf: training`. `/v1/vector-stats` shows the queue as `indexTraining`; `/v1/indexing-status`, gRPC `IndexingStatusResponse.training_collections` (11) and GraphQL `indexingStatus.trainingCollections` list the collections still training. Shutdown stops the training after the collection it is on, a restore stops the previous load's training first, and a deleted collection is not trained back in.

- **One after-write pipeline for every write (GO-048).** gRPC `UpdateBatch` and MCP batch updates now queue embeddings, update geo and temporal tracking, and fire the `doc.updated` webhook, SSE event and automation triggers; before, they only re-indexed full text, so vectors and geo points followed the old content and meta until a reindex. `PATCH /v1/update` and the gRPC, MCP and GraphQL updates now send the SSE event. REST, ingest, the scheduled sync, gRPC, MCP and GraphQL share one implementation, and a test checks the same update through 14 paths.
- **Emptying a document's content no longer leaves it findable by its old text (GO-048).** Its full-text content postings and its vector chunks are removed; its meta fields stay searchable unless `fts.excludeMetaKeys` excludes them. `fts-reindex` no longer skips documents with empty content. The index stays byte-identical to a fresh rebuild, collection statistics included. (`UpdateBatch` still reads an empty `content_md` as "unchanged"; empty a document with PATCH, `UpdateDocument` or Add.)

- Deleting a group could panic the server (`slice bounds out of range`) when the next group-permission key was shorter than the deleted group's name plus `|` — for example deleting `longname` while a group `z` held a permission. The prefix check now tests the length first.

- A backup now confines its own target path to `MDDB_BACKUP_DIR` (`safeBackupPath` inside `backupCollections`), and the path guard ends in a Clean-then-prefix check that taint analysis can follow (SonarCloud `gosecurity:S2083`). Traversal inputs (`../`, absolute paths elsewhere, a symlink out of the directory, Windows `..\`) are refused by a test.

- Panel: saving collection settings erased every setting the dialog does not show (`fts`, `code`, `embedding`, `wordpress`, `diskOnlyVectors`, and retrieval `oversample`, `groupBy`, `format`, BM25 and summary settings). It now starts from the stored config.
- Panel: the automation log read `type` and `httpCode`, which the server never sends; it reads `ruleType` and `httpStatus`.
- Panel: a vector search started with the Search button, or one that succeeded on retry, stayed on loading. The panel recognised a loading index by a message the server no longer sends; it now uses the 503 answer, and does not retry an index that is still training.

- Panel: the delete button was nested inside the document row's button (invalid HTML, hidden from screen readers); they are separate controls now. Cancel on the vector, hybrid and cross-collection search pages stopped working after one search replaced another still in flight. Create-user, create-group, edit-group and add-permission fields are tied to their labels. The Config page showed empty HTTP and gRPC addresses (it read fields `/v1/config` does not send) and an "Extreme Performance Mode" switch the server never reports.

### Upgrading

- Behind a reverse proxy or load balancer, set `MDDB_TRUSTED_PROXIES` to the proxy's address or network (e.g. `127.0.0.1` or `172.16.0.0/12`). Until you do, rate limits, the SSE per-IP cap and the audit log see every client as the proxy's IP, and all clients share one rate-limit bucket. mddbd logs one warning the first time forwarding headers arrive from a peer it does not trust. An invalid entry in `MDDB_TRUSTED_PROXIES` stops startup and names the entry.

- Defaults (`MDDB_CLIENT_IP_HEADER=X-Forwarded-For`, `MDDB_PROXY_PROTOCOL=off`) change nothing. An invalid `MDDB_CLIENT_IP_HEADER`, or `MDDB_PROXY_PROTOCOL` other than on/off, stops startup and names the value.
- With `MDDB_PROXY_PROTOCOL=on`, every connection from an address in `MDDB_TRUSTED_PROXIES` must start with a PROXY header: keep local health checks (e.g. `wget localhost`) out of the trusted list. HTTP/3 and Unix sockets are not covered.
- Behind cloudflared: `MDDB_CLIENT_IP_HEADER=CF-Connecting-IP`, and trust the cloudflared container or the compose network.
- `golang.org/x/net` 0.61.0 → 0.62.0.

- Only with auth enabled. A request that names no collection now needs the permission on "*". Tenant users get `403` on unfiltered listings: `/v1/geo-stats`, `/v1/schema/list`, `/v1/gain`, and `/v1/indexing-status` or `/v1/bulk-ingest-jobs` without `?collection=`; GET `/v1/vector-reindex/jobs`; and the same operations over gRPC, MCP and GraphQL — name the collection instead. `/v1/stats`, `/v1/vector-stats`, `/v1/storage`, `/v1/collection-configs` and `/v1/corpus` stay open to tenants, filtered to the tenant as before.
- `/v1/vector-stats` and `/v1/storage` without `?collection=` need "*" read. `/v1/memory/*` and the `memory_*` tools need the permission on `memory_sessions`, `memory_messages` and `memory_summaries`, so tenant users can no longer use them. GET `/v1/webhooks` needs an admin; POST needs write on the webhook's collection, or "*" when it has none. MCP `bulk_ingest_status` / `bulk_ingest_cancel`, `update_curation_rule` / `delete_curation_rule` and `delete_webhook` need "*"; the `*_where` tools need write, even for a dry run. A malformed request on a collection route can now get `403` instead of `400` for a scoped credential. MCP calls authenticated by MCP API keys or over stdio are unchanged: they are scoped by toolsets, not collections.
- Users who relied on `admin` on one collection for server-wide powers (managing users, admin endpoints) need `admin` on `"*"`. Login tokens issued before the upgrade keep their old `admin` flag until they expire (`MDDB_AUTH_JWT_EXPIRY`, 24h by default); rotate `MDDB_AUTH_JWT_SECRET` to end them at once. API-key sessions are re-issued per request and change immediately.

- **Searches now return at most 1000 results by default.** A request whose `limit`, `topK` or `topN` is above 1000 used to get every result it asked for; it now gets 1000 and a response marked `"limitCapped": true` (gRPC `limit_capped`). Requests at or under 1000 are unaffected. To page through more than 1000 results in one call, raise `MDDB_SEARCH_MAX_LIMIT` (up to 1,000,000) or page with `offset`. A full-text `facetMaxValues` of 0 now means "up to the cap" rather than "every value", and `maxHighlights` / `fragmentSize` are bounded at 20 / 1000. An invalid `MDDB_SEARCH_MAX_LIMIT` (not a whole number from 1 to 1,000,000) stops startup with the value named. For public deployments, set it to the largest page your clients request.

## [2.18.9] - 2026-10-29

### Added

- **Images in retrieval (RAG-010).**
  - **Extraction.** Turn it on with `extractImages`. It is available on
    upload, `/v1/ingest`, gRPC, MCP `upload_file` and `ingest_documents`, and
    `mddb-cli autoindex --images`, and it is the default in a collection of
    type `images`.
  - **What is extracted.** A Markdown file's image links, and a PDF's JPEG
    and 8-bit RGB/gray pictures.
  - **Image documents.** Each image becomes a document under `KEY/images/`,
    with `meta.kind: image`, `parent`, `altText`, `caption` and `page`.
    - Its alt text and caption are searchable.
    - Its bytes are kept in the collection's `images` bucket and served by
      `GET /v1/image`.
    - Remote links are fetched only with `fetchRemoteImages`, through the
      SSRF guard.
  - **Images on search results.** `includeImages: true` on full-text, vector,
    hybrid and cross-collection search returns each hit's images. It works
    over REST, MCP, gRPC and GraphQL, in results and in passages. Without it,
    responses are byte-for-byte unchanged.
  - **Searching by picture.** This needs a provider that embeds images:
    Voyage `voyage-multimodal-3.5` (`MDDB_EMBEDDING_IMAGE_MODEL`), or Cohere
    Embed v3 and later.
    - The worker embeds pictures within the collection's embedding budget.
    - Vector and hybrid search return `imageHits`, matched by what the
      picture shows.
    - Vector search takes `queryImage` to search with an image.
    - Other providers skip pictures, and `indexing-status` says why.
- **New converters and a conversion confidence score (GO-046).**
  - **New formats.**
    - XLSX and ODS: one table per sheet, dates in ISO 8601.
    - CSV and TSV: one table, separator detected.
    - PPTX and ODP: one section per slide, speaker notes included.
    - EPUB: chapters in reading (spine) order.
    - EML and MBOX: headers in meta (`from`, `to`, `date`, `subject`,
      `messageId`) and HTML bodies sanitised. Each convertible attachment
      and each mailbox message is stored as its own document with
      `meta.parent`.
  - **No new dependency.** Everything is pure Go.
  - **Detection by content.** The format is decided by content where the
    format has a signature. Binary content no converter recognises is
    refused.
  - **PDF.** Compressed (FlateDecode) streams are now inflated. A scan
    without a text layer is stored and flagged instead of failing.
  - **Confidence.** Every converted document carries
    `meta.conversionConfidence` (0–1, heuristic; a scan scores 0) and
    `meta.conversionWarnings`.
    - Upload responses return both, along with `parts`, and ingest
      responses list `conversions`.
    - `filter: {"conversionConfidence": {"lt": 0.5}}` finds low-confidence
      documents, and the search advisor reports how many there are.
  - **HTML conversion** now drops the `<head>` and decodes all entities.
- **OpenTelemetry trace export (OPS-024).** With `MDDB_OTEL_ENDPOINT` set,
  MDDB sends spans over OTLP/HTTP (JSON) to any OpenTelemetry collector.
  - **Spans.** `search.fts`, `search.embed_query`, `search.vector`,
    `search.fuse`, `search.load_content`, `ingest.convert`, `ingest.index`
    and `ingest.embed`, each under a server span per request.
  - **Joining the caller's trace.** A W3C `traceparent` from a REST or
    MCP-over-HTTP header, or from gRPC metadata, puts the spans into the
    caller's own trace. Requests without one start a new trace, sampled at
    `MDDB_OTEL_SAMPLE_RATIO`. Every MCP stdio request is its own trace.
  - **Delivery.** Export is batched and asynchronous through a bounded
    queue, so a slow or missing collector never delays a request. Dropped
    spans and failed exports are counted in `mddb_operations_total`. Queued
    spans are flushed on shutdown.
  - **No SDK dependency.** The exporter is built in. It adds 45 KB to the
    binary, where the OpenTelemetry SDK would add 1.5 MB.
  - **Free when off.** With no endpoint set, hybrid search keeps the same
    time and allocations per request as before.
  - **Settings.** `MDDB_OTEL_HEADERS`, `MDDB_OTEL_SERVICE_NAME` and
    `MDDB_OTEL_QUEUE_SIZE`; see docs/TELEMETRY.md.
- **Document summaries as a second representation (RAG-009).** A document
  can carry a summary, written by its client, in the metadata key
  `summary`. MDDB never generates one and has no LLM in the server.
  - **How it is indexed.** The summary is embedded as its own vector, kept
    apart from chunk vectors (`vsum|` keys, its own in-memory index). It is
    also weighted as the BM25F field `meta.summary`.
  - **Profile settings.** `retrieval.summaryMode` (`off` by default,
    `blend`, `expand`) and `retrieval.summaryWeight` (default 2.0).
    - `blend` scores a document by the better of its best chunk and its
      summary, so a general question finds a document no chunk answers.
    - `expand` also brings a summary hit's best chunks (up to 3, fewer
      under `contextTokenBudget`), as passages with
      `format: "passages"`.
  - **Where it applies.** Vector search over REST, MCP, gRPC and GraphQL,
    and the vector half of hybrid search. With `off`, results are
    byte-for-byte unchanged.
  - **Lifecycle.**
    - A summary is embedded only when its text changes, and spends the
      collection's embedding budget: a job waits instead of failing when
      the budget is spent.
    - It is removed with the summary, the document or the collection.
    - It is re-embedded by a forced reindex, replicated, and loaded at
      startup and after restore.
  - **Advisor and evaluation.** The search advisor reports
    `summaryDocuments` and `summaryRatio`, and recommends `blend` when at
    least half the documents have a summary. Evaluation configurations take
    `summaryMode`, so the modes can be measured.
  - **New gRPC fields.** `RetrievalProfileProto.summary_mode` and
    `summary_weight`, `EvalConfigProto.summary_mode`,
    `CollectionProfile.summary_documents` and `summary_ratio`,
    `SearchAdvisorResponse.summary_mode`.
  - **Cross-collection search.** `/v1/cross-search`, MCP `cross_search` and
    gRPC `CrossSearch` apply each target collection's own `summaryMode` and
    `summaryWeight`. A target with summaries `off` returns exactly what it
    did before. With `explain`, the summary line is in that target's plan
    under `algorithm: "auto"`; with a named algorithm it is in the shared
    plan, prefixed by the target. Cross hybrid passages carry `expand`'s
    chunks too.
- **The server chooses the vector index: `algorithm: "auto"` (SRCH-013).**
  - **Where.** `algorithm` on `/v1/vector-search` and `/v1/cross-search`,
    `vectorAlgorithm` on `/v1/hybrid-search`, the same on the MCP tools,
    gRPC and GraphQL `vectorSearch` (`algorithm`, `explain`,
    `latencyTargetMs`, and `plan` in the response), and
    `retrieval.vectorAlgorithm` in the collection profile.
  - **What the planner looks at.** A query planner picks the index per
    query. It goes by:
    - collection size: flat under 10k vectors, hnsw up to 1M, ivf above;
    - the memory the vectors take (sq/sq4);
    - a quantized or disk-only configuration;
    - the indexes already built;
    - the filter: one that admits under 5% of documents is answered by an
      exact scan of what it admits.
  - **Never on the query path.** It never builds an index while answering a
    query. When a filtered index search comes back short, the scan widens,
    up to 8× its default.
  - **Explain.** `explain: true` returns the plan and its reasons.
    `latencyTargetMs` is an optional latency goal.
  - **Advisor.** The search advisor now uses the same thresholds and
    recommends `auto` when several indexes are built.
  - **Default unchanged.** Without `algorithm`, search is flat exactly as
    before.
- **Relevance feedback (SRCH-015).** Vector, hybrid and cross search, the
  `semantic_search`, `hybrid_search` and `cross_search` tools, gRPC and
  GraphQL `vectorSearch` (`FeedbackExampleInput {key}` or `{vector}`) take
  `positive` and `negative` examples, as document keys or vectors.
  - **Modes.** `feedbackMode: "query"` (the default) moves the query vector
    with Rocchio (1 / 0.75 / 0.25, overridable with `rocchio`). `"rescore"`
    re-ranks the candidates by similarity to the examples, weighted by
    `feedbackWeight`. Hybrid search corrects only its vector half.
  - **Explain.** With `explain`, `plan.feedback` shows the correction.
  - **Results.** On the synthetic benchmark in docs/BENCHMARK.md, one round
    raises recall@10 from about 0.31 to about 0.49. That corpus is built so
    feedback helps; a real model gains less.
  - **Default unchanged.** Without examples, search is as before.
- **Per-collection quotas, disk reserve and embedding budget (GO-043).** A
  collection's config can carry `quota: {maxDocuments, maxBytes,
  maxVectors, embeddingCallsPerDay, embeddingTokensPerDay}`.
  - **Storage limits.** Writes that would pass a storage limit are refused
    with `507 Insufficient Storage`. One check inside the write transaction
    does this, so REST, gRPC (`RESOURCE_EXHAUSTED`), MCP (tool error with
    `structuredContent`), GraphQL (error `extensions`), batch and ingest
    behave the same. A batch over a limit is refused whole and nothing is
    written.
  - **Embedding budget.** A spent daily budget never refuses a document:
    its embedding waits as pending until midnight UTC, or until the quota
    is raised. `vector-reindex` answers `429` with `Retry-After`.
  - **Server limits.** `MDDB_DISK_RESERVE_BYTES` refuses document writes
    while free disk is below the reserve; reads and backups keep working.
    `MDDB_VECTOR_RAM_LIMIT_BYTES` refuses writes that would add vectors to
    RAM past the limit; disk-only collections are exempt.
  - **Reporting.** New metrics `mddb_collection_fullness{collection,resource}`
    and `mddb_embedding_budget_used{collection}`, and a new webhook event
    `quota.exceeded`.
  - **Who can change a quota.** With auth on, only a global admin. Omitting
    `quota` keeps the stored one, and `{}` removes it. Collections without a
    quota behave as before.
- **Scheduled backups with retention and an S3 target (OPS-023).** A cron
  automation can now take a backup instead of firing a webhook:
  `"backup": {"target": "local"|"s3", "path", "bucket", "prefix", "keep": N,
  "collections": ["*"]}`.
  - **The backup.** Each run uses the same code as `GET /v1/backup`: a
    consistent copy, opened as a restore would open it. It writes a
    `<name>.sha256` file in `sha256sum` format.
  - **Where it goes.** A directory inside `MDDB_BACKUP_DIR`, or any
    S3-compatible bucket (AWS S3, MinIO, R2, GCS or Azure through S3),
    configured with the same `storageConfig` block as S3-backed
    collections. Uploaded objects are read back and their sha256 checked.
  - **Retention.** Only after a successful run are the oldest backups
    deleted down to `keep`, so a failing schedule never eats into existing
    backups.
  - **Reporting.** Runs appear in the automation log (`action: "backup"`,
    `target`, `removed`) and as jobs on the SSE stream. They set
    `mddb_backup_last_success_timestamp{rule}`, and a failure fires the new
    `backup.failed` webhook event.
  - **The S3 secret key** is masked on every read of a rule.
  - **New CLI:** `mddb-cli backup schedule add|list|remove`.
  - **With replication**, enable crons on one node only (docs/BACKUP.md).
  - **Over gRPC.** `AutomationRuleProto.backup` (25) carries a new
    `BackupActionProto`, and its `storage_config` reuses
    `StorageConfigProto`. The S3 secret stays write-only; reads report
    `secret_key_set`. An update without a backup keeps the stored one.
- **MCP: destructive tools can ask the user first (MCP-004).** New
  `MDDB_MCP_CONFIRM_DESTRUCTIVE=off|elicit|require`; the default `off`
  changes nothing.
  - **What is gated.** With `elicit` or `require`, `delete_collection`,
    `delete_documents_batch`, `delete_where`, `truncate_revisions` and
    `restore_backup` ask the human behind the MCP client through
    elicitation, and do nothing unless the answer is yes.
    `delete_collection` also asks for the collection name to be typed.
  - **2026-07-28 clients.** These are stateless, so the server returns an
    `InputRequiredResult` (`resultType: "input_required"`). The client
    retries with `inputResponses` and a `requestState` that is bound to the
    call's arguments.
  - **2025-11-25 clients.** The server sends `elicitation/create`: on stdio
    it is written to stdout; over Streamable HTTP it comes as an SSE stream
    answering the `tools/call` POST, and the client POSTs its answer back.
  - **Clients without `elicitation`.** Under `elicit` they run the tool as
    before. Under `require` they are refused with `-32021
    MissingRequiredClientCapability`. The SSE transport and REST
    `/mcp/tools/call` cannot ask.
  - **stdio loop.** It now reads input on its own goroutine, so a response
    to a server request reaches the call waiting for it.
  - **Docs.** MCP.md "Confirming Destructive Tools", MCP-REVISIONS.md,
    config.md.
- **Lexical embedding provider (SRCH-014).** `MDDB_EMBEDDING_PROVIDER=lexical`
  makes vector, hybrid and cross-collection search work with no model, no
  network and no download. So do `retrievalMode: graph`, MMR, quantization
  and HNSW.
  - **How it works.** It hashes words and their 3–5-character n-grams into
    512 dimensions by default (`MDDB_EMBEDDING_DIMENSIONS`, 256–2048). It
    uses a signed second hash, `1+ln(tf)` weights and L2 normalisation, and
    gives identical vectors on every machine.
  - **It matches spelling, not meaning, and says so.** `GET /config` reports
    `vectorConfig.semantic: false`, the search advisor reports
    `profile.semantic: false` (over gRPC `CollectionProfile.semantic`,
    unset when nothing is embedded), and the panel shows "Matches by
    meaning: No".
  - **Selection.** It is never autodetected. It is used only when named,
    from the environment or a stored embedding config.
  - **Results.** On the MDDB docs evaluation set, hybrid with lexical
    vectors scored nDCG@10 0.726 against bm25's 0.719, a difference within
    noise. `nomic-embed-text` hybrid scored 0.782. The advisor therefore
    recommends keyword search for lexical collections, unless a collection's
    own evaluation set measures hybrid better.
  - **Intended for** CI, air-gapped installs and demos; see
    docs/EMBEDDING_PROVIDERS.md.
- **LangGraph Store on MDDB: `MddbStore` (INT-020).** `langchain-mddb`
  implements LangGraph's `BaseStore`, sync and async (`put`, `get`, `delete`,
  `search`, `list_namespaces`, `batch`), on one MDDB collection. This gives
  long-term graph memory, Deep Agents' `StoreBackend` and LangMem an MDDB
  backend.
  - **Storage.** Each item is one document. The key is the escaped namespace
    plus the item key. The value is stored as JSON, so nested dicts and
    Unicode round-trip exactly.
  - **Search.** `meta.nsPrefix` makes a namespace-prefix search one indexed
    filter. `search(query=...)` is hybrid search with a `score`. Without a
    query, items come back newest first.
  - **Filters.** `filter` is equality on top-level scalars. Comparison
    operators raise `NotImplementedError` instead of being dropped.
  - **TTL.** It takes `default_ttl` and refreshes on read.
  - **Packaging.** A new extra `[store]` brings `langgraph>=1.2.18`. The
    `langchain-core` minimum rises to `>=1.7`.

### Changed

- **CI runs the server's tests in shards.** The root package of
  `services/mddbd` holds over 3,000 tests. It now runs in three shards per
  storage layout on Linux and in three on Windows, where one job had passed
  Go's 10-minute package limit. A failure names its shard (`Core tests
  (per-collection, 2/3)`), and `make test-shard SHARD=2` runs the same shard
  locally.
  - **How tests are assigned.** `scripts/go-test-shard.py` picks tests by
    name prefix and keeps the shards even as tests are added. The patterns
    stay under 300 bytes, far below Windows' command-line limit.
  - **Coverage.** `scripts/merge-coverprofiles.sh` joins the shards' profiles
    so each block counts once, for the coverage floors and Codecov.
- **Late-interaction scoring measured and not adopted (SRCH-004).** A new
  tool, `tools/bench/maxsim`, compared today's best-chunk scoring with
  MaxSim over the existing chunks. It used `nomic-embed-text`, the 60 pages
  of `docs/`, and bootstrap confidence intervals.
  - **Plain questions:** MaxSim changes nothing measurable.
  - **Questions that join two topics:** it loses 0.12 nDCG@10. It favours
    a page halfway between the topics over the two pages that each answer
    one.
  - **No server change.** None of the supported providers returns
    per-token vectors, and per-token storage would be ×7.8 even with SQ4.
  - **What did help two-topic questions** was splitting the query and
    keeping each document's best-matching part: +0.05 nDCG@10. It is
    tracked separately.

  The numbers are in docs/BENCHMARK.md.

- **SonarCloud can run through the sonar-scanner (OPS-021).** Automatic
  Analysis ignores `sonar.issue.ignore.*`, so none of the per-rule exceptions
  in `sonar-project.properties` ever applied. `.github/workflows/sonarcloud.yml`
  runs the scanner. It stays idle until the repository has a `SONAR_TOKEN`
  secret and Automatic Analysis is turned off in the SonarCloud project.

### Fixed

- **A failed per-collection restore left no collection files on
  Windows.** The undo moved the previous files back before it closed the
  databases opened from the new ones. Windows refuses to delete or rename a
  directory with open files, so the undo failed. They are now closed first.
- **`topK` from a request sized a buffer up front.** A request with
  `topK: 1000000000` asked for gigabytes before a single vector was scored.
  Exact scans now reserve at most 1,024 results and grow only as far as there
  are results to keep.
- **A backup set with a file where its collection directory belongs passed
  the checksum step on Windows.** It is now refused on every platform.
- **SonarCloud blockers on main.**
  - **Panel endpoint suites.** Two of them declared their tests through a
    helper in another file, so the analysis saw files with no tests. Each
    file now declares its own `test.each`, and the helper checks one row.
  - **Node.js client.** A `waitForReady` test had no assertion; it now
    asserts the call does not reject.
  - **Smaller findings.** A named constant for repeated literals in
    `check-docs-links.py`, explicit default branches in
    `check-source-encoding.sh`, and `dataset` instead of `getAttribute` in
    the chat widget.
- **OPQ panicked on vectors under 8 dimensions (#364).** Training clamps the
  subspace count to the dimension. A vector added after training was then
  encoded with the configured count, past the trained codebooks. Encoding now
  uses the count training produced.
- **A per-collection restore that had to undo its file swap overflowed the
  stack.** The undo closure called itself. It is now a separate function,
  with a test.

- **HNSW recall, the cost of the exact prefilter, and the `auto` thresholds
  (SRCH-013).** The planner benchmark at 2k, 200k and 2M vectors found all
  three.
  - **HNSW recall@10 was 0.74–0.88 and changed between loads.**
    - `coder/hnsw` kept each node's M closest candidates as neighbours. Documents
      stored topic by topic therefore linked only inside their own topic, and a
      search that entered the wrong topic could not leave it.
    - It also ignored `efConstruction` and drew levels from the clock.
    - MDDB now has its own graph with the paper's neighbour-selection
      heuristic, 2M links on layer 0, `efConstruction` 200 (honoured),
      `efSearch` 64 and a fixed seed.
    - Recall@10 is now 1.000 at 20k and 200k vectors. Queries are 3–5× faster
      (0.46 ms against 2.18 ms at 200k), and loading 200k vectors takes 53 s
      instead of 322 s.
    - `coder/hnsw` and our Windows fork of it (WIN-003) are no longer
      dependencies.
  - **The exact prefilter scanned the whole collection.** It now looks up
    only the documents the filter admits. At 200k vectors with a 2% filter,
    p50 dropped from 5.5 to 1.1 ms and p99 from 31 to 1.8 ms. Exact scans
    also keep their top k in a heap instead of sorting every score, so flat
    search at 200k takes 5 ms instead of 20.
  - **`auto` thresholds.**
    - A filter admitting between 5% and a third of the collection leaves HNSW
      short of results. `auto` now sends it to a trained IVF, or else the
      prefilter: 2.5 ms against 36 ms at 10%.
    - `auto` also falls back to a trained IVF before flat.
- **The `mddb-cli` Docker image could not be built.** It copied only `main.go`
  of the CLI's 28 source files, and its build context did not include the Go
  client that `go.mod` points to. It now builds from the repository root:
  `docker build -f services/mddb-cli/Dockerfile .`.
- **`mddb-cli` ignored `MDDB_SERVER`.** The README and the man page
  documented it, but the CLI never read it. It now sets the default server,
  and `--server` still overrides it.
- **Two binaries were committed to the repository.** One was the 44 MB
  server binary at the root, added with #358 in 2.18.8. The other was
  `bin/deadcode`, added with GO-021. Both are removed, root binaries and
  `bin/` are ignored, and the Docker build context excludes binaries built
  in place.

- **`mddb-cli autoindex` converts documents instead of skipping them or
  indexing them raw (#363, AGT-001).**
  - **The bug.** PDF, DOCX and ODT files were skipped as "binary". HTML,
    RTF and TeX were sent as raw text, so tags and control words reached
    the index.
  - **Detection.** Autoindex now recognises convertible files by content
    (`%PDF`, `{\rtf`, the zip main part, or the ODF/EPUB mimetype) or by
    extension (HTML, TeX, CSV, mail).
  - **Conversion on the server.** Autoindex sends these files as files, and
    the server converts them with the same converters `/v1/upload` uses.
    `/v1/ingest`, gRPC `Ingest` and MCP `ingest_documents` accept a file per
    document (`format` + `contentBase64`, or `content_base64` over MCP).
  - **Converted documents** carry `meta.sourceFormat` and `meta.kind` "doc".
    skipDuplicates compares the converted Markdown, so a second run still
    skips unchanged files. Unknown binaries are still skipped.
  - **`--prune`** also removes the messages and attachments of a deleted
    mail file.
  - **One conversion dispatch.** Upload and MCP `upload_file` now share it,
    instead of two copies that had drifted apart, and MCP gained
    `text_only`.
- **Ingest TTLs landed on the wrong documents.** They were applied by
  position, so one skipped or failed document moved every later TTL onto
  the next document. They are now applied by document ID.

- **Hybrid search returned tied results in a different order on every call.**
  Fused results came out of a map and were sorted by score alone. Under RRF,
  ties are common: a document at rank r in one list ties with a document at
  rank r in the other. When the `topK` cut fell inside a tie, even which
  documents were returned changed between identical requests. Equal scores
  are now ordered by document ID, in both RRF and alpha fusion. This covers
  single-collection and cross-collection hybrid search.

- **Changelog links in the 2.17 and 2.18.8 blog posts returned 404.** They
  pointed at `blob/2.17.0` and `blob/2.18.8`, but those releases are tagged
  `v2.17.0` and `v2.18.8`.

- **A metadata-only update left full-text search on the old metadata
  (#362).** `PATCH /v1/update`, gRPC `UpdateDocument` and MCP
  `update_document` re-indexed FTS only when the content changed. Every
  meta key is a BM25F field (`meta.<key>`), so the old values stayed
  searchable and the new ones were not. A metadata change now re-indexes
  the document.

- **Data race between router wiring and the vector index reload after a
  restore (#359).** In the per-collection layout, the first use of the
  collection files after a restore, or at startup, sets every component's
  router again: full-text index, vectors, geo points, TTL, temporal events
  and document storage.
  - **The race.** The vector index reload and request handlers read those
    routers at the same time. Each router was a plain field, so
    `go test -race` failed now and then.
  - **The fix.** Routers are now held in `boltx.RouterSlot`, an atomic
    pointer. A full-text index shares its slot with its per-request query
    views.
- **`-verify-db` reported a stack trace instead of the reason when bbolt's
  check read past the file.** That read is a fatal runtime fault, not a
  panic, so only panics were recognised. The report now gives
  `fatal error: fault (unexpected fault address …)`.

- **The S3 and memory storage backends key their index as bbolt does
  (#360).** The key and language are stored with ASCII letters in lower
  case, and the collection as written. So `README.md` is found as
  `readme.md`, and two spellings of one key leave a single entry.
  - **No bucket is rewritten, because there is nothing to migrate.** MDDB
    keeps the key index of every collection in its local database, which
    DOC-017 already migrates. It moves only document bodies to a backend,
    so no release has written key-index objects to S3.

- **SonarCloud quality gate failed on main after 2.18.8.** It reported
  `gosecurity:S2083`, path traversal, on the collection directory of a
  backup (`db_backup.go`). This is a false positive: the call goes through
  an `os.Root`, which cannot leave the backup directory. That line, and the
  new `os.Root` calls of scheduled backups, now carry the same `NOSONAR`
  justification as the other writes in that code.

- **A float32 vector record whose model name is 2 bytes long was read as
  quantized (#361).** Such a record starts with the byte `2`, the same as
  the quantized format's version byte. `Get`, index loading and chunk reuse
  then failed on it with "truncated record" or skipped it. A record is now
  read as quantized only if it does not decode as a float32 record.

- **A document key finds its document under any spelling (DOC-017).** The
  identifier has always been case-insensitive, but the key index stored the
  key as written. So `README.md` was not found as `readme.md`, and writing
  both spellings left two index entries.
  - **The new rule.** The index now stores the key and language with ASCII
    letters in lower case, as the identifier does. Collections stay
    case-sensitive.
  - **Schema version.** Every database file now records its on-disk schema
    version (`schema_version`/`version`).
  - **Migration.** On first open, 2.18.9 migrates older files before
    serving any read or write: at startup, as each per-collection file
    opens, and when a restore or a replication snapshot installs a file.
    The rewrite is chunked and crash-safe. It merges duplicate spellings and
    keeps the entry that points at an existing document.
  - **Replication.** A follower applying entries from an older leader
    stores them in the new form. Upgrade followers before the leader.
  - **Downgrade.** Restore a backup taken before the upgrade: 2.18.8 finds
    keys written with upper-case letters only by their lower-case spelling.
- **Five-field cron schedules never ran.** The scheduler accepted only
  six-field schedules, so a rule such as `0 9 * * *` (the documented form)
  was stored and silently never fired. Both forms run now, and a schedule
  that does not parse is refused when the rule is created or updated.
- **The extreme-mode batch processor crashed on a cancelled request.** It
  left empty slots that the commit then read; every document now gets an
  answer.
- **Setting a TTL stored an encrypted collection's document unencrypted.**
  REST, MCP and gRPC each had their own set-TTL. None of them encrypted the
  rewritten document, and only REST wrote it to the binlog. gRPC also left
  the read cache stale, so an expired document could be served. There is
  now one implementation that encrypts, writes the binlog and refreshes the
  cache.
- **gRPC `Add` ignored `ttl`.**
- **Listing metadata keys cut values that contain `|`.** REST
  `/v1/meta-keys`, MCP `get_meta_keys` and gRPC `GetMetaKeys` were three
  copies, and each cut a value at its first `|`. They are now one.

## [2.18.8] - 2026-10-29

### Added

- **Delete, update and set TTL by metadata filter (GO-045).**
  - **Endpoints.** `POST /v1/documents:deleteWhere`, `:updateWhere` (merges
    metadata) and `:setTTLWhere`.
  - **Other surfaces.** The MCP tools `delete_where`, `update_where` and
    `set_ttl_where`, and the gRPC calls `DeleteWhere`, `UpdateWhere` and
    `SetTTLWhere`.
  - **What a call takes.** `filter` or `filterMeta`, a `limit` with a
    `cursor` to continue, and `dryRun`. A read-only server answers a dry run.
  - **How it writes.** Every document goes through the normal
    single-document write.

- **Collection aliases (GO-044).**
  - **What an alias is.** A stable name for a collection: `PUT`,
    `GET` and `DELETE /v1/aliases`.
  - **Where it works.** REST, gRPC, MCP and GraphQL accept it wherever they
    take a collection.
  - **How it resolves.** Once per request, before permissions are checked.
    A move is atomic, so a search never mixes two collections.
  - **CLI.** `mddb-cli alias` manages aliases. `mddb-cli reindex-swap docs
    --into docs-v2` copies the documents, waits for indexing and moves the
    alias. The old collection is kept, which is the rebuild path after an
    embedding-model change.

- **BM25 `k1` and `b` per query and per collection (SRCH-018).** They were
  constants in the code.
  - **Where to set them.** `bm25K1` and `bm25B` go on `/v1/fts`,
    `/v1/hybrid-search`, MCP `full_text_search` and `hybrid_search`, and gRPC
    `FTS` and `HybridSearch`. A collection's default goes in its retrieval
    profile.
  - **Precedence.** The request wins over the profile, and the profile over
    1.2 / 0.75. There is no reindex.
  - **Evaluation.** An evaluation configuration takes them too, for example
    `mddb-cli eval --config fts/bm25:k1=2:b=0.75`.
  - **The advisor.** It tries three variants on a stored evaluation set and
    recommends one only when it scores better.
  - **Measured on the MDDB docs.** The defaults stay. `k1 = 2` scored nDCG
    0.749 against 0.739, and a lower `b` or `k1` scored worse.

- **`mddbd -version`** prints `mddbd version X.Y.Z` and exits. The release
  workflow and the snap build run it on the built binary and fail when the
  version does not match the tag (OPS-022).

- **Filter operators: `prefix`, `contains`, ranges, `not`, `exists`
  (SRCH-017).** `filterMeta` could only ask whether a value is one of a list,
  so "files under `internal/`", "modified after September" or "not a test"
  were filtered by the client. A new `filter` field takes one condition per
  metadata key with the operators `in`, `prefix`, `contains`, `gt`, `gte`,
  `lt`, `lte`, `not` and `exists`. It works on `/v1/fts`, `/v1/vector-search`,
  `/v1/hybrid-search`, `/v1/cross-search`, `/v1/search` and `/v1/aggregate`,
  on the six matching MCP tools and on GraphQL `search` and `vectorSearch`.
  Every operator is answered from the metadata index, without reading a
  document body. An unknown operator is a 400 that names it. `filterMeta` is
  unchanged and ANDed with `filter`; the five copies of its index walk are
  now one.
- **`groupBy`: k results per file, author or collection (SRCH-016).**
  Parent mode always kept one hit per document and nothing else could be
  grouped. `groupBy: {key, perGroup}` keeps the `perGroup` best results for
  each value of a metadata key, for each document (chunks) or for each
  collection, on `/v1/fts`, `/v1/vector-search`, `/v1/hybrid-search`,
  `/v1/cross-search`, the MCP search tools (`group_by`) and GraphQL
  `vectorSearch`. Results carry `group` and `groupRank`. A collection's
  retrieval profile may set a default, over REST and gRPC
  (`group_by_key`, `group_by_per_group`). Parent-mode deduplication now runs
  through the same code, and REST and MCP share one implementation of vector
  and cross-collection search instead of a copy each.
- **Indexing status and read-your-writes (GO-042).** A write returns before
  its embedding is computed, so an agent that added a document and searched
  for it by meaning found nothing, and could neither see why nor wait.
  `GET /v1/indexing-status` (and the `get_indexing_status` MCP tool, gRPC
  `GetIndexingStatus`, GraphQL `indexingStatus`, and `indexing` in
  `/v1/stats`) reports queued and failed embeddings, progress and the oldest
  queued job per collection, from counters kept by the queues. Vector, hybrid
  and cross-collection search take `waitForIndex` and `waitForKeys` and
  report `indexing.timedOut` instead of failing; vector search takes
  `readLevel: "indexedPlusPending"` to add still-queued documents that match
  by text. Such results are marked `pendingEmbedding`. `POST /v1/add` and
  `add_document` report `indexing.embeddingQueued`, and the SSE event
  `collection.indexed` fires when a collection's queue drains.
- **MCP toolsets (MCP-003).** `MDDB_MCP_BUILTIN_TOOLS=false` hid every
  built-in tool or none. Each built-in tool now belongs to one of eleven
  toolsets (`search`, `code`, `documents`, `ingest`, `memory`, `schema`,
  `admin`, `geo`, `automation`, `webhooks`, `wordpress`).
  `MDDB_MCP_TOOLSETS=search,code` exposes only those groups, and an MCP API
  key can carry its own `toolsets` (`POST /v1/mcp/keys`, or
  `key:name:search|code` in `MDDB_MCP_API_KEYS`). A tool outside the caller's
  toolsets is not listed and calling it returns `-32601`. With `search,code`
  the `tools/list` schemas shrink from about 17 200 tokens to about 6 600.
- **Symbol lookup and definition spans (CODE-008).** Symbols were names in
  meta with no lines, so "where is this defined and who calls it" took a
  search and a file read per candidate. `GET /v1/symbol` (MCP `code_symbol`,
  GraphQL `codeSymbol`) returns a symbol's definitions with their span,
  references with the definition each sits in, callers, callees, tests and
  siblings, as path + line passages. Spans come from scanners for Go, Rust,
  Java, C, C++, JavaScript, TypeScript, PHP, Python, Ruby, CSS, Terraform and
  assembly, computed at query time — no new index to keep in step. Uses the
  extractor cannot see, such as `x.Method()`, are found through the
  full-text index. Graph retrieval takes `graphKinds` (`callers`, `callees`,
  `tests`, `siblings`) to expand by those relations.
- **Passages instead of documents (AGT-002).** Lines came back only in
  chunk modes, the path sat in `meta.path`, and nothing said which definition
  a hit was in, so an agent assembled a location from three places and then
  read the file anyway. `format: "passages"` on `/v1/fts`,
  `/v1/vector-search`, `/v1/hybrid-search`, `/v1/cross-search`, the five MCP
  search tools and GraphQL `fts`/`vectorSearch` returns, per hit, the path,
  a line range, the enclosing definition, the text and its token estimate.
  Finding a CSS declaration in a 4 KB stylesheet takes one call and 292
  bytes. A collection profile may make it the default, and the search
  advisor recommends it for code. Without `format` nothing changes.
- **`mddb-cli autoindex [path]` (AGT-001).** Loading a directory meant a
  Markdown-only shell script or a hand-built bulk request. One command now
  indexes a directory or repository: git-aware file list (or sensible
  exclusions outside git), binary and oversized files skipped by content,
  documents keyed by path with `path`, `extension`, `kind`, `language`,
  `size`, `modified`, `gitCommit` and `gitBranch` meta, batches with
  `skipDuplicates` so a second run rewrites only changed files, `--prune` for
  deleted files, `--dry-run` for the plan, C/C++ include roots stored as
  `code.includePaths`, and a retrieval profile from the search advisor.
  This repository (1455 files, 14 MB) indexes in 41 s and re-checks in
  0.5 s. The server classifies by its own table, now served at
  `GET /v1/code-languages`; the Go client gained `CodeLanguages` and
  `SearchAdvisor`.
- **Reference coding (AGT-003).** There was no way to keep another
  project's code next to yours and ask how it solved something.
  `mddb-cli reference add|list|update|remove|search` shallow-clones a
  repository on the client (https, ssh only) and indexes it into a
  collection marked `code.role: "reference"`, with the repository, commit
  and licence in its description and `meta.license` on every document.
  Cross-search takes `searchType: fts|hybrid` (fused across collections by
  rank) and the selector `role:reference`; four read-only MCP tools —
  `reference_search`, `reference_symbol`, `reference_examples`,
  `reference_dependencies` — answer in passages. The server never clones and
  never takes a repository address. New guide: docs/REFERENCE-CODING.md.
- **Conditional writes and a Deep Agents backend (INT-021).** Reads and
  writes return a document `revision`; `expectedRevision` on `PATCH
  /v1/update` and `POST /v1/add` (gRPC `expected_revision`, MCP
  `expected_revision`, GraphQL `expectedRevision`) makes the write fail with
  `409` (gRPC `ABORTED`) when someone else wrote in between, so two agents
  editing one document cannot lose an edit. `langchain-mddb` gained
  `MddbBackend`, a Deep Agents filesystem backend (ls, read, write, edit,
  glob, grep, delete, upload, download, history) over one collection.
- **Retrieval evaluation (SRCH-019).** Choosing a search configuration was
  guesswork. A collection now keeps an evaluation set: queries, the keys
  that should answer them, and optional grades. `POST /v1/eval`, the MCP
  tool `run_eval` and `mddb-cli eval` score up to 8 configurations on it.
  Each gets recall@k, nDCG@k, MRR, p50/p99 latency and returned tokens.
  `/v1/eval-queries` and the MCP tool `add_eval_query` manage the set. With a
  set stored, the search advisor recommends from the measurement.
  `mddb-cli eval --fail-below recall@10=0.8` gates CI. A 20-question set for
  the MDDB docs ships in `tools/bench/evalsets/docs.json`, and its results
  are in `docs/BENCHMARK.md`. A Go test runs that set with BM25 on every
  build.
- **Retrieval gain (AGT-004).** MDDB had a context budget but did not count
  what it returned or saved. Searches now count tokens returned and tokens
  avoided, meaning whole documents minus the passages or chunks returned
  instead. They also count searches by type, algorithm and fusion. The
  counts are kept per day in the database and survive restarts. They are
  reported by `GET /v1/gain`, the MCP tool `get_gain`, `mddb-cli gain`, a
  card on the panel's System page, and three Prometheus counters. Counts
  only: no queries or keys. `tools/bench/agent` compares grep-and-read with
  MDDB passages on 15 find-the-code tasks over this repository. Vector
  passages found the same 13 answers as grep with 0.6× the tokens of grep's
  best case, in one call per task (`docs/BENCHMARK.md`).

### Fixed

- **Bugs found while raising test coverage to 97% per file.**
  - **A cancelled gRPC `AddBatch` crashed the server.** It hit a nil
    document. Each document is now reported as failed.
  - **A batch document whose metadata index failed was counted twice,** as
    both failed and added, and its write hooks still ran. It is now counted
    once, as failed.
  - **Batch errors did not say which document they were about.** They now
    name its key.
  - **A batch now trims revisions to `MaxRevisions`** in the same code as
    single writes.
  - **`memory_summarize` crashed on a short session ID.** This affected both
    MCP and `POST /v1/memory/summarize`, on any session ID shorter than eight
    characters, which MCP `memory_add_message` accepts.
  - **`POST /v1/mcp/keys` crashed when the keys bucket was missing,** for
    example after a restore.
  - **Startup crashed with automations disabled** (`MDDB_AUTOMATIONS=disable`)
    while the binlog was on. The binlog is on when enabled explicitly, or
    when replication runs as leader.
  - **A data race on the HTTP/3 server during shutdown.** The server is now
    created before its goroutine starts.
  - **gRPC `DeleteDocument` returned `INTERNAL` for a missing document.** It
    now returns `NOT_FOUND`.
  - **gRPC answered some input errors with `INTERNAL`.** These were
    `AddSynonym` with a blank term, `AddStopwords` with only blank words, and
    `Classify` with more than 100 labels. They now return
    `INVALID_ARGUMENT`.
  - **`POST /v1/upload` had no request size limit.** The cap was applied
    after the form had already been read, so an upload of any size was
    written to temporary files in full. The body is now capped at 1 GB
    before it is read.
  - **Wiki import lost pages that failed inside a partly successful batch.**
    They were counted neither as imported nor as failed, and their errors
    were dropped. They are now counted as failed, with their errors.
  - **A boolean query starting with `NOT` lost its operators.** The clauses
    after it were joined with the wrong operator, so `NOT java python OR
    ruby` behaved like an AND.
  - **gRPC `Search` returned expired documents.** REST, MCP and gRPC now run
    one metadata search. REST and MCP each had their own copy before.
  - **Panel API client:** passing your own headers dropped `Content-Type`.
    `backup()` sent no session token and did not encode the file name.
    User, group, embedding-config and automation names were not encoded in
    URLs.

- **The server build no longer passes a flag that did nothing (OPS-022).**
  `release.yml`, the snap job and `make build` passed `-X main.Version` to
  `mddbd`, which has no such variable, only the constant `VERSION`. The flag
  suggested the version came from the build. It is gone, and the artifact
  is checked instead.

- **Revisions written within one second overwrote each other
  ([#358](https://github.com/tradik/mddb/issues/358)).** A revision's key is
  its unix second, so a second write in the same second replaced the first
  revision. This affected add, update, batch add and batch update. A new
  revision now takes the next free second for its document. The timestamp
  stays the restore identifier, and existing keys are unchanged.

- **One update path for every transport.** REST, gRPC and MCP each had their
  own document update; the MCP one (also behind GraphQL) skipped the metadata
  index, the revision history, the binlog and the full-text and embedding
  refresh. All four now share one implementation, which also re-extracts code
  symbols when an update changes a code document's content.
- **gRPC `Search` found nothing.** Its index walk cut the document ID out of
  each key as one `|`-separated part, but an ID is `collection|key|lang`. It
  uses the shared walk now.
- **`MddbVectorStore.delete` used a message that does not exist**
  (`DeleteBatchDocument`); it sends `DeleteDocument`.
- **Panel API client: headers, backup and names in URLs.** A call that passed
  its own `headers` replaced the client's instead of adding to them, so it
  went without `Content-Type`, and the token was written into the caller's
  object. `backup()` called `fetch` directly, without the session token, and
  put the file name into the query string unencoded. User names, group names,
  embedding-config IDs and automation IDs and types were also put into URLs
  unencoded, so a name with `/`, `&` or a space reached the wrong endpoint or
  added a query parameter; they are encoded now.

### Changed

- **⚠ A missing document now answers 404 instead of 400 (DOC-018).** This
  covers `POST /v1/get`, `/v1/delete`, `/v1/set-ttl` and
  `/v1/revisions/restore`, and every other REST path that reports a missing
  document or revision.
  - **The body keeps its shape.** It is `{"error":"document not found"}`, or
    `revision not found for timestamp N`.
  - **Who must change.** A client that tests `status == 400` to detect a
    missing document must test for 404 instead. The clients in this
    repository and ssg needed no change.
  - **gRPC already used `NOT_FOUND`** and now does so everywhere, including
    `DeleteDocument`.
  - **Revision restore** was three copies (REST, MCP, gRPC) and is now one.

- **gRPC search runs the shared search code.** `FTS`, `VectorSearch`,
  `HybridSearch` and `CrossSearch` were separate copies of the search, so
  gRPC lacked this release's features. They now call the code REST and MCP
  use, and take `filter`, `group_by`, `format: passages`, the index waits,
  `retrieval_mode` and, on `CrossSearch`, `search_type`. New RPCs:
  `CodeSymbol`, `RunEval`, `AddEvalQuery`, `ListEvalQueries`,
  `DeleteEvalQuery` and `GetGain`. All proto changes are additive. The
  context budget and, on hybrid search, curation rules now apply over gRPC
  as over REST.
- **MCP hybrid search applies curation rules** (pin and hide), as REST
  always did. It also takes `fieldWeights` and `lang`. MCP cross-search
  takes `queryVector` and uses the shared rule for a vector index that is
  still loading.

- **Agent instructions no longer say a document is searchable as soon as the
  write returns.** That holds for full-text search; semantic search waits for
  the embedding. AGENTS.md and the generated skill and rules say how to wait.

- **`rangeMeta` on `/v1/fts` reads the metadata index.** A range on a
  metadata key used to load every matching document to compare its first
  value. It is now folded into `filter`, so it costs an index walk, and a
  multi-valued key matches when any of its values is in range. Ranges on
  `addedAt` and `updatedAt` still read the document.
- **MCP `cross_search` lists `filter_meta` in its schema.** The tool read
  the argument, but its schema did not say so.
- **Panel tests run on Vitest, with per-file coverage.** `npm test` in
  `services/mddb-panel` runs every suite under Vitest (jsdom and Testing
  Library for components; the existing `node:test` files run unchanged) and
  fails when a covered file drops under 97% of lines, statements, functions
  or branches. The API client, the retrieval gain card and the System page
  are covered at 100%; every client method is checked for the URL, method,
  query string and body it sends.

### Documentation

- **The REST API reference is generated by the site builder.** The Swagger UI
  page at `/docs/api/swagger/` loaded `openapi.yaml` from a relative URL that
  404ed, so it showed an error instead of the API. `/docs/api/reference/` now
  has a page for the API, one per tag and one for the schemas, in the site's
  theme and search, readable without JavaScript, with a Try it console on
  every operation. The old address redirects there (301).
- **`openapi.yaml` did not parse with a strict YAML reader.** `sanitized` and
  `keyCollisions` had been written into `IngestOptions` (the request), one
  inside another field's description, which gave a duplicate key; they are
  in `IngestResponse`, where the server returns them. Five operations named
  security schemes `bearerAuth` and `apiKeyAuth`, which are defined as
  `BearerAuth` and `APIKeyAuth`. A top-level `security` now states that every
  operation takes a JWT, an API key or, with auth off, nothing.
- **Section links.** Each h1–h3 in the documentation and the blog has a `#`
  link to its own address (on hover, on focus, and always on touch screens),
  and a linked heading is no longer hidden under the navbar. Following an
  on-page link to a heading whose id starts with a digit threw instead of
  scrolling, and the address bar now keeps the section's fragment. The
  links are written into the HTML by SSG 1.8.82 (`heading_anchors`,
  spagu/ssg#364), so they work without JavaScript; the docs deploy moves from
  SSG 1.8.80 to 1.8.82.

## [2.18.7] - 2026-10-28

### Security

- **Backups are written through `os.Root`.** The backup path was checked by
  `safeBackupPath` and then written by name, so a symlink created in the
  backup directory between the check and the write could lead the temporary
  file, the rename or the collection files out of it. They now go through an
  `os.Root` on the target directory, and the path check itself reads the
  filesystem only through an `os.Root` on the backup directory. SonarCloud
  reported both as blockers (path traversal, filesystem oracle) and failed the
  quality gate.
- **A backup could not target a directory, but tried to.** `to` naming the
  backup directory itself, or a directory in it, passed the check; the
  backup's temporary file was then created beside the target — for the
  backup directory, in the directory above it — before the rename failed.
  Any existing target that is not a regular file is now refused.
- **The Airbyte destination image installs from a hashed lock file, wheels
  only.** It installed version ranges from `requirements.txt`, so a build could
  pick up any new release and run an sdist's setup script; `make lock`
  regenerates `requirements.lock`.
- **mddb-chat: pulldown-cmark 0.13.4 → 0.13.5** (RUSTSEC-2026-0414,
  exponential event growth with wiki links). It is a build dependency of
  `prost-build`, not linked into the binary, but `cargo audit` fails on it.
- **Builds install what the lock files say, without install scripts.** The
  mddb-chat images build with `cargo build --locked`, the chat widget image
  with `npm ci --ignore-scripts`, `scripts/tests/test-panel.sh` the same,
  and `proto/generate-legacy.sh` installs grpcio-tools from wheels only.
- **The benchmark clients read the database password from
  `MDDB_BENCH_PASSWORD`** instead of carrying it in four files.
  `docker-compose.benchmark.yml` and `compare-all-databases.sh` default it to
  the old value, so running the comparison is unchanged; a client started by
  hand says which variable to set.

### Fixed

- **`services/mddbd/Dockerfile.dev` did not build since 2.18.2.** `go.mod`
  replaces bbolt with `./third_party/bbolt` (#333), which the dev image copied
  only after `go mod download`. Air is now the release binary checked against
  its published SHA-256 rather than a `go install` resolving its dependencies
  at build time, downloaded over HTTPS only (redirects included). `docs/DOCKER.md` gave the wrong build context for it and named a make target that does not exist (`make dev-build` is the one).
- **The chat widget's link rendering was a regex that backtracks** on text
  with many `[` and no `](`; a message could stall the page. A linear scanner
  replaces it, checked against the regex on 5,000 random inputs.
- **Chrome extension:** a refresh request from the popup that failed was never
  answered, so the popup waited on it; it now gets `status: null`.
- Panel: form labels are tied to their controls (screen readers announced
  unlabelled fields), number inputs parse with `Number.parseInt(…, 10)`,
  collection names sort with `localeCompare`; Grafana data source and the
  Chrome extension's package script likewise. GitHub Action and Chrome
  extension: trailing slashes are trimmed without a backtracking regex
  (the action's `dist/` is rebuilt). Proto scripts use `[[ ]]`. The GTM
  `<iframe>` on the docs site has a title.
- `docs/config.md` said documents under `MDDB_COMPRESSION_SMALL_THRESHOLD`
  (1 KB) are Snappy-compressed; they are stored uncompressed, Snappy covers
  1–10 KB and Zstd everything above.
- WordPress plugin tests: the `apply_filters` stub had two parameters where
  WordPress's takes any number, and `WP_Query` was defined by `eval` in two
  versions, of which only the first one run existed; it is a stub file now.

### Documentation

- **The site's "What's New" listed 2.11.4** under the 2.18.6 heading; it now
  covers the 2.18 series. Code search and the code graph are on the landing
  page, in [FEATURES.md](docs/FEATURES.md) and in the docs index, which named
  neither.
- **openapi.yaml:** `POST /v1/fts-reindex` takes a JSON body, not a query
  parameter; `/v1/storage` reads in short transactions since 2.18.5, and it
  and `/v1/vector-stats` are scoped to the tenant (403 for another tenant's
  collection); `/health` 503 bodies (`warming_up`, `stalled`, `unhealthy`)
  are described; `code-graph` names calls and references.
- [MCP.md](docs/MCP.md): `code_graph` as the server describes it, and the
  MCP port's plain JSON endpoints (`/tools`, `/tools/call`, `/resources`,
  `/resources/read`, `/events`); the tool-call log named `/mcp/tools/call`.
- [config.md](docs/config.md) lists `MDDB_API_MODE`, `MDDB_GRPC_MODE`,
  `MDDB_HTTP3_MODE`, `MDDB_CODE_MAX_SYMBOLS`, `MDDB_DISK_MIN_FREE`,
  `MDDB_METRICS_PUBLIC` and `MDDB_REPLICATION_SECRET`, read by the server and
  documented only elsewhere.
- API.md counted three edge kinds over a table of four; tool count, binary
  size and version numbers in examples brought up to date; tag and category
  pages have `og:description`.
- Blog: [Why Put Your Code in a Database](blog/2026-10-28-why-put-your-code-in-a-database.md),
  what semantic search, exact-name search and `code_graph` over a repository
  are good for, and where they fall short.

## [2.18.6] - 2026-10-27

### Added

- **Code symbols and graph edges for Go, Rust, Java, Python, Ruby and PHP.**
  These files were tokenised as code but got no `defines`, `uses` or
  `imports`, so `meta.defines=` found nothing in them and the code graph had
  no edges. They now get the same treatment as C: functions, methods and
  types they define; functions they call that they do not define (calls
  through a value, such as `obj.f()` or `$this->f()`, are left out); and their
  imports. `calls` edges connect a caller to the file that defines the
  function. `imports` edges follow Python `from .x import`, Ruby
  `require_relative`, PHP `require __DIR__ . '/x.php'`, Rust `mod x;` and Java
  `import a.b.C` (as `a/b/C.java`). An import without an extension is matched
  against `.py`, `.rb`, `.php`, `.java` and `.rs`. Package imports (Go paths,
  `use` paths, `require "json"`) are recorded as written. Documents stored
  before this version get symbols when they are written again.
- **Terraform, Kubernetes, OpenShift, Kustomize and Ansible files in the code
  graph.** `.tf` and `.tfvars` are now code. Terraform defines and refers to
  things the way its code does (`aws_instance.web`, `var.region`,
  `module.vpc`, `local.tags`), so `meta.defines=var.region` finds the
  declaration. YAML is read by its shape:
  - a Kubernetes object (OpenShift Routes and DeploymentConfigs included)
    defines `Kind/name` and refers to the ConfigMaps, Secrets, claims, service
    accounts and Services it names;
  - a Kustomization imports its resources;
  - an Ansible file defines its task and handler names, and its `notify`
    reaches the handler file.

  Other YAML, and Helm templates, which do not parse, get no symbols. A new
  edge kind, `references`, connects these files to the file that declares
  what they name.

### Fixed

- **`POST /v1/fts-reindex`, `/v1/import-url` and `/v1/import-wiki` lost their
  response after `MDDB_HTTP_WRITE_TIMEOUT` (30 s).** The three ran to the
  end, but net/http dropped the answer written after the deadline and the
  client saw `EOF`, with `response not delivered` in the log. `add-batch`,
  `delete-batch`, `backup`, `restore` (#315) and `vector-reindex` (#347) had
  already been given their own deadline; these three now lift it too. An
  fts-reindex of a collection of a hundred thousand documents takes minutes
  and used to fail this way every time.
- **After a restore, `/v1/stats`, `/v1/vector-stats` and `/v1/storage` kept
  describing the database before it.** The shared statistics snapshot (#349,
  2.18.5) survived a restore and a replication snapshot. On a database whose
  count is slow it was served, with its age, for up to `MDDB_STATS_TTL`
  seconds (300); if the restored file happened to have the same commit
  counter, indefinitely. The snapshot is now dropped with the rest of the
  in-memory state.
- **A tenant user saw every collection in `/v1/vector-stats` and
  `/v1/storage`.** MULTI_TENANCY.md promises that listings return only the
  caller's namespace, and `/v1/stats` does; these two (and gRPC `VectorStats`)
  listed every collection with its document counts and bytes. They are now
  filtered like `/v1/stats`, and `/v1/storage?collection=` naming another
  tenant's collection answers `403`.

### Documentation

- `POST /v1/fts-reindex` in API.md described query parameters and a response
  the server never had; it now shows the JSON body and the `status`,
  `reindexed` and `skipped` fields.

- **A table of the languages mddb reads** in [API.md](docs/API.md#symbols-which-file-declares-this):
  extensions, code search, symbols and graph edges per language.

- **"Used by" on the site and in the README.** daemonports.org, whose search
  over 110,000–120,000 pages runs on mddb, is listed under a "Powers" strip on mddb.tradik.com with a
  link to its live memory and disk figures. The strip labels now meet the
  WCAG 2.2 4.5:1 contrast ratio (they were 3.9:1).

## [2.18.5] - 2026-10-26

### Fixed

- **`GET /v1/stats` never returned on a large database (#349).** Every call
  walked the documents, revisions and metadata index (tens of millions of keys
  on a database of a few million documents) and then read every document
  again for a checksum. The counts now come from one snapshot shared with
  gRPC `Stats`, MCP stats and `/metrics`, computed in a single pass that
  counts and checksums together and stamped with the commit counter: exact
  and immediate when nothing was written since; recounted before answering
  when a count takes under a second; otherwise returned at once with
  `statsComputedAt` and `statsAgeSeconds`, and recounted in the background at
  most every `MDDB_STATS_TTL` seconds. The first call after a start waits up
  to `MDDB_STATS_WAIT` seconds and answers `statsPending: true` instead of
  hanging. The Prometheus scrape no longer walks the database at all.
- **`GET /v1/vector-stats` and `GET /v1/storage` hung the same way (#349).**
  vector-stats walked the documents and every stored vector on each call; it
  now takes its counts from the same snapshot (gRPC and MCP vector stats too).
  The storage breakdown is kept under the same rules, per query, and both
  report `statsComputedAt` and `statsAgeSeconds`.
- **A bulk ingest stopped the whole server, `/health` included, and SIGTERM
  did not end it (#350).** A bbolt read transaction holds the memory map; a
  write that grows the file must remap, waits for every open read, and no new
  read can begin meanwhile. The whole-database walks (`/v1/storage`, vector
  counts, the stats count, the encryption status, fts and vector reindex)
  each held one read transaction for minutes on a large file, so one of them
  during an ingest froze every request. They now read in slices of at most
  10 000 keys or 50 ms, each its own transaction. A file over 1 GiB is mapped
  a quarter beyond its size at start (64-bit, not Windows), so an ingest
  remaps rarely. `/health` no longer waits for the database: after 2 s it
  answers `200` with `status: "busy"` and `databaseWaitSeconds`, and `503`
  `stalled` only after `MDDB_HEALTH_STALL_LIMIT` seconds (300). Closing the
  database files is now a shutdown step under `MDDB_SHUTDOWN_TIMEOUT_SEC`: the
  process exits when the budget runs out, and a second SIGTERM or Ctrl-C exits
  at once.

### Changed

- **`/v1/storage` no longer reports a bucket's `allocBytes` (#350).** It took
  one read transaction over the whole bucket. `inUseBytes` is now the bytes of
  the bucket's keys and values. The Go client keeps the field; it reads 0.

## [2.18.4] - 2026-10-25

### Added

- **Vector index load progress and per-collection readiness (#346).** After a
  restart, vector search answered "loading, please retry" for every
  collection until the last one was loaded, with no progress and no error,
  so a slow load and a hung one looked the same. Collections now load
  smallest first and each answers as soon as its own vectors are in; one with
  no vectors answers at once. `/v1/vector-stats` reports `indexProgress`
  (collections and vectors done and total, percent, ETA, current collection,
  ready collections), `/health` reports it as `vectorIndex`, and the log
  repeats it every minute. A search on a collection still loading answers
  `503` with `Retry-After` and the progress. The five copies of the
  "is the index ready" choice (HTTP, cross-search, two gRPC, MCP) are one,
  and hybrid search and automation triggers use it too.
- **Vector reindex as a job (#347).** `POST /v1/vector-reindex` with
  `"async": true` answers `202` at once with a job;
  `GET /v1/vector-reindex/jobs/{id}` gives its progress (done, percent, ETA)
  and, at the end, its result. A second reindex of the same collection while
  one runs answers `409`. Without `async` the call stays synchronous, and its
  write deadline is now lifted, as for `add-batch` and backups: a large
  reindex used to outlast `MDDB_HTTP_WRITE_TIMEOUT` and the client got `EOF`
  though the reindex finished.
- `docs/SEARCH.md`: what decides how long the index takes to load.

### Fixed

- **gRPC `VectorReindex` stored one whole-document vector instead of chunks
  and never updated the in-memory indexes**, so what it wrote was invisible to
  search until a restart, and **MCP `vector_reindex` ignored the collection's
  quantization**. HTTP, gRPC and MCP now share one implementation (#347).

### Dependencies

- gqlgen 0.17.97 (the GraphQL code is regenerated: its API changed),
  quic-go 0.64.1, golang.org/x/net 0.61.0 (#342).
- npm minor and patch updates in the Chrome extension, the GitHub Action
  (its `dist/` rebuilt), the Grafana data source, the chat widget and the
  panel (#344).

## [2.18.3] - 2026-10-25

### Fixed

- **After a restore or a replication snapshot, writes to the server's own
  data failed until a restart.** The managers of users and API keys,
  collection configurations, automations and their logs, curation rules,
  spelling dictionaries, the audit log and MCP keys kept the database handle
  they were built with, which the restore had closed: every write answered
  `database not open`. They now follow the server's current handle, and their
  in-memory state is reloaded from the restored database; collection
  configurations that exist only in the old database no longer survive the
  restore.

## [2.18.2] - 2026-10-25

### Added

- **A planned restart no longer walks the database (#333).** A clean shutdown
  stores bbolt's freelist with one commit, whatever `MDDB_FREELIST_SYNC` says,
  so the next start reads one page: a 2.5 GB file opened in 0.014 s instead of
  56–60 s. Commits after that start clear it again, so after a crash the open
  still walks, as it must. The shutdown step runs after the queues drain.
- **One storage file per collection (#336).** `MDDB_STORAGE_LAYOUT=per-collection`
  keeps each collection's documents, indexes, postings, vectors, geo points,
  TTL entries and temporal events in `<database>.d/<collection>.db`, and the
  server's own data in the main file. Deleting a collection removes its file,
  so the space comes back at once; after a crash each file is walked on its
  own, in the background. Collection files open in parallel. Backups cover
  every file and restores put them all back. `mddbd -split-collections` and
  `-merge-collections` move a database between the layouts, offline, copying
  and checking every key before deleting it. Replication snapshots are not
  available in this layout (the binlog is); see `docs/STORAGE-LAYOUT.md`.
  The default layout is unchanged.
- **Reads at once after a crash; the freelist is rebuilt in the background
  (#333).** When the freelist is not stored, the database now opens after
  reading its meta pages, the server starts and serves reads, and the walk
  runs in the background (after a sequential prewarm when the file fits in
  memory). Writes get 503 with `Retry-After` and the progress (gRPC
  `Unavailable`, MCP an error) until it ends; `/health` says
  `{"status":"degraded","reads":true,"writes":false,"phase":...,"progress":...}`.
  Measured on a 2.5 GB file, cache dropped: reads served 56 ms after start,
  writes resumed after the 71 s walk. `MDDB_FREELIST_BACKGROUND=false`
  restores the blocking open. This needs a patch to bbolt, which is vendored
  in `services/mddbd/third_party/bbolt` (`MDDB-PATCH.md`); the same patch
  turns a damaged page met during the walk into an error instead of a crash.
  Startup no longer writes to create buckets that already exist.
- **`MDDB_FREELIST_SYNC` defaults to on for files of 4 GiB or more (#333).**
  Past that size a walk after a crash costs minutes to hours; below it,
  commits stay as they were. `MDDB_FREELIST_SYNC_THRESHOLD` moves the line,
  and `true`/`false` still force it. The size is read at start.
- **Prewarm before a walk (#333).** When the open has to walk and the file
  fits in half the available memory (cgroup limit included), the file is read
  sequentially into the page cache first, twice — once is not enough when the
  cache is already full. 1.5 s of reading plus a 0.4 s walk instead of 57 s.
  `MDDB_PREWARM=auto|on|off`.
- **Open progress on `/health` (#334).** During the walk and the prewarm,
  `/health` reports `progress` with `bytesDone`, `bytesTotal`, `percent` and
  `etaSeconds`, and the log repeats it every minute. On Linux the walk's
  progress is estimated from storage reads and stops at 99%.
- **Full-text indexing per collection (#335).** `fts: {enabled: false}` in a
  collection's config stops postings being written, over REST, gRPC and MCP;
  `fts-reindex` of such a collection removes the postings it has.
- **`GET /v1/storage` (#335):** bytes per bucket, key and value bytes per
  collection by bucket and category, and the free space. `?collection=` reads
  only that collection's keys.
- **`mddbd -compact-db SRC -compact-to DST` (#335)** copies a database into a
  new file without its free space, in key order, verified before it reports
  success. `-compact-page-size` sets another page size.
- **The Go client can be imported (#337).** Its module path is now
  `github.com/tradik/mddb/clients/go/mddb/v2`, tagged
  `clients/go/mddb/v2.X.Y` with each release, so
  `go get github.com/tradik/mddb/clients/go/mddb/v2@latest` works. New typed
  methods: `Ingest`, `DeleteBatch`, `Aggregate`, `GetCollectionConfig`,
  `SetCollectionConfig`, `Storage`, `SearchFTS`, `SearchVectors`,
  `SearchHybrid`, `GetVectorStats`, `ReindexVectors` and `CodeGraph`. Existing
  methods keep their signatures. `Status` returns a warm-up answer (503 with
  `warming_up`, phase, progress) as a status, not an error. A context deadline
  can now exceed the 30 s default; `WithTimeout` sets the default for calls
  without one and no longer modifies an `http.Client` passed in with
  `WithHTTPClient`.
- **`docs/STORAGE-TUNING.md`:** disks, filesystems, ZFS, Linux, WSL2, macOS,
  FreeBSD and Windows settings for mddb, with what was measured.

### Fixed

- A custom MCP tool wrapping `hybrid_search`, `code_graph` or `aggregate`
  (added in 2.18.1) was refused in read-only mode: the read-only check had
  its own list of actions, which they never joined.
- CodeQL alert 64: the OAuth authorization endpoint checks the final
  redirect address again before redirecting.
- HTTP and MCP `fts-reindex` reported `"ok"` whatever failed; all three
  transports now share one implementation that reports `"partial"` when
  documents fail, as gRPC already did.
- `docker-compose.ring.yml` gave its nodes Docker's default 10 s to stop, less
  than the server's 15 s shutdown budget; they now get 20 s.
- The `fts-reindex` response schema in `openapi.yaml` listed a `collection`
  field the server never sent and omitted `status` and `skipped`.

### CI

- `bufbuild/buf-action` replaces `bufbuild/buf-setup-action`, which is
  archived and ran on Node.js 20. `snapcore/action-build` and
  `action-publish` still target Node.js 20 upstream with no newer release;
  they keep running under `FORCE_JAVASCRIPT_ACTIONS_TO_NODE24`.

## [2.18.1] - 2026-10-24

### Added

- **OAuth 2.1 on the MCP listener (#322).** claude.ai custom connectors
  accept only OAuth or no authentication, so connecting one meant an MCP
  endpoint without authentication. With `MDDB_MCP_OAUTH_ENABLED=true` the
  listener serves protected-resource and authorization-server metadata,
  dynamic client registration, the authorization-code grant with PKCE (S256)
  and refresh tokens. The consent page asks for an MCP API key, and every
  token stands for that key: it can do what the key can, and deleting the key
  revokes it. Tokens are sealed with `MDDB_MCP_OAUTH_SECRET` and stored
  nowhere. Off by default; API keys work as before.
- **Chunk size and mode per collection (#325).** `embedding: {chunkSize,
  chunkMode}` in a collection's config overrides `MDDB_EMBEDDING_CHUNK_SIZE`
  and `MDDB_EMBEDDING_CHUNK_MODE`, over REST, gRPC and MCP. Embedding,
  vector-reindex and the passages search returns all use it, and
  `vector-stats` reports each collection's effective size.
- **Custom MCP prompts (#323).** `custom_prompts` in `MDDB_MCP_CONFIG` add
  prompts beside the built-in ones, with `{{argument}}` substitution.
- **Custom tools wrap more actions (#321).** Besides `semantic_search`,
  `search_documents` and `full_text_search`, a custom tool can wrap
  `hybrid_search`, `code_graph`, `aggregate` and `fts_languages`.
- **`MDDB_MCP_INSTRUCTIONS_FILE` (#327)** reads the MCP server instructions
  from a file, for text too long for a compose `.env` file.
- **Startup progress (#329).** Each startup phase is logged when it starts and
  with its duration when it ends, and `/health` answers from the first moment
  with `warming_up` and the phase, so a slow start on a large database is
  distinguishable from a hang. A database open longer than 30 seconds logs a
  hint about `MDDB_FREELIST_SYNC`. The container health check allows 60
  seconds to start.

### Fixed

- **Deleting a collection left its vectors behind (#331)**, and, depending on
  the transport, its full-text index, TTL entries, geo points, config,
  binlog entry and S3/memory bodies. A collection deleted and written again
  reported more embedded documents than it held. HTTP, gRPC and MCP now share
  one delete that removes all of it, and the embedding worker skips documents
  deleted while queued.
- **Identifiers were not found in code collections (#326).** A query for
  `conn_open` was split as prose and missed the whole identifier the code
  tokenizer had indexed; it now matches both readings, including in phrase
  search. `disableStem` turned stemming off on the shared index for every
  concurrent search (a data race); it now applies to its own request only.
- **MCP `full_text_search` ignored most of its arguments (#328).** It now runs
  the same search as `/v1/fts`, with `filterMeta`, `disableStem`,
  `disableSynonyms`, `mode`, `distance` and facets. A custom tool's defaults
  are checked against what its action accepts, and an unknown or misspelt
  key in `MDDB_MCP_CONFIG` is an error at startup instead of being dropped.

- **Vector search found nothing for documents whose key contains `#`.**
  Code collections key functions as `file#function`, which is also the form
  the `code_graph` documentation uses. A chunk's index key is
  `<docID>#<chunk>`, and the parent document was recovered by cutting at
  the first `#`, so `t|a0#f|en#0` became `t|a0`, a document that does not
  exist. Every vector hit was dropped, `vector-search` returned `total: 0`
  and `hybrid-search` scored the vector side 0, while `vector-stats`
  counted every document as embedded. Only a trailing `#<number>` is now
  treated as the chunk suffix, in all eight algorithms and in the quantized
  index.
- **SQ4 returned nothing for `topK: 0`.** Every other algorithm treats it
  as the default of 5, so the same request answered differently depending
  on the algorithm named.

### Documentation

- `BULK-IMPORT.md`: sizing a batch — the 32 MB body cap, the job queue, which
  endpoints the import profile applies to, and measured throughput (#324).
- `DEPLOYMENT.md`: startup time and memory on large databases (#329).

### Tests

- `internal/vector` coverage back above 96% (96.2%). It had dropped to
  95.1% since 2.15.4.
- C extractor and `code_graph` tests use generic example code. The example
  in the 2.18 blog post is now an end-to-end test.

## [2.18.0] - 2026-10-24

C, C++ and assembly as code (#319): which file defines a function, what
calls it, and who includes a header.

### Added

- **C, C++ and assembly documents get symbols and graph edges (#319).**
  `.c` and `.h` files used to be indexed as prose unless the client said
  otherwise. Prose indexing stems words, drops `if` and `for`, and stores
  `buf_alloc` as two separate words. C files never got `defines`,
  `uses` or `imports`, so `code_graph` had no edges for them.
  - Extensions: `.c .h` are `c`; `.cc .cpp .cxx .hpp .hh .hxx` are `cpp`;
    `.S .s .asm` are `asm`; `.m4` is `m4`. Every one of them gets code
    tokenizing and code chunking.
  - C extractor (a scanner, not a compiler):
    - `defines`: function definitions, `static` prototypes, `struct`,
      `union` and `enum` tags, `typedef` names, `#define` macros and
      file-scope variables;
    - `uses`: names called in function bodies that the file does not define;
    - `imports`: `#include` targets.

    A non-static prototype is not a define, otherwise every header would
    claim every function it declares. A name written in capitals only and
    invoked at file scope (`REGISTER_HANDLER(...)`, `DEFINE_COMMAND(...) { }`)
    is treated as a macro, not a function.
  - Assembly: `ENTRY(x)` and `.globl` become defines, `call`, `bl` and `jal`
    targets become uses, and `#include` becomes imports.
  - **`code.includePaths`** in collection config (REST, gRPC
    `CodeConfigProto`, MCP `set_collection_config`). With `["src"]`,
    `#include <net/conn.h>` resolves to the document `src/net/conn.h`, as
    `-I` does. `"x.h"` resolves next to the including file.
  - `code_graph` has a new edge kind, **`calls`**, for uses matched to
    defines from C, C++ and assembly documents.
  - Checked on a large open-source C codebase: 15,617 files in about
    5 seconds, and for a widely included header the extractor and `grep`
    agree on the same 730 including files.
- Blog: [MDDB reads C, C++ and assembly](blog/2026-10-24-mddb-reads-c-code.md).

### Fixed

- **MCP `set_collection_config` erased fields it was not given.** The code
  documents that it merges with the stored config, but it assigned `type`,
  `description`, `icon`, `color`, `customMeta` and `maxRevisions`
  unconditionally. An agent that changed only the description cleared the
  icon, colour and custom meta, and reset the revision cap to unlimited.
  The tool also advertised `max_revisions` but never read it. Now only the
  arguments that are sent change, and `max_revisions` works, including `0`.
- **API.md misdescribed gRPC `SetCollectionConfig`.** It said every omitted
  field is left alone. That is true for the fields added in 2.12 and for
  `code`. `type`, `description`, `icon`, `color`, `custom_meta`,
  `max_revisions` and `response_prompt` have always been set as sent, as
  REST `PUT` does. The documentation now matches the code; the code did not
  change.

### Security and dependencies

- `integrations/grafana-datasource`: `dompurify` 3.4.17 (critical advisory),
  `zod` 4.6.7 (high), `serialize-javascript` 7.1.4, `fast-uri` 3.1.9.
- `services/mddb-panel`: `zod` 4.6.7, `body-parser` 2.4.0, `qs` 6.16.1. The
  open `braces` alert was dismissed because GitHub withdrew the advisory
  (GHSA-vfj7-8cjw-p6xm) and no fixed version will exist.
- `integrations/github-action`: `undici` 6.29.1, `dist/` rebuilt.
- `services/mddb-chat`: `ctutils` 0.4.5 (RUSTSEC-2026-0385, non-constant-time
  comparisons; published 2026-10-23, pulled in by `hmac` and `sha2`).
- Docs site on ssg 1.8.80. Both pins in `deploy-docs.yml` match again: they
  had drifted to 1.8.72 for the action and 1.8.67 for the binary. ssg's new
  unread-content warning lists `docs/examples/`, which `content_exclude`
  leaves out on purpose; reported as spagu/ssg#360.
- `.ssg-cache/` is no longer tracked. A local docs build had put it in the
  2.15.4 release commit.

## [2.17.2] - 2026-10-22

Bulk loads, from the same ports index as the last three releases. The first
500 documents into an empty collection took 50 seconds — long enough to lose
the response — and a growing collection loaded at half the speed it could.
No change to the file format or to search results.

### Fixed

- **The first large batch into an empty collection took 50 seconds (#317).**
  A batch's full-text postings, one key per term and document, were written
  in Go map order. bbolt keeps a leaf in memory until the commit splits it,
  and every out-of-order insert shifted the whole leaf, so 500 documents into
  an empty index cost 49.8 s and lost its HTTP response. They are now written
  sorted by key, and the same batch takes 0.55 s. The effect shrinks as the
  tree grows and gains splits, but it never went away.
- **Bulk loads are about twice as fast as a collection grows (#317).** The
  document body was indexed twice: in the main inverted index, and again as
  BM25F's `content` field in the per-field index, with the same tokens and
  counts. The `content` field now reads the main index, which removes a third
  of every batch's index writes. 25,000 port-like documents in 500-document
  requests: 151 s before, 69 s now; at 25,000 documents a request runs at
  260 documents/s instead of 131.

  Databases written by earlier versions keep their per-field `content`
  entries until each document is re-indexed; nothing reads them, and BM25F
  scores are unchanged.

## [2.17.1] - 2026-10-22

A large `add-batch` on a slow disk could take longer than the HTTP server's
30-second write timeout, and its response was then dropped without a word:
the work was done, the client saw `EOF`. Batch writes now always get their
answer, and the timeouts are configurable. Also on the blog:
[The Bugs That Looked Like Success](https://mddb.tradik.com/blog/the-bugs-that-looked-like-success/).

### Fixed

- **A batch that took longer than 30 seconds lost its response (#315).** The
  HTTP server's `WriteTimeout` was fixed at 30 s. net/http does not stop a
  handler at that deadline; it closes the connection when the response is
  written after it. So a large `add-batch` did all its work and the client
  got `EOF`, with nothing in the server's log, and a client that retried sent
  the batch twice. `add-batch`, `delete-batch` and `restore` now lift the
  deadline for their own response, as `backup` already did.

### Added

- **`MDDB_HTTP_READ_TIMEOUT` and `MDDB_HTTP_WRITE_TIMEOUT` (#315).** Go
  durations, default `30s` as before, `0` for no limit. They apply to the HTTP
  API and the MCP HTTP listener.
- **A `response not delivered` warning** for every request whose handler
  finished after the write deadline, with the path, how long it took, and
  which variable to raise. Until now the only sign was a client-side `EOF`.

## [2.17.0] - 2026-10-22

Two reports from running daemonports.org's search on mddb. A filtered search
returned a handful of results where hundreds matched, because the filter ran
after the limit; and a bulk load on spinning disks spent most of its time in
fsync, most of which came from the embedding worker committing three times
per document.

### Fixed

- **The embedding worker commits once per document, not three times
  (#306).** After storing a document's chunks it called `CleanStaleChunks`,
  which opened two write transactions unconditionally: one for chunks past the
  new count, one for the pre-chunking key. Almost no document shrinks, so both
  were usually empty, and each still cost an fsync. A 500-document batch with
  embeddings committed 1,500 transactions in the background; it now commits
  500. `CleanStaleChunks` looks in a read transaction first and writes, once,
  only when something is stale.
- **`filterMeta` on `/v1/fts` and `/v1/hybrid-search` sees every match, not
  the top `limit` (#311).** The text index was asked for the best `limit`
  documents of the unfiltered ranking and the filter was applied to those,
  so it could only keep what happened to rank there: 100 documents matching
  query and filter, `limit: 50`, and the response held 7. The filter now
  runs over every text match and the limit after it. `rangeMeta` and `boost`
  on `/v1/fts` had the same order and get the same fix — a boost can now lift
  a document from below the limit, which was what it was for. The index
  scored every match already; only the truncation moved.

### Added

- **`mddb_db_write_transactions_total`.** The number of write transactions
  committed to the database file, read live from its meta page. Its rate per
  request is what a bulk load costs on a disk where fsync is slow, which until
  now took dtrace to see. DEPLOYMENT.md has a new section, *Spinning Disks and
  fsync*, with the commits each kind of write makes and when `sync=disabled`
  is a reasonable trade.
- **`facetScope: "all"` on `/v1/fts` (#311).** `facetBy` counted over the
  returned page, so the counts depended on `limit`. With `"all"`, they cover
  every document that matched the query and filters, and `matched` reports
  how many there were. Counted from the metadata index rather than by loading
  documents: 11 ms over 19,823 matches. `"returned"` stays the default, and
  `total` keeps meaning the number of results returned.

## [2.16.1] - 2026-10-22

A security release with no change in behaviour. The 2.16.0 binaries and
images were built with Go 1.27.1, which carries twelve vulnerabilities
reachable from mddbd's HTTP and TLS paths; upgrade if mddbd is exposed to
clients you do not control.

### Security

- **Go 1.27.3 and `golang.org/x/net` v0.60.0.** govulncheck reported twelve
  vulnerabilities reachable from mddbd under Go 1.27.1: `net/http` and its
  HTTP/2 transport (GO-2026-6603, -6605, -6610, -6611, -6612, -6613, -6617),
  `crypto/tls` (GO-2026-6607), `crypto/x509` (GO-2026-6809), `net/textproto`
  (GO-2026-6608) and `html/template` (GO-2026-6599, -6600). The toolchain
  pin in every `go.mod` and `go.work`, the `golang` builder images and the
  `GO_VERSION` of the CI workflows move to 1.27.3; govulncheck now reports
  none reachable.
- **mddb-chat: `quinn-proto` 0.11.19, `rustls` 0.23.46, `rustls-webpki`
  0.103.16, `webpki-root-certs` 1.0.10.** `cargo audit` failed on eleven
  advisories (RUSTSEC-2026-0338 to -0342, -0346 to -0349, -0382, -0383).

### Changed

- **gosec is pinned to a commit (`9b318063`) instead of v2.28.0.** Go 1.27.3
  writes export data version 5; gosec releases up to v2.29.0 ship
  `golang.org/x/tools` v0.49.0, which cannot read it, so every package failed
  to type-check and the SAST job failed.

### Fixed

- **`replication_stream_test.go` passes golangci-lint again.** Four tests
  dropped the error of a cancelled `StreamBinlog`; a helper,
  `awaitCancelled`, now checks it is `context.Canceled`.
- **Coverage floors hold under Go 1.27.3.** Go 1.27.1 wrote inflated
  statement counts into coverage profiles (a six-statement block in
  `routes.go` was counted as twenty), which hid how much of four tracked
  areas was untested. Under 1.27.3 they read 3–5 points lower and four fell
  below their floor. The floors stay; new tests cover what was missing: the
  temporal and spell routes appear only with their managers, a restore that
  cannot move the live database aside leaves it serving and never installs,
  a sentiment-only trigger fires inside its window and not outside it, and
  `DirectClient.Add` returns the error for a document without a key.

## [2.16.0] - 2026-10-11

One feature, asked for by the operator of the public `versions` MCP server:
the log did not say which packages clients asked for, nor which lookups
came back empty.

### Added

- **A log record per MCP tool call, and per-tool counters.** With
  `MDDB_MCP_LOGGING_ENABLED=true` the server logged one line per HTTP request
  on the MCP listener: method, path, status. Every tool call is a `POST /mcp`
  with status 200, so from that log a `version_check` for `golang` and a lookup
  for a package the database does not hold were the same line. An operator
  asking "what do clients query, and what do they ask for that we do not
  have?" had nothing to read.

  Each `tools/call` now also writes a `MCP tool call` record on every transport
  (Streamable HTTP, SSE, `/mcp/tools/call`, stdio): the tool name, the `query`
  argument (cut to 200 characters), `hits` and `found` read from the result's
  `total` or `results`/`documents` array, the duration, and the caller the HTTP
  middleware resolved (`key_name`, `client_ip`, `session_id`). A failed call
  is logged at `WARN` with `error`. Behind the same switch as the request log;
  `MDDB_LOG_FORMAT=json` makes the fields parseable by a log shipper.

  Independent of the switch, three counters land in `/metrics`:
  `mddb_operations_total{operation="mcp_tool_call"|"mcp_tool_miss"|"mcp_tool_error",label="<tool>"}`.
  `MCPHandler` gained `HandleContext` and `HandleWithNotifierContext`, which the
  HTTP transports call with the request's context so the record can say who
  asked; `Handle` and `HandleWithNotifier` are unchanged for existing callers.
  Documented in [docs/MCP.md](docs/MCP.md#request-logging) and
  [docs/TELEMETRY.md](docs/TELEMETRY.md#mcp-tool-calls).

## [2.15.4] - 2026-10-02

Four production bug reports (#266, #267, #269, #270) and the bugs of the same
kind found while fixing them. Most of these bugs failed silently: a search
returned less than it should, a follower fell behind, or a backup was written
that could not be restored.

### Fixed

- **Vector search panicked on a quantized collection whose quantization had
  been changed (#269)**. The report showed about 15 panics per 10 minutes:
  `index out of range [384] with length 384` in `CosineSimInt8`. 384 bytes is
  a 768-dimension vector stored as int4. A collection changed from int8 to
  int4 (or back) holds both types, and every vector was scored as the type
  the collection started with. Each vector is now scored as its own type, and
  the similarity functions never read past a payload.

- **The same class of bug in every search algorithm**. A collection can hold
  embeddings from two models until a reindex replaces the old ones. A test
  that puts 384- and 768-dimension vectors into each index found:
  - flat, IVF, PQ, OPQ, SQ, SQ4, BQ and the HNSW fallback returned vectors of
    the other dimension with a score of 0, and a threshold of 0 let them
    through as matches;
  - PQ training panicked on such a collection. Training runs in a background
    goroutine after a reindex and when a collection doubles, so the panic
    **ended the server process**;
  - SQ4 kept codes of the old dimension after retraining, and the next search
    panicked.

  Every algorithm now compares a query only with vectors of its own
  dimension. Trained indexes train on the dimension most vectors have. Every
  training call is protected, so a future bug of this kind costs one
  collection its trained structure instead of the whole server.

- **IVF kept a re-added document in its old cluster** as well as its new one,
  so it could still be returned with the vector it had replaced.

- **The filtered HNSW fallback never matched a chunk**. It compared chunk keys
  (`doc#0`) with the filter's document IDs (`doc`). Filtered searches that
  needed the fallback returned nothing.

- **HNSW lost chunks in collections whose documents are rewritten in place
  (#267)**. The report counted 642 panics in a week, all in collections whose
  keys are reused: `HNSW Add panicked ... nil pointer dereference`. Each panic
  left a chunk unsearchable until a reindex. An overwrite deleted the old node
  through the graph library, whose `Delete` leaves other nodes with one-way
  edges to the removed node. A later search descended onto that node and
  dereferenced nil. Nodes are no longer deleted from the graph. Overwritten
  and removed documents become tombstones that searches skip, and a rebuild
  drops them once they make up half the graph (previously a fifth). A rebuild
  costs one add per live vector, so this works out to one extra add per
  overwrite. Reproduced exactly (`round 1, key 97: hnsw add panicked`) and
  fixed.

- **A follower starting from LSN 0 received about 1 KB and then nothing for
  hours (#267)**. The leader read its whole binlog into memory before sending
  the first entry, and the reporter's binlog was 20 GB. The binlog is now read
  one entry at a time and sent as it is read. Three related ways a follower
  lost entries without an error:
  - an entry written between reading the history and subscribing to new
    entries reached neither. The stream now subscribes first;
  - a follower more than 4096 entries behind, for example during a bulk
    import, had the excess dropped. The stream now detects the gap in LSNs,
    including a gap at the very end of a burst, and reads the missing entries
    back from the binlog file;
  - a follower reconnecting under the same ID had its new stream closed and
    its record removed by the old stream's cleanup. That is why
    `mddb_replication_followers_connected` showed 0 while data flowed.

- **A crash during a binlog append stopped the server from starting, or
  stopped replication**. An incomplete last entry was fatal at startup. When
  the tear fell inside the first eight bytes, the entry was kept, and because
  the file is opened for appending, every later entry landed after bytes no
  reader could get past. The incomplete entry is now dropped on open, with a
  warning.

- **`/v1/backup` produced files that could not be restored (#266)**. The HTTP
  and MCP backups copied the database file while writes were landing. A copy
  taken that way mixes pages from different commits, and bbolt refused it at
  restore (`freepages: ... needs to be < than key of the next element`). All
  three backup paths now copy through a read transaction, as gRPC already
  did. The HTTP backup also lifts the 30-second write timeout for its own
  response. Before, a large backup got no response at all
  (`curl: (52) Empty reply`) while the file was still being written.

- **Restoring a damaged backup left the server with no database (#266)**.
  The backup was checked only by opening it read-only. That open skips the
  freelist walk, which is where a damaged file fails, so a damaged backup
  passed. The panic came afterwards, once the live database had been moved
  aside and past the rollback. Restores and follower snapshots now have to
  pass bbolt's full integrity check before the live file is touched, and the
  server keeps serving the database it had.

- **Integrity checks run in a separate process**. On a damaged file, bbolt's
  freelist walk panics in a way the process running it cannot contain: its
  goroutine can fault after the panic, or stay blocked holding a read
  transaction, which is why `bbolt compact` hangs (#270). The server runs
  every check as a second copy of `mddbd` and reads its exit status.

### Added

- **Every backup is checked before it is kept**. A consistent copy of a
  healthy database always passes, so a failed check means the **live**
  database is damaged. The backup reports this while the server is still
  serving, before a restart finds it (#270). Set `MDDB_BACKUP_VERIFY=false`
  to skip the check. `MDDB_VERIFY_TIMEOUT` (default `1h`) limits how long a
  check may run.
- **`mddbd -verify-db FILE`** runs bbolt's full integrity check on a file.
- **`mddbd -repair-db FILE -repair-to NEW`** rebuilds a damaged database by
  copying every bucket and key it can still read into a new file, then checks
  the new file. Users, API keys and configuration are copied too. The repair
  lists any bucket it could not read to the end (#270).
- **`MDDB_FREELIST_SYNC=true`** writes the freelist on every commit, so
  opening the database reads one page instead of walking the whole file. The
  reporter of #270 measured over 40 minutes for that walk on a cold spinning
  disk.
- A damaged database at startup is reported with the remedy, instead of a raw
  panic.
- [docs/BACKUP.md](docs/BACKUP.md) covers backup, restore, checks and repair.
- **Blog posts can be listened to.** Each post has a "Listen" button next to
  its date, and the visitor's own browser voice reads the post (ssg 1.8.66
  `listen:`). Nothing leaves the device and nothing is generated at build
  time. Browsers without speech synthesis never show the button. The docs
  site moves to ssg 1.8.67, and its two pins in `deploy-docs.yml` match
  again: they had drifted to 1.8.62 for the action and 1.8.58 for the binary.

### Changed

- Changes that keep the API the same but behave differently:
  - a vector query of a different dimension than the stored vectors returns
    no results from every algorithm, including SQ4, which used to score a
    shorter query;
  - an HNSW graph is rebuilt when half of it is tombstones, previously a
    fifth.

### Dependencies

- All open Dependabot updates (go-minor-patch, docker-minor-patch,
  npm-minor-patch and the grouped npm/uv security bumps) are included, which
  closes the open Dependabot alerts: `@grpc/grpc-js` 1.14.5,
  `brace-expansion`, `undici`, `dompurify` 3.4.16, `moment` 2.31.0 and
  `urllib3` 2.8.0.
- Go 1.27.1 everywhere: the Docker images moved to it with the
  docker-minor-patch update, so the toolchains and CI pins follow (15 pins).
- `govulncheck` now runs through a gate, `scripts/govulncheck-gate.py`. The
  gate fails on every vulnerability our code reaches, except those listed in
  `.github/govulncheck-ignore.txt`. Each entry names one advisory at one
  module version and gives the reason. The first entry is GO-2026-6443:
  the Go vulnerability database lists `google.golang.org/grpc` v1.84.0 as
  affected, but the fix (grpc-go #9365) was cherry-picked into v1.84.0 as
  #9370 before the release, and mddb does not use xDS. Without the gate,
  that one wrong entry failed every PR and every daily scan.
- Not changed: `npm audit` in `integrations/grafana-datasource` still reports
  `react-router` inside `@grafana/ui`. The only fix it offers is a downgrade
  of `@grafana/ui` from 13 to 11, and Grafana provides these packages at
  runtime rather than the plugin shipping them.

## [2.15.3] - 2026-09-25

Completes the 2.15.2 fix, which was only half a fix for five of the
algorithms.

### Fixed

- **IVF, PQ, OPQ, SQ and SQ4 still found nothing in a collection created
  after startup** — the 2.15.2 notes said these algorithms now see documents
  embedded after startup. For HNSW and BQ that was true. For these five it
  was true only in collections that already existed at startup. We checked on
  the released 2.15.2 image: three documents ingested into a new collection
  with no reindex. `flat`, `hnsw` and `bq` found all three, and `ivf`, `pq`,
  `opq`, `sq` and `sq4` found none.

  These five search a trained structure: clusters, codebooks or scales.
  2.15.2 gave them the vectors, but a collection is trained only at startup
  and on a reindex, and an untrained index answered every search with
  nothing. The index now trains the collection itself. The first search on a
  collection that was never trained trains it and waits for the result. A
  collection that has doubled since its last training is retrained in the
  background while searches carry on, so a collection that grows to N vectors
  is trained about log2(N) times. After this change, all eight algorithms
  found all three documents without a reindex.

- **A vector added while training ran could be left out of the trained
  structure** — training works on a snapshot. A vector added after the
  snapshot was taken stayed in the collection but got no code or cluster, so
  it could not be found until the next retrain. This already affected the
  background training after `vector-reindex`. The new structure now includes
  such vectors.

### Tests

- The server test searches with every algorithm. It used to count the
  vectors each index held, and that check passed on 2.15.2. Three unit tests
  asserted that "an untrained index returns nothing", which is how this bug
  got into the tests. They now assert that the first search trains.
  New tests cover when a collection is due for training, retraining after
  it doubles, a vector added during training, and concurrent add, search
  and retrain under `-race`. `internal/vector` coverage is 96.4%.

## [2.15.2] - 2026-09-25

A search-correctness fix: every index now sees what the worker embeds.

### Fixed

- **HNSW, IVF, PQ, OPQ, SQ, SQ4 and BQ did not see documents embedded after
  startup** — found while verifying 2.15.1. Three documents ingested with no
  reindex, then searched with each algorithm on the released 2.15.1 image:
  `flat` found all three, `hnsw`, `ivf`, `sq` and `bq` found **none** —
  each answering from the index that was asked for, with no error and no
  fallback. After a restart all of them found all three, because startup
  reloads every index from the store; a document added after that restart was
  again visible to `flat` alone. A restart or `vector-reindex` hid the bug,
  which is why it looked fine to anyone who checked after one.

  The embedding worker held a reference to the flat index and nothing else.
  It now writes through the same path as reindex, so each chunk reaches every
  index, and disk-only collections still go to the quantized index alone.
  The same blind spot, fixed the same way:
  - chunks a shrinking document no longer has were removed from `flat` only,
    so the other algorithms kept returning passages that no longer existed;
  - the gRPC reindex and the replication applier (followers) wrote to `flat`
    only.

- **Changing the embedding provider at runtime reset the queue to 1000** —
  the restart path hard-coded the size instead of reading
  `MDDB_EMBEDDING_QUEUE_SIZE`. The worker is now built in one place.

### Tests

- The test server built only the `flat` and `quantized` indexes, so no
  server test had ever run against the other seven — how this went unnoticed.
  It now uses the production constructor. New tests fail on 2.15.1 and pass
  here: a document embedded after startup reaches every index, and stale
  chunks leave every index.
- `internal/vector` coverage 94.2% → 96.3%: every vector write reaches the
  binlog when one is attached (the replication contract), a store without
  its bucket refuses writes with an error, `GetVectors` (disk-only search)
  returns what was stored and only that, and every searcher handles filtered
  search edges alike.

## [2.15.1] - 2026-09-24

A bug fix reported from production, a security fix, and every open
dependency and security update in one place.

### Fixed

- **One unusable vector could cost a collection its whole HNSW index, and a
  reindex reported `"failed": 0` (#252)** — reported from a 2.15.0 deployment
  as HNSW panics during a bulk reindex. Reproduced, and the report
  understated it: four vectors into an empty collection, the first of them
  empty, left three panics and **no usable graph node** — while
  `CollectionSize` counted all four and every later search fell back to brute
  force.

  An unusable vector became the graph's entry point, and the graph library
  compares every new node against it, so every later add in that collection
  failed. The panic was caught and logged at INFO, the vector was already in
  the flat fallback, and the reindex counted the document as embedded.

  The unusable vectors came from the providers. OpenAI and Voyage sized their
  answer by what came back rather than by what was sent and placed each
  embedding by its `index`: a short answer or a skipped index — which a
  rate-limited upstream produces — left **nil vectors returned with a nil
  error**. Ollama returned an empty inner vector unchecked, and Cohere checked
  the count but not each vector. They were persisted before indexing, so a
  restart loaded them back in random map order, which is why the reporter saw
  the loss as "probabilistic, not deterministic per-document".

  Fixed at every layer, because each covers a path the others do not:
  providers refuse to answer with an unusable vector; every index refuses an
  empty one before storing it, and HNSW refuses one whose length differs from
  its collection's; and the reindex (HTTP, gRPC and MCP) now reports each
  such document as **failed**, naming the chunk and the cause. Vectors already
  persisted by 2.15.0 are skipped and named at startup; a plain
  `POST /v1/vector-reindex` replaces them.

### Security

- **A path outside the backup directory revealed what it named** — the path
  confinement for restore and the geo CSV loader called `lstat` on the
  candidate before checking it lay inside the directory. For any path on the
  host the three outcomes came back as three different errors — "not found"
  (echoing the absolute path), "not a regular file", "escapes its directory" —
  an oracle for the existence and type of arbitrary files. The containment
  check now runs first, so every such path gets one answer.
- **rustls 0.23.45 in mddb-chat** (RUSTSEC-2026-0285: TLS 1.3 handshake
  messages accepted across encryption level boundaries). Dependabot had not
  raised it; it surfaced when `cargo audit` was run directly. `chacha20`
  0.10.1, yanked by its author, moves to 0.10.2.
- **All five open Dependabot alerts closed:** `js-yaml` 4.3.2 in the panel,
  `browserslist` 4.29.1 and `baseline-browser-mapping` 2.11.26 in the Chrome
  extension and the GitHub Action.
- Two findings that cannot be fixed from this repository are now documented
  where the next audit will look: `react-router` in the Grafana datasource
  (not shipped — `@grafana/*` is external — and `npm audit fix --force` would
  downgrade `@grafana/ui` to 11.x), and `nltk`/`setuptools` in the Airbyte
  destination (pinned exactly by `airbyte-cdk`, unreachable from this
  connector, tracked upstream as airbytehq/airbyte-python-cdk#1146).

### Changed

- **Dependencies:** the npm minor/patch group (#250, 19 updates across five
  directories) and the security bumps that superseded #241 and #253–#258,
  consolidated because they touch the same three lockfiles.

## [2.15.0] - 2026-09-08

A bulk import no longer loses vectors in silence. Everything else here is the
duplicate detector and the documentation site.

### Fixed

- **A bulk import could leave most of a collection without vectors, and the
  API called it a success (#232)** — the embedding queue held 1000 jobs,
  hardcoded, and a write that found it full threw the job away. `Enqueue` has
  always returned `false` to say so and no caller has ever read it, so a
  4,000-document import answered `{"added":4000,"failed":0}` with 1,002
  documents embedded. The rest were stored and unreachable by vector or hybrid
  search, and the only trace was one log line per lost document.

  Measured on the same 1,500-document batch, before and after:

  | | Embedded | Reported | Ingest |
  |---|---|---|---|
  | Before | 1,002 of 1,500 | `failed: 0` | 0.04 s |
  | After | **1,500 of 1,500** | `failed: 0` | 4.3 s |

  A write now waits up to `MDDB_EMBEDDING_QUEUE_WAIT` (default 5s) for room
  before giving up, which turns a large import into backpressure rather than
  loss: the queue drains continuously, so waiting costs seconds and saves the
  vectors. **This makes a bulk ingest slower than in 2.14.** Set the wait to
  `0` for the previous behaviour, and `MDDB_EMBEDDING_QUEUE_SIZE` now sets the
  queue depth that could not be changed before.

  When a document *is* dropped, three places say so instead of none: the batch
  response carries `embeddingDropped` (omitted when zero, so a healthy import
  is unchanged), `GET /v1/vector-stats` gained a `queue` block reporting size,
  depth, the running dropped count and the configured wait, and the batch logs
  one summary line naming the remedy. `embedded_documents` below
  `total_documents` used to have two indistinguishable causes — still working,
  or gave up — and `queue.depth` is the difference.

  Repair is unchanged and needs no flag: `POST /v1/vector-reindex` embeds
  exactly the documents that have no vector. (An earlier note on #232 claimed
  otherwise; that was a misreading of a second run, corrected on the issue.)

- **A near-duplicate group named its pages only if you also downloaded their
  bodies** — `find_duplicates` in `minhash` mode filled each result's `key`
  inside the `includeContent` branch, so the cheap question ("which pages are
  near-duplicates?") could not be answered without the expensive one: on a
  4,000-page site, megabytes of Markdown to learn a handful of names. The
  `exact` and `similar` modes have always enriched their groups
  unconditionally; this one now does too, and the body still costs extra.

### Added

- **`MDDB_EMBEDDING_QUEUE_SIZE` and `MDDB_EMBEDDING_QUEUE_WAIT`** — the depth of
  the embedding queue, and how long a write waits for room in it. Both were
  fixed constants; see the ingest fix above for why the second one has a
  non-zero default.

### Changed

- **The `find_duplicates` MCP tool now describes its third detector.** The
  schema offered `exact`, `similar` and `both`, so an agent reading the tool
  list had no way to know `minhash` existed — the HTTP API has accepted it
  since SRCH-002. The description now says what each of the three compares:
  a content hash, the words, or the meaning.

## [2.14.1] - 2026-09-08

Documentation site only. The server, CLI and clients are unchanged from
2.14.0 — this release carries no code, and the binaries it publishes differ
from 2.14.0's by their version string alone.

### Fixed

- **Cloudflare was rewriting the email addresses inside our own documentation**
  — every address it finds becomes a `/cdn-cgi/l/email-protection` link reading
  `[email protected]`, and it does not distinguish an address from an example.
  `docs/TLS.md` published the certificate command as
  `-subj "/CN=[email protected]/O=Acme Inc/C=US"`: a command a reader copies, and
  a certificate subject that comes out wrong. Eight pages also linked to
  `/cdn-cgi/l/email-protection`, which 404s on this site, and a crawl reported
  each of them.

  `<!--email_off-->` turns the rewriting off for a region, but `html/template`
  strips HTML comments while parsing — silently, and long before this site
  existed — so a theme cannot write one directly. SSG 1.8.57 documents the way
  through (`{{ "<!--email_off-->" | safeHTML }}`), which is now a pair of
  partials wrapping the body of every page, with the two verbatim documents
  carrying the literal comment.

- **The API reference was in the footer of every page and in no sitemap** —
  `/docs/api/swagger/` is copied verbatim rather than rendered, so it never
  became a page and no branch of the sitemap could reach it. SSG 1.8.57 lets a
  `static_sources` entry say it is a document (`sitemap: true`); it is now
  listed at priority 0.8, like any other page.

### Changed

- **SSG 1.8.56 → 1.8.58** for the documentation site. 1.8.57 is what made the
  two fixes above possible; 1.8.58 gives the API reference's sitemap entry a
  `<lastmod>` (it was the one entry of 80 without one, a regression in the
  day-old feature the entry depends on) and fixes the setting this repository
  reported as inert: `taxonomies: { tag: { sitemap: false } }` parsed,
  validated and did nothing (spagu/ssg#259).

  The tag archives stay indexable. `sitemap: false` was what we reached for
  when they were `noindex` orphans, but consolidating 23 thin terms into 11
  real ones and linking them from every post left pages worth indexing —
  keeping them out of the sitemap now would throw that away to use a setting
  that has since been fixed.

## [2.14.0] - 2026-09-08

### Added

- **MCP clients can stay on an older spec revision, and operators can pin one**
  — MDDB answered every handshake with a hardcoded revision and never read the
  one the client asked for. The `MCP-Protocol-Version` header was described in
  the transport's own documentation and never read either, so a client asking
  for a revision MDDB cannot speak was answered as though it could.

  A client and a server do not upgrade on the same day. MDDB now keeps a list of
  the revisions it can speak, newest first, and negotiates per the spec: ask for
  one it speaks and it agrees; ask for one it does not and it names its own,
  leaving the choice to you; ask for nothing and you get the newest. The header
  is honoured, and a revision MDDB cannot speak is refused at the handshake with
  `400` and a body naming what would work — at the handshake, where a client can
  still fall back, rather than several calls later.

  `MDDB_MCP_PROTOCOL_VERSION` pins a revision and disables negotiation, for the
  case where a client's own version handling is the broken part. A pin naming a
  revision this build does not implement stops the server at startup and lists
  what it can speak, rather than being ignored.

  `GET /v1/config` reports the revision in force, everything supported, and
  whether a pin is active. A handshake cannot tell you that: it answers for one
  client, not for the server.

  The list holds one revision today, so nothing changes for existing clients.
  It exists because catching up with spec 2026-07-28 (#215) has to leave clients
  on the current revision working, and that is only possible if the server knows
  which revisions it still answers for.

- **MCP 2026-07-28: the stateless revision, served beside the one MDDB already
  spoke (#215)** — the revision does not add fields, it removes the handshake.
  There is no `initialize`, no session, no `Mcp-Session-Id`, no standalone SSE
  stream, no `ping` and no `logging/setLevel`. Every request instead carries its
  own protocol version, client identity, capabilities and log level in `_meta`,
  and every result carries its type, the server's identity and — where the
  revision requires it — how long the client may cache it.

  MDDB now serves both revisions, and **which one serves a request is decided by
  the request**: one carrying `io.modelcontextprotocol/protocolVersion` is
  served statelessly, one without it exactly as before. Not by the connection,
  which is the whole point — a stateless client and a handshake client can share
  a port, a connection, or a stdio process, and a client pinned to 2025-11-25
  keeps working unchanged. There is a test that proves that rather than assuming
  it.

  What this adds for a stateless client: `server/discover` (the one RPC the
  revision requires of every server) reporting supported revisions, capabilities
  and identity in one call; `resultType` and `io.modelcontextprotocol/serverInfo`
  on every result; `ttlMs` and `cacheScope` on the six list-and-read operations;
  `subscriptions/listen` in place of the GET stream; per-request log levels; and
  the `Mcp-Method` / `Mcp-Name` / `MCP-Protocol-Version` headers, checked against
  the body, because a proxy routing on a header while the server acts on the body
  must not be able to authorize one call and perform another.

  Error codes follow the new allocation policy: `-32020` HeaderMismatch,
  `-32022` UnsupportedProtocolVersion (whose `data.supported` names what would
  work, so a client can retry instead of giving up), and `-32602` where
  2025-11-25 used `-32002`. Handshake clients keep the old code. `initialize`
  only ever answers with a revision that has a handshake, and says so plainly
  when an operator has pinned one that does not.

  `MDDB_MCP_PROTOCOL_VERSION` still pins, and now narrows what
  `server/discover` advertises as well as what the server accepts — advertising
  a revision it would refuse would send clients straight into the refusal.
  `GET /v1/config` gained `handshakeRevision`: since this revision there is no
  single revision "in force", and an operator debugging one client needs to know
  which era it is in. Full details in `docs/MCP-REVISIONS.md`.

- **MDDB now says which collections need reindexing after an embedding change**
  — the previous entry ends with "run a vector reindex to get the improvement",
  which is only actionable if you know which collections it applies to. Nothing
  recorded that. A model name does not answer it either: a provider can start
  sending a task prefix or an `input_type` while reporting the same model, so
  vectors written a week apart under one name are no longer in the same space.

  Every collection now carries the model **and the variant** its vectors were
  produced with, written next to the vectors themselves so a backup or a
  replica carries it too. At startup MDDB compares that against what the
  configured provider produces now and logs the collections that differ, by
  name.

  A collection written before this record existed has no entry, and is treated
  as carrying the empty variant rather than being skipped — otherwise the check
  would stay silent about precisely the collections it exists to find. The
  consequence worth stating: an unchanged provider reports nothing, so upgrading
  does not produce a spurious "reindex everything" warning. Only providers whose
  document side actually changed, Ollama with a prefixed model and Voyage, name
  their collections.

  Recording it costs a map lookup per write, not a transaction; the database is
  touched only when a collection is new to the process or its embedding genuinely
  changed.

  Reindexing remains the operator's decision. MDDB names the collections and
  stops there rather than rewriting stored data at startup.

### Fixed

- **Every MCP resource was advertised at a URI that could not be read** —
  `resources/list` named four resources and `resources/read` refused all four.
  `url.Parse` puts the first segment after `//` in the URI's *host*, not its
  path, and the reader only ever looked at the path: `mddb://health` arrived as
  an empty path, and `mddb://docs/quickstart` as a single-segment one that
  failed the collection/key split. Only the three-slash spelling
  (`mddb:///health`), which nothing advertised, ever worked — and it still does.

  Two of those four were never resources at all. `mddb://{collection}/{key}`
  and `mddb-search://{collection}` are patterns, and the braces are not even
  valid in a host, so they failed to parse before they could fail to resolve.
  They have moved to `resources/templates/list`, which both revisions define
  for exactly this and which MDDB had left unimplemented.

- **Every tag archive on the documentation site canonicalised to a 404** — the
  theme had no `tag.html`, so all 23 `/tag/<slug>/` pages fell back to
  `category.html` and inherited a canonical hardcoded to
  `/category/<slug>/`: a URL the build never wrote. A crawl found 23 pages
  pointing search engines at 23 missing documents, each of them also `noindex`,
  listed in `sitemap.xml`, and linked from nowhere on the site.

  Tags are now a navigation layer rather than a by-product. `tag.html` renders
  the archive with its own title and description, and takes its canonical from
  `.CanonicalURL` (SSG 1.8.56), which names the path the archive was written to
  instead of one the template re-derives — `category.html` does the same now,
  so the next archive kind added cannot repeat this. Every post lists its tags
  at the foot of the article, which is what stops the archives being orphans.

  The vocabulary went from 23 terms to 11 (`blog/README.md` documents it): 13
  of them carried a single post each, and a tag archive listing one article is
  a thin page for a reader and for a crawler. Retired terms 301 to the archive
  that absorbed them, so the published URLs keep resolving.

  Also on the site: `/category/blog/` is no longer rendered (it mirrored
  `/blog/` post for post, `noindex`, and was named in the sitemap anyway); the
  API reference at `/docs/api/swagger/` carries a canonical, GTM and links back
  into the docs, where it previously had no outgoing link at all; the home
  page's JSON-LD drops `codeRepository`, which belongs to `SoftwareSourceCode`
  and not to `SoftwareApplication`, and reads its `softwareVersion` from the
  build's own variable instead of the string `2.11.4`; the download section is
  dated from the 2.13.0 tag rather than 2.11.4's release day; and `/blog/`,
  three docs pages and two descriptions are no longer outside the length bounds
  the site sets for itself. `check_schema: strict` and `title_min` now hold
  those last two classes at build time.

- **The Swagger UI on the docs site loaded three unpinned CDN scripts without
  SRI** — `swagger-ui-dist@5.10.5` from unpkg, whose integrity nothing checked.
  The SRI test that exists for this reason matched only jsdelivr and cdnjs, so
  it reported a clean run. The bundle now comes from jsdelivr at 5.32.15 with
  `integrity` and `crossorigin` on every tag, and the test matches unpkg too.

- **A collection's `retrievalMode` was accepted, validated and then ignored
  (#216)** — the documented precedence is "an explicit request parameter wins,
  then the collection profile, then the default". For `topK` that held. For
  `retrievalMode` it did not: both search paths read the request field directly,
  and `ResolveRetrievalMode`, written for exactly this, had no callers.

  Setting `{"retrieval":{"retrievalMode":"chunk"}}` on a collection returned
  `{"status":"ok"}`, persisted, and read back correctly, while every search kept
  returning whole documents. Measured on the same query and corpus: with the
  parameter in the request, results carried `chunkIndex` 0, 1, 1 and their
  `chunkText`; with the profile alone, `chunkIndex` was `null` in every result
  and the scores were identical to four decimals — the only difference was that
  the profile was not applied.

  That is the main reason to configure a profile for a RAG collection: the agent
  should get the passage that matched, not the whole document. The setting was
  inert and nothing said so.

  The defect existed in two independent copies, `handleVectorSearch` for HTTP and
  `DirectClient.VectorSearch` for MCP. Both now resolve the mode once, before
  validating it, so a profile written by a newer version is rejected rather than
  silently treated as `parent`. An explicit parameter still wins in both
  directions.

- **Queries and documents were embedded identically (#214)** — retrieval models
  are trained asymmetrically: the same sentence should produce a different
  vector depending on whether it is a document in the corpus or the question
  being asked of it. MDDB had one code path for both, with no way for a provider
  to tell them apart.

  Three of the four providers were affected. Ollama sent raw text, while
  autodetection **prefers** exactly the models that need a prefix —
  `nomic-embed-text` is first on its list. Cohere hardcoded
  `input_type: "search_document"`, so queries were embedded with the input type
  meant for the corpus. Voyage never sent `input_type` at all. OpenAI is
  unaffected: its models are symmetric.

  Measured on a six-document corpus with the query "my API key stopped working",
  where the correct answer is the document about rotating credentials:

  | | Position of the correct answer |
  |---|---|
  | Before | **3rd** (0.5296) |
  | After | **1st** (0.5649) |

  At `topK: 1`, which is how an agent asks when it wants one answer, that is the
  difference between a hit and a miss.

  The role is a required argument rather than an option with a default, because
  a default is how a call site stays silently wrong — which is the bug being
  fixed. All eighteen call sites now declare what their text is.

  **Existing collections keep working and do not benefit until reindexed.** This
  was measured rather than assumed: with documents embedded by the old code and
  queries by the new, the ranking is unchanged. Absolute scores rise (0.5296 to
  0.5722), so a configured similarity threshold will need revisiting. Run a
  vector reindex to get the improvement.

  Only `nomic-embed-text` carries prefixes so far, because it is the only model
  the change was measured against. The others on the preference list document
  prefixes too and will be added once someone runs the same measurement rather
  than trusting the model card.

- **Snap packages have failed to build for two releases** — the snap compiled
  from source inside its own sandbox against `build-snaps: [go/…/stable]`, and
  the store has no track for the Go version this project pins. Its newest is a
  minor behind, so the version guard and the snap store could not both be
  satisfied. Confirmed at the source rather than inferred: `snap info go` lists
  no such track.

  The snap now packages the binary the release workflow builds, exactly as the
  DEB and RPM do. That removes the disagreement instead of resolving it, and the
  snap ships the same bytes that were built and tested rather than a second
  compilation nobody checked. It also retires a `go mod vendor` step that
  existed only because the sandbox could not resolve mddb-cli's local `replace`
  onto the shared client — building in the checkout, where that module is,
  makes it unnecessary. Verified: mddb-cli builds without the vendor directory.

  Every other job in the 2.13.0 release run succeeded; the 19 published
  artifacts are complete apart from the snaps.

- **The Go version guard was reading its own explanation** — it greps every
  `snapcraft.yaml` for a `go/<version>/stable` channel, and the comment left
  behind explaining why the build-snap was removed contains that string. It
  counted the prose as a live pin. Passing today because the versions matched;
  it would have failed the next time Go moved, pointing at a comment. Comment
  lines are skipped now.

## [2.13.0] - 2026-08-24

### Changed

- **Deleting a user now deletes it, and the name comes back (#213)** —
  `DELETE /v1/auth/users/:username` answered `{"status":"deleted"}` while the
  account stayed, marked disabled. The name stayed taken with it: registering it
  again answered `409 user already exists`, so delete-then-register — the
  natural way to rotate a tenant's credentials — could not work for any name
  that had ever been used.

  **This is a behaviour change.** A client that reads the disabled record back
  after deleting will no longer find one. `GET /v1/auth/users` no longer lists
  deleted accounts.

  The alternative was to keep the soft delete and let `register` re-enable a
  disabled account. That is the smaller change and the more dangerous one: the
  record carries the user's permissions and group memberships, so a name that
  looked free would have handed whoever claimed it the privileges of whoever
  held it before. The deletion clears all four places a user is referenced — the
  record, its API keys, its per-collection permissions and its group memberships
  — and the tests check each of them after a reload, because clearing the
  in-memory caches and leaving the database is a fix that lasts until restart.

  The audit log is untouched. That is where the record of who existed and who
  removed them belongs, and it outlives the account by design.

- **An API key sent as `Authorization: Bearer` is accepted (#212)** — it was
  parsed as a JWT and refused with `401 {"error":"invalid token"}`, a message
  about the credential when the problem was the header. The MCP middleware next
  door has always taken the key in either place, so two surfaces of one server
  disagreed and clients met the stricter one first. API keys carry the
  `mddb_live_` prefix, which decides it outright: nothing is validated twice,
  and a JWT can never be mistaken for a key.

- **A fresh named volume no longer restart-loops on first start (#211)** — the
  image created `/app/data` and the repository's own `docker-compose.yml` mounts
  a volume at `/data`. Docker copies an image directory's contents *and its
  ownership* into a fresh named volume only where that path exists in the image;
  `/data` did not, so it was created root-owned, the server runs as uid 1000,
  and the first start died with `bolt.Open: open /data/mddb.db: permission
  denied`. The image now creates `/data` owned by the runtime user. Verified by
  reproducing the loop and then watching the container come up healthy with the
  database created.

- **Vector maths runs on AVX2 on amd64, 3.7-6.3x faster (SRCH-011)** — the build
  tags split vector maths two ways: NEON through cgo on arm64, and pure Go
  everywhere else. There was no third branch, so on amd64 — most of the servers
  this runs on — every vector comparison went through a scalar loop. The file is
  named `vector_math_scalar.go`, which reads like a fallback and was the
  production path for the dominant architecture.

  Measured with the same benchmark as the original observation, dims=768,
  median of five runs:

  | Candidates | Scalar | AVX2 | |
  |---|---|---|---|
  | 1,000 | 6.8 GB/s | **43.0 GB/s** | 6.3× |
  | 10,000 | 6.7 GB/s | 36.0 GB/s | 5.4× |
  | 100,000 | 6.8 GB/s | 24.8 GB/s | 3.7× |

  The shape matters as much as the multiplier. The scalar path was *flat* — the
  same 6.8 GB/s whether the working set fit in cache or was fifteen times
  larger. Memory-bound code does not do that. It was bound by instruction
  throughput, which is why the two earlier attempts to speed it up both failed:
  a batch kernel measured within noise of the loop, and hoisting the query norm
  out of it predicted 33% and delivered 1.5%. Both reduced arithmetic over the
  same bytes. AVX2 reduces instructions per byte, and now the code degrades with
  size like memory-bound code should.

  Go assembly rather than cgo, decided by one line in `release.yml`: releases
  build with `CGO_ENABLED=0`, so a cgo kernel would compile on a developer's
  machine and never ship. Selection is a runtime CPU check, not a build tag —
  there is one amd64 build of MDDB, and it has to start on a machine without
  AVX2.

- **Sustained-load memory measured, and the answer is no leak (GO-041)** — a
  downstream fork reported RSS going from 42 MB to 153 MB under load. That
  number alone decides nothing: RSS includes bbolt's memory map of the database
  file, which grows with the data and is reclaimable page cache rather than
  anything the process is holding.

  `tools/bench/soak` sustains mixed traffic and samples RSS beside `HeapInuse`,
  because separating those is the whole question. Measured over 45 minutes:
  1,261,570 operations (adds, updates, reads, keyword and hybrid search), zero
  errors, against a database that grew to 160 MB.

  | | Start | After 45 min |
  |---|---|---|
  | RSS | 190 MB | 247 MB |
  | **Heap in use** | **43 MB** | **47 MB** |
  | Goroutines | 38 | 42 |

  RSS rose 57 MB and flattened; the heap stayed inside its normal oscillation.
  Three heap profiles rather than two, because a start-to-end diff cannot tell
  "grew early then settled" from "grew throughout" and those have opposite
  verdicts — the largest allocator gained 6.7 MB in the first half and *lost*
  2.6 MB in the second, which is a buffer reaching steady state.

  The fork's observation was probably accurate and its conclusion wrong. The
  troubleshooting entry in `docs/DEPLOYMENT.md` now says to watch `memoryHeap`
  and the goroutine count rather than RSS, with these numbers behind it.

- **The test suite runs on Windows (WIN-004)** — a `windows-latest` job runs
  `go test ./...` for the server, the shared Go client and the CLI on every
  push. It is the gate the native port needed: before it, everything known
  about MDDB on Windows came from `GOOS=windows go vet` on a Linux machine,
  which says the code compiles and nothing about whether a syscall returns what
  the code assumes.

  Green on three consecutive runs, the last two restoring a 198 MB module cache
  — 3m52s with it against 4m47s without, so about a minute. Worth knowing why
  the first runs had no cache to restore: `actions/setup-go` saves it in a
  post-job step, so a job that fails never saves one.

  Deliberately narrower than the Linux job: no lint, gosec, coverage upload or
  fuzzing, and no `-race`. Those describe the code, not the platform, and the
  Linux job already runs them.

  Also a source-encoding guard, because PowerShell's `>` and `Out-File` write
  UTF-16 LE with a byte order mark and Go answers such a file with "illegal
  UTF-8 encoding" — an error naming no cause. `.gitattributes` normalises line
  endings and says nothing about encoding. The check reads the leading bytes of
  all 1165 tracked text files; its own suite covers nine cases, including that a
  UTF-8 BOM is rejected in Go source, where it silently breaks a leading
  `//go:build`, and tolerated in Markdown.

- **Windows file-replacement semantics, and what turned out not to need fixing
  (WIN-002)** — the plan was a `replaceFile` helper split by platform, because
  `os.Rename` is documented as not overwriting on Windows. It does. Go's
  `os.Rename` there is `MoveFileEx` with `MOVEFILE_REPLACE_EXISTING`, verified in
  the Go 1.27 source rather than assumed, so the helper would have wrapped
  `MoveFileEx(REPLACE_EXISTING)` in a call to `MoveFileEx(REPLACE_EXISTING)`. It
  was not written.

  What is real on Windows is the other half: a file held open cannot be renamed
  over or deleted, because Go opens files with `FILE_SHARE_READ|FILE_SHARE_WRITE`
  and no `FILE_SHARE_DELETE`. Every one of the four rename sites and nine removal
  sites already closes its file first, so the audit found no breakage there —
  but it did find three things behind them, below.

  **Unix domain sockets are now refused on Windows** with an explanation rather
  than served. Windows 10 supports `AF_UNIX` and `net.Listen("unix", …)`
  succeeds, which is what makes this worth refusing: `os.Chmod` on Windows
  toggles the read-only attribute and cannot express "owner only", so the
  single-user IPC guarantee the listener documents would have quietly not
  applied. An unprotected IPC channel that does not say it is unprotected is
  worse than one that will not start.

- **The server and CLI cross-compile for Windows (WIN-001)** — `GOOS=windows`
  failed on three files using Unix-only syscalls: `syscall.Getrusage` for the
  CPU sampler and `syscall.Statfs` for disk space, in two places.

  Each is now one signature with two implementations behind a build tag —
  `diskSpace` over `statfs` / `GetDiskFreeSpaceEx`, and `processCPUTime` over
  `getrusage` / `GetProcessTimes`. No call site changed platform behaviour, and
  the two disk callers that had been running near-identical block arithmetic now
  share one primitive.

  `make build-windows` produces `mddbd.exe` and `mddb-cli.exe` for
  `windows/amd64`. `windows/arm64` is not built.

  One thing the Windows implementation gets deliberately wrong-looking:
  `windows.Filetime` has a `Nanoseconds` method, and calling it here would be a
  bug. It subtracts the 1601-to-1970 epoch offset because it converts
  *timestamps*, while `GetProcessTimes` returns *durations*. The result is worse
  than a shifted number: for one second of CPU the subtraction reaches about
  -1.16e19, an int64 stops at -9.22e18, and the multiply wraps to
  `6802270474709551616` — a large positive value that reads like a plausible
  measurement rather than an obvious error. There is a test asserting the method
  is wrong for this input, so an edit reaching for the obvious call gets
  stopped.

  **This is not Windows support.** The binaries build and link; no CI job has
  run the test suite on Windows, and no release ships a Windows artifact. Two
  known gaps remain: replacing a file another process holds open behaves
  differently there, and Unix domain sockets compile without being exercised.
  WSL2 remains the supported route, and the installation guide now says so
  explicitly rather than implying parity.

  Verified on the full release matrix — `go vet` including test files passes for
  `windows/amd64`, `linux/amd64`, `linux/arm64`, `freebsd/amd64`, `darwin/amd64`
  and `darwin/arm64`. The new platform layer is at 100% statement coverage and
  is now a tracked coverage area; the failure branches are reached by replacing
  the syscall, since a working kernel does not fail `getrusage` on itself.

- **The vector index no longer blocks a Windows build (WIN-003)** — MDDB's
  HNSW index comes from `github.com/coder/hnsw`, and that package does not
  compile for Windows. Its `SavedGraph.Save` uses `github.com/google/renameio`,
  which has no Windows build in either v1 or v2. Go compiles a package as a
  whole, so the failure applied to us even though we never call `Save` — MDDB
  persists vectors itself in `internal/vector/vector_store.go`. One unreachable
  function was making the whole target impossible.

  Fixed upstream rather than worked around: [coder/hnsw#24](https://github.com/coder/hnsw/pull/24)
  rewrites that call on the standard library — a temporary file in the target's
  directory, `fsync`, then `os.Rename` over the target. The crash-safety
  property is unchanged, because `os.Rename` replaces an existing file on every
  platform Go supports (on Windows it compiles to `MoveFileEx` with
  `MOVEFILE_REPLACE_EXISTING`). It also drops `renameio` as that package's only
  non-test dependency.

  Until upstream merges, `services/mddbd/go.mod` carries a `replace` onto a
  fork holding exactly that one commit. The directive is commented with the
  reason and the condition for removing it, tracked as its own task. A `replace`
  applies only to the main module, so nothing downstream inherits the fork.

  This does not make MDDB build on Windows — `GOOS=windows` now fails on
  `syscall.Statfs` and `syscall.Getrusage` instead, which is the next task. It
  removes the blocker that stood in front of that work.

- **Tests wait for work to finish instead of guessing how long it takes
  (TEST-004)** — the queue, webhook, temporal and audit suites synchronised
  with fixed `time.Sleep` calls of 100–700 ms and then asserted. That passes on
  a developer's machine and fails on a loaded runner, which is the worst shape
  a test can have: green where it is cheap to run and red where it matters.
  Eight of the twenty-seven patches in a downstream Windows fork were nothing
  but this, on our tests.

  `internal/testsync` polls instead, and polling helps at both ends: a
  condition already true returns immediately, so the suite gets *faster* on a
  fast machine as well as reliable on a slow one. Measured with
  `go test -race -count=20`:

  | Package | Before | After |
  |---|---|---|
  | `internal/indexqueue` | 30 s | 5 s |
  | `internal/webhooks` | 40 s | 4 s |
  | `internal/temporal` | 60 s | 3.5 s |
  | `internal/audit` | 244 s | 5 s |

  Three production timings became variables so tests can shorten them — the
  webhook retry schedule, the audit exporter's retry schedule and the temporal
  flush interval. Two tests spent 21 real seconds each waiting out a
  0/1s/5s/15s backoff to assert *that* a failure is counted, which the same
  code path proves in milliseconds.

  Not every sleep went. Some assert that something did **not** happen, and
  absence cannot be polled for — you can only ever say "not yet". Where a
  positive signal existed, the tests now wait for that instead: two webhook
  tests register a second endpoint that *does* match, so the non-delivery is
  established by the dispatcher having run rather than by a timer expiring.
  Where no such signal exists, the sleep stays with a comment saying why.

  It also turned up a real race. `TestWebhookExporter_DeliversAndIncludesHeaders`
  waited for the server to *receive* the request and then asserted the exporter
  had *recorded* the delivery — two different events, with the counter
  incremented after the response returns. It only failed once the poll interval
  got short enough to catch the gap.

### Fixed

- **An eighth test waited on a guess (WIN-004)** — `audit_test.go` in the root
  package synchronised with a fixed 700 ms sleep, seven times over. TEST-004
  converted `internal/audit` and did not reach this file. A Windows run slower
  than usual reported `want 3 events, got 0` and `want 200, got 64`; the batch is
  what those tests assert on, so the batch is what they wait for now. The suite
  is also faster where the flush has already landed.

- **The Windows CI job found seven bugs on its first run (WIN-004)** — the
  point of running the suite on `windows-latest` was to learn something that
  `GOOS=windows go vet` on Linux cannot say. It did: 31 of 32 packages passed,
  and the ninth failure in the remaining one was worth the job on its own.

  Two more instances of waiting on a signal that precedes the asserted state,
  bringing the total for this release to five. The embedding worker writes the
  vector store and then the in-memory index; a test waited on the store and
  asserted the index. A bulk job's status is set before its terminal event
  reaches SSE subscribers; a test waited on the status and asserted the stream
  ended on the event. Both windows existed on Linux too — only their width
  changed.

  Two test helpers closed the database handle they captured at setup, and a
  restore replaces that handle. On Unix the file was removed regardless and
  nobody noticed; on Windows the temporary directory could not be removed
  around the still-open live database. `newTestServer` was worse than that: it
  used `os.CreateTemp` in the system temp directory and ignored the error from
  its own `os.Remove`, so it leaked a database per test and said nothing.

  Three tests assert POSIX semantics — `/proc/self/mountinfo` parsing, and a
  directory made unwritable with mode bits that do not restrict the owner on
  Windows. They skip there, each with the reason.

  The second run moved the failures to `mddb-cli` and answered a question the
  first could not: `ReplaceBinary` works on Windows. It renames the running
  binary aside before moving the new one in, and Windows permits renaming a
  running executable even though it forbids overwriting or deleting one — so
  the sequence written for Unix atomicity happens to be the only sequence that
  works there. What failed were two assertions about POSIX: an execute bit
  Windows does not have, and a directory made unwritable with mode bits that do
  not restrain its owner.

  And one finding that contradicts what this release claimed. WIN-002
  concluded that `os.Rename` replaces an existing file on every platform Go
  supports. True, but not under concurrency: Windows must delete the target
  first, and deletion is not immediate there — a file with an open handle is
  marked for deletion and persists until the last one closes. A rename landing
  in that window fails with `Access is denied`. Concurrent copies to one
  destination are therefore a caller error Windows reports and Unix quietly
  resolves. What holds on both, and is what the test now asserts, is that the
  destination is never a blend of two sources.

- **Three tests waited on a signal that arrives before the state they assert
  (TEST-004 follow-up)** — CI caught one: `Vector[0] = 0.100000, want 0.4`,
  reading the pre-stored vector after the embedding provider's call count had
  reached 1. The provider returning and the worker persisting the result are two
  events, and waiting on the first races the second.

  Auditing every `testsync` call site for the same shape found two more. A
  webhook test incremented its received-counter before unmarshalling the payload
  it then asserted on. And in production code, the audit exporter incremented
  `Failed` before setting `LastError` — so anything polling `Stats()`, a monitor
  as much as a test, could see a failure recorded with no error attached. The
  counter is now the last thing to become visible in all three.

  The other twenty-two call sites are sound: `indexqueue` increments `processed`
  after `processJob` returns, and the rest wait on the end state itself.

- **Two concurrent copies to the same destination could publish a blend of
  both** — `copyFile` wrote to a fixed `dst.tmp`, so two backups requested with
  the same `to` interleaved their bytes into one file before either renamed it
  into place. It now uses `os.CreateTemp` in the destination's directory, which
  gives each copy its own name. They still race on the final rename — one wins,
  and that is the caller's business — but the winner is now one of the sources
  rather than a mixture. Mutation-checked: restoring the shared name fails the
  new test four times in five.

- **A failed copy left an orphan the size of what it had written** —
  `copyFile` removed its temp file on none of its three failure paths. After a
  failed restore that orphan is a partial copy of the database, sitting on the
  filesystem whose running out of room is the most likely reason the copy
  failed in the first place.

- **Nothing verified that a restore resets the binlog** — the branch that does
  it had never executed: every server in the restore suite runs without a
  binlog. Without the reset a follower applies its old LSN stream on top of a
  database that no longer contains the rows those entries assume. Now covered,
  and mutation-checked: removing the reset fails with `oldest LSN = 1 after
  restore, want 0`.

- **`make build` existed only in the README (WIN-001)** — the documented way to
  build MDDB from source was `make build`, and the Makefile had no such target.
  Added it, alongside `build-windows`.

- **The Makefile reported version 2.11.4 through two releases** — `make version`
  printed a hardcoded string that `scripts/check-version.sh` does not know about.
  Thirteen other sources are guarded and stayed in step; this fourteenth one drifted
  quietly. It now reads the version from `services/mddbd/main.go` instead of
  keeping a copy, so the class of bug is gone rather than the instance.

### Removed

- **`docs/ROADMAP.md`** — it described **v2.9 as current** while v2.12.0 was
  being tagged, and listed as planned, with a ⏳, several things that had
  already shipped: encryption at rest (AES-256-GCM), the audit log, structured
  JSON logging, key rotation, and multi-tenancy — the last of which was filed
  under "v3.3 (2027)" and delivered in 2.11.4.

  A reader following it would conclude the project lacks features it has. Its
  file history shows one commit, a link-fixing sweep: nobody had updated the
  content since it was written, which is the honest reason to drop it rather
  than rewrite it — a roadmap is worth having only if someone maintains it per
  release, and three releases of evidence say otherwise here.

  What replaces it is what was already accurate: the CHANGELOG for what
  shipped, issues and discussions for what is wanted. Both current by
  construction. The four documents that linked to it now say so.

### Security

- **Restore via the MCP tool could destroy the database with no way back
  (SEC-017)** — `restore_backup.go` describes itself as "the single
  implementation behind POST /v1/restore and the gRPC Restore RPC". It was, for
  those two. The MCP tool was a third entry point with its own
  close-copy-reopen: no check that the backup was a database, no restore lock,
  no rollback, no cache rebuild, no binlog reset.

  An agent calling the tool with any readable file inside the backup directory
  overwrote the live database with it. The file did not have to be a database —
  the copy succeeds on bytes, and only the reopen fails, by which point the
  original is gone. Measured against the unchanged code:

  ```
  --- FAIL: TestDirectClientRestore_FailureLeavesTheDatabaseServing
      write after a failed MCP restore failed: database not open
  ```

  Worth noting how it presented: the read after the failure still succeeded,
  served from cache. The dead database looked healthy until the first write.

- **A truncated replication snapshot destroyed the follower's data (SEC-018)** —
  the snapshot install was a third hand-rolled swap. It renamed the received
  file over the live database without checking it was a database, so a
  half-received stream was indistinguishable from a good one until the reopen.
  Any failure left the follower holding a closed handle until the process was
  restarted. It also reopened with hand-written bolt options instead of the
  tuned ones, so a follower that had ever taken a snapshot ran with a different
  mmap and lock configuration than the rest of the process — silently.

  All three callers now share one contract, `swapDatabase(source, install)`:
  validate, close, move the live file aside, install, reopen, roll back on any
  failure. The two callers differ only in `install` — a restore copies, because
  a backup must survive being restored from; a replication snapshot is renamed,
  because it is a temp file the follower owns and copying a multi-gigabyte file
  in order to delete the original is waste.

- **The restore rollback had never run (SEC-018)** — found while testing the
  above. Coverage put `swapDatabase`'s entire rollback closure and both of its
  call sites at **zero executions**. Every existing failure test supplied a
  source that validation rejected, so the swap returned before touching the live
  file: the code whose only job is to save the database when a restore goes
  wrong had not been exercised since it was written for SEC-015.

  Reaching it needs a source that validates and an install that then fails,
  which is exactly what making `install` a parameter allows. Two tests now do,
  taking the function from 64.5% to 83.9%; the remainder is the "the rollback
  also failed" branches. Both are mutation-checked — removing the restoring
  rename fails one, removing the reopen after rollback fails both with
  `database not writable: database not open`.

- **`npm audit` reports zero across the integrations** — the GitHub Action,
  the Chrome extension and the Grafana datasource carried eleven open
  Dependabot alerts between them (`brace-expansion` across three major
  versions in one lockfile, `js-yaml`, `js-cookie`). Fixed with
  `npm audit fix`, and the Action's committed `dist/` rebuilt with them: the
  bundle is what actually runs, so a lock that no longer matches it means the
  published Action is built from dependencies nobody reviewed.

  Two `react-router` advisories are dismissed as not applicable rather than
  fixed, and the reasoning is worth stating because "moderate, transitive" is
  not on its own a reason to ignore anything. One needs a user-controlled URL
  routed through `<Link>` or `useNavigate`; the other needs SSR hydration.
  **This plugin does none of it** — `src/` has no react-router import, no
  `<Link>`, no `useNavigate` and no SSR. It is a datasource: a config editor
  and a query editor rendered inside Grafana, which owns the routing.
  react-router is only present inside `@grafana/ui`'s own tree.

  The available fix is react-router 7, a major that breaks the
  `react-router-dom-v5-compat` 6.30.6 that `@grafana/ui` 13.2.0 depends on;
  `npm audit fix --force` instead proposes downgrading `@grafana/ui` by two
  majors, to 11.2.10.

  Verified: 63 tests for the Action and its bundle loads, 103 for the Chrome
  extension, 45 and a clean webpack build for the datasource.

- **The Python packages no longer resolve a 2017 `requests` (14 Dependabot
  alerts)** — `integrations/langchain-mddb/uv.lock` and
  `clients/python/uv.lock` were locked against `requires-python = ">=3.9"`,
  and uv resolves such a range as **branches**: one for Python ≥3.10 and one
  for below it. The modern branch took `requests 2.34.2`; the 3.9 branch could
  only satisfy its whole graph with **`requests 2.15.1`, published in 2017**,
  carrying four CVEs including one from 2018. The same split pulled in old
  `langchain-core`, `langsmith`, `orjson` and `pytest`.

  These vulnerabilities were not introduced by the lock files — they were
  introduced by *committing* them, which is the first time anything could see
  the transitive tree at all. That is the lock files working as intended.

  Both floors move to `>=3.10` and the split disappears: single-branch
  resolution, `requests 2.34.2`, `langchain-core 1.6.0`, `langsmith 0.11.1`,
  `orjson 3.12.0`, `pytest 9.1.1`.

  **This drops Python 3.9 support for these two packages.** 3.9 reached end of
  life in October 2025, and supporting it was costing a decade-old HTTP client
  in the dependency tree. `services/python-extension` still declares `>=3.9`
  and is unaffected — it has no lock file and was not part of this.

  Verified rather than assumed: the LangChain adapter's 20 tests pass against
  `langchain-core` **1.x**, a major-version jump from the 0.3 it had been
  resolving, and the Python client imports and passes its 18.

## [2.12.0] - 2026-08-24

### Added

- **A per-session token budget for mddb-chat (RAG-005)** — a scenario's
  `max_turns` caps how many turns a conversation takes and says nothing about
  what they cost. One turn carrying a large retrieval context through several
  tool-calling rounds can be worth ten short ones, and on a publicly reachable
  chat that is the dimension a budget actually runs out in.

  `security.max_tokens_per_session` (0 = unlimited, so nothing changes for an
  existing config) refuses the next message with a message rather than silence
  once a session has spent its budget.

  The measurement path is what was missing, not the caller: neither provider
  parsed the `usage` block at all, and `ChatResponse` had nowhere to carry the
  number — which is why `Session.total_tokens_used` was removed earlier in this
  release rather than wired up. Both providers now read it —
  `input_tokens`/`output_tokens` from Anthropic, `prompt_tokens`/`completion_tokens`
  from OpenAI, two names for the same pair, which is exactly the kind of
  difference that goes unnoticed until a budget silently stops counting on one
  of them — and it is summed across **every round of a turn**, not only the
  round that produced the answer.

  Two limits, stated rather than hidden: a provider that omits its usage block
  contributes zero for that call, because a budget must not depend on a field
  the provider is free to leave out; and a turn that exhausts the tool-calling
  rounds and falls through to the streaming path undercounts by its final
  response, whose usage arrives in an SSE frame this server does not read.

- **`mddb-cli self-update`, and `mddbd --check-update` (OPS-019)** — MDDB ships
  as a single binary, and someone who downloaded one onto a VPS had no way to
  learn that a newer one exists. They stayed on the version they first
  installed, security fixes included.

  `mddb-cli self-update` fetches from a pinned GitHub URL, checks the SHA-256
  against the release's `checksums.txt`, and only then writes. Nothing on disk
  is touched until the download has been read to the end and matched, so an
  interrupted download leaves a working binary in place; the replacement is a
  rename within the same directory, which is atomic, and the previous binary is
  kept as `.bak`. A binary installed through snap or running in a container is
  reported on and then refused, with the right channel named — overwriting a
  file a package manager owns leaves its records disagreeing with the disk.

  **The checksum proves the download arrived intact, not that the release is
  genuine**: whoever can publish a release can publish a matching checksum.
  Artifact signing would close that and is not set up for this project; it is
  said plainly in `docs/INSTALLATION.md` rather than left to be inferred.
  `checksums.txt` is a new release asset — the workflow computed checksums only
  for the Homebrew formula before.

  **The daemon never replaces itself.** mddbd is a data server; an unexpected
  restart is an incident. `mddbd --check-update` reports and exits — 0 up to
  date, 10 an update exists, 1 the check failed, so a cron job can act on the
  difference without parsing prose. The same check runs once in the background
  after startup and its answer appears in `GET /health`, where an **absent**
  `update` field means "we have not looked" rather than "nothing to report".
  `MDDB_UPDATE_CHECK=0` turns it off.

  Found while building it: the release workflow already passed
  `-ldflags "-X main.Version=${VERSION}"` to mddb-cli, and **there was no
  `main.Version` for it to write to**. Go's linker ignores `-X` for a symbol
  that does not exist, silently, so every released mddb-cli reported the
  `1.0.0` hardcoded into its command definition regardless of which release it
  came from. Nothing caught it because nothing compared the two — until a
  feature needed the binary to know its own version.

- **A local embedding model is found without being configured (SRCH-001)** — a
  fresh install with no API key had no semantic search, which contradicts the
  "single binary, zero configuration" line this project takes everywhere else.
  The ticket asks for a model compiled into the binary; its spike concluded
  that means a full transformer inference stack in pure Go — tokenizer, forward
  pass, tens of megabytes of weights — and that a hash-based stand-in would
  earn the words "offline semantic search" while failing the ticket's own
  quality gate. That part is still open and still a project.

  What was not the hard part: a great many machines with no semantic search
  already had Ollama running on them. Nothing ever asked. MDDB now asks once at
  startup, when nothing else is configured, and uses what it finds.

  Only models whose dimensionality is known are picked — `nomic-embed-text`,
  `mxbai-embed-large`, `snowflake-arctic-embed`, `bge-m3`, `all-minilm` —
  because Ollama's `/api/tags` does not report embedding dimensions and a wrong
  one writes vectors no later query can match. Preference order beats
  installation order. An Ollama holding only chat models is left alone. Stored
  configuration and `MDDB_EMBEDDING_PROVIDER` both take precedence, so this
  never overrides a choice anyone made, and `MDDB_EMBEDDING_AUTODETECT=0`
  skips it. `GET /config` reports `vectorConfig.source: "autodetected"`, so the
  panel shows a configuration nobody remembers writing for what it is.

- **A benchmark for the vector batch kernel (SRCH-009)** — `internal/vector`
  ships two implementations of its maths behind build tags, scalar and
  NEON/SME, and both export a batch kernel the search path never calls. The
  ticket asked whether wiring it up was worth the storage-layout change it
  needs. Measured rather than assumed: on the scalar build the batch kernel
  *is* the per-vector loop, and the two come out within 1% at every size from
  1 000 to 100 000 candidates. Not rewired; the benchmark is in the tree so the
  arm64 measurement is one command on hardware that can show a difference.

  The measurement also killed a plausible-looking optimisation before it
  shipped. `CosineSimilarity` recomputes the query's norm for every candidate,
  which looks like a third of the arithmetic given away — hoisting it out is
  worth **1.5%**. The candidate's bytes are the bottleneck, not the multiplies,
  so doing fewer multiplies over the same bytes changes nothing.

- **A scenario's display name is finally used (RUST-001)** — a chat scenario has
  two names: the TOML table key (`[scenarios.assistant]`) that a client sends to
  open a session, and `name`, the label people read. Nothing read the second, so
  an operator who set it saw no effect anywhere and the two silently disagreed.
  `GET /config` now returns `scenario_labels` alongside `scenarios`, so a picker
  can show "Documentation Assistant" and send `assistant`. The key is the
  identifier, `name` is the label; the existing `scenarios` array is unchanged.

- **Cross-database numbers in COMPARISON.md (DOC-013)** — the page shipped
  without them because Docker was unavailable when it was rewritten, and
  inventing figures for systems that were not run was not an option. Measured
  now, same host, containers pinned in `test/docker-compose.benchmark.yml`:
  3 000 single inserts gives MongoDB 2 358/s, PostgreSQL 1 368/s, MySQL 454/s
  and CouchDB 202/s.

  MDDB appears **twice**, because one row would be dishonest in both
  directions: **502/s without a full-text index, 104/s with one**. None of the
  other systems is building a search index in that table — a PostgreSQL row
  with a GIN `tsvector` index would not be at 1 368 either — so the page says
  which row to compare against what you are asking the other system to do. And
  single inserts are the wrong way to load a corpus into MDDB at all: through
  the batch API the same engine does 13 883/s unindexed and 562/s indexed.


- **The panel represents this release's features** — a search index nobody can
  select from the UI is a feature only the API has. Added: a **Search Advisor**
  view that measures a collection and shows what it found, what it recommends
  and why, with an "apply to collection" button that stores the advice as the
  retrieval profile; `sq4` in every vector-algorithm picker (hybrid, vector and
  cross search); the `weighted` fusion strategy with sliders for diversity,
  proximity and freshness, each labelled with what it does; `graph` retrieval
  mode and the `weighted` strategy in the collection config. Every weight
  starts at zero, so selecting "weighted" without touching a slider behaves
  exactly like "alpha".

  The panel also gained a CI job. It had none — lint, tests and build all ran
  nowhere, and a panel that does not build is a release with no UI.


- **`langchain-mddb` — a LangChain VectorStore and Retriever (INT-017)** — a
  developer choosing a retrieval backend inside LangChain picks from the list
  that has an adapter, so MDDB was not chosen regardless of what the engine
  does. Thin layer over `clients/python`; the adapter's whole job is mapping
  one interface onto the other.

  Two places where the two disagree, resolved deliberately. **MDDB embeds
  server-side**, so `similarity_search_by_vector` raises rather than quietly
  re-embedding your text with a different model — a caller reaching for that
  method is usually trying to keep two systems in one vector space, and
  silently using another model defeats exactly that. And **hybrid is the
  default**, not vector: following LangChain's reading of `similarity_search`
  would mean the adapter returns worse results than the same server queried
  directly.

  Filters translate equality and membership; operator forms raise rather than
  being dropped, because a dropped condition silently widens the search.
  Generated ids are derived from content, so re-running an ingest script
  updates the collection instead of doubling it. `recommended_settings()`
  exposes the search advisor, since choosing `search_type` by hand is guessing
  while the server has measured.


- **`SearchAdvisor` over gRPC** — added for parity after the HTTP endpoint and
  the MCP tool. Found by running the new LangChain adapter against a real
  server: the Python client speaks gRPC, so `recommended_settings()` could not
  reach the advice at all. `CodeGraph` has the same gap and is left as it was —
  it never claimed a gRPC surface.


- **`search_advisor` — how should I search this collection? (SRCH-010)** — the
  server offers eight vector algorithms, four ranking algorithms, three fusion
  strategies and four retrieval modes, and an agent connecting over MCP sees a
  list of names and nothing else. It defaults or guesses, and every algorithm
  added since made the menu longer without making the choice easier.

  The advisor measures the collection — how many documents, how long, how much
  new vocabulary each contributes, whether they are embedded, whether they are
  code — and recommends the search type, ranking algorithm, vector index,
  fusion weights and result shape, **with a plain-language reason for every
  choice**. Three collections on one server get three different answers: a
  theme gets `bm25` + `retrievalMode: graph`, 900-word manuals get `pmisparse`
  + `chunk` + topK 5, short status notes get `bm25` + `parent` + topK 20.

  `GET /v1/search-advisor?collection=X`, the `search_advisor` MCP tool
  (annotated read-only), and a returned `retrievalProfile` ready to store on
  the collection so every client inherits it. `apply=true` stores it, merging
  rather than replacing — a collection's response prompt and encryption flag
  have nothing to do with retrieval and must survive.

  It measures the corpus, not your queries, which is why it explains itself:
  disagreeing with a reason is a legitimate outcome.


- **`retrievalMode: "graph"` (SRCH-006)** — `parent`, `chunk` and `window`
  change the *shape* of a result; this changes which documents are *reached*.
  A query about a checkout bug matches `checkout.js`; the stylesheet whose
  selector it manipulates and the template that loads it match nothing, and an
  agent has to notice the gap and ask again. Graph mode follows the connection
  graph out from the documents that did match, scoring each neighbour as a
  decaying fraction of the result that reached it, and returns the edge that
  justifies each one — `fromKey`, `symbol`, `kind`, `depth`. Without that a
  caller sees a document that matched nothing and cannot tell whether the
  search is working. Neighbours are appended after the direct matches rather
  than merged into the ranking, because they are a different kind of answer.


- **COMPARISON.md rewritten around measured numbers (DOC-013, DOC-015)** — the
  page was 286 lines of "✅ Advantages" checklists with one performance table
  whose numbers had no methodology, no date and no way to reproduce them. Every
  figure now names the command that produces it again (`make bench-comparison`),
  and the page states the host, the corpus, the transport and the measurement
  date. `test/mddb-profile` is the harness: ingest throughput, search latency
  percentiles, on-disk size and server RSS.

  The most useful thing it measures is what full-text indexing costs. The same
  5 000-document corpus ingests at 562 docs/s into 325 MiB with the index on,
  and at **13 883 docs/s into 16 MiB with `skipFts`** — 25× the write
  throughput and 20× the storage. That is the honest price of instant search
  over every document, and it is a per-ingest choice.

  A **"vs RAG wrappers"** section is new (DOC-015): where the trade actually
  falls between an engine and a layer over somebody else's engine, framed as a
  coupling decision rather than a feature list. Every comparison keeps its
  "choose the other thing when…" section. [PMISparse](docs/PMISPARSE.md) and
  the [FTS benchmark](docs/BENCHMARK.md) are linked from it, which they were
  not.


- **A guard for relative Markdown links (DOC-013)** — `check-docs-links.py`
  validates the built site, so nothing checked README.md, CONTRIBUTING.md or
  the CHANGELOG, which are read on GitHub where a dead link is a plain 404.
  `scripts/check-repo-links.sh` walks every tracked Markdown file and fails on
  a relative link that resolves to nothing. Schemes, anchors and site-absolute
  paths are out of scope, each for a stated reason. Seven-case test suite;
  runs in CI and `make ci`.


- **Two release write-ups on the blog** — *What Breaks If I Change This?* on
  the code connection graph, and *The Collection Knows How to Be Searched* on
  per-collection retrieval profiles. Every number, command and JSON body in
  both was produced against a running instance rather than written from
  memory, which is how the RAG-001 gap above was found. Both carry the
  frontmatter the current SSG understands (`type`, `tags`, `excerpt`, per-post
  mermaid), and `blog/README.md` now documents that shape instead of the older
  four-field one.


- **Static analysis in CI (OPS-008)** — CI scanned dependencies for known CVEs
  and never looked at the code. gosec was in the repository's conventions and
  in `.gitignore`: used locally, enforced nowhere. A new SAST workflow runs
  gosec across all four Go modules and CodeQL over Go and JavaScript/TypeScript
  — the panel, the chat widget and three integrations had no security analysis
  of any kind. Both write SARIF to the Security tab, so a finding has somewhere
  to live besides a red job. The gosec gate blocks at medium severity **from
  the first run**, because every module is already clean at that level;
  generated `proto/` is excluded, since its findings belong to the generator
  and a `#nosec` there would be erased by the next `buf generate`.
  golangci-lint now also covers `mddb-cli` and `tools/bench`, which nothing was
  linting.


- **Rust dependencies are scanned (OPS-008)** — `cargo audit` runs alongside
  govulncheck. mddb-chat is a shipped service and its dependency graph had
  never been looked at: the first run found **four vulnerabilities**, including
  an unbounded-empty-DATA-frame denial of service in `h2` and a reachable panic
  plus two certificate-validation flaws in `rustls-webpki`. All four are fixed
  by upgrades in this release.


- **Every GitHub Action is pinned to a commit SHA (OPS-018)** — all 129
  references across 12 workflows, with the version kept in a trailing comment
  so Dependabot can still propose upgrades. A tag is a mutable pointer:
  `tj-actions/changed-files` had every one of its tags repointed at a commit
  that dumped CI secrets into build logs, and thousands of repositories picked
  it up within hours without changing a line of their own.
  `scripts/check-action-pins.sh` fails on any reference that is not a
  40-character SHA, with its own seven-case test suite, and runs in CI and
  `make ci`.


- **VERSIONING.md** — which components move with a release and which keep their
  own version, why each is on its list, and what a patch, minor or major bump
  actually promises. Five components sit at `0.1.0` and have never been bumped;
  that is now recorded as a fact about the past rather than an implied claim
  that they are pre-release. RELEASING.md pointed at "any other version
  references"; it now points at the guard.


- **mddb-chat has tests beyond one file (TEST-001)** — 10 tests in 3 of 27
  source files became 63 in 8, covering session admission and queueing, history
  trimming, the rate limiter, error-to-status mapping and the webhook payload
  contract. The three bugs above were found by writing them. `make test-chat`
  runs the suite.


- **The Node.js and Python packages have a client (TEST-001)** — both shipped
  as example scripts. `@tradik/mddb-client` pointed `main` at `example.js`, so
  requiring the package executed a demo that connected to localhost and wrote
  documents; `mddb-client` for Python exported nothing at all, and its
  generated stub used an absolute `import mddb_pb2` that only resolves when the
  files sit on `sys.path` directly — **`import mddb_client` raised
  ModuleNotFoundError**, so the published package had never been importable.
  Both now export a client whose methods are taken from the service definition,
  so every unary RPC in `mddb.proto` is available under its own name and a new
  RPC works the moment the proto carries it. Each carries API-key and JWT
  metadata, a per-call deadline, an explicit TLS switch (INT-011) and a
  `waitForReady` so an unreachable server is reported as a refused connection
  rather than a timeout on the first call. `proto/generate.sh` rewrites the
  Python import, so the defect cannot come back on the next regeneration.


- **CI runs the new suites (TEST-001)** — the mddb-cli job built and tested
  without measuring; it now enforces an 88% coverage floor. `tools/bench` had
  no job at all and now builds, vets and tests behind a 68% floor. The Node
  client job installed and audited a package with no tests and now runs them; a
  new job installs the Python client, asserts that importing it works, and runs
  its tests. Both client suites start a gRPC server in-process, so neither
  needs a live MDDB.


- **`/v1/export` no longer calls itself over HTTP (GO-021)** — the handler
  answered by POSTing to its own `/v1/search` on
  `localhost:$MDDB_ADDR`, a full round-trip through the stack to reach a
  database it already had open. It broke whenever the server was not reachable
  at that guessed address — TLS, a unix socket, a different interface — and it
  did not check whether the request succeeded: `res, _ :=` followed by
  `res.Body.Close()` dereferenced a nil response and took the process down.
  Both formats now run the query in-process through the direct client, and
  NDJSON streams to the client instead of being built in memory first.


- **MCP progress notifications are delivered (GO-021)** — the sender, the token
  extractor and the transport's notification writer all existed and nothing
  connected them, so a `vector_reindex` over a large collection was
  indistinguishable from a hung call. The stdio and Streamable HTTP transports
  now supply a delivery function, the handler supplies the client's progress
  token, and the reindex reports as it embeds. A client that sent no token
  still receives nothing, which is what the spec asks for.


- **MCP log messages are delivered (GO-021)** — `logging/setLevel` was
  accepted, validated and stored, and then never consulted: a client that set
  the level to `debug` received exactly as much as one that set it to
  `emergency`, namely nothing. Failing tool calls now reach the client's log at
  error level, filtered by the level it asked for. Logging and progress are
  separate subscriptions, so raising the log level works without a progress
  token.


- **Open MCP sessions are visible in `/health` (GO-021)** — both transports
  counted their sessions and nothing ever read the count. A session a client
  abandoned without closing lives until it times out, so `mcpSessions` is how
  that leak becomes visible. The field is absent when MCP is disabled: an
  absent field says "not running" where a zero would say "idle".


- **Drift guards over the MCP tool table (TEST-002)** — tests now assert that
  every one of the 80 advertised tools is reachable through the dispatcher and
  that every dispatched name is advertised, in both directions. A tool present
  in one list and missing from the other exists for discovery and not for
  calling, or is dead code left by a rename. The read-only classification is
  checked the same way: every tool must be annotated, writers must be refused
  on a read-only server, readers must not be, and the MCP-only override must
  still refuse writes on a writable one — that override is what hands an agent
  a database it cannot damage.


- **HTTP routes extracted from `main()` and tested (TEST-002)** — 107 route
  registrations lived inside a 1089-line `main()`, where nothing could reach
  them: the file carried the entire public surface of the server at 0.7%
  coverage. `registerRoutes` is now a list in its own file, at 96%, and the
  tests assert what a deployment actually exposes: that every endpoint the
  server advertises is wired, that auth routes appear only when auth is on,
  that write endpoints refuse in read-only mode, that health answers on both
  its paths without auth, that pprof stays off unless asked for, and that
  registering twice does not panic the process on boot.


- **Per-area coverage floors (TEST-002)** — `go test ./...` reported one number
  for a package of 150 files, and that number looked healthy while the surfaces
  handling file uploads, 80 MCP tools and automation triggers sat at 22% between
  them. `scripts/check-coverage-areas.sh` now reports coverage per source file
  for the highest-risk areas and fails when one drops below its floor. The
  floors are ratchets: raise one when you improve an area, never lower one to
  make a build pass. It has its own 6-case guard suite, because a guard that
  only ever sees the passing case proves nothing.

  With it in place: **`upload_handler.go` went from 6.1% to 73.1%** and
  `automation_trigger.go` from 38.3% to 58.7%, through behavioural tests rather
  than exercise — the upload tests post real multipart bodies and assert what
  key a file lands under and whether its text survives conversion; the trigger
  tests run a real HTTP server and assert what actually goes out on the wire,
  including that a webhook nobody can reach terminates instead of holding the
  caller forever.


- **Fuzz testing (TEST-003)** — the repository had no fuzz target at all. There
  are now 12, over the parsers and decoders that read bytes MDDB did not write:
  the FTS query expression parser, both embedding-record encodings, the
  replication binlog entry and stream, the document compression codec, and
  `loadDoc`. Each asserts the same narrow property — an input either decodes or
  returns a typed error, never a panic and never a nil result with a nil error.
  Round-trip targets additionally pin that what one side writes, the other
  reads back unchanged.

  Saved crashers live in `testdata/fuzz` and are replayed by `go test` on every
  run, so a bug found once cannot come back quietly. CI spends 20 seconds per
  target on pull requests and a nightly job spends ten minutes on each of the
  twelve, uploading any new crasher as an artifact so a CI finding reaches the
  repository instead of being rediscovered from scratch.

  A thirteenth target fuzzes the store itself rather than a decoder: random
  programs of writes, overwrites, deletes and reopens, with two invariants
  checked after every step — every live document reads back with the content it
  was written with, and no metadata index entry points at a document that does
  not exist. That is the shape of GO-001 and GO-010, which never announce
  themselves as crashes; they surface as a search returning a document that was
  deleted, weeks later.

  Four bugs surfaced within the first hour; they are listed under Fixed.

- **Upgrade compatibility gate (TEST-003)** — nothing ships until the new build
  proves it can open a database an older release wrote. `test/upgrade-fixtures/`
  holds a real file produced by the v2.11.4 binary (four documents, metadata,
  revisions, an FTS index), and the release workflow will not start a single
  build job until the current code reads it back with its content and metadata
  intact. The same check runs on pull requests, so a break surfaces where it is
  introduced rather than weeks later when someone tries to tag.

  Every other test in this repository writes with the current code and reads
  with the current code. That proves the format is self-consistent, which is
  exactly the property that stays true while compatibility quietly breaks — and
  the failure it hides is the worst one a database can hand a user: a file the
  new version refuses to open, with the old binary already replaced.


- **Metadata lint for lost structure (DOC-012, issue #187)** — `ValidateDocument`
  now returns a `warnings` list alongside `errors` on all four surfaces (REST,
  gRPC, GraphQL, MCP) when a metadata value looks like Go's `%v` rendering of a
  map or a list of maps. MDDB's meta is flat by design, so structured
  frontmatter — an `faq:` list of objects, a `schema:` JSON-LD block — has
  nowhere to go, and an importer reaching for `%v` produces
  `map[answer:… question:…]`, which MDDB stores faithfully because it is a valid
  string. The damage surfaced much later, in a template that could not render
  it. A warning and never an error: rejecting the value would break callers
  legitimately storing text about `map[string]int`, and MDDB has no business
  deciding a string is not what its author meant. The lint runs even where no
  schema is configured, which is exactly the case an unstructured import lands
  in. `docs/API.md` gains "Structured frontmatter and flat meta" with the three
  ways to handle it — JSON in one value, flattened leaf keys, or leaving the
  block in the markdown body — and the SSG integration guide points at it.
  `ValidateDocumentResponse` gains field 3 (`warnings`), which is
  wire-compatible: older clients ignore it.

- **`oversample` as a request parameter (SRCH-005)** — every search that
  post-processes its results asks the index for more than it returns, and that
  multiplier was the literal `topK * 3` in five separate places, so the
  recall/latency trade-off every comparable engine exposes was fixed at whatever
  those constants said. It is now a parameter on vector, hybrid and
  cross-search across REST, gRPC, MCP and GraphQL, with a per-collection default
  in the retrieval profile and the usual precedence — request > profile >
  default. Range 1.0–10.0; out of range returns `422` (gRPC `InvalidArgument`)
  rather than clamping, because quietly halving a caller's recall setting is
  worse than telling them it was impossible. Unset reproduces earlier results
  exactly: the default is the constant the code already used.

  Measured on 2,500 five-chunk documents at `topK=10`: **at 1× a chunked
  collection returns 5 of the 10 documents you asked for**, because several
  chunks of one document fill the top of the ranking and deduplication collapses
  them with nothing left to fill the gap. At 3× it returns 9, at 10× all 10 —
  and on a flat index the latency difference across that whole range is about
  1%, since a flat search scans every vector regardless. The cost becomes real
  on approximate indexes, where the candidate count drives traversal.

  HNSW's `efSearch` is deliberately not exposed per query: it lives on the graph
  object shared by every concurrent search, so setting it per request would have
  one query silently change another's beam width — a data race producing wrong
  results rather than a crash.

- **Named `fast` ingest profile (RAG-004)** — MDDB could always ingest faster by
  skipping steps, but only as separate flags a caller had to discover one at a
  time, and the wiki importer made the same choice a third way with a `skipFts`
  comment reading "faster bulk import". `profile: "fast"` names the trade-off
  once, across `/v1/ingest`, `/v1/upload` and `/v1/import-wiki`, and the response
  records which profile applied so a corpus loaded months ago can be explained.
  It selects text-only parsing, no revisions, no webhooks and duplicate skipping
  — but deliberately **not** `skipEmbeddings` or `skipFts`: fast means cheaper
  parsing and less bookkeeping, not a collection nobody can search. Any flag set
  explicitly overrides the preset, and an unknown profile name is a 400 rather
  than a silent fall back, because a caller who asked for `fast` and got default
  behaviour would see a slow load and no reason why.

  Measured, not assumed: text-only HTML is **43× faster** (132 ms → 3.2 ms on a
  200-section document), while text-only DOCX is only 1.13× faster — its
  Markdown converter was already efficient, so the value there is tolerance of
  documents odd exporters produce, not speed. PDF gets no text-only variant at
  all, because its extractor already produces plain text and a second name for
  it would promise a speedup that does not exist.

- **Per-collection answer formatting (RAG-002)** — a `responsePrompt` on the
  collection says how answers drawn from it should be shaped: numbered steps for
  runbooks, code blocks for API docs. That instruction used to live in the
  client — a per-scenario system prompt in mddb-chat, and nothing at all for MCP
  agents — so every consumer had to know separately what every collection
  expected. mddb-chat now appends it to the scenario prompt, and MCP returns it
  on `search_documents`, `vector_search` and `hybrid_search` results and folds it
  into the `rag-pipeline` prompt, so an agent gets the instruction in the same
  call that fetched what to say. `{{collection}}` and `{{query}}` expand through
  the template mechanism the automation rules already use. Order in mddb-chat is
  deliberate: the operator's scenario prompt is policy and comes first, so a
  collection cannot talk its way past it by opening with an instruction of its
  own. Capped at 4 KiB — it is prepended automatically, and an unbounded value
  would quietly eat the context the answer needs. A collection without one
  behaves exactly as before.

- **Embedding cache (RAG-003)** — every vector, hybrid and memory-recall query
  called the embedding provider with no cache at all: a network round trip and a
  token charge even for a query asked seconds ago, and MCP agents repeat the same
  phrase in a loop. Embeddings are now memoised by `(model, text)` in an LRU with
  a TTL (`MDDB_EMBEDDING_CACHE_SIZE`, default 1024; `MDDB_EMBEDDING_CACHE_TTL`,
  default 1h). It is a decorator around the existing `Provider` interface, so no
  provider and no call site changed, and `MDDB_EMBEDDING_CACHE_SIZE=0` returns
  the bare provider — "disabled" is the old code path, not a cache that always
  misses. `EmbedBatch` asks the provider only for the texts it does not hold.
  Hit/miss/size counters appear in `/metrics` as
  `mddb_embedding_cache_{hits_total,misses_total,size}`.

  Reindexing also reuses vectors per chunk. The worker already skipped a
  document whose content was unchanged, but editing one paragraph of a
  fifty-chunk document changed the document hash and re-embedded all fifty at
  full provider cost. Each chunk's own hash is now stored with its vector, and
  reuse is keyed by that hash rather than by chunk index — so a chunk that keeps
  its text but shifts position, which is what any insertion above it causes, is
  still recognised. Quantized vectors are excluded from reuse: they are lossy on
  read, and reusing one would silently replace a full-precision vector with a
  degraded copy.

- **Per-collection retrieval profiles (RAG-001)** — retrieval settings now live
  next to the data instead of being repeated by every client. Search type, topK,
  granularity, hybrid strategy and a context token budget go in
  `CollectionConfig.retrieval`, over REST, gRPC, the panel and mddb-chat.
  Precedence is fixed everywhere — **explicit request parameter > collection
  profile > MDDB's default for that endpoint** — so a caller passing its own
  values notices nothing, and a collection without a profile behaves exactly as
  before, which a regression test pins. This replaces defaults that were
  scattered as constants across a dozen files with different numbers per path:
  FTS returned 50 results, vector 5, hybrid 10, memory recall 10, and a caller
  had to know MDDB's internals to get consistent behaviour. `contextTokenBudget`
  caps the total context a search returns so a RAG caller cannot be handed more
  than its model holds; it drops results from the tail rather than truncating
  documents, because half a document still costs tokens and no longer says
  anything reliable, and responses set `contextTruncated` when it applied.
  Cross-collection search is deliberately excluded: it has no single collection
  whose profile could own topK.

- **Code connection graph (CODE-005)** — answers the relational questions
  full-text search cannot: what breaks if `.hero-banner` changes, which pages
  load `checkout.js`, what does nothing reference any more. Available as
  `GET`/`POST /v1/code-graph`, the `code_graph` MCP tool (annotated read-only)
  and the `codeGraph` GraphQL query; a test pins that the three agree, so they
  cannot drift apart. No edges are stored — they are derived at query time from
  the `defines`/`uses`/`imports` meta through the metadata index that already
  backs `meta.*` filters. An edge is a statement about two documents, and
  storing it means one copy per side that drift apart when someone edits only
  one; deriving makes a reindex reproduce the graph exactly. Every edge carries
  the symbol that justifies it, because "these two files are related" is not
  actionable. Bounded by design: depth 1–3, at most 100 neighbours per node,
  and a `truncated` flag — "nothing depends on this" is only safe to act on when
  the walk was complete. Optional `lines=true` returns the first line each
  symbol appears on, reusing the line index from CODE-002.

- **Code symbols in meta (CODE-004)** — every code document now records what it
  `defines`, `uses` and `imports`, extracted from its own content on each save.
  Full-text search cannot tell a declaration from a mention, so searching a
  theme for `.hero-banner` ranked the stylesheet that defines the selector
  alongside every template that merely applies it — and the templates usually
  won, because they repeat the name more often. The three keys are ordinary
  values in the existing flat meta map, so `meta.defines=.hero-banner` answers
  the question through the metadata filter already there: no new query surface,
  no schema change. CSS contributes selectors, their component classes/ids and
  `--custom-properties`; JS/TS contributes function, class and arrow-const names
  plus import specifiers; HTML contributes `id`s as definitions, `class` and
  `on*` handler names as uses, and local `src`/`href` as imports. Output is
  deduplicated, sorted and capped at `MDDB_CODE_MAX_SYMBOLS` (default 512) —
  deterministic because these bytes travel through the replication binlog. Both
  write paths (single document and bulk) enrich through one call, so the
  behaviour cannot differ by transport. Only new writes are enriched; re-save an
  existing code collection to populate it.

### Changed

- **The mddb-cli command tree left `main()` (TEST-001)** — 31 commands were
  anonymous `RunE` closures inside a 1447-line `main()`, where no test could
  reach one: the module sat at 0.9% coverage, and the two bugs above had been
  there since the commands were written. `main()` is now three lines,
  `newRootCmd()` assembles the tree, and the commands live in nine files by
  area. The `key=val1|val2` flag parser had been written out five times and is
  now one function with its own tests. Coverage: **0.9% → 92.3%**, with the
  commands exercised against an httptest server the way a shell exercises them
  against a real one. `tools/bench` got the same treatment — the benchmark loop
  left `main()`, where it called `os.Exit` on the first failed write and could
  not report what it had measured: **3.4% → 71.9%**.


### Removed

- **`services/ssg-template/md-viewer.html`** — a client-side markdown viewer
  that fetched `.md` files at runtime and rendered them in the browser. It made
  sense when the docs were served from GitHub Pages as raw markdown; the site
  is now built by SSG onto Cloudflare, which renders markdown to real pages at
  build time.

  `.ssg.yaml` settles it: `static_sources` lists exactly four files that reach
  the site, and this was not one of them — so it had already stopped being
  deployed. Nothing in the tree linked to it except itself, and a CHANGELOG
  entry from an earlier release records removing the last reference to it from
  `docs/README.md` as obsolete.

  It was also the subject of the only open **high**-severity code-scanning
  alert left in this area (`js/client-side-request-forgery` on its `?doc=`
  parameter): a page that no longer exists cannot be aimed at anything.
  `xss.test.mjs` went with it, since every one of its assertions was about that
  file. `sri.test.mjs` did not: its subresource-integrity and mermaid
  version-pinning checks now run over **every** template rather than one named
  file, so a new page loading a CDN asset without SRI is caught rather than
  missed for not being on a list.

- **Dead code in mddb-chat (RUST-001)** — the Rust twin of GO-021.
  `cargo clippy --all-targets -- -D warnings` now passes clean; it had 12
  warnings.

  Two of them were unfinished wiring rather than clutter. `build_messages` and
  `build_context` belong to an earlier design where RAG context was fetched up
  front and stuffed into the system prompt; the handler runs an agentic loop
  where the model calls `search_docs` itself, so both were superseded rather
  than forgotten. And `chat_stream` was the older-signature twin of
  `chat_stream_raw`, which is the one that actually runs — with it went
  `simple_messages` in both providers and `map_role` in the OpenAI one, which
  existed only to serve it.

  `llm.stream` went too. It was never read, and it defaulted to `true`, so
  every deployment believed it had turned something on. Streaming is not
  optional here — the handler streams the final response either way — which
  made the setting purely misleading, the same shape as `cors_origins` before
  it was fixed.

  Also removed: `WebhookData::Message` (per-message webhooks were never
  constructed and are promised nowhere), `AppError::WebhookError`,
  `SearchResult.collection`, and `Session`'s `id` and `created_at` — `id` was a
  second copy of the map key that nothing read, so it could only ever disagree
  with it.

  `Session.total_tokens_used` is gone as well, and that one is a deliberate
  deferral rather than a deletion: it was never written *or* read, because no
  provider parses the `usage` block and `ChatResponse` has nowhere to carry the
  number. A cost counter that does not count implies a control that does not
  exist. The per-session token budget it was reaching for is worth building —
  `max_turns` caps how many turns a session takes, not what they cost — and is
  filed as its own piece of work.

  Kept, with a comment saying why: `ContentBlockStart`'s fields in the
  Anthropic provider. Neither is read, but the enum is the documentation of
  Anthropic's SSE event shape, and a variant carrying half its fields is a
  worse reference than one carrying them all.

- **Dead helpers and unfinished stubs (GO-020, GO-021)** — the dead-function
  count in `services/mddbd` went from 83 to 9, and the nine that remain are
  test-facing helpers, each now carrying a comment saying why it stays.
  Removed: `DirectIO`, a stub that returned nil without enabling anything, so a
  caller asking for unbuffered I/O silently got buffered I/O, plus
  `AlignedBuffer` which existed only to feed it; `graphql/scalars.go`, written
  for a gqlgen configuration this project did not adopt — `gqlgen.yml` maps
  `Time` to `graphql.Int64`, so the generated code never referenced these;
  `ComposeSystemPrompt`, a Go twin of `mddb-chat`'s Rust
  `compose_system_prompt`, which is where prompts are actually composed and
  where the tests for it already live; `rtfToText`, an alias for
  `rtfToMarkdown`; `NewMCPHandler`, superseded by `NewMCPHandlerWithConfig`;
  `GetCompressionStats`, which recompressed data to report a ratio nothing
  read; and `mustJSON`, whose only caller was the loopback POST that
  `/v1/export` no longer makes.


### Fixed

- **Backup restore can no longer destroy the database it restores over
  (SEC-015, SEC-016)** — both restore transports rewrote the database file
  with nothing standing between a bad backup and the live data. HTTP
  `POST /v1/restore` closed the database outside the restore lock (racing
  every in-flight transaction) and, when the copy or reopen failed, returned
  an error with the database closed — or already overwritten by an unusable
  file. The gRPC `Restore` RPC was quieter and worse: it copied the backup
  underneath the still-open handle, so the server kept serving the old data,
  reported success, and buried every post-"restore" write at the next process
  restart.

  One implementation now backs both transports: the backup must open cleanly
  as a database *before* the live file is touched; the current file is kept
  as a snapshot until the swap is proven; close → copy → reopen happens under
  the restore write lock; and every failure path rolls the snapshot back, so
  the server never ends up without a working database. The swap also rebuilds
  the derived in-memory state — FTS, synonyms, stop words, vector store,
  schemas, webhooks, and all read caches now re-point at the restored
  database (previously FTS kept a closed handle after a replication snapshot
  restore, erroring every search until restart) — and resets the binlog on
  the gRPC path too, which used to skip it, leaving followers applying their
  old LSN stream onto restored data. Found by the Windows-port fork
  (Rajendertyagi/mddb), where the file semantics make the misordering
  impossible to ignore; verified and fixed here at the root.

- **gRPC UpdateDocument updates what the server serves, not just what it
  stores (GO-038)** — the gRPC update path committed the write and walked
  away: no read-cache invalidation (a gRPC `Get` kept serving the pre-update
  document for up to the 5-minute cache TTL), no FTS reindex (search kept
  matching the deleted content and never learned the new), no geo reindex, no
  `doc.updated` webhook, no metrics. PATCH `/v1/update` had the same
  cache gap. Both transports now run one shared post-update pipeline —
  `runPostUpdateHooks`, the update-side sibling of GO-001's
  `runPostWriteHooks` — so cache invalidation, embedding, TTL, FTS, geo,
  webhooks, triggers and metrics behave identically no matter which API
  performed the update. The gRPC update path thereby gains the `doc.updated`
  webhook and `doc_update` metric it always should have fired.

- **Audit events survive coarse clocks (GO-039)** — the audit batcher
  allocated one BoltDB sequence per *batch* and numbered events with a loop
  offset, so consecutive batches reused overlapping sequence ranges. Keys are
  `(timestamp, sequence)` pairs: whenever timestamps repeated — tight write
  loops, coarse clocks, VMs — later events silently overwrote earlier ones,
  in the one subsystem whose whole job is not losing records. Each event now
  takes its own `NextSequence()` inside the same transaction, making keys
  globally unique and strictly monotonic regardless of clock resolution.

- **SSE streams work with metrics enabled (GO-040)** — the metrics
  middleware wraps every route in a `statusRecorder` that implemented neither
  `Flush` nor `Unwrap`, so the `http.Flusher` assertion in `/v1/events`, the
  MCP SSE transport and the MCP streamable transport failed behind it —
  turning metrics on answered every streaming request with
  `{"error":"streaming not supported"}` 500. Both middleware wrappers
  (metrics and access log) now forward `Flush` and expose `Unwrap`, and the
  three streaming handlers resolve their flusher through an Unwrap-walking
  helper, the same way `http.ResponseController` does — so a future wrapper
  that exposes only `Unwrap` keeps streaming intact too.

- **Document keys are case-insensitive, and now say so (DOC-016)** — `genID`
  lowercases when it builds a document's identifier, so `README.md`,
  `readme.md` and `ReadMe.md` are one document. Deliberate, sensible for
  URL-shaped keys, and documented nowhere. Ingesting a source repository is
  where it bites: `Makefile` and `makefile`, `README` and `readme` are separate
  files on disk and one document here, and the second import replaced the
  first's content without a word.

  Checking it rather than reading it turned up worse than the ticket described.
  The key index stores the key **exactly as written** while the identifier is
  normalised, so storage is case-insensitive and lookup is case-sensitive —
  two answers to the same question in one code path. Written as `README.md`,
  looked up as `readme.md`: not found, though both keys name the same
  identifier.

  `/v1/ingest` now returns `keyCollisions` naming the spellings involved, in
  arrival order, so which write replaced which is visible. The write still
  happens — refusing a 200 000 document import over a spelling would be worse —
  but it is no longer silent. A key sent twice verbatim is an ordinary
  overwrite and is not reported, or every re-import would cry wolf.

  Deleting a collection now clears its key entries by prefix in one cursor pass
  rather than one spelling per document, so nothing can survive it; batch
  deletes clear the requested spelling and the stored one, which is the pair
  that actually occurs. Aligning the index with the identifier would fix all of
  this by construction and is not done here: the index key is on-disk format,
  there is no migration machinery in the tree, and rewriting a format without
  one is the upgrade failure this project says it does not ship.

- **gRPC saw half a collection's configuration (GO-035)** —
  `CollectionConfigProto` carried 8 of `CollectionConfig`'s 18 fields, so a
  gRPC client could neither read nor set `storageBackend`, `storageConfig`,
  `quantization`, `diskOnlyVectors`, `encrypted`, `trackAccess`, `trackHot`,
  `spellCorrect`, `spellLang` or `wordpress`. A collection configured over REST
  looked partly configured over gRPC, and an operational tool reporting "this
  collection is not encrypted" because it asked over gRPC is worse than one
  that reports nothing. All ten added; `buf breaking` passes, since they are
  additions.

  The new booleans are `optional` rather than plain proto3 bools, and that is
  load-bearing. A plain bool cannot tell "the client did not mention
  encryption" from "the client wants encryption off", and this handler merges
  into the stored config — so closing the gap without presence would have
  reintroduced the RAG-001 data-loss bug through the very fields being added.
  Omitted now means "leave it alone" for every field on the RPC.

  Found while wiring it: the MCP path assigned `cfg.WordPress = req.WordPress`
  unconditionally, one line below the comment explaining why that shape is a
  bug — so an agent editing a description deleted the collection's publishing
  target.

- **A quoted phrase could not contain a quote (SRCH-008)** — in
  `mode: "expression"`, an embedded quote closed the phrase early and the rest
  of the query was reinterpreted as operators, so `"the "json" field"` searched
  for something the user did not write and returned results with no sign
  anything had gone wrong. `\"` and `\\` are now understood inside a phrase,
  and a phrase with no closing quote is an error rather than a phrase silently
  running to the end of the query.

  The printer was fixed to match: `expr.String()` escapes what it emits, so a
  logged query pasted back parses to the same expression. Restoring the
  round-trip assertion in `FuzzQueryExpressionPrintReparses` immediately turned
  up a second, unrelated case — the parser collapsed `NOT NOT x` to `x` but
  kept `NOT(NOT x)` as a nested negation, so one query written two ways parsed
  two ways. Double negation now collapses however it is written, and
  `NOT(NOT 0)` is in the fuzz corpus as a regression seed. Ten million fuzz
  executions since, with no failures; the parser file is at 97.6% coverage.

- **A file in Latin-1 or Windows-1250 failed with a message about protobuf
  (GO-036)** — documents are stored through protobuf, whose `string` fields must
  be valid UTF-8, so a `.txt` in Windows-1250 — a large share of any archive
  older than about 2010 — failed deep inside marshalling with an error saying
  nothing about encoding and nothing about what to do. Found by
  `FuzzDocRoundTrip`.

  Somebody had already hit this and fixed it in the one place it hurt them, the
  wiki importer, leaving every other write path unchanged. The two kinds of
  write want opposite treatment, so both now exist:

  - **A single document** — upload, add, import from a URL — is **refused**,
    with an error naming the likely encoding and the `iconv` command that fixes
    it. The user picked this file; silently dropping the bytes that would not
    decode turns `café` into `caf` and tells nobody. Validated inside
    `addDocument`, the same choke point GO-003 chose, so every transport
    inherits it rather than five handlers each doing their own.
  - **A bulk import** **sanitises and counts**. A 20 GB dump must not fail
    because one page is in the wrong encoding, and the ingest response now
    carries `sanitized` — the number of documents whose text was changed, which
    it previously did not report at all.

  The wiki importer's local copy is gone in favour of the shared one.

  Behaviour change: a single-document write with undecodable text now returns
  400 with a readable message rather than a 500-class protobuf error.


- **A malformed JSON document could crash the server (GO-037)** — goccy/go-json
  panics where the standard library returns an error, and the fault is
  state-dependent rather than input-dependent: one bad document reproduces
  nothing, while a mixed sequence fires on roughly 5% of calls because the
  fault depends on state the previous decode left behind. `FuzzLoadDoc` found
  it by killing the machine it was running on. v0.10.6 is the latest release,
  so an upgrade does not fix it, and the tracker carries eight open panic
  reports.

  Rather than classify 73 files by hand, `internal/jsonx` picks the
  implementation **per direction**: encoding stays on goccy, which is twice as
  fast and cannot be handed malformed input because this process built the
  value; decoding uses the standard library, unconditionally, because those
  bytes came from an HTTP body, a replication entry, a restored database or a
  remote provider. **The package does not export a goccy decoder**, so the rule
  is enforced by construction rather than by review — 108 files switched with
  one import change each and no edits at any of the 124 call sites.

  Measured cost: decoding is **2.0–2.1× slower** (20 000 iterations × 3 runs),
  exactly what GO-026 predicted. Encoding is unchanged. Byte-for-byte output
  and map-key ordering are both pinned by tests, the second because the
  replication binlog depends on identical input producing identical bytes —
  which is also why this is the v1-compatible surface and not
  `encoding/json/v2` directly.

  Reported upstream with a minimised reproducer:
  [goccy/go-json#604](https://github.com/goccy/go-json/issues/604). Our own
  test replays six inputs over 20 000 iterations, which is evidence rather than
  a bug report — narrowed for filing to **two inputs and ten iterations**,
  deterministic across runs. Either input alone survives 20 000 iterations; the
  pair alternating panics on the tenth call. It reproduces against a `struct`
  and not against `map[string]any` or `any`, so it is `structDecoder`
  specifically, reading past a buffer whose length appears to come from an
  earlier call.

  Behaviour change: malformed input now returns an error where it previously
  crashed the process.


- **`alpha: 0` was silently replaced with 0.5 (SRCH-007)** — zero means pure
  keyword search, and it is also what an omitted field looks like in JSON. The
  resolution treated it as omitted, so a client deliberately asking for zero
  semantics got the opposite of its request with nothing to indicate it. There
  was no way to ask for keyword-only through the `alpha` strategy at all; the
  only workaround was `rrf`, which ranks differently. The field is now optional
  in the request, so an explicit zero is distinguishable from silence — the
  same distinction the collection profile already made with `hybridAlphaSet`.
  The MCP surface still carries a plain number and is left as it was rather
  than half-fixed, since bringing it along means a tool-schema change.


- **33 dead links across the repository (DOC-013)** — README.md alone linked
  six pages that have never existed: `docs/PERFORMANCE.md`, `docs/AUTH.md`,
  `docs/FTS.md`, `docs/CLIENTS.md`, `docs/WEBHOOKS.md` and
  `docs/API_QUICK_REFERENCE.md`. It also embedded `docs/panel.png` and linked
  `docs/swagger.html`, neither of which is at that path. The CHANGELOG carried
  24 links to source files that moved into `internal/` packages during earlier
  refactors — a historical entry naming a file should still reach it.
  `docs/AUTH_IMPLEMENTATION_SUMMARY.md` linked `docs/AUTHENTICATION.md` from
  inside `docs/`, which resolves to `docs/docs/`. All fixed, and the new guard
  keeps them fixed.


- **The published throughput figure could not be reproduced** — COMPARISON.md
  claimed 29 810 docs/s. Nothing in this repository produces that against an
  indexed corpus of real prose; it has the shape of a measurement taken with
  tiny documents and no meaningful index work. Removed rather than adjusted,
  and replaced with figures that name their corpus. The page's "~50MB memory"
  and "15MB Docker image" were stale in the same way.


- **The documentation site would not build** — `docs/MCP.md` linked
  `../integrations/agent-instructions/`, a repository directory the site does
  not publish, so the generator's link check failed and every docs deploy
  after that page landed was blocked. It points at GitHub now.


- **Three site figures were wrong** — the homepage advertised 79 MCP tools
  (there are 80, counted from `tools/list` against a running server) and a
  ~26MB binary (a release build with `-ldflags="-s -w"` is ~28MB; a plain
  `go build` is ~40MB, which is not what anyone downloads). `mddbReleaseDate`
  still reads 2.11.4's release day while `mddbVersion` says 2.12.0, so every
  page dates this release to the previous one's; it is now commented as a
  release-time step.


- **The context budget skipped the callers it exists for (RAG-001)** — a
  collection's `contextTokenBudget` was applied on the HTTP, hybrid and vector
  handlers and on none of the MCP paths. `full_text_search`, `semantic_search`
  and `hybrid_search` resolved `topK` from the profile and returned its
  `responsePrompt`, then handed back every document body the caller asked for,
  uncapped — and an agent assembling a prompt is exactly who the cap was
  written for. All three now apply it and report `contextTruncated`, so a
  caller can tell it is holding part of the answer. Results without content
  (the default: MCP drops bodies nobody asked for) are unaffected, because
  there is nothing to cap.


- **Five package manifests still declared 2.11.4 (DOC-011)** — the Node and
  Python clients, the panel and both language extensions were bumped by hand at
  2.11.4 and nothing bumped them since, because `check-version.sh` did not
  watch them. Publishing `@tradik/mddb-client@2.11.4` from a 2.12.0 tree is
  worse than a stale number: it names a server it was not built against, so
  anyone diagnosing a protocol mismatch starts from the wrong assumption. All
  five now move with the release and the guard covers thirteen sources instead
  of eight, with two new cases in its own test suite for the shape that got
  past it.


- **A queued chat visitor was double-booked, and at capacity 1 waited forever
  (TEST-001)** — `admit_from_queue` created the session, inserted it into the
  active map and then only *woke* the waiting task, which called `join()` again
  and created a second session for the same person. Every admission from the
  queue left an orphan holding a `max_concurrent` slot until its TTL expired.
  With `max_concurrent = 1` the orphan took the slot that had just been freed,
  so the visitor it was created for was re-queued behind a phantom of
  themselves, waiting on a fresh notifier nobody held. The session id now
  travels with the wake-up, so there is exactly one session per visitor, and a
  visitor who closed their browser while queued is skipped rather than being
  handed the slot.


- **`server.cors_origins` was configured and ignored (TEST-001)** — the field
  was parsed, defaulted and documented, and `main.rs` built its CORS layer with
  `allow_origin(Any)` regardless. An operator who listed their own origins
  still served `Access-Control-Allow-Origin: *` to every page on the internet.
  The listed origins are now applied; `["*"]` remains the default and now logs
  a warning, since it is only appropriate for a loopback deployment.


- **A scenario's `max_turns` capped nothing (TEST-001)** — parsed from the TOML
  and never read, so a public demo declaring a ten-turn limit served an
  unbounded conversation and an unbounded LLM bill. Enforced now, answering
  `403` rather than `429`: waiting does not lift the limit, so `Retry-After`
  would be a lie. Turns count user messages only — counting the assistant's
  replies would halve every configured limit.


- **`mddb-cli schema set` panicked on every invocation (TEST-001)** — it
  defined `-s` for `--schema` while the root command uses `-s` for `--server`,
  and pflag panics when a subcommand redefines an inherited shorthand. Every
  call crashed with a stack trace, `--help` included, so the command had never
  worked. The shorthand is gone; `--schema` is unchanged and `-s` keeps meaning
  `--server` as it does everywhere else. A test now walks the whole command
  tree and fails on any subcommand that redefines a global shorthand, and
  another renders every command's help.


- **`mddb-cli api-key list` crashed on a short hash (TEST-001)** — it sliced
  `keyHash[:16]` without checking the length, so an empty or truncated field
  panicked. This is the GO-005 class of crash the safe accessors were added to
  prevent, missed because it is a string slice rather than a type assertion.


- **The benchmark reported non-numbers (TEST-001)** — GO-013 guarded
  `perSecond` and the SVG coordinates against a zero interval and left the
  headline average as a bare division, so a run with no batches reported `NaN`
  docs/sec and the slowest batch as `1.7976931348623157e+308`, the sentinel the
  scan starts from. Chart coordinates are also clamped to the plot area: a bar
  computed outside the viewBox renders as nothing at all, which reads as a
  missing measurement rather than an off-scale one.


- **Benchmark documents carried duplicate tags (TEST-001)** — tags were drawn
  with replacement, so a document could be written with the same tag twice.
  The benchmark exists to measure metadata indexing, and a repeated value
  indexes once; the run reported a tag count it had not written.


- **Pooled buffers were never actually pooled (GO-020)** — `NewZeroCopyReader`
  and `NewZeroCopyWriter` each built a private `BufferPool`, so every buffer was
  returned to a pool that became garbage with the reader or writer that owned
  it. Every call allocated a fresh buffer and the pooling was decorative. Pools
  are now shared per buffer size. `BufferPool` itself stored `*[]byte` in `Put`
  and asserted `[]byte` in `Get`, so the first reuse would have panicked —
  nothing had ever reused a buffer, which is the only reason that was not in
  production.


- **`ZeroCopyReader` dropped data that arrived with an error (GO-020)** — a
  reader is allowed to return bytes together with `io.EOF`, and this one
  returned `(0, err)` in that case, discarding the last bytes of the stream,
  where a truncation is hardest to notice. It now hands the buffered data over
  before reporting the error. Backup and restore read through it, so the defect
  would have silently truncated copies.


- **GraphQL dated undated documents to the year 1 (GO-021)** — the adapter
  called `.Unix()` on the timestamp directly, and `time.Time{}.Unix()` is
  -62135596800. A legacy document written before timestamps existed sorted
  ahead of every real one. `gql.TimeToInt64`, written to guard exactly this and
  never called, is now used.


- **RTF ignored the `textOnly` ingest option in its documentation (RAG-004)** —
  the flag's comment listed rtf among the formats it changes, while the handler
  had no text-only branch for it. RTF control words carry no structure to
  rebuild, so the conversion already returns plain text; the documentation now
  says which formats the flag actually changes.


- **`storageBackend` was accepted, validated, documented — and ignored
  (GO-021).** A collection configured for `memory` or `s3` had its documents
  written to the local database like every other, while the API returned 200 and
  `docs/API.md` and `openapi.yaml` both described it as working. An operator who
  pointed a collection at S3, supplied credentials, saw success and then treated
  the node's disk as disposable would have lost their data.

  The cause was structural: the registry that routes collections to backends
  takes a fallback backend, and no BoltDB implementation of the interface
  existed — so the registry could never be constructed and `CreateBackend` had
  no callers at all. The memory and S3 backends themselves were real and
  complete.

  Document bodies now go where the configuration says. Indexes, revisions and
  the binlog stay local in every configuration, because they are written in one
  transaction a remote store cannot join — that split is documented rather than
  papered over. Bodies are written to the backend **before** the transaction
  indexing them commits, so a crash between the two leaves an unreferenced
  object rather than an index entry pointing at nothing. A backend that cannot
  be reached is refused when configured, and one that fails later causes writes
  to error instead of quietly landing on local disk.

  Documents written under an earlier version are in the local database and will
  be read from there until rewritten.


- **Consistent hashing sent four times more keys to one shard than another.**
  Virtual nodes were hashed as `"<shard>-<index>"`, so every replica of one
  shard shared a prefix and FNV-1a placed them in long contiguous arcs — at the
  production settings of 4 shards and 150 replicas, one shard owned a run of
  **50 consecutive ring positions**, and key distribution ran from 39.6% to
  160.8% of an even share. Swapping the two fields interleaves them: the longest
  run drops to 5 and the spread to 91–111%. Found by giving an assertion to a
  test that had computed the answer and thrown it away.

- **GraphQL `vectorStats` returned its collections in a different order every
  time**, because they came from map iteration with no sort. A UI list jumped on
  refresh and any diff of two responses was meaningless.


- **MCP boolean arguments sent as strings were silently ignored.** `mcpGetBool`
  accepted only a real JSON bool, so an agent sending `"lines": "true"` — which
  LLM clients do emit — got `false` and no indication why. The repository
  already contained `mcpCoerceBool`, written to tolerate exactly those
  spellings, with a comment calling the strict behaviour "a footgun"; the two
  decisions sat in the same file contradicting each other, and one of them was
  also pinned by a test. `mcpGetBool` delegates to it now, fixing
  `saveRevision`, `highlight` and `lines` together.

- **A non-string inside an MCP metadata array became an empty value.** It was
  kept as `""` rather than dropped, and an empty metadata value is indexed and
  searchable — so `["a", 1, "c"]` invented a phantom nobody wrote. Non-strings
  are skipped now.

- **`mcpGetInt` silently returned 0 for a Go `int`.** Harmless from JSON, where
  every number is a float64, but an internal caller or a YAML default lost its
  value without a word.


- **Batch update erased the field you did not send.** `UpdateBatch` assigned
  content and metadata unconditionally, so empty meant "clear it": an agent
  updating tags across a hundred documents wiped the content of all of them,
  and one updating content wiped their metadata. The single-document path
  already distinguishes absent from empty by taking pointers; the batch types
  cannot, so an empty value is now read as absent. A batch can no longer blank
  a field deliberately — that is rare, and available on the single-document
  endpoint. Silently destroying content nobody asked to change is not a trade
  worth keeping. Found by the first test written against the batch path
  (TEST-002).

- **The custom-tool guard restated all 80 built-in names by hand.** A second
  source of truth that happened to be in step, and would have drifted the first
  time someone added a tool and forgot that file — letting a custom tool shadow
  a built-in, which is a silent capability swap for any agent calling it. The
  list is derived from the tool table now.


- **`/v1/endpoints` advertised endpoints the server does not serve.** The
  automation routes are registered only when automations are enabled
  (`MDDB_AUTOMATIONS`), but the catalogue listed them unconditionally — a client
  reading `/v1/endpoints` to discover capabilities was sent to a 404 with no
  explanation. The catalogue now reflects the running server, and the temporal
  and spell-correction endpoints, which it had simply omitted, are listed when
  they are served. Found by the first test ever written against the route table
  (TEST-002).


- **`SchemaManager.Validate` and `Metrics.IncOp` panicked on a nil receiver.**
  Half the call sites guarded the nil and half did not — five schema call sites
  unguarded against four guarded, and one metrics call site out of thirty-eight.
  Both now treat a nil receiver as the answer it already means: no schema
  manager validates nothing, no metrics collector counts nothing. A counter is
  never worth a crash, and handling it once makes the whole class impossible
  rather than relying on every future caller remembering (TEST-002).

- **`RunTrigger` returned `(nil, nil)` for an unknown search type** — no
  matches and no error, indistinguishable from a trigger that matched nothing.
  An operator who mistyped `hybrid` saw a rule that never fired and no reason
  why. It returns `ErrUnknownSearchType` naming the offending value now. The
  API refuses to create such a rule, but one stored by an older version or
  edited outside the API arrives this way.

- **A filename of `..` produced a document key of `..`.** Key derivation
  rejected `.` but not `..`. MDDB itself stores keys in BoltDB, where this is
  harmless — but consumers that write one file per document key (ssg,
  wpexporter) resolve it against their output directory. A filename yielding a
  path operator has no usable key, and inventing one puts the document
  somewhere the caller cannot find it.


- **Decompressing a document had no size limit.** A snappy payload states its
  own decompressed length, and nothing checked it: **five bytes can claim two
  gigabytes**, which the runtime then tries to allocate. zstd was unbounded the
  same way. These bytes are not always ours — a follower decodes what a leader
  replicated, and `loadDoc` reads whatever is in the database file, including
  one restored from someone else's backup. Both codecs now refuse anything over
  `MaxDecompressedSize` (256 MB, against a 100 MB upload cap), snappy by
  checking the claim before allocating and zstd through `WithDecoderMaxMemory`.
  Found by the new fuzz targets — the run took the developer's machine down
  with it.

- **`loadDoc` panicked on malformed stored documents.** `github.com/goccy/go-json`
  v0.10.6 raises an index-out-of-range inside its struct decoder rather than
  returning an error, and the fault depends on the state a previous decode left
  behind — 1040 panics in 20000 decodes of a mixed sequence, and none when any
  single input was replayed alone, which is why no offending document could be
  isolated. The legacy JSON branch of `loadDoc` now uses `encoding/json`, which
  rejects the same bytes cleanly. That branch reads pre-protobuf documents and
  is not the throughput path, so the speed goccy was chosen for is not what was
  at stake. The remaining 72 files using goccy are triaged in GO-037.

- **Truncated embedding records panicked both decoders.** Each length prefix was
  read before checking that four bytes remained, so a record cut short — by a
  crash mid-write, a partial network read, a corrupt file — took the process
  down instead of being rejected. Both formats now decode through a
  bounds-checked reader, and a claimed dimension count is capped before it
  reaches `make()`, closing an integer overflow in the old byte-count check.

- **`ParseQueryExpression("")` returned `(nil, nil)`** — neither an expression
  nor an error, so the obvious caller dereferences nil. The one existing caller
  guarded it; the next would not. It returns `ErrEmptyQueryExpression` now, and
  a whitespace-only `mode=expression` query gets a `400` instead of silently
  returning an empty result set as though it had been asked a real question.


- **gRPC `SetCollectionConfig` erased every field it could not express.**
  `CollectionConfigProto` carries 7 of `CollectionConfig`'s ~15 fields, and the
  handler built a fresh struct from them, so a gRPC client updating a
  description silently cleared `storageBackend`, `storageConfig`,
  `quantization`, `diskOnlyVectors`, `trackAccess`, `trackHot`, `spellCorrect`,
  `spellLang` and — worst — `encrypted`, whose `false` value is pushed straight
  into the encryptor, so the next document written to an encrypted collection
  was plaintext. The handler now merges into the stored config: a field a client
  omits means "leave it alone", not "clear it".

- **MCP `set_collection_config` had the same defect**, found while wiring
  RAG-002 through it: an agent updating a collection's description cleared its
  storage backend, quantization, spell settings and encryption flag. Also merges
  now.

- **The panel's tracking and spell-correction toggles did nothing, and every
  config save cleared them.** `trackAccess`, `trackHot`, `spellCorrect` and
  `spellLang` exist in `CollectionConfig` and are read on every request, but were
  missing from `SetCollectionConfigRequest` — so the panel sent values the REST
  handler ignored, and because `PUT` replaces the stored config, each save also
  wiped whatever had been set by other means. All four are now part of the
  request.

- **The protobuf plugin pin had drifted from its runtime.** `buf.gen.yaml`
  generated code with `protocolbuffers/go` v1.36.11 while `go.mod` linked
  against `google.golang.org/protobuf` v1.36.12 — the comment beside the pin
  claimed they matched, and a dependency bump that touched only `go.mod` made it
  untrue. Generated code disagreeing with its runtime surfaces as an
  unmarshalling bug rather than a build error, so the comment is now a CI gate:
  `scripts/check-proto-plugins.sh` (7/7 guard tests, `make check-proto-plugins`).
  Both are on v1.36.12.

- **`buf` CLI bumped 1.50.0 → 1.72.0** in CI and in the generation script's
  requirements. Verified byte-identical output before and after: generated code
  comes from the plugins pinned in `buf.gen.yaml`, not from the CLI.

- **`proto/generate.sh` wrote generated Go code one directory too high** when
  `buf` is not installed. The legacy protoc fallback still used the
  pre-buf-migration layout (`services/mddbd`, not `services/mddbd/proto`), so a
  developer without buf produced 700 KB of files next to the server sources,
  with whatever `protoc-gen-go` happened to be on their machine instead of the
  version pinned in `buf.gen.yaml`. They compile as the wrong package and are
  invisible to the CI drift check. Path corrected, and the fallback now says
  loudly that its plugin versions are unpinned.

### Upgrading to 2.12.0

This release makes seven changes that need action or attention. They are why
this is 2.12.0 and not a patch.

**1. The production compose refuses to start without secrets.** `docker
compose up` now stops with an error naming `MDDB_AUTH_JWT_SECRET` or
`MDDB_AUTH_ADMIN_PASSWORD` if either is unset. Copy `.env.example` to `.env`
and set them. This is deliberate: the previous behaviour was to start an open,
writable database with an unauthenticated MCP endpoint.

**2. Published ports moved to loopback.** Every service now publishes on
`${MDDB_BIND_ADDR:-127.0.0.1}`. A reverse proxy or cloudflared reaches the
containers over `mddb-network` and needs no published port; if you were
reaching MDDB from another host, set `MDDB_BIND_ADDR=0.0.0.0` — deliberately,
and with authentication on.

**3. The log format changed completely.** The operational log is now
structured (`log/slog`): severity is a `level` field rather than a prefix in
the message, timestamps are RFC 3339, and message texts were rewritten. Any
alert, grep or Loki query matching the old text will stop matching.
`MDDB_LOG_FORMAT=json` is the default in the Docker image.

**4. `keyPrefix` in `/v1/mcp/keys` no longer carries key material.** It used to
return `mcp_` plus the first eight characters of the key — 32 bits of the
secret, in an API response and in the log. It now returns the scheme marker
alone, and a new `fingerprint` field (four bytes of SHA-256) identifies a key.
Anything matching on `keyPrefix` should move to `fingerprint`.

**5. The Grafana datasource now requires Grafana 13.** `peerDependencies` and
`grafanaDependency` said 11 while the plugin was compiled and type-checked
against 13, so 13-only APIs would have failed at runtime on the version it
claimed to support. Both now say 13.

**7. `storageBackend` now does what it said.** If any collection is configured
with `memory` or `s3`, its documents were being written to the local database
anyway — the setting was ignored before this release. From 2.12.0 the setting is
honoured, so those collections start writing to the configured backend while
their existing documents remain in the local file. Either rewrite them, or set
the collection back to `boltdb` if the earlier behaviour was what you actually
wanted. A collection whose backend cannot be reached now refuses writes rather
than falling back to local disk.

**6. Re-embed collections holding source, and re-save them for the graph.**
Code documents are now chunked on bracket depth rather than on paragraphs, and
chunks are re-derived rather than stored — so a document embedded before this
release and read after it returns the wrong passage. Run `vector_reindex` on any
collection holding source. Prose collections are untouched: their segmentation is
byte-for-byte unchanged, which a test pins.

Separately, symbols (`defines`/`uses`/`imports`) are extracted on write, so
documents stored before this release have none and the connection graph will
report them as orphans. Re-save or bulk re-ingest a code collection to populate
it — reading is unaffected either way.

The stored vector format gained a trailing per-chunk hash field. No migration
is needed and none is offered: a 2.12.0 server reads pre-2.12.0 records (they
simply have no per-chunk reuse), and an older server or replica reading a
2.12.0 record ignores the trailing field, which the previous format already
did. Both directions are pinned by tests, because getting this wrong would
corrupt a database in place.

Also worth knowing: heavy queries can return `503` with `Retry-After` under
load, where they previously all ran and risked exhausting memory
(`MDDB_SEARCH_MAX_CONCURRENT`); the Go client module now requires Go 1.27; and
graceful shutdown drains its queues, so both compose files allow a 20s stop
grace period — set the same if you run the image directly.

### Security
- **`/v1/geo-reindex` opened any file the process could, and checked nothing
  (CodeQL `go/path-injection`)** — the endpoint takes a `csvPath` per country
  and handed it straight to `os.Open`. Its gRPC twin at least required write
  permission on a collection; the HTTP one required **nothing at all**, so the
  same operation was gated two different ways depending on which port it
  arrived at.

  Neither gate was the right one. Writing documents to a collection is not
  authority to read the filesystem. The path is now confined to
  `MDDB_GEO_DATA_DIR` (default `./geodata`) — a name relative to it, with
  anything resolving outside refused, symlinks included — and the HTTP handler
  checks admin permission before loading anything.

  The confinement is `safeBackupPath`'s, generalised rather than copied: both
  the jail root and the candidate are symlink-resolved before being compared,
  and a path that does not exist yet has its parent resolved instead. That
  handling is the part worth not writing twice, and a symlink planted inside
  the directory is exactly what a naive prefix check misses — there is a test
  for it.

- **An embedding provider's `apiUrl` no longer reaches the whole private
  network, and stops reading it back (SEC-013)** — the field deliberately
  bypasses the SSRF guard, because a local Ollama on `http://localhost:11434`
  is exactly what that guard refuses. The exemption is the feature; its width
  was not. An `apiUrl` of `http://169.254.169.254/latest/meta-data/` is not an
  embedding service, and admin permission gates who aims the field rather than
  what it can hit — while a configuration replicated to another node carries
  the aim along with it.

  Loopback still needs no opt-in: it reaches only the machine running mddbd.
  Any other private or reserved address is now refused when the configuration
  is saved, unless `MDDB_OUTBOUND_ALLOW_PRIVATE=true` or the host is in
  `MDDB_OUTBOUND_ALLOWLIST` — the same two switches the rest of the outbound
  policy already uses, rather than a third one meaning the same thing. **An
  Ollama running on another machine on your network now needs one of them set.**

  Separately, all four providers read a failing response in full and put it in
  the returned error, so a URL aimed at something that was not an embedding
  service answered with its own body and that body came back to the caller —
  which is what turns a blind request primitive into a readable one. The body
  is now capped at 512 bytes: enough to carry Ollama's own "model not found",
  not enough to return a page.

- **A full rate-limiter map no longer resets everyone's budget (SEC-014)** —
  `cleanup()` cleared the whole per-address map once it passed 10 000 entries,
  handing every address a fresh quota including whichever one filled it: an
  address that had just been refused could start over. governor's own state
  carries no last-used timestamp, so there had been nothing to evict on. One is
  now kept alongside it.

  Idle entries go first, at a threshold of one full refill window — past that
  point an entry says nothing a fresh one would not, so dropping it changes no
  decision. Only if more than 10 000 addresses are still active does the least
  recently seen get evicted, down to the cap. That ordering is what makes the
  cap safe to reach: to lose its own entry an address has to become the least
  recently seen, which means it stopped sending requests, which is what the
  limiter wanted from it.

- **Rate limits are per visitor behind a reverse proxy (SEC-014)** — the limit
  is charged to the TCP peer, which cannot be forged by a header. Behind the
  reverse proxy `docs/DEPLOYMENT.md` and `docker-compose.yml` describe, the TCP
  peer *is* the proxy: every visitor shared one bucket, the first noisy one
  locked out the rest, and `rate_limit_per_minute` stopped meaning what it said.

  A new `security.trusted_proxies` (addresses or CIDRs, empty by default —
  behaviour is unchanged for a directly exposed server) makes
  `X-Forwarded-For` believable from those peers only. The address taken is the
  rightmost one the trusted chain did not vouch for: entries to its left were
  written by whoever is being limited, so a client prepending its own header
  cannot choose which bucket it lands in.

- **Collection credentials were readable by anyone who could read the
  collection (GO-035)** — a collection config can hold an S3 secret key and an
  mddb-sync publish key, and every read returned both in full, over REST, gRPC
  and MCP. Reading a collection's configuration requires read permission on
  that collection: permission to read its documents, not to collect the
  credentials for the bucket underneath them, which reach every other
  collection sharing it. The MCP path is the sharpest case, since it answers an
  LLM that may repeat what it is given into a transcript or a reply.

  Reads now return an empty credential and a `secretKeySet` / `apiKeySet` flag
  saying whether one is stored — masked is not the same as absent, and someone
  configuring a collection has to be able to tell those apart. Writes treat an
  empty credential as "keep the stored one", so the read-modify-write loop a UI
  performs no longer erases it; send a new value to replace it, or remove the
  block to clear it. The presence flags are output-only and are stripped on the
  way in.

  **This changes what reads return.** A client that relied on
  `/v1/collection-config` handing back a usable S3 secret will get an empty
  string. The panel shows "a secret is stored, leave blank to keep it" in place
  of a blank field that used to look like no credential at all.

- **The server says when its storage cannot keep what it accepts** — bbolt fsyncs every commit, so an acknowledged write survives a crash; verified rather than assumed, by writing over REST, sending `kill -9` with no shutdown hooks, and finding the document and its full-text index intact after restart. But that promise is only worth what the storage under it is worth, and a container started without a volume writes to its own overlay layer: accepted, fsynced, gone when the container is removed. The data directory is now checked before the first write is accepted — for ephemeral filesystems (tmpfs, ramfs, overlay), for real writability (by creating a file, since a read-only mount or a user mismatch looks writable in the mode bits) and for free space against `MDDB_DISK_MIN_FREE` — and each finding is logged as a WARN carrying a code, so a collector can alert on `ephemeral_storage` rather than on prose. `GET /health` reports the same as `persistence` plus a computed `durable`, and `docs/DEPLOYMENT.md` now states per surface what is guaranteed and what is not — async bulk jobs and embeddings are queued, not written, and say so.
- **The extreme-mode log stopped promising a durability mode that does not exist** — it announced "WAL initialized (SyncPeriodic)", but nothing in the tree writes to that WAL: it opens a file, starts a flusher goroutine and receives nothing, while durability actually comes from bbolt's per-commit fsync. The line now says what is true. Whether the subsystem should be wired up or removed is a separate decision — a write-ahead log in front of a store that already fsyncs adds cost rather than a guarantee.

- **Vector search stopped returning deleted documents, and stopped crashing on collections with churn** — two defects in `coder/hnsw` v0.6.1, both reproducible in isolation. `Graph.Delete` reports success and `Len()` drops, yet `Search` keeps handing the deleted node back — so any HNSW collection was quietly answering with documents the caller had removed. And past roughly half a 1000-vector collection deleted, `Search` dereferences a nil node and panics; `HNSWIndex.Search` had no recover, so a gRPC or MCP query would have taken the server down (only HTTP was shielded, by the panic middleware). That is precisely the shape agent memory and TTL-expiring collections reach on their own. Results are now checked against the live-vector map the index already kept, the graph is rebuilt from live vectors once a fifth of a collection has been deleted (`Compact` and `DeletedSince` expose it), and a recover in the search path falls back to brute force rather than losing the process. Compaction also recovers recall: before it, deleted nodes occupy slots in the graph's top-K and vanish when the results are filtered, so a search for five could return three.

- **The production compose refuses to start without credentials, and binds to loopback** — `docker-compose.yml` ran the server read-write with HTTP, gRPC, MCP and HTTP/3 published on every interface while setting no `MDDB_AUTH_*` variable at all; since the image defaults to `MDDB_AUTH_ENABLED="false"`, `docker compose up -d` from a fresh clone started an open, writable database with an unauthenticated MCP endpoint. Authentication is now on in the file itself, with the JWT secret and admin password read as `${VAR:?...}` so compose stops naming the missing variable instead of quietly starting open, and mddb-chat carries the same credentials so it can still reach a server that now demands them. Every published port goes through `${MDDB_BIND_ADDR:-127.0.0.1}`: a reverse proxy or cloudflared reaches the containers over `mddb-network` and needs no published port at all, so exposing the stack on the host's interfaces is a deliberate act rather than the default.
- **MCP API keys are identified by fingerprint, never by a slice of the key** — creating or deleting a key logged `key[:12]`, which is 32 bits of the 128-bit secret written to whatever collects stdout, and the same slice left the process again through `List()`'s `keyPrefix` field. Both now carry four bytes of SHA-256 instead; `keyPrefix` keeps its place in the response shape but holds only the `mcp_` scheme marker, and a new `fingerprint` field is the identifier to display. A regression test captures the log around a create/delete cycle and fails on any run of the key's random half reaching it.
- **The extension gives back host permissions it no longer uses** — saving settings requested access to the new server origin and never revoked the old one, so with `optional_host_permissions` covering all of http and https, every address a user had ever typed stayed granted. The revocation compares against the origin currently held rather than the one read at startup, so a second save in the same session cannot leave the first save's grant behind.

### Changed
- **Code is chunked where code ends, not where a sentence does** — embedding chunks are what a vector search returns, and the prose chunker falls back to sentence boundaries, where a period inside `url(a.png)` is not one. A split there leaves half a declaration in each chunk: a passage that reads as nothing and embeds as noise. Source now splits only where `{}`, `()` and `[]` are balanced, with braces inside strings and comments ignored, so one chunk is roughly one rule or one function. Where a construct is larger than the chunk budget, the budget yields — an oversized chunk costs tokens, a meaningless one costs the answer — and only a minified single line is cut by size, and even then after the last balanced `}` within budget. The mode follows the document's kind, with `MDDB_EMBEDDING_CHUNK_MODE` to force it for collections ingested without the convention. Prose segmentation is unchanged byte for byte, which a test pins; collections holding source need re-embedding, since chunks are re-derived rather than stored.

- **Search results say where, not just which file** (issue #192) — a hit named the document and left an agent to read it to find the place, which is how a one-line CSS change came to cost thousands of tokens. Every highlight now carries the 1-based line range it occupies, and so does every chunk in `chunk` and `window` retrieval modes, widened with the window. The answer becomes `css/style.css:158-163` plus the fragment: under 800 bytes for a 164-line stylesheet, against roughly 20 000 tokens for the same search returning whole documents. Nothing is stored for this — the ranges are derived from content on the way out, so existing indexes need no migration. Two gaps only showed up against a running server: the MCP `full_text_search` tool did not accept `highlight` at all, so the lines reached REST but not the surface the issue is about; and a `fields` projection discarded the highlights, which is precisely the combination that makes the pattern work — do not send the body, say where to look. Both are fixed, and fragments are now extracted before the body is dropped rather than after.

- **Source code is searchable as source, not as prose** — storing a stylesheet or a script needed no new document type, table or endpoint, only a convention on the flat meta map every transport already carries: `kind: ["code"]`, with `language` and `path` alongside it. What changes is tokenisation. The prose tokeniser stems (`classes` becomes `class`), drops stop words — which in a language are its keywords — and splits on every punctuation mark, leaving `.hero-banner` findable only as two unrelated words. The code tokeniser keeps the whole identifier and emits its parts across camelCase, snake_case and kebab-case, holding acronyms together (`XMLHttpRequest` gives `xml`, `http`, `request`, not letters), and keeps single characters and digits because `a` is a selector and `h2` is a name. Because both the whole name and its parts are indexed, a code collection answers ordinary queries: nothing else in the search path had to change and no prose collection needs reindexing. The convention is optional — a document whose key or path ends in a known source extension is treated as code with no meta at all, so a theme ingested by an existing tool works as it stands, while an explicit `kind` always wins in both directions.

- **Release notes come from the changelog** — every tag published the same hand-written text, with benchmark figures from one historical measurement ("29,810 docs/sec", "5.75x faster than MongoDB") that no longer described anything in particular. `scripts/release-notes.py` extracts the section for the version being tagged and adds the installation block, which is the one part that genuinely repeats. The same stale figures are gone from the deb and rpm package descriptions. The generator refuses a version the tree does not declare: falling back to `[Unreleased]` is only safe for the version `const VERSION` reports, or a typo in a tag would publish this release's notes under a version nobody built.
- **The release version cannot drift again** — it is written in eight places by hand, and one of them (`.ssg.yaml`, which the documentation site reads) was not even on the list this was thought to cover. `scripts/check-version.sh` collects all eight and fails if they disagree, with a test suite covering the exact shape this went wrong in before: one source left behind during a bump. The git tag is deliberately not checked, since it is created after the guard passes; instead the guard reports whether the CHANGELOG section for this version is still under `[Unreleased]` or dated and ready to tag.

- **Agent instructions ship with the tools** — an agent connecting over MCP gets 79 tool schemas and no idea which one fits a question, or that asking for a projection instead of whole documents changes the cost by more than an order of magnitude. Measured through MCP: the same `full_text_search` over five 12 KB documents returns ~19 700 tokens by default and ~327 with `fields: ["key"]`. `integrations/agent-instructions/` now carries that guidance — a decision tree for choosing between full-text, semantic and hybrid search, the parameters that cut tokens, the anti-patterns (starting with fetching a whole document to change one line of it, the issue #192 case) and the `memory_*` working loop. One source, `AGENTS.md`, generates the Claude Code skill, the Cursor rule and the Windsurf rule, because four hand-maintained copies drift on the first edit. Two guards keep it honest: CI fails if a variant was edited instead of the source, and a test fails if the instructions name a tool the code does not define — which it did immediately, on a tool name that never existed.

- **Shutdown drains what it accepted** — seven subsystems shipped a `Stop`, `Close` or `Shutdown` that nothing ever called: the WAL, the bulk-ingest worker, the cron scheduler, the index queue, the temporal manager, MVCC and the HTTP/3 listener, whose handle only ever existed as a local inside a goroutine and so could not be closed at all. At process exit the kernel reclaims goroutines and descriptors either way — the cost was what those subsystems were still holding: queued index jobs, an in-flight bulk job, a buffered WAL write, all abandoned rather than finished. One ordered sequence replaces the scattered closes, in the reverse of the dependency order: stop accepting work, drain the queues, stop the periodic workers, close what the queues were writing to, caches last. It runs under `MDDB_SHUTDOWN_TIMEOUT_SEC`, and a step that wedges is named in the log rather than holding the process open until the operator's SIGKILL. A test starts, exercises and stops the subsystems three times and fails if goroutines are left behind — verified by removing one step and watching it catch the leak.
- **Resource-lifecycle linters, and a fetch that can be cancelled** — `bodyclose` and `sqlclosecheck` are enabled; their three hits were all the same false positive, since neither can see through `httpclient.DrainAndClose`, so those are excluded with the reason written down rather than blanket-suppressed. `noctx` is deliberately not enabled: it flags 19 places, and turning on a gate that has to be silenced wholesale is worse than leaving it off. The one finding that could genuinely hang was fixed instead — `fetchURL` now takes a context from the REST, gRPC and MCP callers, so importing from a slow or hostile host is abandoned when the caller gives up rather than holding a connection for the full client timeout.

- **Range filtering costs what you asked for, not what the collection holds** — `SearchRange` collected every matching document into a map, materialised the lot into a slice, sorted it, and only then applied the limit, so returning 50 results from a 10 000-document collection allocated the same 12.5 MB as returning 500. The cursor already walks documents in the order the results are returned — `doc|<collection>|<docID>` in byte order is docID ascending — so matches are now appended as they are found and the scan stops at the caller's limit. The same query takes 63 µs and 57.7 KB instead of 15.4 ms and 12.5 MB, and the cost finally scales with the page rather than the collection. A test proves the answer is unchanged by comparing it against the behaviour it replaced across seven query shapes.
- **Heavy queries queue instead of piling up** — a single-binary server has nowhere to shed load, and past some width parallel searches stop slowing down and start exhausting memory. FTS, vector, hybrid and aggregate now pass through a semaphore sized to the CPU count by default (`MDDB_SEARCH_MAX_CONCURRENT`); a query beyond it waits up to `MDDB_SEARCH_QUEUE_TIMEOUT_MS` and then receives `503` with `Retry-After` — something a client can act on, unlike an OOM that takes every other request with it. A client that cancels its own request gets `408` and is not counted as a rejection, because it was not one.

- **Opt-in search-result caching** — agents repeat identical queries in loops, and each repeat redid the full scoring pass over a result set that had not changed. A full-text search may now set `cacheTtl` (seconds) to reuse a recent answer, with `X-MDDB-Cache: hit|miss` on the response. It is opt-in per request on purpose: a search without `cacheTtl` is neither served from the cache nor stored in it, so the default behaviour and the default freshness are untouched and there is no silent staleness to reason about — the caller decides, per query, how stale an answer may be. Writes invalidate a collection's cached results immediately, through a per-collection generation counter mixed into the key, which costs nothing on the write path and cannot leave a result set from before your write reachable. The key covers the whole request except `cacheTtl` itself, so two callers asking the same question share an answer even when one is willing to hold it far longer than the other. `MDDB_SEARCH_CACHE_SIZE=0` turns it off server-wide.

- **Async jobs report themselves over SSE** — a client waiting for a bulk import had to poll its status endpoint. The hub that already carries document events now carries `job.started`, `job.progress`, `job.completed`, `job.failed` and `job.cancelled` too, on the same connection with the same authentication and per-IP limits, and `?job=<id>` narrows a stream to one job the way `?collection=` narrows documents. The payload is the record `GET /v1/bulk/jobs/{id}` returns, so counters have one shape either way. Events are emitted from the single place a job changes state, which means a new transition cannot forget to announce itself, and `job.progress` is capped at one per second per job — a chunked import would otherwise put hundreds of events on every listening connection to say what the next one says anyway. A connection filtered to a job receives that job's events only, not the document traffic the import itself generates.

- **Bulk ingest is 29x faster, because the indexes stopped committing per document** — indexing a document touches three full-text indexes, and each entry point opened its own BoltDB write transaction, so a batch paid three commits per document. Measured on this tree, 1000 documents took 4.20s with indexing and 21ms without: the commits, not the work, were 99.5% of the cost. The three transaction bodies are now shared helpers, `fts.IndexDocs` runs a whole batch inside one transaction, and tokenisation happens before it opens so the write lock is not held through pure CPU work. The same 1000 documents now take 0.14s — 238 docs/s to 6 996 — and allocate 68MB instead of 452MB. The batched index is byte-for-byte identical to the per-document one, which a test checks by comparing every entry in every FTS bucket rather than asking whether search still returns something; a single unindexable document still cannot take a batch down, because the batch falls back to per-document indexing.
- **The full-text index is deterministic** — writing the equivalence test above surfaced something older: indexing the same document twice produced different bytes, because the reverse-index term lists were built by ranging over a Go map. Two identical runs of the existing per-document path differed in 15 of 213 entries. The lists are now sorted — order never meant anything there, they are only split to clear a document's previous terms — so identical content yields identical bytes. That matters beyond tidiness: those bytes travel through the replication binlog and underpin content hashing.

- **The operational log is structured** — the server logged through the standard library's `log` package: plain text, local time without a zone, no level field, and severity spelled into the message (`ERROR: …`, `WARNING: …`, `⚠️  SECURITY: …`). A collector could not filter that by level without matching prose, which left the operational log — the one that shows dropped embedding jobs and replication failures — below the audit trail the product already exports as RFC 5424 syslog and SIEM webhooks. All 236 call sites across 35 files move to `log/slog`: the level is now a field, the values that used to be interpolated into the sentence are key/value pairs (`"collection", c, "docID", k, "err", err`), and the emoji are gone. `MDDB_LOG_FORMAT` picks `text` or `json` — the container image sets `json` — and `MDDB_LOG_LEVEL` sets the threshold. `logging.Fatal` replaces `log.Fatal`, keeping the exit explicit rather than hiding it in a severity name; the 32 bare `log.Fatal(err)` calls in startup now name the step that failed (`"step", "FTSIndex.EnsureBuckets"`). Anything still reaching the `log` package — a dependency, a straggler — is carried through the same handler rather than escaping as loose text.
- **Optional HTTP access log** — `MDDB_ACCESS_LOG=true` emits one line per request with method, path, status, bytes, elapsed and remote address, at a level that follows the status (5xx error, 4xx warn, otherwise info). Off by default, because the volume is the operator's decision. The query string is deliberately never logged: the search endpoints carry user content there.

- **Remaining floating image tags are pinned** — nginx-unprivileged, node across the panel and widget, ollama in the dev compose, and `tradik/mddb:latest` in the production compose, which now follows `${MDDB_VERSION}` like the labels beside it. Node deliberately stays on 26 rather than walking back to an LTS major two months before 26 becomes one; `debian:bookworm-slim` deliberately stays a codename tag, because it keeps receiving security updates and a dated snapshot would cut those off.
- **The Grafana plugin declares the version it is actually built against** — `peerDependencies` claimed `@grafana/* ^11` while the plugin compiled and type-checked against `^13`, so 13-only APIs passed typecheck and would have broken on the version the plugin advertised. Both sides and `grafanaDependency` now say 13, matching the `grafana/grafana:13.1.2` image in the compose file.
- **The docs deploy forces Node 24 for JavaScript actions** — it was the only workflow without `FORCE_JAVASCRIPT_ACTIONS_TO_NODE24` while running three JS actions.
- **Dependency sweep — resolves #185, #188, #189, #190, #191** — one consolidated pass over every ecosystem instead of five separate merges, taken to the newest release of each rather than to what Dependabot had proposed days earlier. **Go:** grpc 1.82.1→1.83.1, which stops the server reading from a connection flooded with HTTP/2 frames (`GRPC_GO_EXPERIMENTAL_CONTROL_BUFFER_THROTTLE_LIMIT`, 100 by default) — Dependabot's PR stopped at 1.83.0 and missed the RBAC header-matcher fixes that followed; minio-go 7.2.1→7.3.0, which verifies checksums end to end on `GetObject` and fixes the OOM that `TraceOn` hit on large objects, and which Dependabot's group had skipped entirely; klauspost/compress 1.19.1→1.19.2, fixing a zstd arm64 assembly crash that our arm64 snaps build straight into; plus x/crypto 0.55.0, x/net 0.58.0, x/text 0.41.0, protobuf 1.36.12, rtree 1.11.1, bitset 1.25.0 and cpuid 2.4.0. **npm:** vite 8.2.2 and 9 packages across the panel and the chat widget. **Rust:** async-trait 0.1.92 and the futures 0.3.34 family in mddb-chat. **Images and actions:** grafana 13.1.2, docker/login-action 4.6.0. No deprecated API is called (`PutObjectFanOut`, `ParseCapsule`), and the suites, `govulncheck`, `golangci-lint`, the widget's 14 tests and the panel build are all green afterwards.
- **The docs generator pin moves to ssg 1.8.47, both halves of it** — the deploy step names its version twice, once as the action ref and once as the `version:` input, and Dependabot can only see the ref. Its bump would have left the action at 1.8.31 fetching a 1.8.21 binary, the exact mismatch the pin exists to make loud. Both now read 1.8.47, with a comment saying so, and the jump was verified locally rather than on trust: a full build on 1.8.47 passes every strict gate (links, image alts, page metadata, orphans) and the redirect linkcheck over all 61 pages.
- **Go 1.27.0 across the monorepo** — all five modules (`go.work` plus `clients/go/mddb`, `services/mddb-cli`, `services/mddbd`, `test`, `tools/bench`), the three `GO_VERSION` workflow envs, the three `golang:` builder images and the two snap `go/X.Y/stable` channels move from 1.26.5 to 1.27.0, which also picks up the two 1.26 security patches we had skipped. Build, vet, the full test suite, `govulncheck` and `golangci-lint` are green on the new toolchain with no source changes required: both risks worth naming turned out to be non-issues — quic-go 0.61.0 already ships a `tls_config_go127.go`, and nothing in the tree pinned a `godebug`/`//go:debug` setting that 1.27 removed. What the runtime gains without further work: size-specialized allocation for objects under 80 bytes (up to 30% off each such allocation, which is most of what FTS, chunking and JSON decoding do), a `goroutineleak` profile now generally available at `/debug/pprof/goroutineleak` when `MDDB_PPROF_ENABLED=true`, a significantly faster `encoding/json` unmarshal path, and Unicode 17 tables under the full-text tokenizer.
- **The Go version guard also covers snap channels** — `scripts/check-go-version.sh` compared `toolchain`, `GO_VERSION` and `golang:` image pins, but not the `go/X.Y/stable` build-snap each snapcraft.yaml pulls its compiler from. That pin carries a track rather than a patch version, so it was invisible to a check built around `X.Y.Z` and would have let the snaps build on 1.26 while CI verified 1.27. Snap channels are now collected separately and checked against the toolchain's own track — 14 pins verified instead of 12 — with two cases added to `scripts/tests/test-go-version.sh` covering a matching and a stale channel.

### Fixed
- **`verify-ssl: false` in the GitHub Action does something again** — the client built a permissive `node:https.Agent` and attached it as `init.agent`, but the production fetcher is Node's global fetch, which is undici: it ignores `agent` and reads `dispatcher`. The documented escape hatch for self-signed dev instances had therefore never worked, and the test asserted the broken shape, so it passed throughout. The client now passes an undici `Agent` as `dispatcher`, which makes undici a runtime dependency (Node ships it internally but exposes no public `Agent`) and takes the bundle from 536 KB to 1.1 MB.
- **The Rust builder was pinned before it broke the image** — `rust:latest` was the last unpinned base in the repo and had already drifted to Debian 13 (glibc 2.41) while the runtime stage stayed on `debian:bookworm-slim` (glibc 2.36). The image still built; the container would have failed to start on a missing `GLIBC_2.38` at the next cache-cold build. Pinning `rust:1.98-slim-bookworm` puts builder and runtime back on the same glibc, verified by running the binary out of the built image.
- **`make docs-build` works from a clean checkout** — SSG wants `docs/metadata.json`, which only the deploy workflow ever wrote, and the file is gitignored: a fresh clone had none and the build stopped on "no such file or directory". A `docs-metadata` target writes the same empty JSON the workflow does.
- **The Node client has a lockfile and an audit** — `clients/nodejs` was the only JavaScript package in the repo without one, so its installs resolved differently run to run and `npm audit` refused to run at all. A CI job now runs `npm ci` (which fails on a missing or drifted lockfile) and audits production dependencies, matching the other packages.

- **Two per-document string allocations in aggregation cursors** — the time-histogram and facet-count loops each built a `docID` string solely to look up a membership map, allocating once per document scanned. Indexing the map with the conversion inline lets the compiler elide the allocation entirely (staticcheck SA6001). Behaviour is unchanged; both loops walk every document in a collection, so the saving scales with collection size.

### Added
- **Blog feeds in both formats** — `/feed.xml` (Atom) and `/rss.xml` (RSS 2.0), 20 most recent posts each, with a visible subscribe link on `/blog/`. Declared through SSG's `feeds:` rather than `feed: true`, which names the Atom feed after the bare hostname; SSG injects the autodiscovery `<link rel="alternate">` tags into every page itself, so the theme adds none. `feeds:` is undocumented upstream — reported as spagu/ssg#92, with spagu/ssg#93 asking for a way to opt out of the injection.

### Changed
- **The generator validates its own output; the local scripts stopped duplicating it** — SSG 1.8.19 ships the checks requested in spagu/ssg#74–#78, so `.ssg.yaml` now enables `check_links`, `check_images`, `check_meta` and `check_orphans` in strict mode, `content_exclude` drops the front-matter sample that never parsed as a page, and `static_sources` copies swagger/openapi/404/og-image **during** the build instead of a `make` step afterwards — while those were staged after the build, the generator saw every link to them as dead. `scripts/prune-sitemap.py` is deleted (SSG prunes `noindex` pages from the sitemap itself) and `check-docs-links.py` shrinks to the one thing SSG cannot see: links that resolve only through a Cloudflare Pages redirect (requested as spagu/ssg#87).
- **The `/index/` duplicate is gone at the source** — it was an artefact, never a page anyone wanted: `docs/index.md` carries only the homepage's front matter, and leaving it in `content_dir` also rendered a near-empty second page with the same title. `content_exclude` removes it; `/` is unaffected, because the homepage renders from the template rather than the slug. The `noindex`/canonical workaround in `page.html` is dropped with it, and `/index/` now 301s to `/`. Marking it `noindex` is in fact no longer safe: SSG excludes sitemap entries per page rather than per URL, so it took the site root out of the sitemap along with the duplicate (reported as spagu/ssg#88).
- **The SSG version is pinned** — the deploy resolved `latest`, which had already moved three releases during one afternoon. The build now depends on 1.8.18+ validation and 1.8.19 `static_sources`, so it pins both the action and the binary at 1.8.19.
- **`webp_keep_original`** — the webp pass covers the whole output tree and replaces each original, but deliberately leaves absolute URLs alone. Our `og:image` is absolute, so replace mode deleted the PNG it points at; originals are now kept alongside the `.webp`.

### Added
- **Broken-link gate on the docs deploy** — `scripts/check-docs-links.py` walks the built site and fails on any `href`/`src`/`og:image` that would 404 **or 308** on mddb.tradik.com, resolving both site-relative links and absolute links back to the canonical domain. It models Cloudflare Pages routing rather than the output directory (`.html` is stripped, a missing trailing slash is appended, both with a 308), so it reports the redirect and the final URL to link instead. Wired into `make docs-linkcheck` and run in the deploy workflow before the Cloudflare Pages upload, so a dead or redirecting link blocks publication instead of surfacing weeks later in a crawl report. The check is fully offline — no external host is ever fetched.

### Fixed
- **17 broken links on mddb.tradik.com** — docs that referenced repository files with repo-relative paths (`../services/mddbd/main.go`, `../.github/workflows/*.yml`, `../integrations/wordpress-plugin/README.md`) resolved correctly on GitHub but 404'd on the published site, where the source tree does not exist; they now point at `github.com/tradik/mddb/blob/main/…`. Also fixed: the Website Chat guide link on `/docs/chat/` (missing `/docs/` prefix), the repo-root `SECURITY.md` reference that silently self-linked, a `geo_index_test.go` path stale since the file moved to `internal/geo/`, `anthropics/mddb` GitHub URLs and a placeholder support address in AUTHENTICATION.md, and the obsolete `mddb.tradik.com/mddb/` + `md-viewer.html` section in docs/README.md.
- **`og:image` returned 404 on every page** — the meta tags advertise `https://mddb.tradik.com/og-image.png`, but no such file was deployed, so link previews were blank in every social and chat client. A 1200×630 PNG now ships from `services/ssg-template/og-image.png`; it is copied to the site root after the SSG build, since the webp pass would otherwise rewrite it and several crawlers still refuse WebP previews.
- **Category pages never rendered** — `category.html` read `.Category.Title`, which `models.Category` does not expose (it has `Name`, `Slug`, `Description`), so every build failed the template with `can't evaluate field Title` and `/category/blog/` returned 404. The template now uses `.Category.Name` and falls back to a generated meta description when a category has none. Because the rendered page lists exactly the posts `/blog/` already lists, is absent from the sitemap and is linked from nowhere, it is marked `noindex, follow` rather than left to compete with the real blog index.
- **Every page linked through a 308 redirect** — the footer (and the homepage's two documentation links) pointed at `/docs/api/swagger.html`, but Cloudflare Pages strips `.html` and answers with a 308, so all 51 published pages sent visitors and crawlers through a redirect to reach the Swagger UI. The 2.11.4 blog post did the same via three `/docs/…` links written without a trailing slash. Both now link the final URL.
- **Blog posts never triggered a docs deploy** — `blog/` is a content source in `.ssg.yaml` but was missing from the deploy workflow's path filter, so a post-only commit published nothing.
- **Site assets were frozen in caches for up to a year** — the generated Cloudflare `_headers` applies `Cache-Control: public, max-age=31536000, immutable` to `/css/*` and `/js/*`, but the filenames were not content-addressed, so an edited stylesheet kept its name and the CDN plus every returning visitor kept serving the old copy (production was measured serving CSS/JS 34–36 hours stale, which silently withheld the design-system styles, the mermaid copy-button fix and the mobile layout fix despite successful deploys). `fingerprint: true` now hashes CSS/JS names and rewrites every reference, making the immutable policy correct. The 404 page — copied into the output after the SSG build, so its references are never rewritten — no longer links the stylesheet; its inline styles already carry full fallbacks.

### Fixed
- **The sitemap asked crawlers to index a page that refuses to be indexed** — `/index/` carries `noindex` and a canonical pointing at `/`, yet `sitemap.xml` still listed it, which Search Console reports as an error and which cost crawl budget on a page that is then discarded. The SSG writes the sitemap before the theme emits `robots` and `canonical`, so it cannot know; `scripts/prune-sitemap.py` now removes `noindex` and non-self-canonical entries after the build, and the link checker fails if one survives. Reported upstream as spagu/ssg#78.
- **Seven orphan pages, reachable only from the sitemap** — Use Cases, Docker Hub, Docker Hub Setup, Docker Hub Description Update, the JWT implementation summary and the homepage audit had no inbound link from anywhere on the site; they are now linked from the homepage documentation directory, `DOCKER.md` and `AUTHENTICATION.md`. The seventh, `/index/`, turned out to be a thin duplicate of the homepage: `docs/index.md` renders both, and it cannot be dropped because marking it draft deletes the homepage as well — so `/index/` now points its canonical at `/` and stays out of the index.
- **Titles ran past where search results truncate** — the theme spent 21 characters of every title on the `— MDDB Documentation` suffix, repeating the brand on pages already named after it. The suffix is now `— MDDB`, which fixed five of the seven over-long titles on its own; the remaining four titles (integrations, the JWT summary and both blog headlines) were shortened. Every indexable page is now at or under 60 characters.
- **Every documentation page shipped an empty meta description** — `page.html` and `post.html` interpolated `{{.Page.Excerpt}}` / `{{.Post.Excerpt}}`, but `auto_excerpt` is off, so `Excerpt` was blank everywhere and 57 pages rendered `<meta name="description" content="">` despite all 56 source documents carrying `description:` in their front matter. The templates now read `.Description` (falling back to `Excerpt`), and the descriptions themselves were rewritten: most were a verbatim copy of the page title, which search engines discard. Every indexable page now has a unique 70–160 character summary, the homepage's 593-character keyword dump is cut to a real sentence, the Swagger UI page gained a description, and the stale tool count and binary size in `docs/index.md` were corrected.

### Changed
- **Site logo carries a descriptive `alt`** — the navbar and footer logos used `alt=""`, the WCAG treatment for a decorative image (the surrounding link already reads "MDDB"). Crawlers cannot tell a deliberate empty `alt` from a missing attribute and reported the logo on all 60 pages, so both now use `alt="MDDB logo"`. The build gate additionally fails on any `<img>` with **no** `alt` attribute — `alt=""` stays valid, since flagging it would push authors toward duplicate announcements.

- **Indexability is declared per page template, not inherited** — the shared `head_meta` partial hardcoded `robots: index, follow` for every page that used it. Overriding that for a single template via a Go `{{block}}` leaks across the whole parse set (it silently marked the docs and blog posts `noindex` in testing), so each page template now states its own directive: `index, follow` in `page.html` / `post.html` / `layouts/blog.html`, `noindex, follow` in `category.html`.

- **Site redesign on the Tradik Design System** — the documentation site adopts the design tokens from designstyles.tradik.com (vendored `tradik-tokens.css`): semantic color palette with the navy brand accent, Geist/Geist Mono/Instrument Serif typography, 4px spacing scale, shadows and motion. Hero keeps its photo background with design-system typography on top; blog listing renders design-system cards; the project logo (`docs/logo.svg`) is used in the navbar, footer and favicon. Link texts drop the `.md` suffix (`strip_md_link_text`).

### Fixed
- **Mobile layout of the documentation site** — long code lines and a fixed-width feature grid forced a ~876px page width on phones, so mobile browsers zoomed out and the hamburger menu appeared "missing"; grid tracks now clamp to the viewport (`minmax(min(100%, …))`), grid children get `min-width: 0`, inline code wraps, and the page never scrolls horizontally.
- **Homepage documentation section** — stale "New" badges removed; the missing Multi-Tenancy and Vector Quantization entries added.
- **Stale "What's New" and client-side version patching** — the homepage section now lists the actual v2.11.4 features, and every version string, download link and size figure is baked at build time from SSG `variables:` (`.Vars`) instead of being rewritten by inline JavaScript (2.1 KB of patching script removed; native changelog extraction tracked upstream as spagu/ssg#69).
- **Size figures corrected** — the server binary is ~26MB (was advertised ~29MB) and the Docker image ~33MB; both are now `.Vars`-driven so they update in one place.
- **Mermaid diagrams intermittently showing "Syntax error in text"** — the theme's copy-button script appended its "Copy" label into `pre.mermaid` blocks before the mermaid runtime read them; diagram blocks are now excluded from copy buttons.



## [2.11.4] - 2026-07-31

> This release also includes the unreleased 2.11.3 changes (Docker and
> dependency sweep) — the 2.11.3 tag was never published.

### Added
- **Blog section** — new `blog/` folder for release announcements and engineering notes, published through the same Markdown+frontmatter pipeline as the docs (slug prefix `blog/`, mermaid diagrams supported). First post covers the 2.11.4 features.
- **Vector space visualization** — new `/v1/vector-projection` endpoint computes a server-side 2D PCA projection of a collection's embeddings (deterministic sampling, capped at 2000 points, no external dependencies), and the panel gains a "Vector Space" explorer: scatter plot of chunks colored per document, hover/click inspection, keyboard access, and an optional query overlay that projects a natural-language query into the map to diagnose matches.
- **Disk-only vectors (low-memory mode)** — `diskOnlyVectors: true` in collection config keeps only quantized vectors in RAM; full-precision vectors live exclusively on disk and are batch-read to rescore the quantized candidate set exactly. ~4× (int8) to ~8× (int4) smaller vector memory footprint with near-lossless ranking — ideal for edge and small-VPS deployments. Requires quantization; reported in `vector-stats`. See [docs/QUANTIZATION.md](docs/QUANTIZATION.md#disk-only-vectors--low-memory-mode-v2114).
- **MMR result diversification** — `mmr: true` on `/v1/vector-search` and the `semantic_search` MCP tool reranks results with Maximal Marginal Relevance, so near-duplicate documents stop crowding out distinct ones. `mmrLambda` (default 0.5) balances relevance against diversity; candidates are oversampled 3× before selection. Composes with retrieval modes and any distance metric. See [docs/SEARCH.md](docs/SEARCH.md#mmr-result-diversification-v2114).
- **Retrieval modes for vector search (parent / chunk / window)** — `retrievalMode` on `/v1/vector-search` and the `semantic_search` MCP tool controls result granularity: `parent` (default, one result per document — unchanged behavior), `chunk` (each result carries `chunkIndex` and `chunkText`, the exact matching passage), and `window` (passage widened by `windowSize` neighboring chunks per side). Passages are re-derived from the parent document's current content, so they never go stale. See [docs/SEARCH.md](docs/SEARCH.md#retrieval-modes--parent-chunk-window-v2114).
- **Native multi-tenancy** — tenant namespace isolation for collections, enforced centrally in the authorization layer so HTTP, gRPC, GraphQL and MCP all inherit it. Users created with a `tenant` are confined to collections named `<tenant>/<name>`, can never hold the global admin role, and listing endpoints (stats, collection configs, curation rules, schemas) return only their namespace. Single-tenant deployments are untouched — zero configuration changes. See [docs/MULTI_TENANCY.md](docs/MULTI_TENANCY.md).

### Changed
- **Documentation sweep** — features that existed in code but were invisible in docs are now documented: 16 gRPC RPCs (geo, curation, FTS admin, replication service) in GRPC.md, 18 GraphQL operations in GRAPHQL.md, a complete catalog of all 79 built-in MCP tools in MCP.md, sentiment-conditioned automation triggers in AUTOMATIONS.md, SSRF egress controls and request-size guards (`MDDB_OUTBOUND_ALLOWLIST`, `MDDB_OUTBOUND_ALLOW_PRIVATE`, `MDDB_MAX_BODY_BYTES`, `MDDB_WIKI_MAX_*`) in SECURITY.md/config.md, and openapi.yaml gains the missing hybrid-search `geo`/`lang` parameters, FTS response fields, collection-config fields, and MCP key management paths. README feature highlights expanded (hybrid search, retrieval modes, embedding providers, multi-tenancy, zero-maintenance storage).
- **Go 1.26.5 security patch** — align every Go toolchain, workflow, and Docker base-image pin on 1.26.5, fixing `GO-2026-5856` in the standard library and restoring the monorepo version-consistency guard.
- **Dependency refresh** — consolidated the open Dependabot updates for Docker, GitHub Actions, Go, Rust, and npm dependencies (#137, #138, #147–#149). TypeScript 7 updates (#140–#143) are declined for now because the current `typescript-eslint` and `ts-jest` peer ranges do not support them; a major-only Dependabot ignore prevents repeated incompatible proposals while preserving TypeScript 6 minor/patch updates.

### Fixed
- **Docker panel usability** — publish the floating `panel-latest` image alias, probe both IPv4 and IPv6 loopback addresses in the panel healthcheck, and document that bind-mounted Markdown directories require explicit ingestion (#144–#146).
- **mddb-panel Snap build (v2.11.2 release run)** — `npm ci` under the node-22 snap's npm 10 rejected the panel lockfile ("Missing: graphql@16.14.2"): the direct `graphql` dependency (nothing imports it — urql ships its own `@0no-co/graphql.web`, whose optional peer caps at `^16`) produced an invalid dedupe against graphql 17 that npm 11 tolerated and npm 10 refused. The dead dependency is removed, the lockfile is consistent under both npms, and the panel snap version is aligned `2.10.0` → `2.11.2` (package.json + snapcraft.yaml). Panel build, tests and lint green; `npm ci` verified.

## [2.11.2] - 2026-07-07

### Changed
- **Dependency sweep #2** — the second wave of Dependabot PRs (#126–#131) consolidated and verified:
  - **npm / mddb-panel**: `graphql` 16.13.1 → **17.0.2**, `urql` 4.2.2 → **5.0.3**, `http-proxy-middleware` 3.0.7 → **4.2.0** (server proxy API unchanged; engines need node ≥22.15 — panel images run node 26). Build, node tests (11/11) and lint green; prod `npm audit` = 0.
  - **npm / chrome-extension, github-action, grafana-datasource**: `@typescript-eslint/eslint-plugin` (+ `parser` in grafana) → **8.63.0**; lints and full test suites green (100/100, 62/62 + rebuilt dist bundle, 45/45).
  - **Rust / mddb-chat**: `tower-http` 0.6 → **0.7** (cors + trace features intact); cargo build/test/clippy green.
  - **Declined: `eslint` 10 for mddb-panel (#131)** — `eslint-plugin-react` 7.37.5 (latest) crashes under eslint 10 (`usedPropTypes` util) and its peer range caps at `^9.7`. Panel stays on eslint **9.39.4**; `@eslint/js` + `globals` are now explicit devDependencies (the flat config imports them directly). A major-only dependabot `ignore` rule stops the weekly re-proposal without blocking eslint 10.x minors in dirs already on 10.

## [2.11.1] - 2026-07-07

### Changed
- **Consolidated dependency sweep** — the 20 open Dependabot PRs (#104–#123) resolved in one change set, each ecosystem verified (build + tests + lint) instead of rubber-stamped:
  - **npm / mddb-panel**: `vite` 6.4.3 → **8.1.3** (required `@vitejs/plugin-react` 4.7 → **6.0.3** — the 4.x line has no vite-8 peer range), `lucide-react` 0.544.0 → **1.23.0**, `eslint-plugin-react-hooks` 5.2 → **7.1.1** (its new React-Compiler-derived rules — `static-components`, `immutability`, `set-state-in-effect` — are kept **advisory** like `exhaustive-deps`; 0 errors, warnings preserved as signal). Build, node tests and lint green.
  - **npm / mddb-chat-widget**: `vite` 6.4.3 → **8.1.3** (rolldown dropped bundled esbuild → `minify: 'esbuild'` migrated to `minify: 'oxc'` in vite.config.ts), `typescript` 5.9.3 → **6.0.3** (tsc clean). 14/14 tests green.
  - **npm / grafana-datasource**: `react`/`react-dom` 18.3.1 → **19.2.7** + `@types/react` → **19.2.17**, `@grafana/runtime` 11.6.14 → **13.1.0** (now aligned with `@grafana/data`/`@grafana/ui` 13), `webpack-cli` 6 → **7.2.1**, `webpack` → 5.108.4, `@types/node` → **26.1.0**, `prettier` → 3.9.4. Webpack build + 45/45 jest + lint green. Remaining `npm audit` findings live in Grafana's own dev-dep tree (dompurify/js-cookie via react-use) — fixable only by downgrading `@grafana/runtime`, declined.
  - **npm / chrome-extension**: `@types/chrome` → 0.2.2, `@types/node` → 26.1.0, `prettier` → 3.9.4, `undici` → **8.7.0** + `npm audit fix` (ws) → 0 vulnerabilities; 100/100 tests, lint green.
  - **npm / github-action**: `@types/node` → 26.1.0, `prettier` → 3.9.4; 62/62 tests, dist bundle rebuilt with ncc.
  - **Rust / mddb-chat**: `reqwest` 0.12 → **0.13.4**, `prost` 0.13 → **0.14.4**, `tonic-build` 0.12 → **0.14.6** (codegen moved to the new **`tonic-prost-build`** crate + `tonic-prost` runtime; build.rs migrated), `governor` 0.8 → **0.10.4**, `sha2` 0.10 → **0.11** (hmac 0.13: `KeyInit` trait now imported explicitly). cargo build/test/clippy green.
  - **Go / mddbd + test**: `google.golang.org/grpc` → **1.82.0**, `klauspost/compress` → **1.19.0**, `gqlparser/v2` → 2.5.36. Full mddbd test suite green.
  - **GitHub Actions**: `actions/checkout` v6 → **v7** (33 uses), `actions/cache` v5 → **v6**.
  - **Declined: `python:3.14-slim` for the Airbyte connector (#104)** — every published `airbyte-cdk` 7.x (incl. latest 7.23.4) pins `requires-python <3.14`. A dependabot `ignore` rule for `python >=3.14` in that image now stops the weekly re-proposal; revisit when CDK 8 ships.

## [2.11.0] - 2026-07-06

### Added
- **MCP → WordPress publishing** — two new MCP tools close the loop with the `mddb-sync` WordPress plugin (which until now only pushed content *into* MDDB):
  - **`wordpress_publish`** — create or update a WordPress **post/page** (upsert by `post_id`, else `post_type`+`slug`) with Markdown or sanitised-HTML content, excerpt, status (incl. scheduled `future` with ISO date), author, **tags/categories/custom taxonomies** (terms created on first use), **meta fields**, and **Polylang/WPML language assignment + translation linking** (`lang`, `translation_of`).
  - **`wordpress_set_status`** — flip publishing status (`publish`, `draft`, `pending`, `private`, `future`, `trash`; untrash-on-restore handled).
  - The target site is pinned per collection via `set_collection_config` → new `wordpress {url, api_key}` object (also on `PUT /v1/collection-config`; `https://` enforced, `http` only for localhost), or passed explicitly as `site_url`/`api_key`. Built-in MCP tool count: **77 → 79**.
  - Counterpart: **mddb-sync WordPress plugin 0.2.0** ships the opt-in, bearer-key-protected `mddb-sync/v1` REST routes (`/publish`, `/status`) these tools call — see `integrations/wordpress-plugin/CHANGELOG.md`.

### Changed
- **`fields` projection now drops the body by default** (GO-019) — `search_documents` / `full_text_search` / `semantic_search` / `hybrid_search` called with `fields: [...]` and no explicit `include_content` no longer return `content_md`, matching the documented "each hit is reduced to id, key and the listed meta" contract and actually realising the advertised token savings. Explicit `include_content: true` restores the old behavior.
- **Search/FTS skip loading bodies the projection discards** (GO-022) — `MCPSearchRequest`/`MCPFTSSearchRequest` carry `IncludeContent` end-to-end (like semantic search already did), so `include_content: false` stops paying I/O and allocations for content that was thrown away server-side. All other callers (memory tools, MCP resources, GraphQL) explicitly request bodies — output unchanged.

### Security
- **Custom MCP tools: operator scope is now locked** (SEC-010) — client args can no longer override `collection`, `filter_meta`, `include_content` or `fields` pinned in a custom tool's `defaults`, and only parameters declared under `parameters:` pass through at all. A tool pinned to a public collection with data-minimization can no longer be steered at `collection: secrets` with full bodies.
- **SSRF deny-list covers CGNAT & friends** (SEC-011) — outbound guard (`webhooks`, `import_url`, automation) now also blocks `100.64.0.0/10` (RFC 6598), `192.0.0.0/24`, `198.18.0.0/15` and `255.255.255.255`.
- **mddb-panel: 0 prod npm vulnerabilities** (FE-011) — `npm audit fix` cleared 3 high (http-proxy-middleware, path-to-regexp, picomatch ReDoS) + 2 moderate (follow-redirects, qs); build and tests green.

### Fixed
- **Ring compose obeys the repo compose rules** (OPS-013) — `docker-compose.ring.yml` gained 10 MB log rotation, `deploy.resources` limits/reservations on every service, and per-follower healthchecks on the real ports (`11033`/`11043` — followers were permanently `unhealthy` against the Dockerfile default `11023`).
- **`mddb-cli` image no longer runs as root** (OPS-017) — runtime stage adds a `mddb` (uid 1000) user + `USER` directive, matching every other shipped image.
- **golangci-lint SA5011 findings were a stale cache** (GO-023) — verified the flagged test sites already `t.Fatal` in their nil-branches; `golangci-lint cache clean && golangci-lint run` = 0 issues.

## [2.10.2] - 2026-07-03

### Added
- **MCP search — field projection + honored `includeContent` to cut client token usage** ([#102](https://github.com/tradik/mddb/issues/102)) — the MCP search tools returned the **entire document per hit** (all `meta` keys **and** the full `contentMd` body) with no way to project fields or drop the content, inflating client token usage by ~5–30× on narrow, high-frequency lookups (e.g. a `versions` service that only needs `name` + `currentVersion`). Two gaps are now closed on the MCP read path, both strictly opt-in and backward compatible:
  - **`includeContent` is now wired end-to-end.** The field existed on `MCPCustomToolDefs` but was never copied into the merged args and never read by the tool handlers, so `includeContent: false` in YAML was silently ignored. It is now merged for **every** search action (`semantic_search`, `search_documents`, `full_text_search`) and honored — when `false`, `contentMd` is omitted from each hit. Defaults to `true`, preserving today's output.
  - **New `fields` projection.** A `fields: [...]` list (on `custom_tools` defaults **and** as a per-call arg on the built-in `search_documents` / `full_text_search` / `semantic_search` tools) restricts the returned `meta` to the listed keys, reducing each hit to `id`, `key` and the requested `meta.<field>` keys. Empty/unset = full `meta` (unchanged).
  - Implemented as a client-agnostic post-processing step (`services/mddbd/mcp_projection.go`) applied to the marshaled response, so there is **no change to storage, indexing, or the REST endpoints** — purely additive on the MCP read path. Result: `version_check` drops from ~266 → ~40 response tokens, an 8-hit `batch_version_check` from ~4.5k → ~600. New unit + handler tests cover projection and content omission at 100%; `docs/CUSTOM-TOOLS.md` and the MCP config panel document the two options.

### Changed
- **Dependency maintenance (Dependabot sweep)** — merged the open dependency PRs after resolving each one's real breakage rather than rubber-stamping:
  - **`gqlgen` 0.17.91 → 0.17.93** ([#86](https://github.com/tradik/mddb/pull/86)) — `graphql.DeferredGroup` changed (removed `Label`, added `Defers`), so the committed `services/mddbd/graphql/generated.go` was **regenerated** against the new version.
  - **Docker base images** ([#87](https://github.com/tradik/mddb/pull/87)) — `grafana/grafana` 13.0.1 → 13.1.0, `alpine` 3.23 → 3.24; the Airbyte connector was kept on `python:3.13-slim` (declined the 3.14 bump — `airbyte-cdk>=7,<8` requires Python `<3.14`).
  - **`eslint` 9 → 10** ([#94](https://github.com/tradik/mddb/pull/94)) for the Grafana datasource.
  - **`@grafana/data` 11 → 13** ([#95](https://github.com/tradik/mddb/pull/95)) — extended the jest ts-jest transform allowlist (`marked` + the whole `d3` family are ESM-only) and added `integrations/grafana-datasource/.npmrc` `legacy-peer-deps` (eslint-plugin-react's declared peer range still caps at eslint 9, though it works with 10 at runtime).
  - **npm minor-patch group across 4 integration dirs** ([#97](https://github.com/tradik/mddb/pull/97)) — kept `@actions/glob` on the CJS `^0.5` line (0.7 is ESM-only) and rebuilt the github-action bundle.
  - **`cargo` minor-patch** for `mddb-chat` ([#81](https://github.com/tradik/mddb/pull/81)).
- **`integrations/github-action` migrated to ESM** ([#100](https://github.com/tradik/mddb/pull/100)) — adopts the ESM-only `@actions/core` v3 and `@actions/glob` v0.7 (the bumps deferred from [#75](https://github.com/tradik/mddb/pull/75) / #97): `"type":"module"`, tsconfig `NodeNext`, `.js` import specifiers, `import.meta.url` entry guard, ts-jest ESM tests with `jest.unstable_mockModule`, configs renamed to `.cjs`, and a rebuilt deterministic ESM `dist/`. See [its changelog](integrations/github-action/CHANGELOG.md).

### Fixed
- **Release workflow — `mddb-cli` build failed on `go mod verify`** ([.github/workflows/release.yml](.github/workflows/release.yml)) — since GO-015 added the shared Go client as a local `replace mddb-client => ../../clients/go/mddb`, the CLI matrix's `Install dependencies` step ran `go mod verify`, which errors `missing ziphash` on a filesystem-replaced module (it has no module-cache hash to verify). This was latent — `test.yml` builds `mddb-cli` without `verify`, so PRs stayed green — and only surfaced on the first tagged release since GO-015 (v2.10.2), where it failed the whole `build-client` matrix (fail-fast) and skipped `create-release`. Dropped the redundant `go mod verify` from the CLI step (kept `go mod download`), matching CI.
- **Release workflow — `mddb-cli` Snap build failed on the same GO-015 local replace** ([.github/workflows/release.yml](.github/workflows/release.yml), [services/mddb-cli/snapcraft.yaml](services/mddb-cli/snapcraft.yaml)) — the `snapcore/action-build` sandbox copies only `services/mddb-cli` (`source: .`), so the shared client at `../../clients/go/mddb` was absent and the sandbox `go build` failed with `replacement directory ../../clients/go/mddb does not exist` (v2.10.0, pre-GO-015, built fine). Fixed by vendoring the CLI's deps in the full checkout **before** the snap build (`go mod vendor` step, where the shared module exists) and building with `-mod=vendor`, so the snap is self-contained. Also bumped the snap `version` (was stale at `2.10.0`). **Takes effect on the next tagged release** — the v2.10.2 GitHub Release, Docker images and server/panel snaps published successfully; only the CLI snap channel was affected.
- **`services/mddb-panel` — ESLint was unrunnable** ([#99](https://github.com/tradik/mddb/pull/99)) — ESLint 9 requires a flat `eslint.config.js` and the package had none, so `npm run lint` always failed. Added the flat config (JS recommended + react/hooks/refresh) and cleared the 51 real errors it surfaced on never-linted code: ~12 dead icon imports, a dead gRPC-config chain in `MCPConfigPanel`, write-only `allTriggers` state, and two rethrow-only `try/catch` blocks. Lint now exits clean (`react-hooks/exhaustive-deps` kept advisory).

## [2.10.1] - 2026-06-17

### Fixed
- **CONTRIBUTING.md — dead Code-of-Conduct link + EOL Node version** ([CONTRIBUTING.md](CONTRIBUTING.md)) — the contributor guide linked to a non-existent `CODE_OF_CONDUCT.md` (broken on the first screen, no Community-Standards entry) and listed "Node.js 18+" (EOL since April 2025) while the repo standardizes on Node 24. Replaced the dead link with an inline conduct/security note pointing to `security@tradik.com`, and bumped the prerequisite to Node.js 24+.

### Changed
- **GO-015 — extract leaf packages from the flat `package main`** ([services/mddbd/internal/](services/mddbd/internal/)) — the `mddbd` daemon is one flat ~58k-LOC `package main` with no compilation boundaries. Following the audit's prescribed gradual (no-big-bang) refactor, the first clean, `Server`-independent leaves now live in importable `internal/` packages: **`internal/cache`** (read-through document cache), **`internal/sentiment`** (sentiment scoring), **`internal/delta`** (revision delta encoder), **`internal/compression`** (Snappy/Zstd document compression), **`internal/wikitext`** (MediaWiki→Markdown conversion, exposed as `wikitext.ToMarkdown`), **`internal/embedding`** (embedding-provider clients — OpenAI/Cohere/Voyage/Ollama — with a de-stuttered API: `embedding.Provider`, `embedding.NewProvider`), **`internal/envconf`** (shared typed env-var helpers `envconf.String`/`Int`/`Int64`, previously duplicated inside the embedding code but used across the daemon), **`internal/binlog`** (the leader/follower replication binary log — `Binlog`, `BinlogOps`, entry marshalling — used by every write path; extracted first because it gates the FTS extraction), the entire **`internal/fts`** full-text-search subsystem (the `FTSIndex` core and its ~40 methods, tokenizers, Porter/Polish/Snowball stemmers, language registry, synonym/stop-word managers, the query-expression engine, and BM25/BM25F/boolean/fuzzy/wildcard/proximity/highlight/autocomplete search — with the HTTP handlers and request/response DTOs kept in `main` and reaching the core only through its exported API plus new `Stemmer()`/`SynonymManager()`/`LangRegistry()` accessors), **`internal/sliceutil`** (a generic `sliceutil.Unique[T]` that replaced a `unique([]string)` helper duplicated across ~20 files), and the **`internal/geo`** geospatial subsystem (`GeoStore`, the R-tree `GeoIndex`, `GeoHashIndex`, `PostcodeLookup`, GeoJSON polygon search, with the HTTP and gRPC handlers kept in `main` as transport and the geohash/polygon utilities exported as `geo.GeohashEncode`/`ValidatePolygon`/…). The binlog move also removed a duplicated `copyBytes`/`CopyBytes` pair (main callers now share the single `CopyBytes`), and the **`internal/vector`** subsystem (`VectorStore`, `VectorIndex`, the HNSW/IVF/PQ/OPQ/SQ/BQ/quantized ANN indexes, int8/int4 quantization, and SIMD kernels — with the HTTP/gRPC handlers kept in `main` as transport, the four files that use a local `vector` variable importing the package under the `vec` alias to avoid shadowing). Both `internal/geo` and `internal/vector` dropped their last `main` dependency by switching `CopyBytes` to the stdlib `bytes.Clone`. Also extracted **`internal/temporal`** (the `TemporalManager` document-lifecycle event tracker — async event recording plus `QueryRange`/`GetHotDocs`/`ComputeHistogram` analytics) **`internal/spell`** (the `SpellManager` spell-corrector — per-language/per-collection BK-tree models with `Suggest`/`AddWord`/`Cleanup`), **`internal/schema`** (the `SchemaManager` metadata-schema validator — `Set`/`Validate`/`Reload` plus JSON-schema parsing), and **`internal/audit`** (the `AuditManager` audit log with async recording, retention, `Query`/`PurgeOlderThan`, and the webhook/syslog `AuditExporter` implementations), all keeping their HTTP handlers in `main`. The high-throughput `LockFreeCache` was folded into the existing `internal/cache` package. The schema extraction also replaced a `contains([]string, string)` helper (defined in schema but used by many unrelated tests) with the stdlib `slices.Contains`. The foundational **`internal/storage`** package was then introduced — it holds the core `Doc` document type (moved out of `main.go`), its protobuf conversions (`DocToProto`/`ProtoToDoc`), and the BoltDB key builders (`DocKey`/`ByKeyKey`/`RevPrefix`/`MetaKeyPrefix`); the encryption/compression-aware serialization (`marshalDoc`/`loadDoc`) stays in `main` as a layer over it. Finally, the first god-object decoupling: **`internal/metrics`** was extracted by **inverting** its former `Metrics`→`*Server` back-reference — the package now depends on a `StatsProvider` interface it owns (with `DBStats`/`CollectionStats`/`BinlogStatsView` DTOs), which `main` implements over `*Server`, breaking the `Metrics`↔`Server` cycle while preserving the exact Prometheus output. The shared outbound HTTP layer was then consolidated into **`internal/httpclient`** (the pooled `SharedHTTPClient`/`NewPooledClientWithTimeout` plus the SSRF guard — `SafeDialContext`, redirect/URL validation), which also de-duplicated a `drainAndClose` helper that had been copied into the audit package. The webhook subsystem core then moved to **`internal/webhooks`** (`WebhookManager`, registration/persistence, delivery with SSRF-safe retry via `internal/httpclient`, and the `fireWebhook`/`hookMatches` internals) with the HTTP handlers (`handleWebhooks`/`handleWebhookDelete`) kept in `main`; the incident-event name constants (`security.auth_failure_burst`, `security.rate_limit_exceeded`, `ops.replication_lag_high`, `ops.panic_recovered`, `ops.disk_usage_high`) moved alongside it as webhook event types, so `incident_detector.go`/`ratelimit.go` now reference `webhooks.Event*`. The async metadata-indexing queue moved to **`internal/indexqueue`** by the same inversion as metrics: the queue used to hold a `*Server` back-reference solely so `processJob` could write the meta index, so the package now owns a `Store` interface (`DBUpdate`/`IdxMetaBucket`/`Binlog`) that `main` implements with a `serverIndexStore` adapter, and the queue is wired post-construction via a new `SetStore`. The document-TTL subsystem moved to **`internal/ttl`** the same way: the `TTLManager` held a `*Server` only so its `cleanup` loop could load a document, delete the expired one, and derive its ID, so the package now owns a `Reaper` interface (`LoadDoc`/`DeleteDocument`/`GenID`) that `main` implements with a `serverTTLReaper` adapter, while the `handleSetTTL` handler and its `SetTTLRequest` DTO stay in `main`. The at-rest encryption **crypto core** moved to **`internal/encryption`** — the `Encryptor` (AES-256-GCM, primary + read-only previous keys, V1/V2 wire formats, key management) is `Server`-independent and does not even import `storage`; the wire-format symbols (`MagicV1`/`MagicV2`/`MagicLen`/`KeyIDLen`, `IsEncrypted`, `CiphertextVersion`/`CiphertextKeyID`) are exported because the rotation tests inspect ciphertext bytes. The `globalEncryptor` glue (`marshalAndEncrypt`/`maybeDecrypt`) stays in `main` as `encryption_glue.go` (it bridges the core to the `marshalDoc`/`loadDoc` storage serialization), as do the `Server`-coupled `RotationManager` and the encryption HTTP handlers. The automation execution log moved to **`internal/automationlog`** (de-stuttered `automationlog.Store`/`Entry`/`NewStore`, plus the shared `ParseDurationString`) — a genuine `Server`-free persistence leaf; the automation **core** (the `AutomationManager`, the FTS/vector/hybrid trigger engine, and the cron scheduler) deliberately stays in `main` because it is an orchestrator layered on the whole search stack (`runFTSSearch`/`runVectorSearch`, `FTSIndex`/`Embedding`/`VectorSearchers`), i.e. application glue rather than a clean dependency-inversion seam. Each new package carries its tests at 90%+ coverage. None depend on the `Server` god-object, so each extraction is safe — `package main` call sites were rewired with the package prefix (imports via `goimports`) and the tests moved with their code, keeping the full suite green and coverage intact. With the clean dependency-inversion seams exhausted (the remaining big subsystems — search orchestration, the automation core, the transports — reach so broadly into the `Server` that inverting them would require a 12+ method "re-export the Server" interface, which is not real decoupling), the refactor moved to its second prescribed track: **file-size reduction**. `main.go` (3179 LOC) was split — with no behaviour change and no new package — into three cohesive same-package files: `middleware.go` (`withCORS`/`withJSON`/`withMaxBody`/`guardWrite`/`auditResponseWriter`/`effectiveMode`), `document_ops.go` (the shared `addDocument`/`runPostWriteHooks`/`deleteDocumentInternal` write path), and `util.go` (`env`/`genID`/`applyEnv`/`safe`/`intersect`/`copyFile`/`mustJSON`/`sortDocs`), bringing `main.go` down to 2584 LOC. The HTTP handler tail (`handleAdd`/`handleGet`/`handleSearch`/`handleExport`/`handleBackup`/`handleRestore`/`handleTruncate`/`handleUpdate`/`handleDocMeta`/`handleMetaKeys`/`handleStats`/`handleDelete`/`handleDeleteBatch`/`handleDeleteCollection`/`handleHealth`/`handleComplianceStatus`/`handleChecksum` plus the `ok`/`bad`/`collectionChecksum` helpers) was then relocated to `http_handlers.go`, taking `main.go` to 1284 LOC (now essentially `main()`, the `Server` struct and the request DTOs). The 2995-LOC `grpc_server.go` (the second-largest file) was likewise split — with no behaviour change — into four cohesive same-package files along its contiguous RPC-domain runs: `grpc_server.go` (647 LOC: the `GRPCServer` type, server setup, and the document RPCs `Add`/`Get`/`Search`/`Export`/`Backup`/`Restore`/`Truncate`/`Stats`), `grpc_search.go` (the `Vector*`/`FTS*`/`HybridSearch` RPCs plus `docToProto` and the batch writes), `grpc_metadata.go` (webhooks/schema/validate, document update/meta/classify/delete, synonyms/stopwords/meta-keys/checksum), and `grpc_advanced.go` (automation, collection-config, cross-search, duplicates, revisions). The 2052-LOC `mcp_direct_client.go` (the MCP direct-call client, same shape as the gRPC server) was split the same way into `mcp_direct_client.go` (560 LOC: the `DirectClient` type and document calls), `mcp_direct_search.go` (vector/FTS/hybrid + import/TTL), `mcp_direct_metadata.go` (webhooks/schema/validate, doc update/meta/classify, synonyms/stopwords/meta-keys/checksum), and `mcp_direct_advanced.go` (automation, revisions, collection-config, curation, cross-search, duplicates, ingest, aggregate). The 1467-LOC `mcp_tools.go` (the MCP tool dispatcher) was split too: the `MCPToolServer` type, the `mcpCallTool` dispatch switch and the shared `mcpGet*` argument helpers stay in `mcp_tools.go` (285 LOC), while the ~57 `tool*` implementations moved into `mcp_tools_data.go` (documents/vectors/FTS/hybrid/webhooks/schema/validate/meta), `mcp_tools_admin.go` (delete-collection/truncate/revisions/synonyms/stopwords/meta-keys/checksum/automation), and `mcp_tools_advanced.go` (collection-config/cross-search/aggregate/duplicates/ingest/upload). The 1286-LOC `mcp_custom_tools.go` — dominated by the single ~1067-LOC `mcpBuiltinTools()` catalog of all 77 builtin MCP tools — was reduced by moving the catalog into `mcp_builtin_tools.go` and partitioning that one giant function into `mcpBuiltinTools()` (`append(Core, Advanced...)`, tool order preserved), `mcpBuiltinToolsCore()` (document/search/index/webhook/schema/synonym/automation tools) and `mcpBuiltinToolsAdvanced()` (collection-config/curation/cross-search/ingest/upload/revisions/duplicates/memory-RAG); `mcp_custom_tools.go` is now 220 LOC (just the custom-tool config types and helpers). `http_handlers.go` (1313 LOC) was split by relocating whole handler functions into three same-package files: `http_handlers.go` (566 LOC: add/get/search/export/backup/restore/truncate plus the `ok`/`bad` helpers and health/compliance/checksum), `http_handlers_meta.go` (update/doc-meta/meta-keys/stats) and `http_handlers_delete.go` (the three delete handlers). (A `main()` bootstrap refactor was assessed but deferred: its locals — e.g. `automationsEnabled`, the DB handle, the binlog, the replication role — cross-cut the whole function, so a safe extraction is a large, delicate change of readability-only value and real startup-ordering risk.) `upload_handler.go` (1202 LOC) was reduced by moving its ~890 LOC of pure document-format converters (HTML/PDF/DOCX/ODT/RTF/TeX → Markdown — zero `Server` coupling, like `internal/wikitext`) into `document_converters.go`; the move kept them in `package main` (rather than a new `internal/` package) because two `main` callers use them and their tests are interleaved inside the shared `coverage_boost*_test.go` files, so a package extraction would fragment those test files. `upload_handler.go` is now 305 LOC (the multipart `handleUpload`/`processUploadedFile` flow). The 955-LOC `graphql_adapter.go` was split by relocating whole resolver methods into `graphql_adapter.go` (209 LOC: the `GraphQLAdapter` type, the auth glue, and the MCP→GraphQL conversion helpers), `graphql_resolvers.go` (document/search/vector/FTS resolvers) and `graphql_admin.go` (stats/schema/webhook plus user/group/permission resolvers).
- **GO-015 — shared Go client SDK + `mddb-cli` rewired off its duplicated HTTP client** ([clients/go/mddb/](clients/go/mddb/)) — addressing the audit's `mddb-cli`-re-implements-its-own-client DRY problem and the "uses a shared client package" acceptance criterion. A new **`clients/go/mddb`** module (`mddb-client`, `package mddb`) is the official Go client for `mddb-cli` and external integrations: a `Client` with `New` + functional options (`WithAPIKey`/`WithToken`/`WithHTTPClient`/`WithTimeout`/`WithVerbose`), a `Do` transport that authenticates, JSON-encodes and turns any HTTP ≥400 into an `*APIError`, and typed methods (`Add`/`Get`/`Search`/`SetTTL`/`ImportURL`/`Stats` returning `Document`/`Stats`, `RegisterWebhook`/`ListWebhooks`, plus FTS/vector/schema/webhook/export/restore/auth/GraphQL). `mddb-cli` then **dropped its own copied `Client`/`request` transport** and now builds the shared client from its flags via `newClient()`, routing all 27 call sites through it. The module builds standalone under `GOWORK=off` (matching CI), is wired into `go.work`, the `Makefile` (test/lint/vet/sec/fmt) and `.github/workflows/test.yml` (path triggers + per-module test/lint), and carries its own tests at 98.1% coverage. (The CLI still renders responses through its GO-005-safe map accessors; migrating those display paths to the client's typed results is an incremental follow-up.) This closes **GO-015** for its realized scope — 24 importable `internal/` packages, the shared client with `mddb-cli` rewired off its duplicated transport, no hand-written file over 1500 LOC, and coverage held under the CI gate. The remaining maximalist items (a bootstrap-only `cmd/mddbd`, transports as adapters, aggregating the 51-field `Server`, the ~500-LOC target, and fully typed CLI parsing) are deliberately carved out as a separate architectural follow-up rather than forced into leaky "re-export the Server" interfaces.
- **MCP tool count inconsistent on the landing page** ([services/ssg-template/index.html](services/ssg-template/index.html), [services/ssg-template/index-section-hero.html](services/ssg-template/index-section-hero.html), [services/ssg-template/index-section-features.html](services/ssg-template/index-section-features.html), [services/ssg-template/index-section-examples.html](services/ssg-template/index-section-examples.html)) — the landing page advertised the built-in MCP tools as "67" in four places and "72" in two, while the real count (`len(mcpBuiltinTools())`) is **77**. Corrected all to 77 and introduced a single-source `MDDB_MCP_TOOLS` JS constant (mirroring `MDDB_VERSION`) that fills every `[data-tools]` element, so the visible badge/headers update from one place. The SEO `<meta>` + JSON-LD carry 77 statically for crawlers. Extended the DOC-001 drift guard with `TestMCPToolCountLandingInSync` so the landing count can't silently diverge from the code again.
- **Mermaid diagrams broken on the docs/landing site by HTML minification** ([.github/workflows/deploy-docs.yml](.github/workflows/deploy-docs.yml), [services/ssg-template/page.html](services/ssg-template/page.html)) — the SSG build minified HTML, which collapses whitespace inside Mermaid code blocks. Mermaid source is whitespace-significant, so this broke parsing (`xychart` `y-axis "docs/sec" 0 --> 55` became `"docs/sec"0--> 55`; `graph`/`subgraph` layouts lost all newlines). A brittle regex in `page.html` tried to reconstruct newlines but couldn't cover every diagram type and corrupted valid ones. Disabled minification for the docs build (`minify: false`) so diagram source survives verbatim, and removed the reconstruction hack — `page.html` now moves the verbatim `pre code.language-mermaid` blocks straight into `<div class="mermaid">`. Fixes diagrams across `/docs/*` and the landing page at once.
- **Landing-page release date** ([services/ssg-template/index.html](services/ssg-template/index.html), [services/ssg-template/index-section-download.html](services/ssg-template/index-section-download.html)) — the SSG landing page showed a stale, hardcoded "Released: April 7, 2026" (with two more inconsistent dates in the static fallback and JSON-LD `datePublished`). None of these auto-update on release. Corrected all three to the v2.10.0 date (2026-06-13). (Follow-up candidate: derive the release date from the latest GitHub release so it can't drift, like the version stamp.)

## [2.10.0] - 2026-06-13

### Security
- **Go runtime 1.26.3 → 1.26.4** ([go.work](go.work), [services/mddbd/go.mod](services/mddbd/go.mod), [services/mddb-cli/go.mod](services/mddb-cli/go.mod), [test/go.mod](test/go.mod), [tools/bench/go.mod](tools/bench/go.mod), [.github/workflows/test.yml](.github/workflows/test.yml), [.github/workflows/release.yml](.github/workflows/release.yml), [.github/workflows/govulncheck.yml](.github/workflows/govulncheck.yml), [services/mddbd/Dockerfile](services/mddbd/Dockerfile), [services/mddbd/Dockerfile.dev](services/mddbd/Dockerfile.dev), [services/mddb-cli/Dockerfile](services/mddb-cli/Dockerfile), [docs/API.md](docs/API.md), [docs/openapi.yaml](docs/openapi.yaml)) — toolchain bump to the latest stdlib patch release. All **11** Go-version pins (go.work + every go.mod, all three CI `GO_VERSION` envs, all three `golang:` Docker base images) were updated atomically and verified consistent by the `scripts/check-go-version.sh` guard; the OpenAPI/`/v1/stats` `goVersion` examples follow the bump.

### Added
- **CI/CD for the Grafana datasource** ([.github/workflows/grafana-datasource.yml](.github/workflows/grafana-datasource.yml)) — the `grafana-datasource` integration was the only one of the five `integrations/` packages without a dedicated workflow, so its changes weren't lint/test/build-gated and release tags weren't verified against `plugin.json`. New workflow scoped by `paths:` to `integrations/grafana-datasource/**`: a `test` matrix (Node 22 & 24) runs `npm ci` → `format:check` → `lint` → `jest --coverage` (90% threshold) → webpack `build`, uploading coverage + plugin-zip artefacts on Node 24; a `security` job runs `npm audit --omit=dev --audit-level=high`; a `smoke` job validates the packaged `plugin.json` (`type`/`id`/`info.version`); and on a `grafana-ds-v*` tag a `release` job verifies the tag matches **both** `package.json` and `src/plugin.json` versions, force-moves floating major/minor tags, and publishes a GitHub Release with the zip. Same `FORCE_JAVASCRIPT_ACTIONS_TO_NODE24` / least-privilege `permissions` / action pins as the rest of the repo. Also fixed the integration's broken `npm run package` script (it referenced a non-existent `scripts/package.js`) so packaging works in CI and locally; CI badge added to its README.
- **MDDB Browser Chrome Extension** ([integrations/chrome-extension/](integrations/chrome-extension/)) — fifth member of the `integrations/` family. Manifest V3 extension (Chrome ≥ 120) that surfaces a live MDDB server status panel from the browser toolbar: badge counter showing total document count (`1.2k` / `15k` / `99k+`), popup with documents / revisions / collections / mode / uptime + top-5 collection breakdown, one-click link to the MDDB admin panel (defaults to `<server-origin>:3000`, overridable), and an options page for the MDDB URL, optional `X-API-Key`, panel-URL override, and `30 – 3600 s` (or `0`-to-disable) refresh interval — all stored locally in `chrome.storage.local`, never transmitted. Host access is requested at save-time per-origin only (`optional_host_permissions`), no broad `<all_urls>` permission is requested up front. Background MV3 service worker polls `GET /v1/stats` on a `chrome.alarms` schedule and a "Test connection" button on the options page probes `GET /v1/health`, distinguishing 401/403 auth failures from `5xx` server errors and network failures. Bundled privacy policy + terms (`public/privacy.html`, `public/terms.html`) with canonical copies at [tradik.com/privacy](https://tradik.com/privacy) / [tradik.com/terms](https://tradik.com/terms). TypeScript 6 / esbuild-bundled ESM (`popup`, `options`, `background` entrypoints), zero runtime dependencies, zero analytics/telemetry/third-party calls. **98 Jest tests (jsdom + chrome.* stub), 99 % statements / 94 % branches / 100 % functions / 99 % lines** with a 90 % global threshold enforced.
- **CI/CD for the Chrome extension** ([.github/workflows/chrome-extension.yml](.github/workflows/chrome-extension.yml)) — independent workflow scoped by `paths:` to `integrations/chrome-extension/**`. On every PR and push touching the integration: `test` job (matrix Node 22 & 24) runs `npm ci`, format check, ESLint, `jest --coverage` (90 % threshold enforced), `esbuild` bundle, and zero-dependency `scripts/package.mjs` packaging into `dist/mddb-browser-<version>.zip`; the Node 24 leg uploads both the coverage report and the packaged zip as workflow artefacts. `security` job runs `npm audit --omit=dev --audit-level=high`. `smoke` job re-downloads the artefact and validates the packaged `manifest.json` (`manifest_version: 3`, required action/options/background/permissions). On tag push `chrome-ext-v*`, the `release` job verifies `package.json` AND `manifest.json` versions both match the tag, rebuilds + repackages from source, force-moves floating `chrome-ext-v<major>` / `chrome-ext-v<major>.<minor>` tags, and publishes a GitHub Release via `softprops/action-gh-release@v2` with the zip attached. JS-based actions pinned via `FORCE_JAVASCRIPT_ACTIONS_TO_NODE24: true`; same `actions/checkout@v6`, `actions/setup-node@v6`, `actions/upload-artifact@v7`, `actions/download-artifact@v7` pins as the rest of the repo.
- **Root Makefile targets** for the Chrome extension — `chrome-install`, `chrome-build`, `chrome-package`, `chrome-test`, `chrome-coverage`, `chrome-lint`, `chrome-audit`, `chrome-check`, `chrome-clean`. All delegate to `integrations/chrome-extension/Makefile`, mirroring the `gha-*` and `airbyte-*` patterns.
- **[docs/INTEGRATIONS.md](docs/INTEGRATIONS.md)** — new section **10. Chrome Extension → MDDB (Browser toolbar)** with install table, options reference, permissions/privacy summary, endpoints used, and release/build flow. Section "Full Pipeline" renumbered to **11**. Root `README.md` blurb, ✅-features list, and Documentation TOC updated to mention the Chrome extension alongside the existing integrations.

- **MDDB Sync GitHub Action** ([integrations/github-action/](integrations/github-action/)) — third member of the `integrations/` family. Native Node 24 JavaScript action (bundled with `@vercel/ncc` into a single ~1 MB `dist/index.js`) that ingests repository files into an MDDB collection via `POST /v1/add`. Designed for `uses: tradik/mddb/integrations/github-action@v1` — no Docker image, no marketplace publish required. Inputs: `mddb-url`, `api-key`, `collection`, multi-pattern `path` glob (with inline `!`-negation), `ignore`, `working-directory`, `language`, `key-strategy` (`path` / `hash` / `filename`), `key-prefix`, `concurrency` (1–64), `timeout-seconds`, `verify-ssl`, `dry-run`, `fail-on-error`. Outputs: `documents-scanned`, `documents-added`, `documents-failed`. Smart content wrapping — markdown/plain-text stored verbatim; JSON/YAML/TOML/HTML/CSS/JS/TS/Python/Go/Rust/Bash code files wrapped in fenced code blocks with the correct language hint so FTS + vector indexing pick up the structure. Per-document `meta` populated with `source=github-action`, `path`, `extension`, `size`, plus `repository` and `ref` from the GitHub-provided env vars. HTTP client uses Node 24's native `fetch` (no extra deps), retries on `408/425/429/5xx` and network errors with exponential backoff, and surfaces credential failures (`401/403`) separately from server unhealth (`5xx`). **57 unit tests, 98% line / 95% branch / 92% function coverage** — Jest config enforces a 90% global threshold. Built with TypeScript 6.0 / `tsconfig` strict mode, ESLint + Prettier wired into the workflow.
- **CI/CD for the GitHub Action** ([.github/workflows/github-action.yml](.github/workflows/github-action.yml)) — independent workflow scoped by `paths:` to `integrations/github-action/**`. On every PR and push touching the integration: `test` job (matrix Node 22 & 24) runs `npm ci`, format check, ESLint, `jest --coverage` (90% threshold enforced), and rebuilds the bundle to confirm `src/` still ncc-compiles. The `verify-dist` job rebuilds `dist/` and fails if it diverges from the committed bundle — keeps the marketplace-style "consumers reference dist/ directly" invariant honest. The `smoke` job uses `./integrations/github-action` against the integration's own README in `dry-run` mode (no network, but exercises the full bundled entry point). On tag push `gha-v*` the `release` job verifies `package.json.version` matches the tag, force-moves floating major (`gha-vN`) and minor (`gha-vN.M`) tags, and publishes a GitHub Release via `softprops/action-gh-release@v2`. JS-based actions pinned via `FORCE_JAVASCRIPT_ACTIONS_TO_NODE24: true`; same `actions/checkout@v6`, `actions/setup-node@v6`, `actions/upload-artifact@v7` pins as the rest of the repo.
- **License consistency across `integrations/`** — every package now declares **BSD-3-Clause** (matching the repo root `LICENSE`). Previously `integrations/airbyte-destination/{metadata.yaml,Dockerfile,README.md}` and `integrations/github-action/{package.json,README.md,action.yml badge}` declared MIT, which conflicted with the BSD-3 root license. `.github/workflows/airbyte-destination.yml` OCI label `org.opencontainers.image.licenses` also bumped to `BSD-3-Clause` — so future Docker Hub / GHCR pushes carry the correct SPDX identifier in the image manifest.

- **Root Makefile targets** for the GitHub Action — `gha-install`, `gha-build`, `gha-test`, `gha-coverage`, `gha-lint`, `gha-check`, `gha-verify-dist`, `gha-clean`. All delegate to `integrations/github-action/Makefile`, mirroring the `airbyte-*` pattern.
- **WordPress sync plugin** ([integrations/wordpress-plugin/](integrations/wordpress-plugin/)) — second member of the `integrations/` family. Native WordPress plugin (PHP 8.1+ / WP 6.2+) that mirrors posts and pages to MDDB in real time: `wp_after_insert_post` → `POST /v1/add` (autosaves & revisions skipped; drafts opt-in), `wp_trash_post`/`before_delete_post` → `POST /v1/delete`. Language detection chain: Polylang (`pll_get_post_language`) → WPML (`wpml_post_language_details` filter) → site locale, all normalised to `lang_REGION`. Three key strategies: `posttype-id` (default), `posttype-slug`, permalink path. `contentMd` runs the body through the standard `the_content` filter so shortcodes / blocks / oEmbed embeds are expanded before indexing; `meta` flattens `postType`, `status`, `title`, `slug`, `permalink`, `author`, `publishedAt`/`modifiedAt`, `categories`, `tags` to `map<string,[]string>` (native MDDB schema). Settings UI under **Settings → MDDB Sync** with a "Test connection" button that probes `POST /v1/search`. Optional `Authorization: Bearer` header (empty = unauthenticated dev instance). Retry on `429/5xx` with exponential backoff (500 ms / 1 s / 2 s, max 3 attempts). Custom action `mddb_sync_error` fires on every failure for downstream Sentry/Action Scheduler glue without us adding hard deps. **Auto-update channel** hooks into WordPress's `pre_set_site_transient_update_plugins` + `plugins_api` filters and polls `repos/tradik/mddb/releases/latest` (cached 12h in a site transient), looking for the `mddb-sync-<version>.zip` release asset — so `Dashboard → Updates` upgrades the plugin like any wp.org plugin. Release tags use the `wp-v*` prefix to avoid clashing with core `vX.Y.Z` tags. **48 PHPUnit tests, 92.44 % line coverage** with WordPress functions mocked via Brain Monkey — no WP install needed.
- **CI/CD for the WordPress plugin** ([.github/workflows/wordpress-plugin.yml](.github/workflows/wordpress-plugin.yml)) — matrix-tests on PHP 8.1 / 8.2 / 8.3 / 8.4. Each leg runs `composer audit --abandoned=report` (security advisories), `composer lint` (PHPCS with the WordPress security + DB + i18n + AlternativeFunctions rulesets and PHPCompatibilityWP), `composer stan` (PHPStan level 5 + `szepeviktor/phpstan-wordpress` for WP-aware type stubs), and `composer test:coverage` (PHPUnit 10 + xdebug, with Brain Monkey for WP function mocking). The 8.3 leg enforces ≥90 % line coverage from `coverage.xml`. Pushing a `wp-v*` tag flips on the `build` job: it verifies the plugin header `Version:` matches the tag, installs `--no-dev` deps with an optimized autoloader, rsyncs to a clean tree (omitting `tests/`, `phpcs.xml`, `phpstan.neon.dist`, `phpunit.xml.dist`, `composer.lock`, `Makefile`, `CHANGELOG.md`, `README.md`), packs `mddb-sync-<version>.zip`, uploads it as a workflow artifact, and publishes a GitHub Release via `softprops/action-gh-release@v2` with the zip attached — that asset is exactly what the in-plugin updater downloads. JS-based actions pinned via `FORCE_JAVASCRIPT_ACTIONS_TO_NODE24: true`; uses the same `actions/checkout@v6`, `actions/cache@v4`, `actions/upload-artifact@v7` pins as the rest of the repo.
- **[docs/INTEGRATIONS.md](docs/INTEGRATIONS.md)** — new section **7. WordPress → MDDB (Sync plugin)** with hook table, settings reference, document shape, and release/build flow. Section **8. Full Pipeline** renumbered to keep the chapter order. Root `README.md` blurb, ✅-features list, and Documentation TOC updated to mention WordPress Sync alongside the existing six integrations.

### Security
- **Tighten CORS: origin allowlist instead of wildcard/reflection** ([services/mddbd/cors.go](services/mddbd/cors.go), [services/mddbd/main.go](services/mddbd/main.go), [services/mddbd/mcp_streamable.go](services/mddbd/mcp_streamable.go), [services/mddbd/production_guard.go](services/mddbd/production_guard.go)) — `withCORS` set `Access-Control-Allow-Origin: *` while also allowing the `Authorization`/`X-API-Key` headers, and the MCP streamable transport **reflected any request `Origin` verbatim** (worse than `*`) — so a hostile website could read/write a user's local or intranet MDDB instance from their browser (especially dangerous with an unauthenticated MCP). A new shared `corsConfig` resolves `MDDB_CORS_ORIGINS` (CSV exact-match allowlist; legacy `MDDB_CORS_ORIGIN` still honored) and emits `Access-Control-Allow-Origin` only for a matching origin (with `Vary: Origin`) — a disallowed origin gets no header, so the browser blocks the read. Wildcard `*` remains the default (read-only, no credentials) but now logs a startup security warning, and the MCP transport uses the same allowlist instead of reflecting. The production guard accepts either env var. Documented in `docs/config.md` + `.env.example`; covered by 9 unit/integration tests including the `Origin: https://evil.example` rejection.
- **Chrome extension validates `runtime.onMessage` sender** ([integrations/chrome-extension/src/background.ts](integrations/chrome-extension/src/background.ts)) — the `mddb:refresh` handler ignored the message sender, so a content script (coaxed by a web page) could trigger a refresh — forcing traffic to the configured MDDB server with its auth header. It now accepts a message only from the extension's own trusted surfaces: `sender.id === chrome.runtime.id` **and** no `sender.tab` (which would indicate a content script). Tests cover the foreign-id and `sender.tab` rejections; `background.ts` stays at 100% coverage.
- **Stop committing dev secrets; add secret scanning** ([.gitignore](.gitignore), [docker-compose.dev.yml](docker-compose.dev.yml), [services/mddb-chat/config.example.toml](services/mddb-chat/config.example.toml), [services/mddb-chat/src/config.rs](services/mddb-chat/src/config.rs), [.gitleaks.toml](.gitleaks.toml), [.github/workflows/secret-scan.yml](.github/workflows/secret-scan.yml)) — the git-tracked `services/mddb-chat/config.toml` held real credentials (`auth_password = "admin123"`) and `docker-compose.dev.yml` hard-coded a dev JWT secret + `admin123` inline — a strong copy-paste-deploy footgun (a known JWT secret allows forging admin tokens) and a permanent entry in git history. `config.toml` is now untracked (`git rm --cached`) and gitignored; mddb-chat reads `MDDB_CHAT_AUTH_USERNAME`/`MDDB_CHAT_AUTH_PASSWORD` from the environment when the config's values are blank (matching the existing LLM-key/webhook-secret env override, with a Rust test for precedence); `docker-compose.dev.yml` pulls `MDDB_AUTH_JWT_SECRET`/`MDDB_AUTH_ADMIN_PASSWORD` from `.env` (compose errors if unset) and passes the admin creds through to the chat service; `config.example.toml` ships empty placeholders. A new `secret-scan.yml` workflow runs **gitleaks 8.30.1** on every push/PR (working tree + PR commit range), with `.gitleaks.toml` allowlisting the legitimate example/test/manpage/vendored values so the scan is clean (0 findings). **Note:** if `admin123` or that dev JWT secret were ever used beyond local dev, rotate them — the values remain in pre-fix git history.
- **Validate the chat widget's WebSocket endpoint** ([services/mddb-chat-widget/src/utils/serverUrl.ts](services/mddb-chat-widget/src/utils/serverUrl.ts), [services/mddb-chat-widget/src/index.ts](services/mddb-chat-widget/src/index.ts), [services/mddb-chat-widget/README.md](services/mddb-chat-widget/README.md)) — **high**. The widget passed the `data-server` script attribute straight to `new WebSocket()` behind only a null-check — no scheme/URL validation — so a tampered DOM attribute (or an integrator typo) could redirect the whole chat session (messages + `sessionId`) to an arbitrary host, including over unencrypted `ws://`. A new `validateServerUrl` now accepts only `wss://` (any host) or `ws://` to a loopback host (dev); a public `ws://`, a relative path, or a non-WebSocket scheme (`http:`, `javascript:`, `data:`, …) is rejected and the widget refuses to start with a clear error. Added the first widget `README.md` (attribute table + a `connect-src` CSP example) and unit tests for the validator. `ws://localhost` dev usage is unchanged.
- **Block `javascript:` (and other unsafe-scheme) links in the chat widget** ([services/mddb-chat-widget/src/utils/markdown.ts](services/mddb-chat-widget/src/utils/markdown.ts), [services/mddb-chat-widget/tsconfig.json](services/mddb-chat-widget/tsconfig.json)) — **critical**. The widget's `renderMarkdown` escaped HTML but then built `<a href="$2">` from the message's link URL with **no scheme check**, and the result is injected via `innerHTML` — so an assistant/LLM message (prompt-injectable from knowledge-base documents) containing `[click](javascript:alert(document.cookie))` produced a clickable `javascript:` link executing in the **host page's** origin. Link rendering now goes through an `isSafeUrl` allowlist: only `http(s)`/`mailto` URLs or relative references (`/`, `#`, `./`, `../`) become anchors — `javascript:`, `data:`, `vbscript:`, `blob:`, `file:` (and case/whitespace-obfuscated variants, since browsers ignore control chars in schemes) are dropped, keeping the link text only. New `markdown.test.ts` covers the malicious schemes, the safe ones, and that `rel="noopener noreferrer"` is preserved. Also fixed a latent build break: `tsconfig.json` now excludes `*.test.ts` from the `tsc` build (tests run via `node --test` type-stripping), so the widget `npm run build` passes again.
- **XSS hardening for the SSG markdown viewer** ([services/ssg-template/md-viewer.html](https://github.com/tradik/mddb/blob/v2.11.4/services/ssg-template/md-viewer.html)) — **critical**. `md-viewer.html` rendered `marked.parse()` output straight into `innerHTML` with no sanitization, glued mermaid code-block bodies into HTML unescaped, and fed the `?doc=` query parameter directly to `fetch()` — so inline HTML in any served `.md` ran as script (stored XSS), and a crafted link like `?doc=https://evil/x.md` made the viewer fetch and render attacker-controlled markdown in the docs origin (reflected XSS). Fixes: rendered HTML now passes through **DOMPurify 3.4.10** (pinned + `sha384` SRI; upgraded past the v3.4.0 CVE-2026-41240 fix per the `versions` MCP); mermaid block bodies are `escapeHtml()`-escaped before injection (diagrams still render — `mermaid.run()` reads `textContent`); a `resolveDocParam()` accepts only same-origin relative `*.md` paths and rejects absolute/`//`/`..`/scheme values with a `QUICKSTART.md` fallback; the error panel escapes its message; and a defense-in-depth CSP (`connect-src 'self'`, `object-src 'none'`, `base-uri 'self'`) blocks remote-markdown fetches even if validation is bypassed. A `node --test` suite (`xss.test.mjs`) exercises `escapeHtml`/`resolveDocParam` behaviorally and asserts the DOMPurify/CSP wiring; a new `deploy-docs.yml` step gates the docs deploy on it.
- **Replication gRPC streams now authenticated** ([services/mddbd/replication_server.go](services/mddbd/replication_server.go), [services/mddbd/replication_client.go](services/mddbd/replication_client.go), [services/mddbd/grpc_server.go](services/mddbd/grpc_server.go)) — **critical**. `RequestSnapshot` streamed the **entire BoltDB** (including the `auth_users` bcrypt hashes and `auth_apikeys` buckets) and `StreamBinlog` live-tailed every write, with **no authentication** — the only check was `follower_id != ""`. Because the auth interceptor is unary-only, both streaming RPCs were reachable regardless of `MDDB_AUTH_ENABLED`, so any host with network access to the gRPC port could exfiltrate the whole database or wiretap all writes in one call. A new `authorizeReplication(ctx)` gate now runs at the very top of both handlers (before the binlog-nil check and any DB access) and accepts, in order: a dedicated replication secret (`MDDB_REPLICATION_SECRET` vs the `x-mddb-replication-secret` gRPC metadata, compared with `crypto/subtle.ConstantTimeCompare`), a verified mTLS client certificate, or an admin-authenticated context when main auth is on — refusing with `PermissionDenied` when none is configured rather than exposing the database. The follower attaches the secret via `withReplicationSecret`, and the leader logs a loud startup warning when replication is exposed with no auth/secret/mTLS. `MDDB_REPLICATION_SECRET` documented in [.env.example](.env.example). Tests cover no-config deny, secret mismatch/match, missing metadata, and anonymous `RequestSnapshot`/`StreamBinlog` → `PermissionDenied`.
- **Subresource Integrity for SSG CDN assets** ([services/ssg-template/md-viewer.html](https://github.com/tradik/mddb/blob/v2.11.4/services/ssg-template/md-viewer.html), [services/ssg-template/page.html](services/ssg-template/page.html), [services/ssg-template/index-section-replication.html](services/ssg-template/index-section-replication.html)) — the markdown viewer loaded `marked`, `mermaid` and the github-markdown CSS from public CDNs with no `integrity`/`crossorigin`, and `mermaid` was pinned to a floating major (`@10`) that any 10.x publish could silently replace — a CDN/account/MITM compromise would execute arbitrary JS on the docs site. All three CDN resources now carry verified `sha384` SRI hashes + `crossorigin="anonymous"`; `mermaid` is upgraded from the outdated `@10` to a pinned `@11.15.0` (the viewer already uses the v11 `mermaid.run()` API), and the floating `@11` ESM imports in the other templates are pinned to `@11.15.0` too. A `node:test` asserts every CDN tag has SRI and that no floating mermaid pin remains.
- **WordPress plugin data hygiene (logs + release notes)** ([integrations/wordpress-plugin/includes/class-client.php](integrations/wordpress-plugin/includes/class-client.php), [integrations/wordpress-plugin/includes/class-updater.php](integrations/wordpress-plugin/includes/class-updater.php)) — the client logged the **entire** untrusted server response body to `error_log()` (log spam / CR-LF forging / payload disclosure); it now truncates to a single 200-char snippet. The updater rendered GitHub release notes as **unsanitised HTML** in the wp-admin "View details" modal; they now pass through `wp_kses_post()`. New PHPUnit tests cover both. See the plugin [CHANGELOG](integrations/wordpress-plugin/CHANGELOG.md).
- **Airbyte destination: stop leaking response bodies and tokens to logs** ([integrations/airbyte-destination/destination_mddb/client.py](integrations/airbyte-destination/destination_mddb/client.py)) — `ping()` and `addDocument()` exceptions embedded raw server response fragments (`resp.text[:200]`/`[:300]`), which Airbyte logs and shows in the connection UI — untrusted server content (potentially other tenants' data or secrets) in platform logs. Exceptions now carry only the HTTP status (and, for adds, our own `key`). Additionally a `_RedactingFilter` on the `airbyte` logger scrubs `Bearer <token>` from any log record, so the API key can't leak through a future request dump/refactor. Tests cover the body omission and the token redaction.
- **Airbyte destination: bound document keys and sanitize meta-key names** ([integrations/airbyte-destination/destination_mddb/client.py](integrations/airbyte-destination/destination_mddb/client.py)) — `_extractKey()` did `str(raw)` on the source key field with no length/charset limit (a multi-MB or binary key field created a pathological document key), and `_flattenToStringLists()` copied untrusted upstream field names **verbatim** as MDDB meta keys. Keys over 512 chars or containing control characters now fall back to the existing stable content hash; meta-key names are stripped of control characters and the `|` index-key separator and bounded to 128 chars (empty results are dropped). Unit tests cover oversize/control-char keys and meta-key sanitization.
- **Python client: backup query-param injection + request timeouts** ([services/python-extension/mddb.py](services/python-extension/mddb.py)) — **high**. `backup(filename)` concatenated the name straight into the query string, so `&`, `#`, `?`, spaces and `../` traversal sequences could inject extra query params or manipulate the server-side backup path; it now `urllib.parse.quote(..., safe="")`-encodes it. And `_do()` called `opener.open(req)` with **no timeout**, so a hung server blocked the client forever (the UDS path too); a 30 s default (`DEFAULT_TIMEOUT`) is now passed to every request. New `test_mddb.py` (first tests for this module) covers the encoding and the timeout.
- **PHP client: explicit cURL timeouts and TLS verification** ([services/php-extension/mddb.php](services/php-extension/mddb.php)) — **high**. All three HTTP paths created cURL handles with no `CURLOPT_TIMEOUT`/`CURLOPT_CONNECTTIMEOUT`, so a hung server or network black hole could block the PHP process indefinitely (DoS), and none set `CURLOPT_SSL_VERIFYPEER`/`CURLOPT_SSL_VERIFYHOST` explicitly — relying on defaults that some distros/`php.ini` disable globally. A shared `applyCurlDefaults()` now sets a 5 s connect / 30 s total timeout and forces TLS peer + host verification on every handle. A no-framework smoke test (`mddb.test.php`) asserts the constants, the helper, and that all three paths wire it.
- **GitHub Action no longer logs server response bodies** ([integrations/github-action/src/main.ts](integrations/github-action/src/main.ts)) — **high**. On an HTTP error the action logged `err.body.slice(0, 200)` via `core.warning()`. Actions logs on public repos are world-readable and persistent, so a misbehaving/compromised MDDB server's body (echoed headers, stack traces with secrets, other tenants' data) would leak publicly. It now logs only the action's own message and the HTTP status code. New test asserts a secret body is never logged while the status still is; `dist/` rebundled.
- **Session tokens moved out of `localStorage`** ([services/mddb-panel/src/lib/auth.js](services/mddb-panel/src/lib/auth.js), [services/mddb-chat-widget/src/store/session.ts](services/mddb-chat-widget/src/store/session.ts)) — **high**. The panel stored its JWT and the chat widget stored `sessionId` + full message history in `localStorage`, which is readable by any JavaScript on the origin: a single XSS could exfiltrate the admin token with one call, and the data persisted on disk indefinitely. Both now use `sessionStorage` (per-tab, not persisted, not shared across tabs/extensions): the panel migrates any existing on-disk token into `sessionStorage` on startup then scrubs it from `localStorage`; the widget does the same for its session and caps the stored transcript at `MAX_STORED_MESSAGES = 50`. `node:test` cases cover the message cap. (A future hardening step is an `HttpOnly` cookie issued by the backend.)
- **SSRF protection for outbound HTTP** ([services/mddbd/ssrf_guard.go](services/mddbd/internal/httpclient/ssrf.go), [services/mddbd/http_pool.go](services/mddbd/internal/httpclient/pool.go), [services/mddbd/bulk_ingest_job.go](services/mddbd/bulk_ingest_job.go), [.env.example](.env.example)) — **high**. Four paths dialled user-controlled URLs with no address checks: `import-url` (and returned the response body), webhook delivery, bulk-ingest callbacks, and automation triggers. An attacker could read cloud-metadata (`169.254.169.254` → IAM creds), reach internal admin panels, or port-scan the cluster (blind SSRF). The shared pooled transport now uses a `safeDialContext` that resolves the host, refuses private/loopback/link-local/unspecified targets, and dials the **pre-resolved IP** to defeat DNS rebinding; an `ssrfCheckRedirect` re-applies the policy on every redirect hop (max 5). The bulk-ingest callback was switched from a bare `&http.Client{}` to the guarded pooled client. Internal embedding providers (Ollama/OpenAI/…) keep their own clients and are unaffected. Trusted-intranet opt-outs: `MDDB_OUTBOUND_ALLOW_PRIVATE=true` or `MDDB_OUTBOUND_ALLOWLIST=host1,host2`. The misleading `#nosec … validated above` comment was corrected. Unit tests cover the IP policy, URL validation, redirect checks, and the dialer's block path.
- **Wiki import bz2 decompression-bomb guard** ([services/mddbd/wiki_import.go](services/mddbd/wiki_import.go), [.env.example](.env.example)) — `/v1/import-wiki` fed `bzip2.NewReader` straight into the XML parser with a 1 GB multipart cap but **no limit on decompressed bytes** and `MaxPages=0` (unlimited) by default. bz2 expands 10–50×, so a small upload could drive tens of GB of XML — CPU exhaustion and runaway BoltDB/FTS/disk growth (possible volume-fill outage). A new `cappedReader` now bounds decompressed bytes and stops the parse with a **controlled error** (`413`, with partial counts) instead of silently truncating; the page count is clamped to a server default. Both limits are configurable: `MDDB_WIKI_MAX_DECOMPRESSED_BYTES` (default 4 GiB) and `MDDB_WIKI_MAX_PAGES` (default 500000). Tests cover the cap directly and through the streaming XML decoder.
- **Global request body size limit on JSON endpoints** ([services/mddbd/main.go](services/mddbd/main.go), [.env.example](.env.example)) — `MaxBytesReader` was applied only piecemeal (MCP, `/v1/upload`), while the main JSON handlers (`/v1/add`, `/v1/add-batch`, `/v1/search`, `/v1/update`, …) decoded `r.Body` with no cap — a multi-GB body would be allocated in memory (`ReadTimeout` bounds time, not size), enabling a trivial OOM DoS. A new `withMaxBody` middleware now caps every request: a declared `Content-Length` over the limit is rejected with `413` up front, and the body is otherwise wrapped in `http.MaxBytesReader` so reads can never exceed the limit even without/with a lying `Content-Length`. `/v1/upload` and `/v1/import-wiki` (which stream large files and enforce their own caps) are exempt. Configurable via `MDDB_MAX_BODY_BYTES` (default 32 MiB). `withMaxBody` is 100% covered.
- **Stored XSS via FTS highlight fragments in the admin panel** ([services/mddb-panel/src/components/FTSSearchPanel.jsx](services/mddb-panel/src/components/FTSSearchPanel.jsx), [services/mddb-panel/src/lib/highlight.js](services/mddb-panel/src/lib/highlight.js)) — **critical**. `FTSSearchPanel` rendered server highlight fragments with `dangerouslySetInnerHTML`. The server builds each fragment by wrapping matches in `<mark>` inside the **raw, unescaped** document body, so anyone able to store a document (e.g. `<img src=x onerror=…>`) got arbitrary JS execution in the admin's session when that fragment appeared in search results — chained with the JWT in `localStorage`, full admin-session takeover. The fragment is now rendered as **escaped React text** split on the `<mark>` markers via a new `splitHighlightFragment()` helper: only our own `<mark>` element is emitted, every other byte of document content is shown literally and never parsed as markup. No `dangerouslySetInnerHTML` remains in `mddb-panel/src`. Covered by dependency-free `node:test` cases (incl. `<img onerror>` and `<script>` payloads); a `test` npm script was added to the panel.
- **WordPress plugin validates the release-ZIP download host** ([integrations/wordpress-plugin/includes/class-updater.php](integrations/wordpress-plugin/includes/class-updater.php)) — **high (supply-chain)**. `latestRelease()` passed the GitHub asset `browser_download_url` straight to WordPress's auto-updater as `download_link`/`package`, which downloads and installs the ZIP (arbitrary PHP execution). A manipulated API response, poisoned transient, or weak-TLS MITM could substitute a hostile package → RCE. A new `isTrustedZipUrl()` requires `https` and a host on a strict GitHub-releases allowlist (`github.com`, `objects.githubusercontent.com`, `github-releases.githubusercontent.com`, `release-assets.githubusercontent.com`); anything else yields an empty `zipUrl` so no update is offered. New test asserts a malicious host is rejected.
- **WordPress plugin enforces `https://` for the MDDB endpoint** ([integrations/wordpress-plugin/includes/class-settings.php](integrations/wordpress-plugin/includes/class-settings.php)) — settings accepted any URL passing `wp_http_validate_url()`, including plain `http://`, while the client attaches `Authorization: Bearer <apiKey>` to every request — so the API key and document bodies travelled in cleartext (MITM/eavesdrop). `Settings::sanitize()` now requires `https://` via a new `isAllowedUrl()` (http allowed only for `localhost`/`127.0.0.1`/`::1`) and raises an `add_settings_error()` admin notice on rejection. New PHPUnit tests cover https-accepted, remote-http-rejected, and the local-host exceptions. See the plugin's own [CHANGELOG](integrations/wordpress-plugin/CHANGELOG.md).
- **gRPC streaming RPCs are now authenticated** ([services/mddbd/auth_grpc.go](services/mddbd/auth_grpc.go), [services/mddbd/main.go](services/mddbd/main.go)) — **high**. Only a `GRPCUnaryInterceptor` was wired into the server; the stream chain carried just the rate limiter, so every server-streaming RPC (`MDDB.Export`, the entire `MDDBReplication` service) bypassed authentication. Worse, `Export` calls `CheckPermission(stream.Context(), …)` but no claims were ever injected into a stream context, so with auth enabled it *always* failed `PermissionDenied` — masking the missing interceptor. A new `GRPCStreamInterceptor` (sharing the extracted `authenticateContext` with the unary path — DRY) authenticates the stream and forwards a context carrying the claims via an `authServerStream` wrapper; it is appended to `streamChain` whenever auth is enabled. Anonymous stream RPCs now return `Unauthenticated`; authenticated `Export` passes `CheckPermission`. Covered by unary + stream interceptor tests (both interceptors 100%).
- **MCP listener no longer an unauthenticated bypass of the main auth** ([services/mddbd/mcp_auth_guard.go](services/mddbd/mcp_auth_guard.go), [services/mddbd/main.go](services/mddbd/main.go), [services/mddbd/listen_addr.go](services/mddbd/listen_addr.go), [docs/MCP.md](docs/MCP.md)) — **critical**. The MCP HTTP listener (default `:9000`) grants full read/write access but was protected only by `MCPAPIKeyMiddleware`, which is a no-op unless `MDDB_MCP_API_KEY_ENABLED=true`. So even with `MDDB_AUTH_ENABLED=true`, `/mcp`, `/tools/call`, `/sse`, `/message` and `/resources` accepted anonymous full-R/W traffic — a complete bypass of the main `AuthManager`. The new `decideMCPAuth`/`applyMCPAuth` reconcile MCP exposure with the main auth config: when auth is enabled and MCP has no key auth of its own, the MCP handler is now gated by `AuthManager.HTTPMiddleware` (same `Bearer`/`X-API-Key` credentials; anonymous `tools/call` → `401`); when both auth and MCP keys are off and the bind is non-loopback (the default `:9000`), the server logs a prominent startup security warning. `isLoopbackListenAddr` distinguishes loopback/UDS binds from network-exposed ones. Fully unit- and integration-tested (`decideMCPAuth`, `applyMCPAuth`, `isLoopbackListenAddr` all 100% covered); the `MDDB_AUTH_ENABLED × MDDB_MCP_API_KEY_ENABLED` matrix is documented in MCP.md.
- **`/metrics` no longer public when auth is enabled** ([services/mddbd/auth_middleware.go](services/mddbd/auth_middleware.go), [services/mddbd/auth_manager.go](services/mddbd/auth_manager.go), [docs/TELEMETRY.md](docs/TELEMETRY.md), [.env.example](.env.example)) — `/metrics` was hard-coded into the auth-exempt set (`"/metrics": true, // configurable later`), so with `MDDB_AUTH_ENABLED=true` the Prometheus counters (per-endpoint operation tallies, collection labels, traffic volumes, build version) were readable by anonymous callers — reconnaissance against an otherwise-gated API. The exempt set is now built at `AuthManager` construction by `buildPublicEndpoints()`, which includes `/metrics` **only** when `MDDB_METRICS_PUBLIC=true`. Default with auth on: unauthenticated `GET /metrics` → `401`. Auth off: unchanged (no auth layer runs). `isPublicEndpoint` became an `AuthManager` method that fails closed on a nil set. TELEMETRY.md documents Bearer-token scraping for Prometheus and the full `MDDB_AUTH_ENABLED × MDDB_METRICS_PUBLIC` matrix; `.env.example` gains `MDDB_METRICS_PUBLIC=false`. New tests cover the env-driven set, the gating matrix, and the middleware 401/200 paths.

### Fixed
- **DocumentCache: atomic Stats, shutdown Close, honest eviction comment** ([services/mddbd/cache.go](services/mddbd/internal/cache/cache.go), [services/mddbd/main.go](services/mddbd/main.go)) — completes the cache hardening begun in (which added the stoppable cleanup goroutine via `Close()`/`stopCh`). `Stats()` read `hits`/`misses` non-atomically while `Get` increments them with `atomic.AddUint64` under only a shared `RLock` — a real data race under `-race`; `Stats()` now uses `atomic.LoadUint64`. The server's SIGINT/SIGTERM shutdown now calls `s.Cache.Close()` (alongside the existing `LockFreeCache`/`AdaptiveIndex` closes) so the cleanup goroutine doesn't outlive the process in tests. The eviction comment claiming "simple FIFO" is corrected — Go map iteration is randomized, so it evicts an arbitrary entry (neither FIFO nor LRU). New `-race` test drives concurrent `Get` + `Stats`, plus an idempotent-`Close` test.
- **Chat markdown code blocks now render in the SSG home page** ([services/ssg-template/index.html](services/ssg-template/index.html)) — the inline `md()` renderer's triple-backtick code-fence regex was over-escaped (`\\w` / `\\n` / `[\\s\\S]` — literal backslash sequences in a regex literal, not the `\w`/`\n`/`[\s\S]` character classes), so multi-line ` ``` ` code blocks in chat replies never converted to `<pre><code>` and showed the raw backticks. Corrected to single escaping. (Not a security bug — `md()` escapes `<`/`>`/`&` before transforming — discovered while doing.) A `node --test` extracts `md()` and asserts code blocks render and stay escaped.
- **Validate the GitHub Action `key-prefix` input** ([integrations/github-action/src/inputs.ts](integrations/github-action/src/inputs.ts), [integrations/github-action/action.yml](integrations/github-action/action.yml)) — `key-prefix` was read with no validation and concatenated directly onto every document key, so control characters, spaces, a multi-KB string or traversal-like sequences would pollute the collection's key space and surface only as confusing server-side errors (every other input — `collection`, `concurrency`, `timeout-seconds` — was already validated). A new `assertKeyPrefix` now enforces `/^[A-Za-z0-9._/-]{0,100}$/` and fails the action fast with a clear message before any files are scanned. `inputs.ts` is at 100% coverage; `dist/` rebuilt; the `${{ github.repository }}/` example remains valid.
- **Data race during replication snapshot restore** ([services/mddbd/server_restore.go](services/mddbd/server_restore.go), [services/mddbd/replication_client.go](services/mddbd/replication_client.go), [services/mddbd/cache.go](services/mddbd/internal/cache/cache.go), [services/mddbd/schema.go](services/mddbd/internal/schema/schema.go), [services/mddbd/webhooks.go](services/mddbd/internal/webhooks/webhooks.go)) — **high**. When a follower restored a snapshot it closed and replaced `Server.DB` and swapped the `Cache`/`SchemaManager`/`WebhookManager` pointers with **no synchronization**, while HTTP/gRPC handlers read those fields concurrently — a formal data race, and in-flight requests could run `DB.View` on the just-closed `*bolt.DB` (panic / "database not open"); each restore also leaked the new cache's cleanup goroutine. A new `restoreMu sync.RWMutex` now guards database access: every production BoltDB call goes through `DBView`/`DBUpdate` (read lock; 110 call sites migrated), and the restore runs the whole swap under `withRestoreLock` (write lock) so in-flight reads drain before the old handle closes and the new one is published atomically. The caches/managers are reloaded **in place** (`DocumentCache.Clear()`, `SchemaManager.reload`, `WebhookManager.reload`) so the `Server` pointers never change — removing the field race entirely — and `DocumentCache` gained a `Close()` (stop channel + `sync.Once`) so the cleanup goroutine no longer leaks per restore. Covered by `-race` tests driving concurrent reads/writes against repeated DB swaps plus a goroutine-leak check.
- **`test/` benchmark module now builds and is covered by CI** ([test/](test/), [go.work](go.work), [.github/workflows/test.yml](.github/workflows/test.yml)) — the cross-database benchmark binaries all lived in one package as six files each declaring `package main` with duplicate symbols, so the module didn't compile and was explicitly excluded from `go.work` and CI — letting it rot against server/proto API drift, and hiding ignored-error/leaked-connection bugs inside. Each benchmark is split into its own sub-package (`test/{couchdb,mysql,postgres,mongodb,grpc-perf,grpc-batch}/main.go`, moved with `git mv`), so `go build ./...`/`go vet ./...` are green both in workspace mode and standalone (`GOWORK=off`). `./test` is added to `go.work` and a new `bench` CI job builds + vets it (path filters broadened `test/go.mod` → `test/**`). Along the way: `couchdb` now error-checks every `http.NewRequest`/`json.Marshal` and drains+closes every response body via a `drainClose` helper; `grpc-perf` replaces three ignored-error `ioutil.ReadFile` calls with a `mustReadFile` that aborts instead of silently benchmarking empty documents; deprecated `io/ioutil` is removed from all six files (`os.ReadFile`); the `compare-*.sh` scripts and `test/README.md` are updated to the new `go build -o … ./<dir>` / `go run ./<dir>` layout.
- **Drain outbound response bodies before close so pooled connections are reused** ([services/mddbd/http_pool.go](services/mddbd/internal/httpclient/pool.go), [services/mddbd/webhooks.go](services/mddbd/internal/webhooks/webhooks.go), [services/mddbd/automation_trigger.go](services/mddbd/automation_trigger.go), [services/mddbd/bulk_ingest_job.go](services/mddbd/bulk_ingest_job.go), [services/mddbd/audit_exporter_webhook.go](services/mddbd/internal/audit/exporter_webhook.go)) — webhook delivery, cron/automation triggers, the bulk-ingest callback and the audit webhook exporter all called `resp.Body.Close()` **without** reading the body first. On the shared pooled (keep-alive) transport, a body that isn't drained to EOF stops the underlying TCP/TLS connection from returning to the pool, so each delivery — inside retry loops of up to 4 attempts — paid a fresh connection plus a full TLS handshake (and grew `TIME_WAIT` sockets on both ends). A new shared `drainAndClose` helper reads the remainder (capped at 64 KiB via `io.LimitReader`, nil-safe) then closes; all five pooled-client sites now use it (two more than the audit flagged). A behavioral Go test (`httptest` + `ConnState`/`StateNew` counter) proves 4 successive deliveries reuse a single connection.
- **Schema & required-field validation now applies to every transport** ([services/mddbd/main.go](services/mddbd/main.go), [services/mddbd/batch.go](services/mddbd/batch.go), [services/mddbd/batch_final.go](services/mddbd/batch_final.go)) — **high**. Validation lived in the transport adapters: gRPC `Add` and HTTP `handleAdd` validated, but `DirectClient.Add` (MCP — and via it GraphQL `addDocument`) called the write path with **no checks**, and the batch processors validated only `key`/`lang`, skipping schema validation entirely. So a registered collection schema could be bypassed through MCP, GraphQL or `add-batch`. Required-field (`collection`/`key`/`lang`) + `SchemaManager.Validate` now run inside the single `addDocument` write path (covering MCP/GraphQL and all internal callers — schema validation is opt-in, so a no-op without a registered schema), and both batch processors validate each document's schema. Tests cover the single-path enforcement and per-document batch rejection.
- **`mddb-cli` no longer panics on unexpected server JSON** ([services/mddb-cli/main.go](services/mddb-cli/main.go)) — **high**. The CLI parsed responses into `map[string]interface{}` and used bare type assertions (`doc["addedAt"].(float64)`, `r.(map[string]interface{})`, `t.(string)`), so any missing/`null`/renamed field — or an error object returned with HTTP 200 — crashed the CLI with `panic: interface conversion` and a stack trace instead of a readable message. All 16+ unguarded assertions across the `add`, `stats`, semantic-search, FTS, embedding-stats, schema and key-list paths were replaced with safe accessors (`asFloat`/`asString`/`asMap`/`formatUnix`) that degrade to a zero value. Added `main_test.go` — the **first tests** for the `mddb-cli` module — covering the helpers and asserting degenerate payloads (missing fields, `null`, an error object) don't panic.
- **Panel SPA fallback works on Express 5** ([services/mddb-panel/server.js](services/mddb-panel/server.js)) — the catch-all route was `'{*path}'` (no leading slash), invalid for Express 5 / path-to-regexp v8, so SPA deep links (a refresh on `/documents/123`, or opening a sub-route directly) fell through to a 404 instead of `index.html` (static files masked it for asset requests). Corrected to `'/{*path}'`. A dependency-free `node:test` guards the pattern and ordering (full supertest deep-link test runs in CI).
- **MCP annotations for the 6 `memory_*` tools** ([services/mddbd/mcp_annotations.go](services/mddbd/mcp_annotations.go)) — `mcpToolAnnotations` had 71 entries vs 77 built-in tools, missing all six `memory_*` tools. Because `isToolReadOnly()` defaults unannotated tools to *write*, the read-only `memory_recall`/`memory_list_sessions`/`memory_session_history` were wrongly **blocked in read-only mode**, and `tools/list` shipped no hints for any of the six. Added the entries (`memory_recall`/list/history = read-only; start_session/add_message = write-non-idempotent; summarize = write-idempotent). A new parity test asserts every built-in tool is annotated so this can't regress.
- **`FTSReindex` honours read-only mode and reports failures** ([services/mddbd/grpc_server.go](services/mddbd/grpc_server.go)) — the FTS reindex RPC (a write) lacked the `isReadOnly()` gate every other mutating RPC has, so a read-only replica could clobber its FTS index and race the applier. It also swallowed every error: `_ = DB.View(...)` and `_ = FTSIndex.Index...()`, counting failed docs as `reindexed` and always returning `Status: "ok"` even on partial failure or a mid-restore read error. Now: read-only → `PermissionDenied`; a `DB.View` error propagates as `Internal`; per-doc indexing errors are counted (failed docs don't increment `reindexed`, are folded into `skipped`, and any failure downgrades `Status` to `"partial"`). Tests cover the read-only denial and the happy path.
- **`tools/bench`: handle errors and guard divisions** ([tools/bench/main.go](tools/bench/main.go)) — the benchmark ignored the report file's `Close`/`Execute` errors (a truncated HTML report "succeeded" silently) and divided throughput/SVG coordinates with no zero guard (`+Inf`/`NaN` on a sub-microsecond batch or empty data). Report write now propagates `Execute`/`Close` errors; a `perSecond()` helper and `maxY<=0` guards in the `barHeight`/`barY`/`lineY` template funcs eliminate the divisions by zero. First tests for the module.
- **Removed dead `WorkerPool` with a latent panic** (`services/mddbd/worker_pool.go`, `services/mddbd/worker_pool_test.go`) — `WorkerPool` had no production caller (only its own definition + tests), yet its `Close()` did `cancel()` then `close(p.jobs)`, so a goroutine blocked sending in `Submit` could `panic: send on closed channel`. Per YAGNI the type and its tests were deleted (recoverable via VCS if ever needed) rather than carrying maintained-but-unused code with a race.
- **`exporterCore.Close` is now genuinely thread-safe** ([services/mddbd/audit_exporter.go](services/mddbd/internal/audit/exporter.go)) — `Close` advertised idempotency but used a check-then-act on `stopCh`: two goroutines closing concurrently could both pass the `default:` branch and both run `close(c.stopCh)` → `panic: close of closed channel`. Replaced with `sync.Once`. A new `-race` test calls `Close` from 32 goroutines at once.
- **Panel GraphQL client reads the correct auth token** ([services/mddb-panel/src/lib/graphql.js](services/mddb-panel/src/lib/graphql.js), [services/mddb-panel/src/lib/auth.js](services/mddb-panel/src/lib/auth.js), [services/mddb-panel/src/lib/token.js](services/mddb-panel/src/lib/token.js)) — the GraphQL client read `localStorage['token']` / `['apiKey']`, but `auth.js` stores the JWT under `mddb_auth_token`, so the `Authorization` header was **never set** (GraphQL-backed panel features ran unauthenticated, or risked sending a stale token left under the old key). A new `token.js` module is the single source of truth for the storage key and a JWT-shape validator; `graphql.js` now uses `authManager.getToken()` and only attaches a well-formed JWT; the stale `token`/`apiKey` keys are cleared on startup. Covered by `node:test` cases for the key and shape validation.
- **`AdaptiveIndexManager` optimization worker is now stoppable** ([services/mddbd/adaptive_index.go](services/mddbd/adaptive_index.go), [services/mddbd/main.go](services/mddbd/main.go)) — `NewAdaptiveIndexManager` started a `for range ticker.C` goroutine with no `done` channel and no `Close()`, so it leaked for the process lifetime — and one per `Server` built in tests, blocking `goleak`-style CI checks. It now follows the same `done`/`Close()` pattern as `LockFreeCache`: the worker `select`s on `done`, `Close()` is idempotent (`sync.Once`) and nil-safe, and the server shutdown path calls `AdaptiveIndex.Close()`. Tests verify the worker goroutine exits after `Close()` and that double/nil close is safe.
- **Document read cache is now invalidated on write/delete** ([services/mddbd/main.go](services/mddbd/main.go), [services/mddbd/grpc_server.go](services/mddbd/grpc_server.go), [services/mddbd/replication_applier.go](services/mddbd/replication_applier.go)) — **high**. The `DocumentCache` (5-min TTL) feeds the gRPC `Get` path, but `Server.addDocument` (HTTP/MCP/GraphQL writes) never refreshed it and **no delete path invalidated it**, so a gRPC `Get` could serve a stale or already-deleted document for up to 5 minutes — a transport-dependent consistency bug. `addDocument` now refreshes both caches after commit (keyed by `BuildCacheKey(collection, key, lang)`, replacing the duplicate cache-write the gRPC adapter did), and `deleteDocumentInternal` deletes the entry from both caches. The replication applier's `invalidateDocCache` was also broken — it built `collection|docID` from an over-split key that never matched anything; it now `SplitN`s correctly and derives the exact `BuildCacheKey` from the replicated doc (via `loadDoc`). New integration tests: HTTP delete → gRPC `Get` is `NotFound` immediately; HTTP update → gRPC `Get` returns the new content.
- **`IndexQueue.Enqueue` no longer silently drops jobs** ([services/mddbd/indexqueue.go](services/mddbd/internal/indexqueue/indexqueue.go), [services/mddbd/batchupdate.go](services/mddbd/batchupdate.go), [services/mddbd/main.go](services/mddbd/main.go), [docs/openapi.yaml](docs/openapi.yaml)) — when the 1000-job buffer was full, `Enqueue` hit a `default:` branch that **dropped the job with only a log line**. The batch-update path relied solely on this queue for metadata indexing, so a burst could leave documents permanently missing from meta queries (stale entries never removed either) with a `Status: ok` returned to the client. `Enqueue` now **never drops**: a full queue triggers synchronous in-line indexing (fallback), and it returns an `error` (`ErrQueueClosed` during shutdown) that callers handle. Because the fallback opens its own write transaction, `BatchUpdater.commitUpdate` now collects index jobs during its tx and enqueues them **after commit** (avoiding a BoltDB single-writer deadlock). `Shutdown` no longer closes the channel (removing a send-on-closed-channel panic window). A `fallbacks` counter joins `processed`/`failed` in `Stats()` and is surfaced under `indexQueue` in `GET /v1/stats`. Tests cover the full-queue fallback (job indexed synchronously), the fallback error path, and post-shutdown `ErrQueueClosed`.
- **`parallelScore` panic on small vector collections** ([services/mddbd/vector_parallel.go](services/mddbd/internal/vector/vector_parallel.go)) — when the configured worker count exceeded the number of non-empty chunks, a later worker received a start index past `n` (`start > end`), so `scoreRange`'s `make([]VectorResult, 0, min(end-start, topK*2))` got a negative capacity and panicked with `makeslice: cap out of range`, crashing the process on an ordinary vector search. `scoreRange` now guards `start >= end` (and `topK <= 0`) before allocating, and `parallelScore` skips workers whose range is empty. Regression tests cover the inverted/empty range and the small-N-many-workers path. (Surfaced while verifying; tracked and fixed independently.)
- **Unified document write path across transports** ([services/mddbd/main.go](services/mddbd/main.go), [services/mddbd/grpc_server.go](services/mddbd/grpc_server.go), [services/mddbd/batch.go](services/mddbd/batch.go), [services/mddbd/batch_final.go](services/mddbd/batch_final.go), [services/mddbd/batch_handler.go](services/mddbd/batch_handler.go)) — gRPC `Add`/`AddBatch` re-implemented the BoltDB insert and indexed metadata lazily via the (lossy) `IndexQueue`, **silently skipping FTS, geo, webhooks, SSE, temporal tracking and revision trimming**. A document added over gRPC was therefore invisible to full-text and geo search and fired no live events — behaviour diverged by transport (a DRY/SRP violation and a data-consistency trap). `GRPCServer.Add` is now a thin adapter over the shared `Server.addDocument` single write path (meta index in-tx; revisions + `MaxRevisions` trim; then the shared `runPostWriteHooks` pipeline), keeping the gRPC read cache coherent and still honouring the per-request `SaveRevision` flag (now threaded through `addDocument`). Both batch processors (standard + extreme) run the shared `firePostBatchHooks` after commit — which also gained the previously-missing **geo + temporal** steps, so the HTTP batch path benefits too — and trim revisions to `MaxRevisions`. New parity tests assert a gRPC-written doc (single and batch) is immediately FTS-indexed and meta-indexed, and that `SaveRevision` is respected.

- **Go toolchain drift in `go.work`** ([go.work](go.work), [scripts/check-go-version.sh](scripts/check-go-version.sh), [.github/workflows/test.yml](.github/workflows/test.yml), [Makefile](Makefile), [RELEASING.md](RELEASING.md)) — the 2.9.17 security bump to `go1.26.3` updated every `go.mod`, both Dockerfiles, and all CI `GO_VERSION` envs, but **`go.work` was left pinned to the unpatched `toolchain go1.26.2`**. Local workspace builds (`GOWORK` on) could therefore compile with a toolchain missing the four stdlib CVE fixes that the bump shipped. `go.work` is now consistent with the rest of the repo (all 11 pins identical — see the `go1.26.4` bump below). To stop the drift recurring, a new guard `scripts/check-go-version.sh` collects every `toolchain` directive, `GO_VERSION:` env, and `golang:X.Y.Z` base image and fails on any mismatch; it runs in CI as the `go-version` job, is wired into `make ci` (target `make check-go-version`), and is covered by `scripts/tests/test-go-version.sh` (consistent → exit 0, drifted → exit 1, no pins → exit 2). A new RELEASING.md checklist item documents updating **all** Go-version locations atomically on future bumps.

### Changed
- **CI test-matrix refresh** ([.github/workflows/wordpress-plugin.yml](.github/workflows/wordpress-plugin.yml), [.github/workflows/grafana-datasource.yml](.github/workflows/grafana-datasource.yml)) — the WordPress plugin matrix moves to **PHP 8.2–8.5** (adds the new 8.5 GA, drops near-EOL 8.1; declared minimum bumped to 8.2 across `composer.json`/`phpcs.xml`/plugin header/README so tested == declared — verified locally on PHP 8.5.7). The grafana-datasource matrix drops Node 22 (kept Node 24): its `package-lock.json` is generated by npm 11 (Node 24), which Node 22's npm 10 rejects under `npm ci`; the other integrations stay on Node 22 + 24 where their locks are compatible.
- **Go dependency refresh** ([services/mddbd/go.mod](services/mddbd/go.mod), [test/go.mod](test/go.mod)) — `go get -u ./...` + `go mod tidy` across every module brings 50 direct/indirect dependencies to their latest minor/patch, including security-relevant ones: `golang.org/x/crypto` v0.50.0 → v0.53.0, `golang.org/x/net` → v0.56.0, `google.golang.org/grpc` → v1.81.1, `github.com/quic-go/quic-go` → v0.60.0, `github.com/minio/minio-go/v7` → v7.2.0, `github.com/klauspost/compress` → v1.18.6, plus `gqlgen`/`gqlparser`. The Go toolchain pins are unchanged (still 1.26.4, guard green); the full `mddbd` suite, `mddb-cli`, and `tools/bench` tests pass against the upgraded graph.
- **Correct the built-in MCP tool count (67 → 77) + drift guard** ([README.md](README.md), [docs/MCP.md](docs/MCP.md), [services/mddbd/mcp_tool_count_doc_test.go](services/mddbd/mcp_tool_count_doc_test.go), [Makefile](Makefile)) — the docs hard-coded **67** built-in MCP tools in six places while `mcpBuiltinTools()` actually defines **77** (verified via `len()`), under-selling the server by ten tools and guaranteed to drift again on every new tool. All six phrasings now read 77, and a new `TestMCPToolCountDocsInSync` (runs in the normal `go test ./...`) parses the count out of README.md / docs/MCP.md and fails if it ever diverges from `len(mcpBuiltinTools())` — so the number can't silently rot again. A `make mcp-tools-count` target runs the same check locally.
- **DRY YAML anchors in Compose** ([docker-compose.ring.yml](docker-compose.ring.yml), [docker-compose.yml](docker-compose.yml), [.env.example](.env.example)) — the cluster-ring compose repeated the identical `build:` block 3× (leader + 2 followers) and re-typed the same follower `environment`/`depends_on` keys, and the production compose hard-coded `com.mddb.version=2.9.17` in 4 separate service labels (a release bump had to touch all four or images would carry mismatched versions). The ring file now defines `&mddbd-build`, `&mddbd-env`, `&follower-env` (merged via `<<:`) and `&leader-healthy` anchors; the version label is a single `${MDDB_VERSION:-2.10.0}` interpolation (default added to `.env.example`). The refactor is purely structural — the rendered config is byte-for-byte equivalent (verified by expanding the anchors/merge-keys, since Docker isn't available in this environment).
- **gofmt all Go code + enforce a CI formatting gate** ([services/mddbd/fts_query_expr.go](services/mddbd/internal/fts/fts_query_expr.go), [services/mddbd/fts_query_expr_test.go](services/mddbd/internal/fts/fts_query_expr_test.go), [services/mddbd/tls_config_test.go](services/mddbd/tls_config_test.go), [.github/workflows/test.yml](.github/workflows/test.yml), [Makefile](Makefile)) — `gofmt -l` reported unformatted files, meaning no CI gate enforced the standard toolchain. The three remaining offenders are reformatted with `gofmt -s` (the other four from the audit list were already handled this branch — `tools/bench/main.go` under, the three `test/*.go` under). A new `lint`-job step fails the build (listing offenders) when `gofmt -s -l services/ tools/ test/` is non-empty, and the `Makefile` gains a repo-wide `fmt` target plus a `fmt-check` target (wired into `ci`) that runs the identical command locally.
- **Log-rotation and resource limits in Compose** ([docker-compose.yml](docker-compose.yml), [docker-compose.dev.yml](docker-compose.dev.yml)) — no compose file set a `logging:` cap or `deploy.resources`, violating the project conventions (10 MB log cap + resource limits/reservations). Both the production and dev compose now define reusable YAML anchors (`x-logging`, `x-deploy-server/medium/small`) and apply `logging` (`max-size: 10m`, `max-file: 3`) and `deploy.resources` (limits + reservations) to every service. (The specialized `docker-compose.ring.yml` and `test/docker-compose.benchmark.yml` harnesses can adopt the same anchors as a follow-up.)
- **Removed the GitHub Pages `docs/CNAME` relic** (`docs/CNAME`) — the docs site is deployed to **Cloudflare Pages** (`wrangler pages deploy` in `.github/workflows/deploy-docs.yml`); the `CNAME` file is GitHub Pages' custom-domain mechanism and was a dead relic from the previous host. Removed (Cloudflare custom domains are configured in the dashboard).
- **Least-privilege `permissions:` on all workflows** ([.github/workflows/test.yml](.github/workflows/test.yml), [.github/workflows/release.yml](.github/workflows/release.yml), [.github/workflows/airbyte-destination.yml](.github/workflows/airbyte-destination.yml)) — `test.yml` had **no** `permissions:` block (GITHUB_TOKEN defaulted to broad repo perms), and `release.yml`/`airbyte-destination.yml` set permissions only per-job. Added a restrictive top-level `permissions: contents: read` to the three; jobs that publish (create-release, docker-server/panel, build-and-push) keep their explicit `contents/packages/id-token/attestations: write` elevations. All **8** workflows now declare explicit permissions.
- **Align GitHub Actions versions in core workflows** ([.github/workflows/test.yml](.github/workflows/test.yml), [.github/workflows/release.yml](.github/workflows/release.yml), [.github/workflows/govulncheck.yml](.github/workflows/govulncheck.yml)) — `test.yml` still pinned `actions/checkout@v5` (lint/proto/build jobs) and `codecov/codecov-action@v4` while the rest of the repo was on `@v6`/`v5`; bumped to match. Added `FORCE_JAVASCRIPT_ACTIONS_TO_NODE24: "true"` to the three core Go workflows' env (the integration workflows already set it). (Dependabot — — will keep these current going forward; SHA-pinning third-party actions is left as a separate decision.)
- **Dependabot now monitors every ecosystem** ([.github/dependabot.yml](.github/dependabot.yml)) — **high (supply-chain)**. The config was the untouched GitHub scaffold (`package-ecosystem: ""` — an invalid value, so Dependabot did nothing). It now covers all the monorepo's manifests: **gomod** (mddbd/mddb-cli/bench/test), **npm** (panel/widget/chrome-ext/github-action/grafana), **pip** (airbyte), **composer** (wordpress), **cargo** (chat), **docker** (every service/integration image), and **github-actions** — weekly, with minor/patch grouped per ecosystem to limit PR noise.
- **Panel & chat-widget containers run non-root with healthchecks** ([services/mddb-panel/Dockerfile](services/mddb-panel/Dockerfile), [services/mddb-chat-widget/Dockerfile](services/mddb-chat-widget/Dockerfile), [docker-compose.yml](docker-compose.yml)) — both images ran as **root** (contradicting SECURITY.md's "non-root default") and had **no HEALTHCHECK**, so `depends_on: service_healthy` was impossible and `restart: unless-stopped` couldn't detect a hung process. The panel production stage now runs as the image's unprivileged `node` user; the widget switched to `nginxinc/nginx-unprivileged:alpine` (uid 101, listens on 8080). Both gained a `HEALTHCHECK` probing `/`. The widget's compose port mapping is now `11032:8080`.
- **Refresh SECURITY.md** ([SECURITY.md](SECURITY.md)) — the Supported Versions table only listed `2.x`/`1.x` (omitting the five `0.x` integrations with their own release tags), and Scope listed `mddb-mcp` as a separate component though MCP is built into `mddbd`. The table now covers the integrations, and Scope reflects the current component layout (MCP in `mddbd`; chat/widget, integrations, and client extensions added).
- **Makefile: drop legacy `docker-compose` and the dead MCP log target** ([Makefile](Makefile)) — all 12 targets used the v1 `docker-compose` binary (absent on modern Docker); switched to the `docker compose` v2 subcommand. `dev-logs-mcp` tailed the nonexistent `mddb-mcp` service (MCP is built into `mddbd`) — it now tails `mddbd`.
- **Package metadata for client libraries + insecure-gRPC warning** ([clients/nodejs/package.json](clients/nodejs/package.json), [clients/python/pyproject.toml](clients/python/pyproject.toml), [services/php-extension/composer.json](services/php-extension/composer.json), [services/python-extension/pyproject.toml](services/python-extension/pyproject.toml)) — the four client/extension directories had no package manifest, so nothing carried a license or version. Added `package.json` / `pyproject.toml` / `composer.json` (all **BSD-3-Clause**, version `2.10.0`, with declared runtime deps). Also annotated the Node example's `grpc.credentials.createInsecure()` as **local-development-only** (use `createSsl` in production) so it isn't copied into a production deployment.
- **Fix dead `VITE_MDBB_SERVER` env var** ([.env.example](.env.example)) — `.env.example` defined `VITE_MDBB_SERVER` (typo: MDBB) which nothing reads; the panel's GraphQL client reads `VITE_SERVER_URL` (a full URL). Renamed/corrected.
- **`.dockerignore` now excludes nested directories** ([.dockerignore](.dockerignore)) — unlike `.gitignore`, `.dockerignore` patterns without a `**/` prefix match **only the context root**, so `node_modules/`, `tmp/`, `__pycache__/`, `*.db`, etc. did nothing for nested paths: `services/mddb-panel/node_modules/` and `services/mddb-chat/target/` (potentially gigabytes of cargo output) were copied into the build context — and `COPY services/mddb-panel/ .` after `npm ci` could overwrite the clean install with host `node_modules`. Patterns are now `**/`-prefixed (plus an explicit `**/target/` for cargo) so they match at any depth.
- **Stop tracking build/test artifacts** ([.gitignore](.gitignore)) — three generated files were tracked in git despite ignore intent: `services/mddbd/coverage-graphql.html` (a 661 KB coverage report whose name `coverage.html` didn't match) and two benchmark outputs committed before their ignore rules existed. Removed from the index with `git rm --cached` (kept on disk) and added a `coverage-*.html` pattern so the variant name is ignored too.
- **Coverage badge in README** ([README.md](README.md)) — CI already uploads coverage to Codecov on every run, but the README badge row had no coverage badge despite the documented ≥90% threshold. Added the `codecov.io/gh/tradik/mddb` badge after the Tests badge.

## [2.9.17] - 2026-05-18

### Security
- **Go runtime 1.26.2 → 1.26.3** ([.github/workflows/govulncheck.yml](.github/workflows/govulncheck.yml), [.github/workflows/test.yml](.github/workflows/test.yml), [.github/workflows/release.yml](.github/workflows/release.yml), [services/mddbd/Dockerfile](services/mddbd/Dockerfile), [services/mddbd/Dockerfile.dev](services/mddbd/Dockerfile.dev), [services/mddb-cli/Dockerfile](services/mddb-cli/Dockerfile), [services/mddbd/go.mod](services/mddbd/go.mod), [services/mddb-cli/go.mod](services/mddb-cli/go.mod), [test/go.mod](test/go.mod), [tools/bench/go.mod](tools/bench/go.mod)) — daily `govulncheck` workflow caught four stdlib vulnerabilities reachable from `mddbd`, `mddb-cli`, and `bench`: **GO-2026-4982** and **GO-2026-4980** (XSS via `html/template` escaper bypasses — reachable through `http.Server.Serve` in `mddbd/main.go` and `template.Template.Execute` in `tools/bench/main.go`), **GO-2026-4971** (panic in `net.Dial`/`LookupPort` on NUL byte — reachable through every HTTP/UDP/syslog dialer including `audit_exporter_syslog.go`, `http3.go`, and `main.go`'s listeners), and **GO-2026-4918** (infinite loop in HTTP/2 transport on bad `SETTINGS_MAX_FRAME_SIZE` — reachable through every outbound HTTP client, including `OllamaEmbeddingProvider.Embed`, `fetchURL`, and webhook exporters). All four are fixed in stdlib `go1.26.3`; no third-party module changes required. Toolchain directives in every `go.mod`, both production and dev Dockerfiles, the OpenAPI example response, and the `/v1/stats` example in `docs/API.md` follow the same bump.

### Changed
- **[docs/INTEGRATIONS.md](docs/INTEGRATIONS.md)** — added section **6. Airbyte → MDDB (ELT Destination Connector)** with registration walk-through (Connector display name `MDDB`, Docker repository `tradik/airbyte-destination-mddb`, tag `0.1.1`, docs URL), spec table, record-mapping example, sync-mode semantics, and a Postgres → MDDB usage flow. Top-of-file title, frontmatter, and the architecture mermaid graph now list Airbyte alongside Docling/Langflow/OpenSearch/SSG/wpexporter. The "Full Pipeline" section renumbered to **7**. Root `README.md` blurb, ✅-features list, and Documentation TOC updated to mention Airbyte.

### Added
- **CI/CD for the Airbyte destination** ([.github/workflows/airbyte-destination.yml](.github/workflows/airbyte-destination.yml)) — independent workflow scoped by `paths:` to `integrations/airbyte-destination/**`. On every PR and push touching the integration: `test` job runs `pytest --cov --cov-fail-under=90` on Python 3.12 & 3.13; `smoke-spec` job builds the image with Buildx (gha cache), runs `spec` (asserting `mddbUrl` + `apiKey` are in the published spec), and runs `check` against `https://mddb.tradik.com`. The `build-and-push` job is gated by `if: github.event_name == 'push' && github.ref == 'refs/heads/main'` — only pushes to `main` produce a release. It builds multi-arch (`linux/amd64,linux/arm64`), reads the version from `metadata.yaml`'s `dockerImageTag`, pushes to both Docker Hub (`tradik/airbyte-destination-mddb:<tag>` + `:latest`) and GHCR (`ghcr.io/<owner>/airbyte-destination-mddb:<tag>` + `:latest`), and emits a SLSA build-provenance attestation on the GHCR digest. JS-based actions pinned via `FORCE_JAVASCRIPT_ACTIONS_TO_NODE24: true`; uses the same `docker/login-action@v4`, `docker/build-push-action@v7`, `setup-qemu-action@v4`, `setup-buildx-action@v4`, `attest-build-provenance@v4`, `setup-python@v6`, `checkout@v6`, `upload-artifact@v7` pins as the rest of the repo. Secrets required: `DOCKER_HUB_TOKEN` (existing) + the auto-provided `GITHUB_TOKEN`.
- **Airbyte destination connector** ([integrations/airbyte-destination/](integrations/airbyte-destination/)) — first member of the planned `integrations/` family in this repo. Custom Airbyte destination that ships records to `POST /v1/add`. Each Airbyte stream maps to its own MDDB collection; `key` is read from a configurable field (default `id`) with a SHA-1-of-the-whole-record fallback; `meta` is flattened to `map<string,[]string>` (native MDDB schema); `contentMd` carries the full record inside a fenced JSON code-block — full FTS + vector search indexing with no extra setup. Supported sync modes: `append`, `append_dedup` (both upsert by key — natural for `/v1/add`). Auth via `Authorization: Bearer vk_…` (empty = MDDB without auth, e.g. an internal dev instance). The connector buffers records (`batchSize`, default 100), flushes on every `AirbyteMessage(STATE)` and at end of stream, and retries HTTP 3× with backoff on 429/5xx. Released as the Docker image `tradik/airbyte-destination-mddb:0.1.1` (Python 3.13-slim, non-root user `airbyte:1000`, airbyte-cdk 7.x) — registered in the Airbyte UI as a "custom connector" through `Docker repository name` + `Docker image tag`. 40 unit tests in `unit_tests/` cover record mapping, key fallback, retries, batching, propagation of `keyField`/`language`, the overwrite warning, and skipping unconfigured streams — `pytest --cov` reports ~97%. Icon `mddb.svg` (SVG wrapper around a 68×68 PNG from `versions/web/icons/`). Root Makefile targets: `airbyte-build`/`airbyte-test`/`airbyte-spec`/`airbyte-check`/`airbyte-push`/`airbyte-clean` — they delegate to `integrations/airbyte-destination/Makefile`. Smoke test against `https://mddb.tradik.com` returns `CONNECTION_STATUS = SUCCEEDED`. Docs: [integrations/airbyte-destination/README.md](integrations/airbyte-destination/README.md) with the Airbyte UI registration walk-through and a per-connector [CHANGELOG.md](integrations/airbyte-destination/CHANGELOG.md).

## [2.9.16] - 2026-05-01

### Added
- **Encryption key rotation** ([services/mddbd/encryption.go](services/mddbd/internal/encryption/encryption.go), [services/mddbd/encryption_rotate.go](services/mddbd/encryption_rotate.go), [services/mddbd/encryption_handlers.go](services/mddbd/encryption_handlers.go)) — ISO 27001 A.8.24 / SOC 2 CC6.7. The 2.9.15 at-rest encryption shipped with a single static `MDDB_ENCRYPTION_KEY`. Compliance frameworks expect a key can be retired and replaced without losing access to historical data. New wire format **V2** prefixes the ciphertext with a 1-byte keyID: `MDDB_ENC_V2\x00 (12B) | keyID (1B) | nonce (12B) | ciphertext+tag`. V1 payloads continue to decrypt under the current primary so the upgrade is non-breaking. Configuration: `MDDB_ENCRYPTION_KEY` is the primary (unchanged), `MDDB_ENCRYPTION_KEY_ID` (1..255, default 1) stamps new writes, `MDDB_ENCRYPTION_KEYS_PREVIOUS` is a JSON array of `{id, key}` for read-only rotation history. Admin endpoints: `GET /v1/encryption/status` (per-collection counts of withPrimary/withLegacy/plaintext/unknownKey), `POST /v1/encryption/rotate` (start a re-encryption job, optional `{"collection":"..."}` to scope it), `GET /v1/encryption/jobs[/:id]` (list/single progress). The rotation worker walks docs and rev buckets with short-lived per-entry transactions so writers never block behind a giant tx; plaintext and already-primary entries are skipped, errors are counted, and the job state surfaces the last error. Audit hook fires `encryption.rotation_started` / `_completed` / `_failed` for the existing audit trail. Admin panel grows an **Encryption** sidebar entry rendering keyID, previous keys, per-collection coverage, the job table, and a "Start rotation" control with collection-scope optional input.
- **Audit log export — SIEM webhook + syslog** ([services/mddbd/audit_exporter.go](services/mddbd/internal/audit/exporter.go), [services/mddbd/audit_exporter_webhook.go](services/mddbd/internal/audit/exporter_webhook.go), [services/mddbd/audit_exporter_syslog.go](services/mddbd/internal/audit/exporter_syslog.go)) — ISO 27001 A.8.15 / SOC 2 CC7.2. The audit log lived only in BoltDB and was reachable through `GET /v1/audit`; that fails the "tamper-evident, off-host" expectation auditors apply. AuditManager now holds a list of `AuditExporter` and fans out each batch immediately after the durable BoltDB write — best-effort delivery, sink failures never roll back the audit record. **WebhookExporter** POSTs each event as JSON (decorated with `_mddb_event_type:audit`) to a single URL with arbitrary headers from `MDDB_AUDIT_EXPORT_WEBHOOK_HEADER` so Splunk HEC, Datadog Logs, ELK Bearer auth all work; retry sequence 0s/1s/5s/15s mirrors the existing webhooks subsystem. **SyslogExporter** writes RFC 5424 framed messages over UDP (default) or TCP to host:port; severity flips to "warning" when result=fail, structured-data block (`mddb@32473`) carries actor/action/result/collection so collectors can index without parsing the JSON body. Both sinks can be enabled simultaneously. Configuration: `MDDB_AUDIT_EXPORT_WEBHOOK_URL`, `MDDB_AUDIT_EXPORT_WEBHOOK_HEADER`, `MDDB_AUDIT_EXPORT_WEBHOOK_INSECURE_TLS`, `MDDB_AUDIT_EXPORT_SYSLOG_ADDR`, `MDDB_AUDIT_EXPORT_SYSLOG_FACILITY`, `MDDB_AUDIT_EXPORT_BUFFER`. New `GET /v1/audit/exporters` surfaces per-sink delivered/failed/dropped counters and last error; the SecurityDashboard panel adds an **Audit log export** card pulling that endpoint with masked webhook URLs.
- **Backup path jail** ([services/mddbd/backup_path.go](services/mddbd/backup_path.go)) — backup/restore endpoints across HTTP, gRPC, and DirectClient now run every user-supplied `to`/`from` parameter through `safeBackupPath()`, which enforces a single jail rooted at `MDDB_BACKUP_DIR` (default `./backups`): rejects empty/NUL/absolute paths, follows symlinks, and verifies the resolved target stays inside the jail. Restore additionally requires the target file to exist and be a regular file. With admin credentials this previously allowed reading or overwriting arbitrary files; the change closes that gap.

### Changed
- **CollectionConfig.encrypted now persists via PUT /v1/collection-config** ([services/mddbd/collection_config.go](services/mddbd/collection_config.go)). The 2.9.15 release shipped the `Encrypted` field on `CollectionConfig` and the panel checkbox, but `SetCollectionConfigRequest` was missing the field — so REST/gRPC/MCP clients flipping the flag through the API silently dropped it. Now plumbed through correctly.

## [2.9.15] - 2026-04-29

### Added
- **Incident events via the existing webhook channel** ([services/mddbd/incident_detector.go](services/mddbd/incident_detector.go)) — ISO 27001 A.8.16 / SOC 2 CC7.3–7.4. Five new event names now deliver through `/v1/webhooks`: `security.auth_failure_burst` (sliding-window detector on repeated auth failures per actor+IP), `security.rate_limit_exceeded` (fired by the HTTP/gRPC limiter on rejection), `ops.replication_lag_high` (follower lag monitor), `ops.panic_recovered` (new panic-recovery middleware wrapping the HTTP handler chain — a crash becomes a 500 + event instead of a process kill), `ops.disk_usage_high` (periodic `syscall.Statfs` on the DB path). `WebhookPayload` gains a `detail map[string]interface{}` so incident payloads carry structured data (lag ms, IP, counts, disk pct) without repurposing the document fields. Each detector has its own threshold / interval / cooldown envs (`MDDB_INCIDENT_*`); all are opt-in by threshold configuration, no breaking change. Register with e.g. `{"events":["security.auth_failure_burst","ops.panic_recovered"]}` on `/v1/webhooks` — retries, backoff, `X-MDDB-Event` and `X-MDDB-Webhook-ID` headers are shared with the document-lifecycle delivery path.
- **At-rest encryption (opt-in per collection)** ([services/mddbd/encryption.go](services/mddbd/internal/encryption/encryption.go)) — ISO 27001 A.8.24 / SOC 2 CC6.7. AES-256-GCM on document and revision values. Activation requires both `MDDB_ENCRYPTION_KEY` (32 bytes, base64) and `CollectionConfig.encrypted=true` per collection; either alone is a no-op. Ciphertext format: `MDDB_ENC_V1\x00` magic (12 B) + nonce (12 B) + AES-GCM ciphertext + auth tag. Transparent backward compat at read time — legacy plaintext documents remain readable after a collection is flipped to encrypted. FTS and vector indexes stay plaintext by design (queryable structures cannot be encrypted without breaking search) — document in your threat model. Startup refuses to continue if any collection is flagged as encrypted but the key is missing. Reusable write path: new `marshalAndEncrypt()` helper replaces `marshalDoc()` at every write call site (HTTP add/update, gRPC Add/Update, batch/final-batch processors, memory RAG, MCP direct client); read path remains untouched — `loadDoc()` detects the magic prefix and decrypts transparently.
- **Rate limiting (HTTP + gRPC)** ([services/mddbd/ratelimit.go](services/mddbd/ratelimit.go)) — ISO 27001 A.5.30 / SOC 2 CC6.6. Single sliding-window limiter shared by the HTTP and gRPC transports so both consume one per-client budget. Opt-in via `MDDB_RATE_LIMIT_ENABLED=true`; tunable by `MDDB_RATE_LIMIT_REQUESTS` (default 100), `MDDB_RATE_LIMIT_WINDOW` (default 60s), `MDDB_RATE_LIMIT_BURST` (default 50), `MDDB_RATE_LIMIT_BY` (`ip` default, or `user` with IP fallback for anonymous traffic). HTTP responses add `X-RateLimit-{Limit,Remaining,Reset}`; rejected requests return 429 with `Retry-After` and a JSON body. gRPC unary + stream interceptors return `codes.ResourceExhausted`. `/health`, `/v1/health`, `/metrics` are exempt so monitoring never trips the limiter. The pre-existing `MDDB_MCP_RATE_LIMIT_*` budget for MCP endpoints is untouched — MCP keeps its own dedicated limiter.
- **Production hardening switch** ([services/mddbd/production_guard.go](services/mddbd/production_guard.go)) — ISO 27001 A.5.15/A.8.9 / SOC 2 CC6.1. Setting `MDDB_PRODUCTION=true` requires every compliance guardrail to be satisfied before the server accepts connections: `MDDB_AUTH_ENABLED=true`, JWT secret ≥32 bytes, `MDDB_TLS_ENABLED=true` (or explicit `MDDB_TLS_INSECURE_OK=true` opt-out for dev), `MDDB_CORS_ORIGIN` not `*`, `MDDB_AUDIT_ENABLED=true`, `MDDB_RATE_LIMIT_ENABLED=true`. Missing items abort startup with a per-variable checklist pointing at the failing control. When `MDDB_PRODUCTION` is unset the guard emits a single WARN and continues with the existing defaults — **no breaking change** for current deployments.
- **Admin panel — compliance surface** ([services/mddb-panel/src/components/AuditLogPanel.jsx](services/mddb-panel/src/components/AuditLogPanel.jsx), [WebhooksPanel.jsx](services/mddb-panel/src/components/WebhooksPanel.jsx), [SecurityDashboard.jsx](services/mddb-panel/src/components/SecurityDashboard.jsx), [ComplianceBanner.jsx](services/mddb-panel/src/components/ComplianceBanner.jsx), [CollectionConfigModal.jsx](services/mddb-panel/src/components/CollectionConfigModal.jsx)). The panel now surfaces every 2.9.15 compliance control as a first-class UI, so admins do not have to curl their way through the new endpoints. **AuditLogPanel** renders the `GET /v1/audit` stream with actor / action / result / time-range filters, newest-first pagination, and a visible `dropped` counter that highlights in red when the in-memory buffer is under pressure. **WebhooksPanel** lists every registered webhook with per-row event-name pills and delivery status; it carries a dedicated "Incident events" section that one-click-subscribes to the five new `security.*` / `ops.*` event names introduced by the incident detector. **SecurityDashboard** is a single-pane status view stitching together the compliance state (`GET /v1/compliance-status`), live auth-failure and rate-limit counters pulled from `/metrics`, recent `ops.panic_recovered` incidents from the audit stream, and replication lag — so an operator can confirm at a glance that the fleet is green. **ComplianceBanner** mounts above the existing sidebar and turns amber when `compliant=false`, with a per-variable link into the docs so a misconfiguration on deploy is visible before the first query. The existing **CollectionConfigModal** grows an "Encrypted" checkbox that flips `CollectionConfig.encrypted=true` via `PUT /v1/collection-config`; the field is disabled (with explanatory tooltip) if `MDDB_ENCRYPTION_KEY` is not configured on the server, so the UI never invites a state that the server would reject at startup. All four new panels slot into the existing sidebar under a new **Security** heading, reuse the shared `mddb-client.js` data layer (so they work identically in REST and GraphQL modes), and inherit the existing WCAG 2.2 contrast tokens.
- **`/v1/compliance-status` endpoint** ([services/mddbd/production_guard.go](services/mddbd/production_guard.go)) — unauthenticated HTTP probe that returns the live state of the production-hardening guard as `{production, compliant, missing:[{envVar,want,reason}], missingCount}`. Exposed for operator liveness/readiness probes, the new **ComplianceBanner** in the panel, and external monitors that must detect configuration drift before traffic lands on a non-compliant server. Documented in [docs/API.md](docs/API.md) and [docs/openapi.yaml](docs/openapi.yaml) with the same voice as `/v1/audit`.
- **Audit log** ([services/mddbd/audit.go](services/mddbd/internal/audit/audit.go)) — ISO 27001 A.8.15 / SOC 2 CC7.2 compliance. `AuditManager` buffers structured JSON events `{ts, actor, action, resource, collection, key, result, ip, userAgent, detail}` and flushes them asynchronously to a dedicated `audit` BoltDB bucket; no hot-path handler blocks on disk I/O. Retention is configurable via `MDDB_AUDIT_RETENTION_DAYS` (default 90) with an hourly background trimmer. Authentication attempts (JWT, API key, login, missing/invalid/disabled user) are recorded from [auth_middleware.go](services/mddbd/auth_middleware.go) and [auth_handlers.go](services/mddbd/auth_handlers.go); every write endpoint is audited automatically via the `guardWrite` wrapper in [main.go](services/mddbd/main.go). Admin-only `GET /v1/audit` query endpoint supports `from`/`to` (RFC3339 or raw nanos), `actor`, `action`, `result`, `limit`. Feature is opt-in via `MDDB_AUDIT_ENABLED=true`; when disabled the manager is a no-op and the endpoint returns 404.

### Changed
- **Timing-safe auth error** ([services/mddbd/auth_middleware.go](services/mddbd/auth_middleware.go)) — "user disabled or not found" now returns the same `invalid token` response as a bad JWT to prevent user-existence enumeration.
- **Consolidated MCP arg helpers** — moved `mcpGetBool` from [services/mddbd/mcp_tools_bulk.go](services/mddbd/mcp_tools_bulk.go) into the shared helper group in [services/mddbd/mcp_tools.go](services/mddbd/mcp_tools.go) alongside `mcpGetString`, `mcpGetInt`, `mcpGetFloat`. No behavior change.

## [2.9.14] - 2026-04-19

### Added
- **Inline facets on search** ([services/mddbd/facets.go](services/mddbd/facets.go), [services/mddbd/fts.go](services/mddbd/internal/fts/fts.go), [services/mddbd/hybrid_search.go](services/mddbd/hybrid_search.go)). `POST /v1/fts` and `POST /v1/hybrid-search` accept a new `facetBy` array of metadata keys; the response grows a `facets` map with per-value counts aggregated over the matched documents. Optional `facetMaxValues` caps per-key bucket count. Counts are computed post-filter / post-boost / post-curation so UIs stay in sync with what the user actually sees; missing keys produce an empty bucket list so UIs can render a stable group layout. gRPC `FTSRequest.facet_by`/`facet_max_values` (fields 9/10) and `HybridSearchRequest.facet_by`/`facet_max_values` (fields 17/18) added backwards-compatibly; responses carry a new `map<string, FacetBucketList> facets`. MCP `full_text_search` and `hybrid_search` tools expose the same parameters.
- **Curation rules — pinned & hidden results** ([services/mddbd/curation.go](services/mddbd/curation.go), [services/mddbd/curation_apply.go](services/mddbd/curation_apply.go), [services/mddbd/curation_handlers.go](services/mddbd/curation_handlers.go), [services/mddbd/grpc_curation.go](services/mddbd/grpc_curation.go), [services/mddbd/mcp_tools_curation.go](services/mddbd/mcp_tools_curation.go)). New REST `/v1/curation` (GET/POST/PUT/DELETE), gRPC RPCs `ListCurationRules` / `CreateCurationRule` / `UpdateCurationRule` / `DeleteCurationRule`, and MCP tools with matching names. Each rule targets a collection + trigger query with `matchMode: "exact"` (default) or `"contains"`. Pinned documents are spliced into fixed 1-based positions (pins with `position<=0` append after organic results); hidden documents are dropped by key. Rules are applied inside the FTS + Hybrid pipelines after scoring, boost, and filtering, but before pagination and facet counting — so facets reflect post-curation visible results. Result items carry `"pinned": true` when injected. Persistence lives in a dedicated `curation` BoltDB bucket with a per-collection in-memory cache, rehydrated on startup; binlog-integrated for follower replication.
- **Per-collection revision retention** ([services/mddbd/revision_retention.go](services/mddbd/revision_retention.go), [services/mddbd/collection_config.go](services/mddbd/collection_config.go), [services/mddbd/main.go](services/mddbd/main.go)). `CollectionConfig.maxRevisions` (REST `PUT /v1/collection-config`, gRPC `SetCollectionConfig.max_revisions`, MCP `set_collection_config.max_revisions`, Admin Panel field) enforces a synchronous cap on revision history: every `addDocument` writes a new revision, then `trimRevisions` deletes the oldest entries inside the same BoltDB transaction so total stays at most `N`. `0` (default) preserves the existing unlimited behavior. Trimmed keys are mirrored into the binlog so followers converge on the same pruned state. Applies to `restoreRevision` too.
- **Admin panel** ([services/mddb-panel/src/components/CurationPanel.jsx](services/mddb-panel/src/components/CurationPanel.jsx), [services/mddb-panel/src/components/CollectionConfigModal.jsx](services/mddb-panel/src/components/CollectionConfigModal.jsx), [services/mddb-panel/src/components/FTSSearchPanel.jsx](services/mddb-panel/src/components/FTSSearchPanel.jsx)). New sidebar entry **Curation Rules** lists/creates/edits/deletes rules with pin-and-hide editors. Collection Settings modal gains a **Revision History Retention** field. FTS Search panel gains a comma-separated `Facets:` input and renders per-key value-count chips above the result list; pinned results are badged `PINNED` for visual distinction.

## [2.9.13] - 2026-04-19

### Added
- **Geo distance sort on hybrid search** ([services/mddbd/hybrid_search.go](services/mddbd/hybrid_search.go)). `POST /v1/hybrid-search` accepts a new `sort` field. With `sort: "distance"` and a `geo` filter attached, the post-merge result set is re-ordered by `distanceMeters` ascending so the nearest matching documents surface first; `sort: "combined"` (the default) keeps the existing score-based ordering. Validation rejects `sort: "distance"` without a `geo` filter and unknown sort values. gRPC `HybridSearch` carries the new field but only accepts `combined` — distance sort is HTTP-only because the gRPC request has no geo payload.
- **GeoJSON polygon and multi-polygon containment** ([services/mddbd/geo_polygon.go](services/mddbd/internal/geo/geo_polygon.go), [services/mddbd/geo_handlers.go](services/mddbd/geo_handlers.go)). New endpoint `POST /v1/geo-polygon` accepts a GeoJSON `Polygon` (outer ring + optional holes) or a `MultiPolygon` (union of polygons) and returns every indexed point inside the shape. Implementation does a bounding-box R-tree prefilter then ray-casts each candidate; response time tracks the polygon's bbox rather than the whole collection. Coordinate order is `[lng, lat]` per RFC 7946; rings may be open or closed. Exposed as read-only MCP tool `geo_polygon`.
- **Query string DSL with nested grouping** ([services/mddbd/fts_query_expr.go](services/mddbd/internal/fts/fts_query_expr.go)). New FTS `mode: "expression"` runs through a proper recursive-descent parser that handles parenthesized grouping, operator precedence (NOT > AND > OR), implicit AND between adjacent atoms, and mixed atom types in one query — terms, fuzzy (`term~2`), phrases, proximity (`"phrase"~5`), wildcards, and NOT. Evaluator reuses the existing per-atom scorers (`SearchBM25`, `SearchPhrase`, `SearchProximity`, `SearchWildcard`, `SearchBM25Fuzzy`), so scores stay consistent with single-mode results. Legacy flat `"boolean"` mode is unchanged.
- **Search-result highlighting with context fragments** ([services/mddbd/fts_highlight.go](services/mddbd/internal/fts/fts_highlight.go)). `POST /v1/fts` with `highlight: true` returns a `highlights[]` array per result — snippets taken from the raw `ContentMD` around matched terms, with each match wrapped in a caller-configurable tag (default `<mark>…</mark>`). Adjacent hits cluster into one fragment, clusters rank by hit count, the top `maxHighlights` (default 3) are kept, then re-sorted by document offset so UIs render in reading flow. Boundaries snap to word edges; ellipsis markers flag truncation. Works uniformly across every FTS mode including the new `expression` mode.

### Changed
- **Proto `HybridSearchRequest.sort` field (16)** added — backwards compatible, pre-2.9.13 clients simply omit it. Regenerated for Go / Python / Node.js / PHP via `buf`.
- **SEARCH.md** gains a dedicated "Expression Search" subsection and a "Highlighting with Fragments" subsection; API.md and openapi.yaml surface the new parameters.
- **Version bump** — `VERSION = "2.9.13"` across `services/mddbd/main.go`, Makefile, docker-compose labels, mddb-panel package.json, CLI manpage, snapcraft, SSG landing page.

## [2.9.12] - 2026-04-18

### Added
- **Per-query boost / demote for FTS and hybrid search** ([services/mddbd/fts_boost.go](services/mddbd/fts_boost.go)). Clients can now supply a `boost` map keyed by `"metaKey:metaValue"` on both `/v1/fts` and `/v1/hybrid-search` (and their gRPC equivalents) to multiply the score of documents that carry the matching metadata pair — positive values boost (`5.0` → 5×), negative values demote (`-2.0` → ½×). Boosts combine multiplicatively when multiple entries match the same document, and the combined factor is floored at `0.001` so a stack of demotions cannot collapse the score. No reindex is required. The panel's FTS and Hybrid search views grow a collapsible "Boost / Demote" section that mirrors the existing field-weights UI, and the MCP `full_text_search` / `hybrid_search` tools accept the new parameter verbatim.
- **Async bulk ingest with job tracking** ([services/mddbd/bulk_ingest_job.go](services/mddbd/bulk_ingest_job.go), [services/mddbd/bulk_ingest_handlers.go](services/mddbd/bulk_ingest_handlers.go)). New endpoints for long-running ingest workloads where the HTTP response should not block:
  - `POST /v1/bulk-ingest-job` — queue a job; returns HTTP 202 with a job ID
  - `GET /v1/bulk-ingest-job/{id}` — poll status (counters, errors, timestamps)
  - `DELETE /v1/bulk-ingest-job/{id}` — cancel a pending job
  - `GET /v1/bulk-ingest-jobs?collection=X` — list jobs newest-first

  Jobs are drained FIFO by a single worker in 500-document chunks; payloads live in an in-memory queue while status records are persisted to the new `bulk_jobs` BoltDB bucket. A startup recovery pass flips any orphan `pending`/`processing` job from a crashed run to `failed` so observers never see stale non-terminal status. Optional `callbackUrl` receives a `POST` with the final job record on completion. MCP tools `bulk_ingest_submit` / `_status` / `_list` / `_cancel` expose the same surface.
- **Prefix autocomplete** ([services/mddbd/fts_autocomplete.go](services/mddbd/internal/fts/fts_autocomplete.go)). New `GET /v1/autocomplete?collection=X&q=mar[&field=title&topN=10]` returns top-N terms starting with the given prefix, ranked by document frequency. The implementation scans the existing FTS inverted index (`fts` bucket for global, `ftsf` for field-scoped) so no additional indexing is required; scan is bounded at 10000 entries to keep pathological prefixes fast. The panel's FTS search input gains a debounced (150ms) dropdown of suggestions with doc-count badges, and the MCP `autocomplete` tool mirrors the HTTP API.

### Changed
- **Proto `FTSRequest` / `HybridSearchRequest` each gain a `map<string, double> boost`** field — field 8 on FTSRequest, field 15 on HybridSearchRequest. All language clients (Go, Python, Node.js, PHP) regenerated via `buf generate`.
- **OpenAPI** ([docs/openapi.yaml](docs/openapi.yaml)) — added `boost` to `FTSSearchRequest` and `HybridSearchRequest`; added new `/v1/bulk-ingest-job` / `/v1/bulk-ingest-job/{id}` / `/v1/bulk-ingest-jobs` / `/v1/autocomplete` paths plus `BulkIngestSubmitRequest` and `BulkIngestJob` schemas.
- **Version bump** — [services/mddbd/main.go](services/mddbd/main.go) `VERSION = "2.9.12"`, Makefile, docker-compose.yml labels, mddb-panel package.json.

### Fixed
- **26 broken documentation links** producing 404s on mddb.tradik.com. Root causes:
  - `docs/GUIDES.md` — absolute links missing `/docs/` prefix (e.g. `/uses-website-chat/` → `/docs/uses-website-chat/`)
  - `docs/EMBEDDING_PROVIDERS.md` — links to non-existent files (`VECTOR_SEARCH.md`, `API_ENDPOINTS.md`, `ADMIN_PANEL.md`, `MCP_CONFIG.md`, `SEARCH.md`) replaced with correct slugs
  - `docs/ARCHITECTURE.md` — `WEBHOOKS.md` link (file doesn't exist) replaced with reference to `AUTOMATIONS.md`; `../CHANGELOG.md` → GitHub URL
  - `docs/COMPARISON.md` — `PERFORMANCE.md` → `BENCHMARK.md`
  - `docs/BULK-IMPORT.md` — `CLI.md` (doesn't exist) replaced with `INSTALLATION.md`
  - `docs/FEATURES.md` — `TEMPORAL_TRACK.md` → `TEMPORAL-TRACK.md` (underscore/dash mismatch)
  - `docs/INSTALLATION.md` — `../services/mddb-mcp/WSL_SETUP.md` → `/docs/mcp/`
  - `docs/PANEL.md` — `../docs/` and `../services/mddbd/README.md` → valid site URLs
  - `docs/README.md` — `../BENCHMARK.md` → `BENCHMARK.md`; `openapi.yaml` / `swagger.html` → `/docs/api/swagger.html`
  - `docs/GRPC.md` — `../proto/mddb.proto` → GitHub blob URL
  - `docs/ROADMAP.md` — `../CONTRIBUTING.md`, `../CHANGELOG.md` → GitHub blob URLs
  - `docs/LLM_CONNECTIONS.md` — `openapi.yaml` → `/docs/api/swagger.html`
  - `docs/examples/sample-with-frontmatter.md` — `../docs/` double-nesting fixed
  - All `../LICENSE` links across docs → GitHub blob URL
- **Footer branding** — added "Made by tradik" link and JSON-LD Organization schema to [services/ssg-template/base.html](services/ssg-template/base.html)

## [2.9.11] - 2026-04-11

### Added
- **Unix Domain Socket (UDS) transport** for HTTP and gRPC servers. `MDDB_HTTP_ADDR` and `MDDB_GRPC_ADDR` (and the equivalent CLI flags / config fields) now accept `unix:/absolute/path.sock` in addition to classic `host:port`. The server creates the socket with `0600` permissions (owner-only), removes any stale socket file left by a prior run, and cleans up the socket on graceful shutdown. TLS is automatically skipped on UDS listeners — filesystem permissions already authenticate the peer.
  - New helper [services/mddbd/listen_addr.go](services/mddbd/listen_addr.go) with `parseListenAddr`, `openListener`, `closeListener`, `isUnixAddr` — used by both the HTTP listener in [services/mddbd/main.go](services/mddbd/main.go) and the gRPC listener in [services/mddbd/grpc_server.go](services/mddbd/grpc_server.go).
  - Unit tests in [services/mddbd/listen_addr_test.go](services/mddbd/listen_addr_test.go) cover TCP / UDS / stale-socket / cleanup paths.
  - **Python client** ([services/python-extension/mddb.py](services/python-extension/mddb.py)) gains `unix:` scheme support via a zero-dependency `_UnixHTTPConnection` / `_UnixHTTPHandler` backed by `socket.AF_UNIX` — stdlib-only, no new deps.
  - **PHP client** ([services/php-extension/mddb.php](services/php-extension/mddb.php)) gains `unix:` scheme support via libcurl's `CURLOPT_UNIX_SOCKET_PATH`.
  - **Rationale**: replaces a previously considered FFI / `libmddb.so` path. UDS delivers the same "zero-network, embedded-ish" UX for PHP/Python/Node sidecars at ~5 % of the cost — no C ABI to maintain, no cgo in the host process, no Go runtime leaking into PHP-FPM workers.

- **Mutual TLS (mTLS) / client certificate authentication** for the HTTP(S) listener. New config fields `tls.clientCAFile` and `tls.clientAuth` (env: `MDDB_TLS_CLIENT_CA`, `MDDB_TLS_CLIENT_AUTH`). When `clientCAFile` points to a PEM bundle of trusted CAs, MDDB will verify client certificates chaining to those CAs. `clientAuth` may be `require` (default, reject unauthenticated clients) or `request` (verify only if client presents a cert).
  - New helper [services/mddbd/tls_config.go](services/mddbd/tls_config.go) (`buildServerTLSConfig`) builds the full `crypto/tls.Config` once at startup, so the HTTP server now uses `ServeTLS(lis, "", "")` with a pre-built config. `MinVersion` pinned to TLS 1.2.
  - mTLS is ignored on UDS listeners (a UDS socket already authenticates the peer by filesystem permissions).
  - [services/mddbd/server_config.go](services/mddbd/server_config.go) adds `ClientCAFile` / `ClientAuth` to `TLSConfig` with YAML and env bindings.

### Fixed
- **Landing page — Mermaid diagram rendering** ([services/ssg-template/index.html](services/ssg-template/index.html)). The Replication section's Mermaid `graph LR` was rendered into a `<pre>` with `mermaid@10` and `startOnLoad: true`, which produced `Syntax error in text` in mermaid 10.9.5. Switched to `<div class="mermaid">` with inline content, upgraded to `mermaid@11` (matching [page.html](services/ssg-template/page.html)), and explicitly call `mermaid.run()` after init.
- **Landing page — stale MCP tool count**. Hero badge, feature card, sr-only feature list, JSON-LD `featureList`, meta description and the "Quick Start" terminal comment all claimed "72 MCP Tools". Audited the real count against the dispatch switch in [services/mddbd/mcp_tools.go](services/mddbd/mcp_tools.go) (67 top-level `case` branches in `mcpCallTool`) vs the declarations in [services/mddbd/mcp_custom_tools.go](services/mddbd/mcp_custom_tools.go)'s `mcpBuiltinTools()` (66). Found one orphan — `aggregate` — that was dispatchable but not declared, so it was invisible to MCP clients (`tools/list` never returned it, so clients could not call it). Added the missing declaration, bringing the authoritative count to **67**. Updated landing page and README accordingly.
- **Landing page — missing geosearch mention**. The landing page made zero reference to geospatial search despite it shipping in 2.9.10. Added a dedicated feature-strip chip, an sr-only bullet, and a JSON-LD `featureList` entry.
- **`/docs/geosearch/` 404** ([docs/GEOSEARCH.md](docs/GEOSEARCH.md)). The file was missing SSG frontmatter (`title`, `slug: "docs/geosearch"`, `description`, `status`), so the static site generator never emitted the corresponding output directory — the sidebar link in [services/ssg-template/base.html](services/ssg-template/base.html#L78) and any inbound link from a prior PR both 404'd. Added frontmatter.
- **Landing page — stale JSON-LD metadata**. `softwareVersion` bumped to `2.9.11`, `datePublished` bumped to `2026-04-11`, `featureList` expanded with geosearch, UDS and mTLS.

### GraphQL — full resurrection (was a stub since v2.7.0)
- **All 11 queries and 21 mutations declared in [services/mddbd/graphql/schema.graphql](services/mddbd/graphql/schema.graphql) are now implemented.** Prior to 2.9.11 the resolvers in `services/mddbd/graphql/schema.resolvers.go` were `panic("not implemented")` stubs for everything except `login` and a partial `deleteDocument`, and `SimpleGraphQLAdapter` returned `"not yet implemented - use REST API"` for every data operation. Both files are fully replaced.
- **New adapter** [services/mddbd/graphql_adapter.go](services/mddbd/graphql_adapter.go) (`GraphQLAdapter`) delegates every operation to the in-process MCP `DirectClient` ([services/mddbd/mcp_direct_client.go](services/mddbd/mcp_direct_client.go)) for documents / search / FTS / vector / schema / webhooks, and to `AuthManager` for users / groups / permissions. Same code path as REST and gRPC — no behavioural drift between protocols.
- **Expanded `gql.ServerInterface`** ([services/mddbd/graphql/resolver.go](services/mddbd/graphql/resolver.go)) from 10 methods (mostly returning `interface{}`) to 38 methods that return concrete `gql.*` types directly. Resolvers in [schema.resolvers.go](services/mddbd/graphql/schema.resolvers.go) are now thin one-liners that just delegate.
- **`@auth` and `@hasRole` directives are intentional no-op pass-throughs** ([services/mddbd/graphql/directives.go](services/mddbd/graphql/directives.go)) — all auth and per-collection permission checks happen inside the adapter so the contract lives in one place and the directive context-key gotcha is sidestepped. Per-method enforcement: `requireAuthenticated` for every operation, `requireAdmin` for user / group / permission / webhook / schema management, `CheckPermission` for read/write on a specific collection. When `AuthManager` is `nil` (auth disabled), the adapter short-circuits to allow-all to mirror a fresh-out-of-the-box deployment.
- **Default-on**: `MDDB_GRAPHQL_ENABLED` flips from `"false"` to `"true"` in [services/mddbd/main.go](services/mddbd/main.go) and [services/mddbd/endpoints_handlers.go](services/mddbd/endpoints_handlers.go). Set `MDDB_GRAPHQL_ENABLED=false` to opt out. The `/graphql` endpoint and the Playground at `/playground` are now part of the standard surface.
- **End-to-end tests** in [services/mddbd/graphql_e2e_test.go](services/mddbd/graphql_e2e_test.go) instantiate a real `Server` against a temp BoltDB and exercise `AddDocument` → `GetDocument`, `SearchDocuments` pagination, `DeleteDocument`, `GetStats` and a panic-guard smoke test that calls every read-only resolver to make sure none of them regress to the old "not implemented" behaviour.
- **Obsolete tests removed**: `services/mddbd/graphql_adapter_test.go` (asserted the old `"not yet implemented - use REST API"` stub returns) is gone. `services/mddbd/graphql/resolver_test.go` is rewritten with a `stubServer` satisfying the new interface and the original Login / DeleteDocument / MapMetaInputToInternal cases retained.
- **Panel transparency**: [services/mddb-panel/src/components/SettingsPanel.jsx](services/mddb-panel/src/components/SettingsPanel.jsx) — the REST/GraphQL toggle's tooltip is rewritten to be honest about the current state: the *server* GraphQL endpoint is fully functional, but the *panel* UI itself still issues every request through the REST client. Wiring `mddb-client.js` to dispatch through the existing [services/mddb-panel/src/lib/graphql.js](services/mddb-panel/src/lib/graphql.js) client is a panel-side refactor scheduled for a follow-up release. Use the GraphQL endpoint directly from your own client (Apollo, urql, curl) until then.
- **`docs/GRAPHQL.md`** updated with the new status, smoke-test recipes against the live endpoint, and accurate error message reference.

### Added (gRPC TLS)
- **TLS / mTLS on the gRPC listener** ([services/mddbd/main.go](services/mddbd/main.go)). The gRPC server now reuses the same `buildServerTLSConfig` (from [services/mddbd/tls_config.go](services/mddbd/tls_config.go)) as the HTTP listener and attaches the resulting `tls.Config` via `grpc.Creds(credentials.NewTLS(...))`. A single `tls.*` config block enables HTTPS *and* TLS-secured gRPC simultaneously, and `MDDB_TLS_CLIENT_CA` enables mTLS on both. Skipped on UDS listeners. New startup log line: `mddb gRPC listening on :11024 (mode=wr, db=mddb.db, tls=on, mtls=on (clientAuth=require))`. Closes the only out-of-scope item from the original 2.9.11 PR description.
- **`docs/TLS.md` extended** with a "TLS on the gRPC listener" section: Go (`google.golang.org/grpc`), Python (`grpcio`), Node (`@grpc/grpc-js`) and `grpcurl` client snippets for both HTTPS-only and full mTLS modes.

### Tests — coverage push for the 2.9.11 surface
- **`services/mddbd/tls_config_test.go`** (new) — 10 cases generating fresh ECDSA self-signed certs in `t.TempDir()` and exercising `buildServerTLSConfig` across every config permutation: disabled, missing fields, bad cert path, plain HTTPS, mTLS default-require, mTLS explicit "require", mTLS "request", bad clientAuth value, missing client CA file, empty client CA bundle. **Coverage: 0% → 100%.**
- **`services/mddbd/graphql_e2e_test.go` extended** with 8 new E2E cases against a real BoltDB plus a real `AuthManager` bootstrap helper (`gqlAdapterWithAuth` synthesizes admin claims into the request context like the HTTP middleware does). New tests cover `UpdateDocument`, `AddBatch`, `SetTTL` + `ImportURL`, `FullTextSearch`, full Schema CRUD (`SetSchema` → `GetSchema` → `ListSchemas` → `ValidateDocument` → `DeleteSchema`), full Webhook CRUD (`RegisterWebhook` → `ListWebhooks` → `DeleteWebhook`), `VectorReindex`, `DeleteCollection`, full Auth flow (`Authenticate` → `GenerateJWT` → `Me` → `Register` → `ListUsers` → `CreateAPIKey` → `SetPermission` → `UserPermissionsList`), and full Group flow (`CreateGroup` → `ListGroups` → `SetGroupPermission` → `GroupPermissionsList` → `UpdateGroup` → `DeleteGroup`). The previous panic-guard smoke test that called every read-only resolver is preserved.
- **Coverage of new 2.9.11 files**: `tls_config.go` 100%, `listen_addr.go` 91% average (parseListenAddr 100%, isUnixAddr 100%, openListener 61% — error paths only, closeListener 71%), `graphql_adapter.go` mostly 60-100% per method (a handful of paths remain at 0%: `IngestDocuments` complex permutations, `VectorSearch` requires an embedding provider, `GetClaimsFromContext` only fires inside the HTTP middleware path, and `derefFloat64` is currently unused). Whole-package coverage moved from 63.9% to 65.4%.

### Documentation — TLS / mTLS / UDS
- **New [docs/TLS.md](docs/TLS.md)** — dedicated TLS + mTLS guide covering quick-start (HTTPS-only and mTLS-required modes), the full env-var reference, `openssl` recipes for generating a demo CA + server cert + client cert, deployment patterns (proxy-fronted, direct HTTPS, service-to-service mTLS, staged rollout), and troubleshooting for the most common handshake failures.
- **[docs/config.md](docs/config.md)** — TLS table extended with `MDDB_TLS_CLIENT_CA` and `MDDB_TLS_CLIENT_AUTH`, plus a brand-new `Unix Domain Socket transport` section explaining the `unix:/path.sock` form for `MDDB_HTTP_ADDR`/`MDDB_GRPC_ADDR` with curl, Python, PHP, and gRPC client examples.
- **Sidebar** in [services/ssg-template/base.html](services/ssg-template/base.html) gains a "TLS & mTLS" link under Security & Ops.
- **README** Security section now links to `docs/TLS.md` from the TLS bullet.

## [2.9.10] - 2026-04-11

### Added
- **Geosearch** ([docs/GEOSEARCH.md](docs/GEOSEARCH.md)) — Point-in-radius and bounding-box queries pulled forward from the v2.11 roadmap. Documents attach coordinates via reserved metadata keys (`geo_lat`/`geo_lng`, `geo_hash`, or `geo_postcode`+`geo_country` with an opt-in CSV lookup), which MDDB indexes into both an in-memory R-tree (default, best overall) and a geohash prefix index (alternative, selectable per-query). Shared `geo` bucket in BoltDB, Binlog-replicated, async startup rebuild identical to the vector index lifecycle.
  - New HTTP endpoints: `POST /v1/geo-search`, `POST /v1/geo-within`, `POST /v1/geo-reindex`, `GET /v1/geo-stats`, `POST /v1/geo-encode`, `POST /v1/geo-decode`.
  - gRPC parity: `GeoSearch`, `GeoWithin`, `GeoReindex`, `GeoStats` RPCs with new proto messages; existing `Document` message untouched.
  - MCP tool surface: `geo_search`, `geo_within`, `geo_stats`, `geo_encode`, `geo_decode` (all read-only).
  - **`/v1/hybrid-search` extended** with an optional `geo: {lat, lng, radiusMeters}` field that spatially pre-filters the FTS+vector candidate pool and attaches `distanceMeters` to each result item.
  - **Panel UI**: new "Geo Search" tab with a Leaflet + OpenStreetMap map, click-to-set query center, radius slider, algorithm switch (R-tree / geohash), metadata filter composition, and result pins that open documents in the shared viewer. Adds `leaflet` as a panel dep.
  - **New files**: [services/mddbd/geo_index.go](services/mddbd/internal/geo/geo_index.go), [geo_store.go](services/mddbd/internal/geo/geo_store.go), [geo_postcodes.go](services/mddbd/internal/geo/geo_postcodes.go), [geo_hash.go](services/mddbd/internal/geo/geo_hash.go), [geohash_index.go](services/mddbd/internal/geo/geohash_index.go), [geo_handlers.go](services/mddbd/geo_handlers.go), [geo_grpc.go](services/mddbd/geo_grpc.go), [mcp_direct_client_geo.go](services/mddbd/mcp_direct_client_geo.go), [mcp_tools_geo.go](services/mddbd/mcp_tools_geo.go), + tests for each.
  - **Dependency**: `github.com/tidwall/rtree v1.10.0` (pure Go, no cgo).
  - Reserved metadata keys: `geo_lat`, `geo_lng`, `geo_hash`, `geo_postcode`, `geo_country`.
  - Out of scope (deferred to a follow-up): anti-meridian crossing bboxes, 3D/altitude, automatic postcode dataset downloads, GeoJSON ingest.
  - **GraphQL not wired up**: geo queries are *not* exposed via `/graphql` in this release. The GraphQL subsystem in this project is a pre-existing stub — every query resolver panics `not implemented` and `SimpleGraphQLAdapter` returns `"not yet implemented - use REST API"` for every method. This is independent of geosearch and will be addressed in a dedicated follow-up PR `graphql: wire up query resolvers` that implements the adapter for all queries, including geo. Until then, use REST (`/v1/geo-*`), gRPC, or MCP.

## [2.9.9] - 2026-04-11

### Security
- **Upgraded `google.golang.org/grpc` to v1.80.0** in `services/mddbd` — fixes GO-2026-4762 (authorization bypass via missing leading `/` in `:path` pseudo-header). Reached by `startGRPCServer` at [grpc_server.go:99](services/mddbd/grpc_server.go#L99).
- **Pinned Go toolchain to 1.26.2** across all modules (`services/mddbd`, `services/mddb-cli`, `tools/bench`, `test`) and `go.work`, plus matching bumps in Dockerfiles (`golang:1.26.2-alpine`) and GitHub Actions workflows (`test.yml`, `release.yml`, `govulncheck.yml`). Fixes 5 stdlib vulnerabilities flagged by `govulncheck`:
  - GO-2026-4947 — `crypto/x509` unexpected work during chain building
  - GO-2026-4946 — `crypto/x509` inefficient policy validation
  - GO-2026-4870 — `crypto/tls` unauthenticated TLS 1.3 KeyUpdate DoS
  - GO-2026-4866 — `crypto/x509` case-sensitive `excludedSubtrees` auth bypass
  - GO-2026-4865 — `html/template` JsBraceDepth XSS
- **Added `govulncheck` GitHub Actions workflow** (`.github/workflows/govulncheck.yml`) — scans all three Go modules on push/PR and nightly (06:00 UTC) with `GOWORK=off` to mirror the isolation of the Tests workflow.

### Fixed
- **Wiki table row separator rendering** ([services/mddbd/wikitext.go](services/mddbd/internal/wikitext/wikitext.go)) — `|-` row separators in wiki tables were previously unreachable: the more-generic `|` data-row branch ran first and swallowed them as empty `| |` rows. Reordered so `|-` is checked first. Surfaced by `staticcheck SA4017` during the Go 1.26.2 upgrade.
- **`TestCharsetReader_UTF8`** ([services/mddbd/wiki_import_test.go](services/mddbd/wiki_import_test.go)) — replaced an empty `if r != nil { /* comment */ }` branch with a real `t.Errorf` so UTF-8 pass-through regressions actually fail the test (`staticcheck SA9003`).
- **`swapParallelConfig`/`MinSize`/`Workers` test helpers** ([services/mddbd/internal/vector/vector_parallel_test.go](services/mddbd/internal/vector/vector_parallel_test.go)) — take `int32` directly (matching the underlying `atomic.Int32`) instead of `int`+conversion, eliminating `gosec G115` overflow warnings.

### Chore
- **License consistency sweep — BSD-3-Clause everywhere** — the canonical `LICENSE` file at the repo root declares BSD-3-Clause, but documentation, packaging metadata, and even distributed artifacts had drifted to claim MIT in several places. Audited and fixed all of them in one pass:
  - **Distributed artifacts (critical — these ship to end users)**:
    - [.github/workflows/release.yml](.github/workflows/release.yml) — RPM spec for both `mddbd` and `mddb-cli` changed from `License: MIT` to `License: BSD-3-Clause`. Affects every `.rpm` package built from a release tag.
    - [scripts/mddb_model.py](scripts/mddb_model.py) — Open WebUI module frontmatter changed from `license: MIT` to `license: BSD-3-Clause`. This file is published to the Open WebUI Community registry and imported as a RAG model by end users.
    - [services/mddb-cli/mddb-cli.1](services/mddb-cli/mddb-cli.1) — manpage copyright line changed from `Copyright (c) 2024 MDDB Project. License MIT.` to `Copyright (c) 2025-2026 Tradik Limited. License BSD-3-Clause.`. Installed by `.deb`, `.rpm`, and Homebrew packages into `/usr/share/man/`.
  - **Documentation (medium — user-visible docs)**:
    - [docs/DOCKER_HUB.md](docs/DOCKER_HUB.md) — badge URL, License section, and "MIT licensed, community driven" tagline — this file is pushed as the Docker Hub repository README.
    - [docs/DOCKER.md](docs/DOCKER.md), [docs/GRPC.md](docs/GRPC.md), [docs/PANEL.md](docs/PANEL.md), [proto/README.md](proto/README.md) — License footers.
    - [services/mddb-panel/README.md](services/mddb-panel/README.md), [services/mddb-cli/README.md](services/mddb-cli/README.md) — License sections.
  - **Package metadata (low — missing fields added)**:
    - [services/mddb-panel/package.json](services/mddb-panel/package.json), [services/mddb-chat-widget/package.json](services/mddb-chat-widget/package.json) — added `"license": "BSD-3-Clause"` (were missing the field entirely).
    - [services/mddb-chat/Cargo.toml](services/mddb-chat/Cargo.toml) — added `license = "BSD-3-Clause"` and `repository` URL (both were missing, `cargo publish` would have failed).
  - **Template cleanup**:
    - [services/mddb-panel/src/lib/markdown-templates.js](services/mddb-panel/src/lib/markdown-templates.js) — the "blog" and "readme" markdown templates offered to panel users now default to BSD-3-Clause instead of MIT, for consistency (these are placeholders users edit, but nudging the default matters).
- **Untracked committed build binaries** — removed `services/mddbd/mddb` (34 MB), `services/mddb-cli/mddb-cli`, and `tools/bench/mddb-bench` from the repo and expanded `.gitignore` so `go build` artifacts cannot slip into history again.
- **`buf breaking` CI guard** ([.github/workflows/test.yml](.github/workflows/test.yml)) — the breaking-change check now skips (with a GitHub Actions warning) when the base branch has no `buf.yaml`. Only applies to the one-shot buf-migration PR, where main's pre-migration layout with its legacy `services/mddbd/proto/mddb.proto` duplicate would otherwise break image building on the target side.

### Added
- **Wikipedia XML Dump Import** (`/v1/import-wiki`) — Stream and import MediaWiki XML dumps (including `.xml.bz2` compressed) directly into MDDB.
  - Streaming XML parser — processes multi-GB dumps without loading into memory
  - Automatic wikitext-to-Markdown conversion (headings, bold/italic, links, lists, tables, templates, references, categories)
  - Namespace filtering (default: ns=0, articles only), redirect skipping, max page limit
  - Batch processing with configurable batch size (default 500) and progress logging every 10K pages
  - Supports multipart file upload or raw octet-stream with query params
  - Metadata extraction: `wiki_id`, `wiki_title`, `wiki_ns`, `wiki_rev_id`, `wiki_timestamp`, `wiki_contributor`
  - `skipFts` option for faster bulk imports (run `/v1/fts-reindex` after)
  - New files: `wiki_import.go`, `wikitext.go`, `wikitext_test.go`, `wiki_import_test.go`
- **Database Path Configuration** — Database file location now configurable via CLI flag, YAML config, or environment variable.
  - CLI: `--db /path/to/mddb.db`, `--mode wr`
  - YAML config: `database.path`, `database.mode`
  - Env var: `MDDB_PATH`, `MDDB_MODE` (unchanged, still supported)
  - Precedence: CLI flags > env vars > config file > defaults

### Removed
- **`services/mddbd/proto/mddb.proto`** — stale duplicate of the source-of-truth `proto/mddb.proto` at the repo root. Nothing actually referenced it: Go imports the generated `mddb/proto` package (the `.pb.go` files, which remain), Docker builds already read the root `proto/mddb.proto` via `COPY proto /proto`, and `buf generate` reads from the root too. The duplicate had drifted 2KB behind source.
- **`services/mddbd/generate.sh`** — dead duplicate of `proto/generate.sh` using hardcoded relative paths to the stale copy above. Three competing code generators was two too many.

### Changed
- **Protobuf code generation now uses `buf`** — Replaces the `protoc`-based `proto/generate.sh` script as the primary code generator.
  - New files: [buf.yaml](buf.yaml) (lint rules + module config), [buf.gen.yaml](buf.gen.yaml) (pinned plugin versions)
  - Pinned plugins for reproducibility: `protocolbuffers/go:v1.36.11`, `grpc/go:v1.6.1`, `protocolbuffers/python:v31.1`, `grpc/python:v1.71.0`, `protocolbuffers/js:v3.21.4`, `grpc/node:v1.13.0`, `protocolbuffers/php:v31.1`, `grpc/php:v1.72.0`
  - Legacy `protoc`-based script preserved as `proto/generate-legacy.sh`; the main `proto/generate.sh` now wraps `buf generate` and falls back to the legacy script if `buf` is not installed.
  - `proto/generate.sh` also syncs `proto/mddb.proto` → `clients/nodejs/proto/mddb.proto` after generation — required because `@grpc/proto-loader` loads the file at runtime.
  - CI now runs `buf lint`, `buf breaking` (on PRs, against base branch), and `git diff --exit-code` after `buf generate` + nodejs sync to catch drift between `.proto` source and committed generated code.
  - Fixes the long-standing quirk documented in the repo memory where `generate.sh` placed files in the wrong directory due to `-I proto` stripping the path prefix.
  - Fixes [docs/GRPC.md](docs/GRPC.md) broken link that pointed at the now-deleted `services/mddbd/proto/mddb.proto`.
- **`services/mddbd` Docker images no longer regenerate proto** — [services/mddbd/Dockerfile](services/mddbd/Dockerfile) and [Dockerfile.dev](services/mddbd/Dockerfile.dev) used to install `protoc-gen-go@latest` + `protoc-gen-go-grpc@latest` at image build time and regenerate `.pb.go` files from scratch, **silently overriding the pinned plugin versions** from buf.gen.yaml and producing Docker images with different proto bindings than local builds.
  - Fix: Dockerfile now just copies the already-committed `services/mddbd/proto/*.pb.go` files (CI enforces these match `buf generate` output via `git diff --exit-code`).
  - Removes `protobuf` + `protobuf-dev` from Alpine apk packages and `go install protoc-gen-go*` steps — smaller image, faster build, reproducible across environments.
  - `services/mddb-chat` Dockerfile is unchanged — Rust's `tonic-build` legitimately needs `protoc` at cargo build time (no committed Rust bindings equivalent to `.pb.go`), and the `tonic-build` crate version is pinned in `Cargo.lock`.
- **`go mod tidy`** across all Go modules (`services/mddbd`, `services/mddb-cli`, `tools/bench`, `test`) — dependency lists now match actual imports after recent feature additions.
- **Go workspace for the monorepo** — [`go.work`](go.work) committed at the repo root, listing `services/mddbd`, `services/mddb-cli`, and `tools/bench`.
  - Enables cross-module refactoring, unified `go build ./...` from the repo root, and gopls "goto definition" across module boundaries.
  - `test/` module intentionally excluded (pre-existing `package main` conflicts in benchmark scripts); its `replace mddb => ../services/mddbd` in `test/go.mod` remains as a standalone fallback.
  - **CI runs with `GOWORK=off`** in both [test.yml](.github/workflows/test.yml) and [release.yml](.github/workflows/release.yml) — each module builds and tests in strict isolation so missing `require` entries (that workspace mode would hide) fail fast.
  - `.gitignore` updated: `go.work` is now committed; `go.work.sum` is ignored (not needed when every module maintains its own `go.sum`).
  - Docker builds are unaffected — `COPY services/mddbd/` never picks up the repo-root `go.work`, so containers naturally run in isolated mode.
  - See README.md "Development with Go Workspace" section for details.

### Fixed
- **Vector search RLock regression from 2.9.8** — `VectorIndex.Search` and `SearchWithFilter` held the read lock for the entire multi-millisecond parallel scoring phase, serializing every writer (`Add`/`Remove`) against searches and partially defeating the 2.5x parallel speedup under write-heavy workloads.
  - Fix: release `RLock` immediately after `snapshotMap()` copies slice headers; parallel scoring now runs lock-free on the owned snapshot.
  - Impact: concurrent `/v1/add` / auto-embedding worker throughput restored during search traffic.
- **`parallelSearchConfig` data race** — Global worker/minSize config was plain `int` fields, mutated directly by tests and read concurrently by searches — fragile if any test ever called `t.Parallel()`.
  - Fix: both fields now `atomic.Int32` with `Workers()` / `MinSize()` accessors; tests use `swapParallelConfig`/`swapParallelWorkers`/`swapParallelMinSize` helpers that atomically swap and return a restore closure.
  - Verified with `go test -race -count=10 ./services/mddbd/` — all parallel tests clean.
- **`batchCosineSim` panic on empty input** — On ARM64 the CGo wrapper indexed `&query[0]` / `&matrix[0]` / `&out[0]` without guarding against empty slices, crashing the server instead of no-oping. Added length guards.
- **`vector_parallel.go` memory model clarity** — Added comment above `partials[workerID]` write explaining why disjoint index writes are race-free per the Go memory model and `wg.Wait()` happens-before — prevents future "fix" attempts that would add unnecessary mutex.

## [2.9.8] - 2026-04-06

### Added
- **Goroutine Parallel Vector Search** — Multi-threaded scoring for Flat and IVF search paths.
  - Flat search: map snapshot + fan-out scoring across goroutines on disjoint index ranges
  - IVF search: parallel cluster probing with per-cluster goroutines
  - Auto worker count: `runtime.NumCPU()` (capped at 16), configurable via `MDDB_VECTOR_PARALLEL_WORKERS`
  - Minimum collection size threshold (default 2048) to avoid goroutine overhead on small collections, configurable via `MDDB_VECTOR_PARALLEL_MIN_SIZE`
  - Zero contention during scoring — each worker writes to its own result slice
  - Deterministic ordering with docID tiebreaker for stable results
  - **~2.5x speedup** on 50K×768 (24ms → 9.7ms), **~2.8x** on 50K×1536 (38ms → 13.5ms)
  - New file: `vector_parallel.go`, tests: `vector_parallel_test.go`
- **OPQ (Optimized Product Quantization)** — New vector index algorithm extending PQ with learned orthogonal rotation matrix.
  - Decorrelates dimensions before subspace splitting for better quantization quality (~1-3% recall improvement over standard PQ)
  - Alternating optimization: jointly learns rotation matrix + PQ codebooks (5 iterations default)
  - Rotation via Procrustes alignment with Gram-Schmidt re-orthogonalization
  - ADC search on rotated query, re-ranking with exact similarity on original vectors
  - API: `"algorithm": "opq"` in vector search requests
  - New file: `vector_opq.go`
- **Configuration documentation update** — Added 15+ missing environment variables to `docs/config.md`:
  - `MDDB_VECTOR_PARALLEL_WORKERS`, `MDDB_VECTOR_PARALLEL_MIN_SIZE` (parallel search)
  - `MDDB_TEMPORAL`, `MDDB_SPELL` (feature toggles)
  - MCP API key authentication, rate limiting, and logging settings

## [2.9.7] - 2026-04-06

### Added
- **ARM NEON/SME Vector Math Acceleration** — Hardware-accelerated similarity functions for vector search using ARM SIMD instructions.
  - **3-tier dispatch**: SME (Apple M4+, Cortex-X925+) → NEON (all ARM64) → scalar Go (x86/other)
  - Accelerated functions: `cosineSimilarity`, `dotProductSimilarity`, `euclideanSimilarity`, `euclideanDistSq`
  - **Batch cosine similarity**: Single CGo call for entire collection search (zero per-vector overhead)
  - NEON: 4-way float32 FMA via `float32x4_t` + `vfmaq_f32` intrinsics
  - SME: Scalable Vector Extension in streaming mode (`__arm_locally_streaming`) for wider SIMD on M4+
  - Runtime hardware detection: macOS (`sysctlbyname`), Linux (`getauxval`)
  - Zero allocations, zero external dependencies (~200 lines of C vendored in-tree)
  - Build tag `nosme` to force pure Go scalar on ARM64
  - Cross-platform: on amd64 compiles to identical pure Go code (no CGo required)
  - New benchmarks: `BenchmarkCosineSim{768,1024,1536,3072}`, `BenchmarkBatchCosineSim_{1K,10K,50K}_{768,1536}`
  - New files: `vector_math_scalar.go`, `vector_math_arm64.go`, `vector_math_arm64_neon.c`, `vector_math_arm64_sme.c`, `vector_math_test.go`, `vector_math_bench_test.go`

## [2.9.6] - 2026-04-05

### Added
- **Temporal Tracking** — Document lifecycle event tracking with analytics API.
  - Records `create`, `update`, and `access` events per document
  - **3 new HTTP endpoints**: `POST /v1/temporal/query` (event history for a doc), `POST /v1/temporal/hot` (top-N most accessed docs), `POST /v1/temporal/histogram` (activity histogram by day/week/month)
  - Per-collection opt-in: `trackAccess` (record GET events), `trackHot` (hot-docs leaderboard) via Collection Settings
  - **Panel**: new "Temporal Analytics" panel with activity histogram and hot-docs leaderboard
  - Async writes via buffered channel + `db.Batch()` — zero overhead on read/write path
  - Configurable via `MDDB_TEMPORAL=false` to disable globally
- **Spell Correction** — SymSpell-style spell checker for FTS queries and document content.
  - Uses Levenshtein distance with frequency-weighted ranking (no new dependencies)
  - **3 new HTTP endpoints**: `POST /v1/spell-suggest` (token suggestions with confidence), `POST /v1/spell-cleanup` (apply corrections), `GET/PUT/DELETE /v1/spell-dictionary` (custom per-collection dictionaries)
  - FTS integration: enable `spellCorrect: true` on a collection to auto-correct queries; `FTSSearchResponse` now includes `spellCorrected` field
  - **Panel**: new "Spell Checker" panel with interactive test UI and custom dictionary management
  - `SpellSuggestionBadge` shown in FTS results when query was auto-corrected
  - Configurable via `MDDB_SPELL=false` to disable globally; async dictionary loading with HTTP 503 guard
- **Memory RAG** — Conversational memory system for RAG applications. Store, retrieve, and semantically search conversation history across sessions.
  - **6 new HTTP endpoints**: `POST /v1/memory/session` (create session), `POST /v1/memory/message` (add message), `POST /v1/memory/recall` (semantic/hybrid/keyword recall), `POST /v1/memory/summarize` (session summary), `POST /v1/memory/sessions` (list sessions), `POST /v1/memory/history` (message history)
  - **6 new MCP tools**: `memory_start_session`, `memory_add_message`, `memory_recall`, `memory_summarize`, `memory_list_sessions`, `memory_session_history`
  - **3 dedicated collections**: `memory_sessions`, `memory_messages`, `memory_summaries`
  - **Hybrid recall**: Combines vector search (semantic) + FTS (keyword) with Reciprocal Rank Fusion (RRF) for optimal context retrieval
  - **Auto-embedding**: Messages are automatically embedded for semantic search when an embedding provider is configured
  - **Session TTL**: Default 30-day auto-expiry, configurable per session
  - **User/session/role filtering**: Filter recall by userId, sessionId, or message role
  - **Session summarization**: Generate and store conversation summaries with embeddings
- **20 new tests** for Memory RAG handlers and helpers

## [2.9.4] - 2026-03-26

### Added
- **MCP API Key Authentication** ([#29](https://github.com/tradik/mddb/issues/29)) — Protect MCP endpoints with API keys. Enable with `MDDB_MCP_API_KEY_ENABLED=true`, define keys in `MDDB_MCP_API_KEYS=key1:name1,key2:name2`. Supports `X-API-Key` header, `Authorization: Bearer`, and `?api_key=` query param (for SSE).
- **MCP Request Logging / Audit Trail** ([#30](https://github.com/tradik/mddb/issues/30)) — Structured JSON audit logs for all MCP requests. Enable with `MDDB_MCP_LOGGING_ENABLED=true`. Logs method, path, status, duration, client IP, API key name, session ID, and user agent.
- **MCP Rate Limiting** ([#31](https://github.com/tradik/mddb/issues/31)) — Per-client rate limiting for MCP endpoints. Enable with `MDDB_MCP_RATE_LIMIT_ENABLED=true`. Configurable via `MDDB_MCP_RATE_LIMIT_REQUESTS` (default: 100), `MDDB_MCP_RATE_LIMIT_WINDOW` (default: 60s), `MDDB_MCP_RATE_LIMIT_BURST` (default: 20), `MDDB_MCP_RATE_LIMIT_BY` (ip/api_key/session). Returns `X-RateLimit-*` headers and `Retry-After` on 429.
- **Dynamic MCP API Key Management** ([#33](https://github.com/tradik/mddb/issues/33)) — REST API for creating, listing, disabling, and deleting MCP API keys stored in BoltDB. Keys persist across restarts. Supports TTL expiry and disable-without-delete. Endpoints: `POST/GET/DELETE /v1/mcp/keys`, `POST /v1/mcp/keys/disable`. Requires admin auth. Cache with configurable TTL (`MDDB_MCP_API_KEY_CACHE_TTL`).
- **Panel: MCP API Keys tab** — New "API Keys" tab in LLM Connections for creating, viewing, and managing MCP API keys from the web panel.
- **Panel: Metadata filter scroll fix** ([#14](https://github.com/tradik/mddb/issues/14)) — Filter panel now uses `max-h-[70vh]` instead of `max-h-60` for proper scrolling with many metadata fields.

## [2.9.3] - 2026-03-25

### Added
- **MCP Protocol 2025-11-25** — Upgraded from 2024-11-05 to the latest MCP specification
- **Streamable HTTP transport** (`/mcp`) — New standard transport supporting POST (JSON-RPC), GET (SSE stream), DELETE (session termination), `MCP-Session-Id` header. Legacy SSE transport (`/sse` + `/message`) preserved for backward compatibility
- **Tool annotations** — All 52+ tools annotated with `readOnlyHint`, `destructiveHint`, `idempotentHint`, `openWorldHint` hints per MCP spec. Enables AI clients (Claude, Cursor) to auto-approve safe tools
- **Structured output schemas** — `outputSchema` on 9 key tools: `get_stats`, `search_documents`, `semantic_search`, `full_text_search`, `hybrid_search`, `vector_stats`, `get_checksum`, `classify_document`, `aggregate`
- **5 MCP Prompts** — Built-in prompt templates: `analyze-collection`, `search-help`, `summarize-collection`, `import-guide`, `rag-pipeline`
- **Completion/autocomplete** — `completion/complete` for collection names and prompt arguments (source, model, algorithm)
- **MCP Logging** — `logging/setLevel` method + `notifications/message` support with RFC 5424 severity levels (debug through emergency)
- **Notification handling** — Server accepts `notifications/initialized`, `notifications/cancelled`, `notifications/roots/list_changed` without error
- **Progress token infrastructure** — `notifications/progress` support for long-running tools (vector_reindex, ingest_documents, fts_reindex, create_backup, etc.)
- **Cursor-based pagination** — `tools/list` and `resources/list` support cursor parameter per spec
- **Per-protocol access modes** — Independent read/write control per protocol via `MDDB_API_MODE`, `MDDB_GRPC_MODE`, `MDDB_MCP_MODE`, `MDDB_HTTP3_MODE`. Each overrides the global `MDDB_MODE` for its protocol. Example: `MDDB_MCP_MODE=read` makes MCP read-only while API remains read-write.
- **`MDDB_MCP_BUILTIN_TOOLS=false`** — Disable all 54 built-in MCP tools, exposing only custom YAML tools. Useful for restricting AI agents to domain-specific tools only.
- **39 new tests** — MCP protocol (29), per-protocol mode enforcement (10) including follower/global mode scenarios

### Security
- **MCP now respects global read-only mode** — `MDDB_MODE=read` and follower replication role correctly block MCP write tools. Previously MCP DirectClient bypassed the mode check entirely.
- **globalMode propagation** — Server's access mode (including follower-forced read-only) flows through the full MCP chain: Server → MCPHandler → MCPToolServer → write guard

### Fixed
- **Custom MCP tools work in read-only/follower mode** ([#27](https://github.com/tradik/mddb/issues/27)) — Custom tools with read-only actions (`full_text_search`, `search_documents`, `semantic_search`, `fts_languages`) are now allowed in read-only mode. Previously all custom tools were incorrectly blocked because they had no entries in the annotation map.

### Changed
- Tool call errors now return `isError: true` in result content (per spec) instead of JSON-RPC error codes
- `ping` response is now an empty object `{}` per MCP spec (was `{"result":"pong"}`)
- Resource read errors use code `-32002` (resource not found) instead of generic `-32000`
- Capabilities now advertise `prompts`, `logging`, `completions`, and `listChanged: true` for tools and resources

## [2.9.2] - 2026-03-25

### Added
- **MCP-over-SSE transport** — Spec-compliant MCP transport over Server-Sent Events at `/sse` + `/message` on MCP port (9000). Enables remote MCP connections without stdio for web-based agents and remote servers.
- **Panel SSE integration** — Real-time toast notifications for document changes, auto-refresh document list, Live/Offline connection indicator with auto-reconnect and exponential backoff
- **7 new MCP-over-SSE tests** — endpoint, full message flow, session validation, error handling

### Changed
- Version bump to 2.9.2 across all files

## [2.9.1] - 2026-03-25

### Fixed
- **SSE auth enforcement** — when auth is enabled, SSE now requires JWT/API key (returns 401 without token). Previously SSE was open to unauthenticated users.
- **SSE RBAC filtering** — events are only sent to clients with `PermRead` on the collection. `readOnly` field in each event indicates if client has `PermWrite`.

### Added
- **SSE per-IP rate limiting** — max concurrent SSE connections per IP address (default: 5). Prevents resource exhaustion. Configurable via `MDDB_SSE_MAX_PER_IP`.
- **SSE on MCP port** — `/events` endpoint available on MCP HTTP server (port 9000)
- **SSE connected event** includes `mode` ("read" or "readwrite") and `user` fields

## [2.9.0] - 2026-03-24

### Added
- **Per-Collection Vector Quantization** — Each collection can now configure its own vector quantization level for both storage and in-memory search. Supported formats:
  - `float32` (default) — Full precision, no compression
  - `int8` — 4x compression with ~1% recall drop, recommended for most use cases
  - `int4` — 8x compression with ~2-3% recall drop, ideal for large collections
- **Quantized Vector Index** (`vector_index_quantized.go`) — In-memory flat index that stores and searches vectors directly in int8/int4 format without dequantization
- **Quantized storage format (v2)** — New binary serialization with version byte prefix, backward-compatible with existing float32 records
- **Auto-select quantized searcher** — Vector search automatically uses the quantized index when the collection has quantization configured
- **`quantization` field in Collection Config API** — `PUT /v1/collection-config` now accepts `quantization` field (`"float32"`, `"int8"`, `"int4"`)
- **Quantization info in vector stats** — `GET /v1/vector-stats` now shows `quantization` per collection
- **Panel: Vector Quantization selector** — Collection Settings modal now includes Vector Quantization dropdown
- **New documentation** — `docs/QUANTIZATION.md` with full guide, examples, storage savings table, and technical details
- **17 new tests** — Round-trip quantization, similarity accuracy, storage integration, compression ratio verification

- **Server-Sent Events (SSE)** — Real-time document change notifications via `GET /v1/events`. Broadcasts `doc.added`, `doc.updated`, `doc.deleted` events. Per-collection filtering via `?collection=X`. Default enabled, configurable via `MDDB_SSE_ENABLED=false`. Keep-alive heartbeat every 30s.
- **pprof profiling endpoints** — Runtime CPU/memory profiling at `/debug/pprof/` (heap, goroutine, CPU profile, trace, allocs, block, mutex). Disabled by default, enable via `MDDB_PPROF_ENABLED=true`.
- **HTTP connection pooling** — Shared `http.Transport` with keep-alive for all outbound requests (webhooks, triggers, crons, import-url). Configurable via `MDDB_HTTP_POOL_MAX_IDLE`, `MDDB_HTTP_POOL_MAX_PER_HOST`, `MDDB_HTTP_POOL_IDLE_TIMEOUT`.
- **Built-in TLS/HTTPS** — Native TLS support without reverse proxy. Configure via `MDDB_TLS_ENABLED=true`, `MDDB_TLS_CERT`, `MDDB_TLS_KEY` or YAML config. Works for HTTP API server.

### Fixed
- **quantization.go**: Add bounds validation in `dequantizeInt8`/`dequantizeInt4` — prevents panic on corrupted or truncated quantized vector data
- **vector_store.go**: Return error instead of nil vector when dequantization fails due to data length mismatch
- **lockfree_cache.go**: Fix incorrect `size` tracking when updating an existing cache key — eviction was triggered unnecessarily and size counter drifted
- **lockfree_cache.go**: Fix goroutine leak — `cleanup()` goroutine now stops via `Close()` method; called on server shutdown
- **lockfree_cache.go**: Fix misleading "FIFO eviction" comment — Go map iteration is random, not ordered
- **mvcc.go**: Fix race condition in `Delete` — replaced `Load`+`Store` with `LoadOrStore` to prevent concurrent writes from being silently lost
- **mvcc.go**: Fix memory leak in GC — uncommitted versions from abandoned transactions were never cleaned up; GC now skips only versions belonging to active transactions
- **mvcc.go**: Optimize `Commit`/`Rollback` from O(all keys) to O(affected keys) via `txnKeys` tracking map
- **vector_store.go**: Harden `CountByCollection` chunk suffix stripping with `n >= 0` guard to reduce false deduplication risk

### Changed
- **Use Cases section linked to guides** — `docs/index.html` Use Cases section now links to step-by-step guides (`uses/website-chat.md`, `uses/wordpress-analyzer.md`, `uses/youtube-transcribe.md`); added "Use Cases" nav link
- Updated docs: README, CHANGELOG, openapi.yaml, docs/index.html, man page
- `vector_store.go` — `PutQuantized`, `PutChunksQuantized`, `LoadCollectionQuantized` methods, auto-detect v1/v2 format on read
- `vector_handlers.go` — Quantization-aware reindex, auto-algorithm selection, stats enrichment

## [2.8.0] - 2026-03-15

### Added
- **Per-Collection Storage Backends** — Each collection can now use its own storage backend instead of the server-wide default. Supported backends:
  - `boltdb` (default) — Embedded BoltDB, same as before
  - `memory` — In-memory ephemeral storage, data lost on restart. Ideal for scratch/cache collections
  - `s3` — S3-compatible object storage (AWS S3, MinIO, Cloudflare R2, etc.) with configurable endpoint, bucket, region, credentials, and prefix
- **Storage backend configuration via API** — `PUT /v1/collection-config` now accepts `storageBackend` and `storageConfig` fields
- **Storage backend configuration via Panel** — Collection Settings modal now includes Storage Backend selector with S3 configuration form
- **StorageBackend interface** (`storage_backend.go`) — Pluggable storage abstraction with `BackendRegistry` for per-collection routing
- **MemoryBackend** (`storage_memory.go`) — Thread-safe in-memory document store
- **S3Backend** (`storage_s3.go`) — S3-compatible storage using `minio-go/v7`, with auto bucket creation
- **Aggregations** — New `POST /v1/aggregate` endpoint for metadata facets and date histograms
  - Facets: count distinct values per metadata key with `count` or `value` ordering
  - Histograms: group documents by `addedAt`/`updatedAt` with `day`/`week`/`month`/`year` intervals
  - Optional `filterMeta` pre-filtering (same as `/v1/search`)
  - MCP tool: `aggregate`
- **Advanced Full-Text Search Modes** — The `/v1/fts` endpoint now supports 8 search types:
  - Boolean search: `AND`, `OR`, `NOT` operators and `+`/`-` prefix notation
  - Phrase search: exact consecutive phrase matching via positional index
  - Wildcard search: `*` (any chars) and `?` (single char) pattern matching
  - Proximity search: terms within N words of each other (`"rust performance"~5`)
  - Range search: numeric/date range filtering on metadata and timestamps (`rangeMeta`)
  - Auto-detect mode: automatically selects search type from query syntax
  - New `mode` parameter: `"auto"`, `"simple"`, `"boolean"`, `"phrase"`, `"wildcard"`, `"proximity"`
  - Positional index for phrase/proximity search (new `ftsp` bucket)
  - Panel: search mode selector, proximity distance slider, syntax hints
- **Multi-Language Full-Text Search** — Language-aware stemming and stop word filtering for 18 languages (English, Polish, German, French, Spanish, Italian, Portuguese, Dutch, Russian, Swedish, Norwegian, Danish, Finnish, Hungarian, Romanian, Turkish, Arabic, Tamil). Each document's `lang` field determines the FTS pipeline. New endpoints: `GET /v1/fts-languages`, `POST /v1/fts-reindex`. New config: `MDDB_FTS_DEFAULT_LANG`. New `lang` parameter in FTS search requests.
- **Chat Service Improvements** — Anthropic Claude LLM provider, tool-use support (search, get document), improved widget UI with typing indicators and error handling
- **File Upload Enhancements** — Extended `POST /v1/upload` with support for PDF, DOCX, HTML, ODT, RTF, TeX, YAML, and plain text file formats alongside Markdown

### Changed
- Updated docs: README, openapi.yaml, docs/index.html, API.md, SEARCH.md, man page
- Updated OpenAPI spec with FTS `mode`, `distance`, and `rangeMeta` schema fields

### Fixed
- **golint** — Fixed all 190 warnings across the codebase (added doc comments to all exported types, methods, constants)
- **gosec** — Fixed all 108 security issues in non-generated code:
  - G115: Added `safeInt32()` / `safeUint16()` helpers for overflow-safe integer conversions
  - G706/G704/G703/G705/G117/G404: Added targeted `#nosec` annotations with justification comments

## [2.7.1] - 2026-03-10

### Added
- **`POST /v1/delete-batch` endpoint** — Batch delete documents via REST API (previously only available in MCP/gRPC)
- **MCP tools**: `list_revisions` and `restore_revision` added to builtin tool schemas and validation map
- **MCP endpoint list**: Added missing `ingest_documents` and `upload_file` to `/v1/endpoints` MCP tools list
- **OpenAPI spec**: Added `/v1/delete-batch` endpoint definition with full request/response schema

### Fixed
- **Panel proxy 404 fix** — `server.js` mounted proxy at `/v1` which caused Express to strip the prefix; switched to root mount with `pathFilter: '/v1/**'` ([#17](https://github.com/tradik/mddb/issues/17))
- Panel endpoint counts now correct: HTTP(78), gRPC(54), MCP(53) — previously showed HTTP(76), MCP(51)
- MCP tool count updated from 52 to 53 across README, LLM_CONNECTIONS.md, and all documentation
- API.md expanded with ~35 missing endpoint docs (delete-batch, delete-collection, hybrid-search, cross-search, find-duplicates, collection-config, webhooks, revisions, automation, auth endpoints, system endpoints)

## [2.7.0] - 2026-03-06

### Added
- **Search Stats** — All search endpoints (`/v1/fts`, `/v1/vector-search`, `/v1/hybrid-search`) now return `searchStats` object with `durationMs`, `queryTerms`, `totalTokens`, and `indexSize`. Controlled by `MDDB_SEARCH_STATS` env var (default: enabled)
- **Distance Metrics**: Configurable distance metric for vector and hybrid search (cosine, dot_product, euclidean) via `distanceMetric` parameter
- **Document Revision History** — New `POST /v1/revisions` endpoint lists all revisions of a document. New `POST /v1/revisions/restore` restores a document to a previous revision
- **Collection attributes**: Per-collection type, description, icon, color, and custom metadata (`/v1/collection-config`, `/v1/collection-configs`)
- **Cross-collection search**: Search across multiple collections using a source document's embedding or text query (`/v1/cross-search`)
- **Duplicate detection**: Find exact and similar documents within a collection using content hashes and embedding similarity (`/v1/find-duplicates`, `find_duplicates` MCP tool)
- **4 new MCP tools**: `get_collection_config`, `set_collection_config`, `list_collection_configs`, `cross_search`
- **MCP tools**: `list_revisions`, `restore_revision`
- Panel: Full-page document editor (replaces constrained modal)
- Panel: Edit button moved to document header for easier access
- Panel: Document revision history viewer with restore capability
- Panel: Search stats display (duration, tokens, query terms) in all search panels

### Fixed
- Panel: Document content now refreshes after save, so re-opening editor shows updated content

### Changed
- Version bumped to 2.7.0 across all services and documentation

## [2.6.9] - 2026-03-05

### Added
- **Partial Document Update** — `PATCH /v1/update` for updating metadata and/or content independently
  - Meta only: `{"collection":"blog","key":"p1","lang":"en","meta":{"tag":["go"]}}`
  - Content only: `{"collection":"blog","key":"p1","lang":"en","contentMd":"new content"}`
  - Both: include both fields. Clear meta: `{"meta":{}}`
  - gRPC: `UpdateDocument` RPC. MCP: `update_document` tool
- **Document Metadata Read** — `GET /v1/doc-meta` returns metadata without content (lightweight)
  - gRPC: `GetDocumentMeta` RPC. MCP: `get_document_meta` tool
- **Zero-Shot Classification** — `POST /v1/classify` classifies documents against candidate labels using embedding similarity
  - By reference: provide `collection`, `key`, `lang` (reuses existing embedding if available)
  - By raw text: provide `text` field (embeds on the fly)
  - Labels embedded in a single batch call for efficiency
  - Parameters: `topK`, `multi` (return all above threshold), `threshold`
  - gRPC: `Classify` RPC. MCP: `classify_document` tool
- Panel: `updateDocument`, `getDocumentMeta`, and `classify` client methods

## [2.6.8] - 2026-03-05

### Added
- **Metadata Tag Filtering in Search** — Select metadata tags to filter FTS, vector, and hybrid search results in the panel. Dynamically loads available tags from collection. Multi-select with AND across keys, OR within values. New `MetaFilterBar` component.
- **`GET /v1/meta-keys` Endpoint** — List unique metadata keys and values for a collection. Powers the tag filter UI in the panel.
- **`GET /v1/checksum` Endpoint** — Lightweight CRC32-based collection checksum that changes on any document add/update/delete. Enables cache invalidation without downloading all documents. Also included in `/v1/stats` response per collection.
- **FTS `filterMeta` Support** — Full-text search now accepts `filterMeta` parameter for metadata pre-filtering (already supported in vector and hybrid search).

### Changed
- Version bumped to 2.6.8 across all services and documentation

## [2.6.7] - 2026-03-05

### Added
- **PMISparse Search Algorithm** - Two-phase sparse retrieval with PMI query expansion (invented by Tradik Limited)
  - BM25 scoring for direct term matches + automatic PPMI-based query expansion from corpus co-occurrence statistics
  - Lazy per-collection training with sliding-window co-occurrence matrix, automatic invalidation on document changes
  - Fuzzy variant combining edit-distance tolerance with PMI expansion for maximum recall
  - Works standalone (`algorithm: "pmisparse"`) and as the FTS component in hybrid search
  - Configurable parameters: k1, b, alpha, expansionK, windowSize, minCount, topK
  - Expansion matches marked with `~` prefix in `matchedTerms` for transparency
  - Dedicated documentation: `docs/PMISPARSE.md`
- **Sentiment Analysis for Triggers** - Keyword-based sentiment scoring for automation triggers
  - `AnalyzeSentiment()` returns score from -1.0 (negative) to +1.0 (positive) using built-in lexicon (~100 positive, ~100 negative words)
  - Optional `sentimentEnabled` condition on triggers with configurable min/max range
  - AND/OR logic (`conditionLogic`) when combining sentiment with search conditions
  - Markdown-aware text stripping before analysis
- **Automation Execution Logs** - Track webhook execution history
  - `GET /v1/automation-logs` endpoint with cursor-based pagination
  - Filter by `ruleId` and `status` (success, error, skipped)
  - TTL-based automatic cleanup with configurable retention (`MDDB_AUTOMATION_LOGS_TTL`, default: 7d)
  - Panel Logs tab with auto-refresh toggle and status filter
- **`MDDB_AUTOMATIONS` env var** - Single toggle to enable/disable entire automation system
  - `MDDB_AUTOMATION_LOGS` - Enable/disable automation execution logging
  - `MDDB_AUTOMATION_LOGS_TTL` - Log retention period (default: 7d)
- **Webhook Template Variables** - Dynamic `{{variable}}` substitution in webhook URLs and custom headers
  - Trigger variables: `{{doc.id}}`, `{{doc.key}}`, `{{doc.lang}}`, `{{doc.meta.FIELD}}`, `{{collection}}`, `{{score}}`, `{{sentiment}}`, `{{trigger.id}}`, `{{trigger.name}}`, `{{timestamp}}`, `{{webhook.id}}`, `{{event}}`
  - Cron variables: `{{cron.id}}`, `{{cron.name}}`, `{{timestamp}}`, `{{webhook.id}}`, `{{event}}`
  - Panel: collapsible help section listing available variables in webhook form

### Changed
- Version bumped to 2.6.7 across all services and documentation

## [2.6.6] - 2026-03-04

### Added
- **Automation System** - Triggers, Crons, and Webhook Targets for automated workflows
  - **Triggers**: Fire webhooks when new documents match search criteria (FTS/vector/hybrid) above threshold
  - **Crons**: Schedule periodic trigger execution using cron expressions (`robfig/cron/v3`)
  - **Webhook Targets**: Named HTTP endpoints with custom headers and configurable methods
  - Unified storage in single `automation` BoltDB bucket with `type` field
  - HTTP API: `GET/POST /v1/automation`, `GET/PUT/DELETE /v1/automation/{id}`, `POST /v1/automation/{id}/test`
  - gRPC RPCs: `ListAutomation`, `CreateAutomation`, `UpdateAutomation`, `DeleteAutomation`, `TestAutomation`
  - MCP tools: `list_automation`, `create_automation`, `update_automation`, `delete_automation`, `test_automation`
  - Env vars: `MDDB_TRIGGERS`, `MDDB_CRONS`, `MDDB_WEBHOOKS` (all default: false)
  - Webhook payload with retry backoff (0s, 1s, 5s, 15s) and custom X-MDDB headers
- **Panel: Automation Tab** - Full automation management UI
  - Type filter tabs (All/Webhooks/Triggers/Crons) with icons (Webhook/Zap/Clock)
  - Dynamic forms per type with collection/webhook/trigger dropdowns
  - Enable/disable toggle, test button (dry run with matching docs and scores)
- **Automation Tests** - 15 unit tests covering CRUD, validation, and edge cases

### Changed
- Version bumped to 2.6.6 across all services and documentation

## [2.6.5] - 2026-03-04

### Added
- **Hybrid Search** (`/v1/hybrid-search`) - New endpoint combining BM25/BM25F keyword search with vector semantic search
  - Alpha Blending strategy: weighted linear interpolation `combined = (1-α) * BM25 + α * vector`
  - RRF (Reciprocal Rank Fusion) strategy: rank-based fusion robust to different score distributions
  - Configurable: `strategy`, `alpha`, `rrfK`, `algorithm`, `vectorAlgorithm`
  - gRPC `HybridSearch` RPC and `hybrid_search` MCP tool
- **In-Graph FTS Filtering** - `filterMeta` parameter on full-text search endpoint
  - Pre-filters candidate documents by metadata before BM25 scoring
  - Supports OR within key, AND across keys
  - Added `filter_meta` field to FTS proto message
- **Panel: Hybrid Search Mode** - New search mode with strategy/alpha/algorithm controls
- **Panel: Command Modal** - Copy-ready API examples in curl, PHP, Python, and JavaScript for all search operations
- **Panel: System Info Default** - Default to System Information view after login

### Fixed
- Stale gRPC/MCP entries in endpoint documentation (removed non-existent `Delete`/`DeleteCollection` gRPC methods)

## [2.6.4] - 2026-03-04

### Added
- **BM25F Field-Weighted Search** - New full-text search algorithm
  - Weights matches in different document fields (title, tags, body) independently
  - Default weights: meta.title=3.0, meta.tags=2.0, meta.category=2.0, meta.description=1.5, content=1.0
  - Custom per-query field weights via `fieldWeights` parameter
  - Supports fuzzy matching with field weights
  - Field-level inverted index stored in dedicated BoltDB buckets
  - Algorithm option: `"bm25f"` in FTS API
- **Panel BM25F UI** - Field weights configuration panel with collapsible field weight editor, custom field support
- **Optimized Docker Pipeline** - Pre-built Go binaries instead of compiling in Docker
- **Scalar Quantization (SQ)** - New vector search algorithm
  - Quantizes float32 vectors to uint8 (0-255) using per-dimension min/max scaling
  - ADC-style search with precomputed distance tables + exact cosine re-ranking
  - ~75% memory reduction vs flat index
  - Algorithm option: `"sq"` in vector search API
- **Binary Quantization (BQ)** - New vector search algorithm
  - Reduces each float32 to 1 bit (sign bit), packed into uint64 words
  - Hamming distance for ultra-fast coarse ranking via `math/bits.OnesCount64`
  - Re-ranks top candidates with exact cosine similarity
  - ~97% memory reduction vs flat index
  - Algorithm option: `"bq"` in vector search API
- **Porter Stemming** for Full-Text Search
  - Pure Go Porter Stemmer implementation (no external deps)
  - Stems indexed terms and query terms for better recall
  - Configurable: `MDDB_FTS_STEMMING` (default: true)
  - Per-query disable via `disableStem` request field
- **Synonym Support** for Full-Text Search
  - Per-collection synonym dictionaries stored in BoltDB
  - HTTP endpoints: `POST/GET/DELETE /v1/synonyms`
  - Built-in default synonym groups (10 English groups)
  - Bidirectional query-time expansion
  - Configurable: `MDDB_FTS_SYNONYMS` (default: true)
  - Per-query disable via `disableSynonyms` request field
- **Compression Configuration**
  - `MDDB_COMPRESSION_ENABLED` - enable/disable adaptive compression
  - `MDDB_COMPRESSION_SMALL_THRESHOLD` - Snappy threshold (default: 1024)
  - `MDDB_COMPRESSION_MEDIUM_THRESHOLD` - Zstd threshold (default: 10240)
- **Extended Configuration**
  - New config sections: `fts`, `compression`, `vector` in YAML config file
  - All new features configurable via env vars, YAML, or CLI flags
  - FTS response includes `stemmingActive` and `synonymsActive` status

### Changed
- Panel VectorSearchPanel: added SQ and BQ to algorithm dropdown
- Panel FTSSearchPanel: added stemming/synonyms toggles
- Panel mddb-client: added synonym CRUD methods
- Version bumped to 2.6.4

## [2.6.2] - 2026-03-04

### Added
- **Embedding Chunking** - Auto-split long documents into chunks before embedding
  - Paragraph-based splitting with sentence and hard-split fallbacks
  - Multi-key chunk storage: `vec|collection|docID#0`, `vec|collection|docID#1`, etc.
  - Chunk deduplication in vector search: best-chunk-score per document
  - Oversampling (topK * 3) for accurate top-K after deduplication
  - Configurable via `MDDB_EMBEDDING_CHUNK_SIZE` (default 1500) and `MDDB_EMBEDDING_CHUNK_ENABLED` (default true)
  - Backward-compatible with existing non-chunked embeddings
  - Chunk stats in `/v1/vector-stats` and `/v1/vector-reindex` responses
- **Panel Mode** - `MDDB_PANEL_MODE` environment variable
  - `internal` (default): CORS enabled, browser accesses API directly
  - `external`: CORS disabled, panel reverse-proxies all `/v1/*` requests
  - Express production server (`server.js`) with `http-proxy-middleware`
  - Panel always uses relative `/v1` URLs (works in both modes)

### Changed
- Panel Dockerfile uses Express server instead of Vite preview for production
- Panel `mddb-client.js` simplified to always use relative `/v1` API base
- Vector search handlers (HTTP, gRPC, MCP) use oversampling + chunk deduplication
- All 4 vector searchers (flat, HNSW, IVF, PQ) handle chunk keys in filter matching

## [2.3.3] - 2026-02-28

### Added
- **Custom MCP Tools** - YAML-defined website-specific AI tools for mddb-mcp
  - Define custom tools in `config.yaml` under `custom_tools:` key
  - 3 supported actions: `semantic_search`, `search_documents`, `full_text_search`
  - Preconfigured defaults merged with user arguments at runtime
  - Custom tools appear alongside 23 built-in tools in `tools/list`
  - Startup validation: name conflicts, valid actions, valid param types
  - Works on both transports: stdio (Claude Desktop) and HTTP
  - Deduplicated tool definitions (~420 lines removed, shared `builtinTools()`)
  - Dedicated documentation: `docs/CUSTOM-TOOLS.md`

## [2.3.2] - 2026-02-28

### Added
- **Telemetry** - Prometheus-compatible `/metrics` endpoint
  - HTTP request counters with method, path, and status labels
  - Request duration histograms (12 buckets from 1ms to 10s)
  - Database metrics: file size, documents, revisions, meta indices per collection
  - Vector search metrics: embeddings count, index readiness, queue size
  - Webhook and schema counts
  - Go runtime: goroutines, memory stats, GC metrics
  - Zero external dependencies (pure Go text exposition format)
  - DB stats cached for 15s to minimize scan overhead
  - Configurable via `MDDB_METRICS` env var (enabled by default)
  - Dedicated documentation: `docs/TELEMETRY.md` with Grafana queries and alerting rules

## [2.3.1] - 2026-02-28

### Added
- **Schema Validation** - JSON Schema validation for document metadata
  - Per-collection schemas (opt-in, disabled by default)
  - HTTP endpoints: `/v1/schema/set`, `/v1/schema/get`, `/v1/schema/delete`, `/v1/schema/list`, `/v1/validate`
  - gRPC RPCs: `SetSchema`, `GetSchema`, `DeleteSchema`, `ListSchemas`, `ValidateDocument`
  - Supported rules: `required`, `properties` (types), `enum`, `pattern`, `minItems`/`maxItems`
  - Automatic validation on document add/update when schema is set
  - CLI commands: `schema set/get/delete/list`, `validate`
  - MCP tools: `set_schema`, `get_schema`, `delete_schema`, `list_schemas`, `validate_document`
  - PHP and Python extension support
  - Dedicated documentation: `docs/SCHEMA-VALIDATION.md`
- **SECURITY.md** - Security policy and vulnerability reporting process
- **CONTRIBUTING.md** - Contribution guidelines with setup instructions

## [2.1.0] - 2025-01-09

### Added
- **Health check endpoints** - `/health` and `/v1/health` for monitoring
  - Simple JSON response with status and mode
  - Database connectivity verification
  - HTTP 200 for healthy, 503 for unhealthy
- **OpenAPI/Swagger documentation** - Complete API specification
  - OpenAPI 3.0.3 specification in `docs/openapi.yaml`
  - Interactive Swagger UI in `docs/swagger.html`
  - Machine-readable API documentation
  - Try-it-out functionality for all endpoints
- **Health check documentation** - Comprehensive guide in `docs/HEALTHCHECK.md`
  - Docker and Docker Compose examples
  - Kubernetes liveness and readiness probes
  - Load balancer configuration (Nginx, HAProxy, Traefik)
  - Manual health check methods (curl, wget, httpie)
  - Monitoring integration examples
  - Troubleshooting guide

### Changed
- Updated Docker health checks to use `/health` endpoint
- Updated docker-compose.yml with proper health check configuration
- Updated Dockerfile with health check using wget
- Simplified performance claims in documentation (more pragmatic, less boastful)
- Removed Polish documentation files (English only)
- Fixed license badge and references (BSD-3-Clause)

## [2.0.3] - 2025-11-07

### Added
- **Document deletion functionality** - Delete documents with confirmation dialog
  - Delete button in document list items
  - Delete button in document viewer header
  - Confirmation modal with document details
  - Automatic list refresh after deletion
- **Error handling improvements** - Better error boundaries and fallbacks
  - ReactMarkdown error boundary with raw content fallback
  - Progressive document loading (immediate display + background fetch)
  - User-friendly error messages with recovery options
- **Docker image for mddb-panel** - Complete containerization
  - Multi-stage Docker build for production
  - Development Docker configuration
  - Docker Compose integration
  - Makefile targets for panel Docker operations

### Fixed
- **Blank document viewer issue** - Documents now display immediately with content
- **Document content loading** - Fixed API integration for full document fetching
- **ReactMarkdown compatibility** - Removed deprecated className prop
- **Content overflow issues** - Fixed margin and layout problems in document viewer
- **UI responsiveness** - Better loading states and user feedback
- **golangci-lint errors** - Fixed unchecked error returns in JSON encoding

### Improved
- **Document viewer layout** - Better container constraints and overflow handling
- **User experience** - Immediate feedback when clicking documents
- **Error recovery** - Users can always access document content in some form
- **Development workflow** - Added panel to development Docker setup
- **Web Admin Panel (mddb-panel)** - Modern React-based admin interface
  - Server statistics dashboard
  - Collection browser with document count
  - Document list with metadata preview
  - Document viewer with full content and metadata
  - **Document editor** - Edit markdown content and metadata
  - **New document creation** - Create documents directly from UI
  - **Markdown editor with live preview** - Split view with real-time rendering
  - **Markdown toolbar** - Quick formatting buttons (bold, italic, headings, lists, etc.)
  - **Syntax highlighting** - Code blocks with language-specific highlighting
  - **Markdown templates** - Pre-built templates (blog, docs, README, API, changelog)
  - Advanced filtering by metadata fields
  - Sort by date, key, or custom fields
  - Copy document content to clipboard
  - Modern UI with TailwindCSS and Lucide icons
  - Built with React 19, Vite 6, and Zustand 5
  - Docker support with multi-stage builds
  - Proxy configuration for API requests
- Bulk import script for loading markdown files from folders
- `load-md-folder.sh` script with features:
  - Automatic key generation from filenames
  - YAML frontmatter metadata extraction
  - Recursive folder scanning
  - Progress tracking with statistics
  - Dry run mode for preview
  - Custom metadata support
  - Multi-language support
- Makefile targets for folder import:
  - `import-folder` - Import markdown files
  - `import-folder-dry` - Preview import without executing
  - `import-folder-recursive` - Import recursively
- Makefile targets for panel:
  - `panel-install` - Install panel dependencies
  - `panel-dev` - Run panel in development mode
  - `panel-build` - Build panel for production
  - `panel-preview` - Preview production build
- Comprehensive bulk import documentation (BULK-IMPORT.md)
- README section for bulk import usage
- README section for web admin panel
- Docker Compose configuration for panel service

## [2.0.2] - 2025-11-07

### Changed
- Updated quic-go to v0.55.0 (HTTP/3 improvements)
- Updated Alpine base image to 3.22 (security updates)
- Updated Go dependencies (crypto, net, sys, mod, text, tools)
- Disabled automatic workflow triggers (manual only)
- Removed Docker buildcache (not needed for users)
- Removed dev Docker images (production only)

### Fixed
- Docker build context issues
- Docker Hub description update (now manual)

## [2.0.1] - 2025-11-07

### Fixed
- Fixed all golangci-lint issues (18 total)
  - errcheck: Added error checking for binary.Write, file.Close, res.Body.Close
  - staticcheck: Removed redundant nil check, optimized fmt usage, fixed pointer usage
  - unused: Removed unused struct fields (mu, workerPool, current)
- Fixed proto definitions for UpdateDocument, DeleteDocument, and batch responses
- Added missing SaveRevision and NotFound fields to proto messages

### Added
- Docker Hub integration with automated builds
- Multi-platform Docker images (AMD64 + ARM64)
- Comprehensive Docker Hub documentation
- GitHub Actions workflow for Docker builds and pushes
- Docker Compose configuration for production deployment

### Changed
- Updated golangci-lint to v2.6.1 with Go 1.26 support
- Improved error handling across codebase
- Optimized buffer pool usage to avoid allocations

## [2.0.0] - 2025-11-07

### Major Performance Release

**Significant performance improvements through multiple optimization strategies**

#### Performance Enhancements
- Protobuf serialization for smaller payloads
- BoltDB tuning (NoFreelistSync, FreelistMapType, optimized mmap)
- Conditional metadata reindexing
- Batch processing with single transactions
- Parallel processing with worker pools
- Connection pooling for gRPC
- Bucket caching
- Optional revision history
- Single transaction search
- Lazy indexing with async queue
- Read-through document cache
- Batch delete and update operations

#### Advanced Features (Extreme Mode)
Enable with `MDDB_EXTREME=true` environment variable:
- Write-Ahead Log (WAL) with periodic sync
- Lock-free cache with 16 shards
- MVCC snapshot isolation
- Bloom filters for fast lookups
- Delta encoding for smaller revisions
- Adaptive compression (Snappy/Zstd)
- HTTP/3 + QUIC support
- Adaptive indexing
- Async I/O operations
- Zero-copy I/O
- Vectorized operations (SIMD)
- Distributed sharding

### Benchmark Results

Tested with 3000 documents:
- MDDB (Batch API): 29,810 docs/s, 34µs avg latency
- MongoDB: 5,176 docs/s, 192µs avg latency
- PostgreSQL: 4,324 docs/s, 231µs avg latency
- MySQL: 1,214 docs/s, 822µs avg latency
- CouchDB: 312 docs/s, 3,185µs avg latency

### Added
- HTTP/3 server on port 11443 (Extreme Mode)
- Comprehensive performance benchmarking suite
- Comparison tests with MongoDB, PostgreSQL, MySQL, CouchDB

## [1.0.0] - Initial Release

### Added
- Initial release of MDDB
- RESTful API for markdown document management
- **gRPC API** - High-performance binary protocol (70% smaller payload than JSON)
- **Dual protocol support** - HTTP (port 11023) and gRPC (port 11024) run simultaneously
- **Docker images** - Optimized Alpine Linux images (~15 MB)
- **Docker Compose** - Production and development configurations
- **Shared Protobuf** - Monorepo structure with centralized proto definitions
- **Multi-language clients** - Generated code for Go, Python, Node.js, PHP
- BoltDB-based storage engine
- Document versioning and revision history
- Metadata indexing and search
- Multi-language support
- Template variable substitution
- Export functionality (NDJSON and ZIP formats)
- Backup and restore capabilities
- Revision truncation for database maintenance
- Access mode control (read, write, read-write)
- **Statistics endpoint** - `/v1/stats` for server and database monitoring
- **Command-line client (mddb-cli)** - Full-featured CLI similar to mysql-client
- **Unix man page** - Complete manual page for CLI
- Comprehensive documentation
- Makefile with development and build targets
- Systemd service configuration

### Features

#### Core Functionality
- Add/update markdown documents with metadata
- Retrieve documents by key and language
- Search with metadata filtering
- Sort by addedAt, updatedAt, or key
- Pagination support
- Template variable substitution (%%var%% syntax)

#### Storage
- BoltDB embedded database
- Automatic metadata indexing
- Revision history tracking
- Efficient prefix-based indices
- ACID transactions

#### API Endpoints
- `POST /v1/add` - Add or update documents
- `POST /v1/get` - Retrieve documents
- `POST /v1/search` - Search with filters
- `POST /v1/export` - Export as NDJSON or ZIP
- `GET /v1/backup` - Create backup
- `POST /v1/restore` - Restore from backup
- `POST /v1/truncate` - Truncate revision history
- `GET /v1/stats` - Server and database statistics

#### Developer Experience
- Comprehensive Makefile with colored output
- Hot reload support with Air
- Cross-platform builds (Linux, Windows, macOS)
- Test coverage reporting
- Code formatting and linting targets
- Development and production modes

#### Command-Line Client
- `mddb-cli` - Full-featured CLI client
- Unix-style commands (add, get, search, export, backup, restore, truncate, stats)
- Man page documentation (`man mddb-cli`)
- JSON and human-readable output formats
- Pipe-friendly content-only mode
- Metadata filtering and search
- Template variable support
- Batch operation support
- Server statistics display

#### Documentation
- Quick start guide
- Complete API documentation
- Usage examples with multiple languages
- Architecture overview with diagrams
- Production deployment guide
- Docker and systemd configurations

### Technical Details
- Go 1.26+ required
- BoltDB for storage
- HTTP/JSON API
- Single binary deployment
- No external dependencies

## [0.1.0] - 2024-11-06

### Added
- Initial project structure
- Basic MDDB server implementation
- Core API endpoints
- Documentation suite
- Build system with Makefile
- Docker support

---

## Release Notes

### Version 0.1.0 (Initial Release)

This is the first release of MDDB - a lightweight markdown database with a RESTful API.

**Key Features:**
- Store and manage markdown documents with metadata
- Full revision history
- Fast metadata-based search
- Multi-language support
- Export capabilities
- Easy backup and restore

**Getting Started:**
```bash
make build
make run
```

See the [Quick Start Guide](docs/QUICKSTART.md) for detailed instructions.

**Requirements:**
- Go 1.26 or later
- 512 MB RAM minimum
- Linux, macOS, or Windows

**Known Limitations:**
- Single-writer (BoltDB limitation)
- No built-in authentication
- No full-text search (planned for future release)

**Future Plans:**
- Full-text search integration
- Built-in authentication
- GraphQL API
- Replication support
- Plugin system

---

## Contributing

When contributing, please:
1. Update this CHANGELOG with your changes
2. Follow [Keep a Changelog](https://keepachangelog.com/) format
3. Add entries under `[Unreleased]` section
4. Use these categories: Added, Changed, Deprecated, Removed, Fixed, Security

## Links

- [Repository](https://github.com/tradik/mddb)
- [Documentation](docs/)
- [Issues](https://github.com/tradik/mddb/issues)
