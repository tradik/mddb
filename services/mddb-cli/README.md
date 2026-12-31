# mddb-cli - MDDB Command-Line Client

A command-line client for MDDB (Markdown Database), with an interface similar to `mysql-client` for managing markdown documents.

> Built on the shared Go SDK [`clients/go/mddb`](../../clients/go/mddb/) (`github.com/tradik/mddb/clients/go/mddb/v2`), which you can use in your own Go programs.

## Installation

### Build from Source

```bash
# From project root: builds services/mddbd/mddbd and services/mddb-cli/mddb-cli
make build
```

`make build` stamps the release version and the commit into the binary, so
`mddb-cli --version` says which source it came from:

```text
mddb-cli version 2.19.14 (commit c87c340b9f0d)        # make build
mddb-cli version 2.19.14 (commit c87c340b9f0d-dirty)  # ... with uncommitted changes
mddb-cli version dev (commit c87c340b9f0d)            # plain go build in a checkout
mddb-cli version dev                                  # nothing recorded (no git, -buildvcs=false)
```

The version is always the first word after `version`; the commit, when known,
follows in parentheses. A plain `go build` inside the git checkout takes the
commit from the VCS stamp Go records; `-dirty` means the tree had local changes.
Self-update treats a `dev` build as a development build and leaves it alone.

### Docker

The image is built from the repository root, because the CLI uses the Go
client from `clients/go/mddb`:

```bash
docker build -f services/mddb-cli/Dockerfile -t mddb-cli .
# The build context has no .git; name the source explicitly, or --version says "dev":
docker build -f services/mddb-cli/Dockerfile -t mddb-cli \
  --build-arg MDDB_VERSION="$(make -s version | sed -n 's/^MDDB Version: //p')" \
  --build-arg MDDB_COMMIT="$(git describe --always --dirty --abbrev=12 --exclude='*')" .
docker run --rm -e MDDB_SERVER=http://host.docker.internal:11023 mddb-cli stats
```

### Manual Installation

```bash
cd services/mddb-cli
go mod tidy
go build -o mddb-cli .
sudo cp mddb-cli /usr/local/bin/
sudo cp mddb-cli.1 /usr/local/share/man/man1/
```

## Quick Start

```bash
# Index this repository (or any directory) in one command
mddb-cli autoindex .

# Add a document
echo "# Hello World" | mddb-cli add blog hello en_US

# Get a document
mddb-cli get blog hello en_US

# Search documents
mddb-cli search blog

# Create backup
mddb-cli backup
```

## Usage

### Global Options

```bash
-s, --server URL     MDDB server URL (default: http://localhost:11023)
-j, --json           Output raw JSON
-v, --verbose        Verbose output
-h, --help           Show help
--version            Show version and, when known, the commit it was built from
```

### Commands

#### reference - Index other projects' code to learn from

```bash
mddb-cli reference add github.com/etcd-io/bbolt [--ref v1.4.0] [--name bbolt]
mddb-cli reference list
mddb-cli reference update [name]
mddb-cli reference remove <name>
mddb-cli reference search "how are freelist pages released"
```

Shallow-clones into the user cache directory (`MDDB_REFERENCES_DIR` overrides
it), indexes the clone into `ref-<owner>-<repo>` marked `code.role:
reference`, with the licence and source on every document. See
[docs/REFERENCE-CODING.md](../../docs/REFERENCE-CODING.md).

#### eval - Measure retrieval quality

```bash
mddb-cli eval <collection> [--queries file.json] [--config fts/bm25]... [--k 10] [--fail-below recall@10=0.8,ndcg=0.6]
```

Runs the collection's evaluation set, or the queries in `--queries`, under
each `--config` (`fts/<algorithm>`, `vector[/<index>]`, `hybrid`, optionally
with BM25 parameters: `fts/bm25:k1=2:b=0.75`). It prints
recall@k, nDCG@k, MRR, latency and tokens for each. With `--fail-below` it
exits non-zero when any configuration scores under a threshold, which makes
it a CI gate. See
[docs/SEARCH.md](../../docs/SEARCH.md#measuring-instead-of-guessing).

#### gain - What retrieval saved

```bash
mddb-cli gain [--window 30d]
```

Prints, for the whole server, the searches by type and algorithm, the
tokens returned, and the tokens saved by passages and chunks compared with
whole documents. Token counts are estimates. The definitions are in
[docs/TELEMETRY.md](../../docs/TELEMETRY.md#retrieval-gain).

#### alias, reindex-swap - Stable names for collections

```bash
mddb-cli alias set docs docs-v1        # create or move
mddb-cli alias list
mddb-cli alias delete docs             # the collection stays
mddb-cli reindex-swap docs --into docs-v2 [--timeout 30m]
```

`reindex-swap` copies every document of the collection `docs` points at into
`docs-v2`. Give `docs-v2` its new configuration first, such as an embedding
model or chunking; without one, the old configuration is copied. It waits
until `docs-v2` is indexed, then moves the alias. The old collection is
kept, so you can roll back with `alias set`.

#### corpus - Packs of collections to install elsewhere

```bash
mddb-cli corpus build k8s-docs --license CC-BY-4.0 --version 1.31 \
  --source CC-BY-4.0=https://github.com/kubernetes/website@release-1.31
mddb-cli corpus build --name handbook -c policies -c faq=CC-BY-4.0 --license MIT
mddb-cli corpus install ./k8s-docs-1.31.mddbpack [--sha256 <sum>]
mddb-cli corpus list
mddb-cli corpus remove k8s-docs
```

A pack is a snapshot of one collection or several, installed read-only on
another server without re-embedding or reindexing. `build` refuses without
`--license`. With `-c` for each collection a pack holds several: it needs a
`--name`, a collection may carry its own licence (`-c NAME=LICENSE`), and each
installs under its own name; `remove` takes the pack's name and removes all of
them. See [docs/CORPUS-PACKS.md](../../docs/CORPUS-PACKS.md).

#### dicom - Import CT and X-ray studies, find organs and measure them

```bash
mddb-cli dicom import ./study -c imaging
mddb-cli dicom import study.zip -c imaging --subject SUBJ-001 --body-part CHEST
mddb-cli dicom segment dicom/2.25.1001/2.25.2001 -c imaging --organ leftKidney
mddb-cli dicom segmenter run dicom/2.25.1001/2.25.2001 -c imaging
mddb-cli dicom current dicom/2.25.1001/2.25.2001/masks/left-kidney -c imaging
mddb-cli dicom review dicom/2.25.1001/2.25.2001/masks/left-kidney -c imaging
mddb-cli dicom report dicom/2.25.1001 -c imaging --deidentify
mddb-cli dicom events add -c imaging --subject SUBJ-001 --date 2023-05-12 --kind shockWave --side left
mddb-cli dicom facts set -c imaging --subject SUBJ-001 patientHeightM=1.65@2024-05-01 spleenRemoved=yes@2015
mddb-cli dicom results add -c imaging --subject SUBJ-001 --date 2024-05-02 --examination blood --item "creatinine=95.5 µmol/L,60..90,high"
mddb-cli dicom history -c imaging --subject SUBJ-001
mddb-cli dicom card -c imaging --subject SUBJ-001
mddb-cli dicom hypotheses dicom/2.25.1003/2.25.2003/masks/left-kidney -c imaging --subject SUBJ-001 --at 40,210,310
mddb-cli dicom spine dicom/2.25.1001/2.25.2001 -c imaging
mddb-cli dicom aorta dicom/2.25.1001/2.25.2001 -c imaging
mddb-cli dicom body-compare dicom/2.25.1001/2.25.2001 dicom/2.25.1002/2.25.2002 -c imaging
mddb-cli dicom wall dicom/2.25.1001/2.25.2001 -c imaging
mddb-cli dicom bowel dicom/2.25.1001/2.25.2001 -c imaging
mddb-cli dicom vessels dicom/2.25.1001/2.25.2001 -c imaging
mddb-cli dicom appendix dicom/2.25.1001/2.25.2001 -c imaging
mddb-cli dicom entheses dicom/2.25.1001/2.25.2001 -c imaging
mddb-cli dicom references list
```

`dicom import` imports a directory, a ZIP or a single file in DICOM format. The server needs
the `dicom` module switched on, and authentication. `--subject` names the
person all files belong to; without it the server derives the subject ID from
the patient ID, for which it needs `MDDB_DICOM_PSEUDONYM_KEY`. Files without
the DICOM marker are skipped, symbolic links are not followed, and file names
are not sent. The exit code is 1 when a series failed or is incomplete, when
the server refused files, or when nothing was stored.

A large directory is sent in several requests. When the server is busy
(`503`), the command waits as long as the server asks and sends the request
again, at most 6 times. When a request fails for another reason, such as a rate
limit (`429`), or the server stays busy, the command prints what was stored so
far and stops.
Run it again: it sends every file once more, and files that are already stored
are replaced.

`dicom organs` has the server look for every organ it can find in a CT of the
abdomen, store a mask of each, and print for every organ whether it was found and,
if not, why. `--organs pancreas,spleen` looks for some of them only. Organs that have a
mask keep it unless you add `--replace`.

`dicom segment --organ` does it for one organ. The names are `liver`, `spleen`,
`leftKidney`, `rightKidney`, `gallbladder`, `stomach`, `pancreas` (its body and tail),
`urinaryBladder`, `leftPsoas`, `rightPsoas`, `leftLung`, `rightLung`, `leftRibs`,
`rightRibs`, `leftHipBone`, `rightHipBone`, `sacrum`, `leftFemoralHead` and
`rightFemoralHead`.
With `--focus MASK --at SLICE,ROW,COLUMN` it stores a dense focus that a review
listed. `--name` sets the last part of the key of the mask. The first argument
is the key of the series, which the timeline lists. `--prefer segmenter` takes the
outline of the organ that a segmentation model made, when there is one.

`dicom segmenter run` sends a series, or with the key of a study each CT series of
it, to the segmentation model the operator connected to the server, waits, and
prints the masks it stored. `--no-wait` prints the id of the job and returns;
`dicom segmenter status ID` and `dicom segmenter cancel ID` take it. A scan of the
head is sent only with `--allow-recognizable`. `dicom segmenter info` shows the
model, the structures it knows and the jobs. `dicom current MASK` chooses which
outline of an organ reports use when there are several.

`dicom review` takes the key of a mask and prints the volume on each date, the
parts of another density, dense foci with a suggestion, the density of a liver, and
the thickness and density of a pancreas. For the dense foci of a kidney it adds stone measurements with published
success rates; `--stone-options` takes other marks and models as a JSON object, such as
`'{"sizeMarksMm": [5, 15], "models": []}'`. `--reference MASK` names the mask of another date, in whose axes `--json`
output then gives the places too, and `--novelty` adds regions unlike the rest of
the organ. The list is for a clinician to review and is not a diagnosis.

`dicom report` takes the key of a study and prints everything measured about it:
the organs that have a mask, the findings with the decisions about them, and the
changes since earlier dates, each number with its error. It is text, or with
`--json` the JSON of the API. `--deidentify` leaves out keys, the subject and
dates, and `--reference-collection` names a collection with studies of other
subjects to compare the organs with. The analyses of a whole series are in the
report where they were made; `--measure-missing` makes them first at every
date up to this one, which takes up to 5 minutes. The report is not a diagnosis.

`dicom events add` enters a treatment, a laboratory value or another event for a
subject. `--date` is a day, a month (`2023-05`) or a year, and `--help` lists the
kinds. `dicom events list` prints the events with their keys, with `--versions` the
earlier versions too, and `dicom events remove KEY` deletes one.

`--kind note` with `--study` or `--event` notes something about a study or an event.

`dicom results add` enters the result of another examination, with one `--item` for each
value, as `NAME=VALUE UNIT,LOW..HIGH,FLAG`, or the `--conclusion` of a report. The range
and the flag are those printed on the result and can be left out. `dicom results list`
and `dicom results remove KEY` work as for events.

`dicom attachments add EVENT FILE` adds a PDF, a PNG, a JPEG or a text file to an event or
a result, `dicom attachments get KEY -o FILE` downloads one to a new file, and `dicom
attachments remove KEY` deletes it. `dicom events list` prints the keys of the files.

`dicom card` prints everything known about a subject sorted by what it is about: facts,
studies with their measurements and notes, events, and results with their values over
time. `--deidentify` leaves out keys, the subject, dates, typed text and user names.

`dicom facts set` states facts about a patient that a report uses, as `FACT=VALUE`, with
`@YYYY-MM-DD` after a height, a weight or a waist and `@YYYY` after an operation or a
diagnosis; `--help` lists the facts. `dicom facts show` prints them with their source
and key, and with `--needed` the missing ones and the values of a report that need them.
`dicom facts delete KEY` deletes an entered one.

`dicom history` prints the studies, events, decisions and stored calculations of a
subject by date, then each organ and each finding over the studies. `notAnalysed`
means that nothing was measured yet. `--deidentify` leaves out keys, the subject,
dates, notes and user names.

`dicom hypotheses` compares the explanations for a dense focus that is seen again
after a treatment. It takes the key of the mask of the organ with `--at
SLICE,ROW,COLUMN`, or the key of the stored mask of the focus. Lines that start with
`missing` name the inputs the clinician has to give. Give each as a fraction of 1
with `--set FACTOR=VALUE` or `--set FACTOR=LOW..HIGH`. `--store` stores the
calculation. The result is for a clinician to assess and is not a diagnosis.

`dicom spine`, `dicom aorta` and `dicom body` take the key of a CT series and
print what the server measured in it: the vertebrae and disc spaces, the
diameters and the calcium of the aorta, or the size, fat and muscles of the
trunk. Lines that start with `to review` name places for a clinician to look at.
`--store-masks` stores the structures as masks of the series, and `--options`
takes the options of the API as a JSON object. `dicom spine-compare`,
`dicom aorta-compare` and `dicom body-compare` take two series of one subject,
the earlier one first, and print what changed. Run `dicom spine` before
`dicom body`: it gives the level, and a comparison needs it for both series.

`dicom wall`, `dicom bowel` and `dicom vessels` work the same way and measure the
spine themselves. `dicom wall` lists places in the abdominal wall and prints where the
rectus muscles are farthest apart. A part of the midline above `midlineReferenceMm` by
more than the measurement error is one of the places. `dicom bowel` begins with how much of the bowel was
followed, and `dicom vessels` with the phase of the contrast agent, without which there
are no branches. `dicom wall-compare`, `bowel-compare` and `vessels-compare` take two
series of one subject. An empty list does not mean that nothing is there.

`dicom appendix` looks for the appendix and begins with how sure the answer is; without
contrast agent it stays uncertain. `dicom entheses` looks for calcium at the attachments
of tendons around the pelvis and prints which of them the scan does not show. It says
nothing about tears or inflammation, which CT does not show. `dicom appendix-compare` and
`entheses-compare` take two series of one subject. None of them stores masks.

`dicom review`, `report`, `spine`, `aorta` and `body` print published reference values
beside the measurements. `--references none` leaves them out, and `--references ID,ID`
keeps some. `dicom references list` prints the table with the ids and the citations.

Characters that a terminal cannot print are shown as U+FFFD, and in `--json`
output as `\u` escapes. See [docs/DICOM.md](../../docs/DICOM.md).

#### autoindex - Index a directory or repository

```bash
mddb-cli autoindex [path] [-c collection] [--lang en] [--include glob]... [--exclude glob]...
                   [--max-file-size bytes] [--profile fast] [--images] [--no-frontmatter]
                   [--prune] [--dry-run]
                   [--semantic[=go,python,php,c,cpp,rust]] [--semantic-timeout 20m]
                   [--semantic-concurrency 4] [--semantic-memory-mb N]
                   [--compile-commands build/]
                   [--changed-since REF] [--watch [--interval 2s]]
mddb-cli autoindex hook install|uninstall|status [path] [--events post-commit,...] [-- autoindex flags]
```

`--changed-since REF`, `--watch` and `autoindex hook install` (v2.19.10+)
send only what changed while you work: since a commit, on every save, or after
each commit in the background. The hook reads the API key from `MDDB_API_KEY`.
See [docs/BULK-IMPORT.md](../../docs/BULK-IMPORT.md#keeping-a-collection-current---changed-since---watch-hook-v21910).

`--semantic` runs a language server over the checkout (gopls, basedpyright or
pyrefly, phpactor or PHPantom, clangd for C and C++, rust-analyzer for Rust)
and sends definitions, references and implementations with the documents.
Alone it means `auto`; a list after `=` makes those languages required. clangd
needs the build's `compile_commands.json`: the root and `build/` are searched,
or name it with `--compile-commands`. rust-analyzer needs the workspace's
`Cargo.toml` at the root or one directory below it (`rustup component add
rust-analyzer`). See
[docs/BULK-IMPORT.md](../../docs/BULK-IMPORT.md#semantic-facts-from-a-language-server---semantic-v2193).

A Markdown file's frontmatter becomes metadata (v2.19.0+): the file is sent as
it is and the server reads the frontmatter once, with the parser `/v1/upload`
uses, then stores the body without the block. `tags: a, b`, `tags: [a, b]` and
a `- a` block list all become lists; the file meta below wins for a key both
name. `--no-frontmatter` stores Markdown files untouched.

Walks the directory (git-aware), skips binary and oversized files, sends the
rest in batches with path, kind, language, size, modified and git metadata,
and stores a retrieval profile from the search advisor. A second run rewrites
only changed files. PDF, DOCX, ODT, RTF, XLSX, ODS, PPTX, ODP and EPUB
(recognised by content) and HTML, TeX, CSV, TSV, EML and MBOX (by extension)
are sent as files, which the server converts to Markdown (v2.18.9+); the
report lists each with its format and conversion confidence, e.g.
`~ scan.pdf: converted from pdf (confidence 0.00: 3 of 3 pages have no extractable text ...)`.
With `--images` (v2.18.9+) each Markdown file is sent with the JPEG, PNG, GIF
and WebP files its relative image links name (inside the indexed tree, at
most 2 MB each), and the server stores them, and the pictures of PDFs, as
image documents under the file's key, with alt text and captions searchable
([docs/SEARCH.md](../../docs/SEARCH.md#images--alt-text-captions-and-pictures)).
See [docs/BULK-IMPORT.md](../../docs/BULK-IMPORT.md).

#### plan - A project's backlog in a collection (v2.19.11+)

```bash
mddb-cli plan [-c collection] [--lang en] add "<prompt>" [--size S|M|L] [--issue N]...
                                              [--release X] [--model M] [--order N] [--slug s]
mddb-cli plan next [--peek]
mddb-cli plan done <slug> [--commit sha] [--note "..."]
mddb-cli plan list [--status todo,doing,done]
mddb-cli plan import BACKLOG.md
mddb-cli plan export [--status todo,doing] > BACKLOG.md
```

One document per row in `<repo>-work` (the collection `autoindex` would pick
for the working directory, with `-work` added): key `backlog/<slug>`, the
prompt as content, and meta `kind: backlog`, `status` (`todo`, `doing`,
`done`), `size`, `order`, `issues`, `release`, `model`. `plan next` takes the
first `todo` row by `order` and marks it `doing` with a conditional write
(`expectedRevision`): two sessions asking at the same moment get different
rows. `plan done --note` also writes `progress/<date>-<slug>`.

`plan import` reads the first Markdown table of a file (`| Prompt | Size |
Model |`, a `|---|` separator, one line per row) and adds its rows after the
existing ones; a prompt already in the backlog is not added twice. Columns
other than Prompt, Size and Model are kept as meta, so `plan export` writes the
same table back. A table written as `plan export` writes it (`| a | b |`
lines, `|---|---|` separator) comes back byte for byte; the text around the
table is not stored. The commands find rows with meta filters and the next row
with a facet over `order`, so none of them reads the whole collection. See
[docs/WORK-TRACKING.md](../../docs/WORK-TRACKING.md#3-keep-the-plan-in-a-collection).

#### add - Add or update a document

```bash
# From stdin
echo "# Content" | mddb-cli add COLLECTION KEY LANG

# From file
mddb-cli add blog post1 en_US -f post.md

# With metadata
mddb-cli add blog post1 en_US -f post.md \
  -m "category=tech|tutorial,author=John Doe"
```

**Options:**
- `-f, --file FILE` - Read content from file
- `-m, --meta META` - Metadata (format: key=val1|val2,key2=val)
- `--no-frontmatter` - Store the content as it is, frontmatter block included

A frontmatter block at the top is read as `/v1/upload` reads it (v2.19.0+):

```markdown
---
title: Getting Started
tags: [tutorial, beginner]
topics:
  - go
  - search
---
# Getting Started
```

is stored as the body `# Getting Started` with meta `title=[Getting Started]`,
`tags=[tutorial, beginner]` and `topics=[go, search]`; `tags: tutorial, beginner`
gives the same list. A `-m` key wins over a frontmatter key of the same name.
Content without frontmatter is sent unchanged.

#### get - Retrieve a document

```bash
# Basic retrieval
mddb-cli get blog post1 en_US

# With template variables
mddb-cli get blog post1 en_US -e "year=2024,author=John"

# Content only (for piping)
mddb-cli get blog post1 en_US -c > output.md
```

**Options:**
- `-e, --env ENV` - Template variables (format: key=val,key2=val2)
- `-c, --content-only` - Output only content

#### search - Search documents

```bash
# All documents
mddb-cli search blog

# With filter
mddb-cli search blog -f "category=tech|tutorial"

# Multiple filters (AND logic)
mddb-cli search blog -f "category=tech,status=published"

# With sorting
mddb-cli search blog -S addedAt -a

# With pagination
mddb-cli search blog -l 10 -o 20
```

**Options:**
- `-f, --filter FILTER` - Metadata filter
- `-S, --sort FIELD` - Sort field (addedAt, updatedAt, key)
- `-a, --asc` - Sort ascending
- `-l, --limit N` - Limit results (default: 50)
- `-o, --offset N` - Offset results

#### export - Export documents

```bash
# Export as NDJSON
mddb-cli export blog -o backup.ndjson

# Export as ZIP
mddb-cli export blog -F zip -o backup.zip

# Export with filter
mddb-cli export blog -f "status=published" -o published.ndjson
```

**Options:**
- `-F, --format FORMAT` - Format: ndjson, zip (default: ndjson)
- `-o, --output FILE` - Output file (default: stdout)
- `-f, --filter FILTER` - Metadata filter

#### backup - Create database backup

```bash
# Auto-generated filename
mddb-cli backup

# Custom filename
mddb-cli backup my-backup.db
```

#### backup schedule - Scheduled backups (v2.18.9+)

The server takes these itself, on a cron schedule, and keeps the newest
`--keep` on a directory inside `MDDB_BACKUP_DIR` or in an S3-compatible
bucket. They are cron automations with a backup action and run when the
server has `MDDB_CRONS=true` (see `docs/BACKUP.md#scheduled-backups`).

```bash
# Nightly at 03:00, seven kept in MDDB_BACKUP_DIR/nightly
mddb-cli backup schedule add --name nightly --cron "0 3 * * *" --path nightly --keep 7

# Offsite to S3 (or MinIO, R2...); the secret comes from MDDB_BACKUP_SECRET_KEY
export MDDB_BACKUP_SECRET_KEY=...
mddb-cli backup schedule add --name offsite --cron "0 4 * * *" --target s3 \
  --endpoint s3.eu-west-1.amazonaws.com --region eu-west-1 --tls \
  --bucket mddb-backups --prefix prod-eu/ --access-key AKIA... --keep 30

mddb-cli backup schedule list
mddb-cli backup schedule remove <id>     # the backups already taken stay
```

`add` flags: `--name`, `--cron` (both required; 5 fields, or 6 with seconds
first), `--target local|s3`, `--path`, `--bucket`, `--prefix`, `--keep`,
`--collections a,b` (per-collection layout only), `--endpoint`, `--region`,
`--access-key`, `--secret-key` (default `$MDDB_BACKUP_SECRET_KEY`), `--tls`,
`--disabled`. `remove` refuses an ID that is not a backup schedule.

#### sync - Synced sources (v2.19.0+)

A synced source keeps a collection in step with a sitemap, a list of URLs
or the objects under an S3 prefix, on a cron schedule. It is a cron
automation with a sync action and runs when the server has
`MDDB_CRONS=true` (see `docs/AUTOMATIONS.md#synced-sources`).

```bash
mddb-cli sync create --name docs --cron "0 * * * *" --source sitemap \
  --url https://docs.example.com/sitemap.xml --collection docs --prune

# S3 (or MinIO, R2...); the secret comes from MDDB_SYNC_SECRET_KEY
export MDDB_SYNC_SECRET_KEY=...
mddb-cli sync create --name kb --cron "*/30 * * * *" --source s3 --collection kb \
  --endpoint s3.example.com --tls --bucket kb --prefix articles/ --access-key AKIA...

mddb-cli sync list                      # every source, its last run and result
mddb-cli sync list --collection docs    # the sources feeding docs
mddb-cli sync run <id>                  # run now; prints the job id
mddb-cli sync delete <id>               # the documents it wrote stay
```

`create` flags: `--name`, `--cron`, `--source sitemap|urls|s3`,
`--collection` (all required), `--lang` (default `en`), `--url`, `--urls a,b`,
`--bucket`, `--prefix`, `--endpoint`, `--region`, `--access-key`,
`--secret-key` (default `$MDDB_SYNC_SECRET_KEY`), `--tls`, `--prune`,
`--max-documents`, `--max-bytes`, `--disabled`. `list` shows the last result
as `status +added ~updated =unchanged -deleted !failed: error`; the S3 secret
is never shown. `run` fails (409) while the previous run is still going.
`delete` refuses an ID that is not a synced source.

#### restore - Restore from backup

```bash
mddb-cli restore backup-1699296000.db
```

⚠️ **Warning:** This replaces the current database!

#### truncate - Clean up old revisions

```bash
# Keep last 5 revisions
mddb-cli truncate blog

# Keep last 10 revisions
mddb-cli truncate blog -k 10

# Remove all revisions
mddb-cli truncate blog -k 0
```

**Options:**
- `-k, --keep N` - Number of revisions to keep (default: 5)
- `-d, --drop-cache` - Drop cache (default: true)

#### replication - Cluster status, promote and demote (v2.19.8+)

```bash
mddb-cli replication status            # role, term, leader, nodes
mddb-cli replication promote           # admin: make this node the leader
mddb-cli replication promote --force   # admin: without votes (automatic failover off only)
mddb-cli replication demote            # admin: step the leader down
```

See [CLUSTER.md](../../docs/CLUSTER.md).

#### placement - Collections across node groups (v2.19.8+)

On a server with `MDDB_PLACEMENT_GROUPS`, each whole collection lives in one
group of nodes (each group a cluster: leader and followers).

```bash
mddb-cli placement                      # node, groups, collection -> group, recent moves
mddb-cli placement status --json        # the server's answer as it is
mddb-cli placement move blog g3         # admin: start moving blog to group g3
mddb-cli placement move blog g3 --wait  # admin: wait for the end; non-zero exit when it failed
```

A move goes through `copying`, `catching-up` and `fenced`, and ends `done` or
`failed`. `--wait` is bounded by `--timeout` (default `1h`). Without placement
configured, `placement` prints one line saying so and exits 0.

#### stats - Show server statistics

```bash
# Display statistics
mddb-cli stats

# JSON output
mddb-cli stats -j
```

Shows:
- Database path and size
- Access mode
- Total documents, revisions, and indices
- Per-collection statistics

#### diagnose - A bundle to attach to an issue (v2.18.10+)

```bash
mddb-cli diagnose --inspect               # what it would contain; writes nothing
mddb-cli diagnose                         # mddb-diagnose-<host>-<time>.tar.gz
mddb-cli diagnose --profiles --integrity --out bundle.tar.gz
```

A tar.gz describing the server (build, configuration through an allowlist,
stats, metrics, query-shape counters, recent error classes) without document
content, metadata values, document IDs, query text, keys, actors, IP addresses
or paths. Collection names are hashed unless `--keep-names` is given.
`MANIFEST.json` lists every file, its size, its SHA-256 and the redaction
applied; the CLI checks each file against it. Needs an admin login or key.
`--profiles` adds `runtime.json` (goroutine count, heap and GC counters; stacks and heap profiles come from `/debug/pprof`), `--integrity` bbolt's
consistency check of every database file (slow on a large database). See
[TELEMETRY.md, "Diagnose bundle"](../../docs/TELEMETRY.md#diagnose-bundle).

## Examples

### Basic Workflow

```bash
# 1. Add a document
cat > post.md <<EOF
# My First Post
This is the content of my first post.
EOF

mddb-cli add blog first-post en_US -f post.md \
  -m "category=blog,author=John Doe,tags=golang|database"

# 2. Retrieve it
mddb-cli get blog first-post en_US

# 3. Search for it
mddb-cli search blog -f "category=blog"

# 4. Export all blog posts
mddb-cli export blog -o blog-backup.ndjson
```

### Working with Templates

```bash
# Add document with template variables
cat > welcome.md <<EOF
# Welcome to %%siteName%%

The year is %%year%% and we're glad you're here!
EOF

mddb-cli add pages welcome en_US -f welcome.md

# Retrieve with substitution
mddb-cli get pages welcome en_US \
  -e "siteName=My Awesome Site,year=2024"
```

### Bulk Operations

```bash
# Import multiple files
for file in posts/*.md; do
  key=$(basename "$file" .md)
  mddb-cli add blog "$key" en_US -f "$file" \
    -m "category=blog,status=published"
done

# Export and process with jq
mddb-cli export blog -j | \
  jq -r '.[] | select(.meta.category[] == "tutorial") | .key'

# Backup all collections
for collection in blog pages docs; do
  mddb-cli export "$collection" -o "backup-${collection}.ndjson"
done
```

### Maintenance Tasks

```bash
# Daily backup script
#!/bin/bash
DATE=$(date +%Y-%m-%d)
mddb-cli backup "backup-${DATE}.db"

# Clean up old revisions
mddb-cli truncate blog -k 5
mddb-cli truncate pages -k 10

# Export published content
mddb-cli export blog -f "status=published" -o "published-${DATE}.ndjson"
```

### Integration with Other Tools

```bash
# Convert to HTML with pandoc
mddb-cli get blog post1 en_US -c | pandoc -o post.html

# Count documents
mddb-cli search blog -j | jq '. | length'

# List all keys
mddb-cli search blog -j | jq -r '.[].key'

# Find documents by author
mddb-cli search blog -j | \
  jq -r '.[] | select(.meta.author[] == "John Doe") | .key'
```

## Metadata Format

Metadata uses a simple key=value format:

```
key1=value1|value2,key2=value3
```

This creates:
```json
{
  "key1": ["value1", "value2"],
  "key2": ["value3"]
}
```

Multiple values for the same key are separated by `|` (OR logic).
Multiple keys are separated by `,` (AND logic).

## Filtering

Filters use the same format as metadata:

```bash
mddb-cli search blog -f "category=tech|tutorial,status=published"
```

This matches documents where:
- (category = "tech" OR category = "tutorial") AND
- (status = "published")

## Environment Variables

```bash
export MDDB_SERVER=http://localhost:11023
mddb-cli get blog post1 en_US  # Uses MDDB_SERVER
```

## Output Formats

### Human-Readable (default)
Formatted output with labels and structure.

### JSON (`--json`)
Raw JSON responses from server.

### Content-Only (`-c` with get)
Only markdown content, suitable for piping.

## Updating

```bash
mddb-cli self-update --check    # report only
mddb-cli self-update            # download, verify against checksums.txt, install
```

A snap or container install is updated through its own channel; the command
says which. On Windows `self-update` (with `--check` too) stops with a non-zero
exit: releases carry Linux, macOS and FreeBSD archives only, so build the
Windows binary from source with `make build-windows`
([docs/INSTALLATION.md](../../docs/INSTALLATION.md#windows)).

## Man Page

View the full manual:

```bash
man mddb-cli
```

## Troubleshooting

### Connection Refused

```bash
# Check if server is running
curl http://localhost:11023/v1/search

# Specify different server
mddb-cli -s http://localhost:8080 search blog
```

### Permission Denied (install)

```bash
# Use sudo for installation
sudo make install-all
```

### Command Not Found

```bash
# Check installation
which mddb-cli

# Add to PATH if needed
export PATH=$PATH:/usr/local/bin
```

## Uninstallation

```bash
make uninstall-cli
```

Or manually:
```bash
sudo rm /usr/local/bin/mddb-cli
sudo rm /usr/local/share/man/man1/mddb-cli.1
```

## See Also

- [MDDB Documentation](../../docs/)
- [API Reference](../../docs/API.md)
- [Examples](../../docs/EXAMPLES.md)

## License

Business Source License 1.1 - see [LICENSE](../../LICENSE) and [LICENSING.md](../../LICENSING.md).
