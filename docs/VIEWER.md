---
title: "MDDB Viewer - Imaging App for Clinicians"
slug: "docs/viewer"
description: "MDDB Viewer, a separate web app where clinicians sign in with a password and read CT and X-ray studies stored in MDDB: how to run it, create read-only accounts and hand out the address."
status: publish
---

# MDDB Viewer - Imaging App for Clinicians

MDDB Viewer (v2.19.16) is a web app for people who read CT and X-ray studies
and do not run the server. They open its address in a browser, sign in with a
username and password, and see the studies of the collections their account may
read. Users, settings and all other documents are in the
[admin panel](PANEL.md), a separate app with its own address.

The studies, and the masks and descriptions made in the viewer, are stored by the
[`dicom` module](DICOM.md) of an MDDB server.

> Values marked as candidates and texts written by a language model are drafts
> for a person to review. The viewer makes no diagnosis, and it is not a medical
> device.

## Quick start

You need an MDDB server with [authentication](AUTHENTICATION.md) on, the
[`dicom` module switched on](DICOM.md#quick-start) and at least one imported
study.

1. Build and start the viewer from a checkout of the repository, with Node.js
   24.3 or later:

   ```bash
   cd services/mddb-viewer
   npm ci
   npm run build
   MDDB_SERVER=http://localhost:11023 npm start
   ```

2. [Create an account](#accounts) that may read the collection.
3. Open `http://localhost:3200` and sign in with it.
4. Choose the collection, enter a **Subject ID** and press **Show studies**.
   The import prints the subject ID, and the field suggests stored ones.

## Run it with Docker

Both compose files start the viewer beside the server on port 3200:

```bash
docker compose up -d --build mddb-viewer
```

To build the image alone, use the root of the repository as the build context.
The viewer shares its imaging code with the panel, so
`services/mddb-viewer` is not enough:

```bash
docker build -f services/mddb-viewer/Dockerfile -t mddb-viewer .
docker run -d --name mddb-viewer -p 3200:3200 \
  -e MDDB_SERVER=http://mddb.example.internal:11023 mddb-viewer
```

## Put it on the network

The viewer serves plain HTTP. Put a reverse proxy with a TLS certificate in
front of it before anybody signs in from another machine, because passwords and
images pass through it.

Browsers talk only to the viewer, which passes requests under `/v1/` on to
`mddbd`. The server's own port can stay closed to them. All of the REST API is
reachable this way for a signed-in account, within its permissions.

Give clinicians the HTTPS address, for example `https://viewer.example.org`,
with their username and password. There is no link to it in the panel. The
address never contains a subject ID or a study, so a bookmark or the browser
history does not name a patient.

## Settings

| Variable | Default | Read | Meaning |
|---|---|---|---|
| `MDDB_SERVER` | `http://localhost:11023` | at start | Address of the MDDB server |
| `PORT` | `3200` | at start | Port the viewer listens on |
| `VITE_GTM_ID` | not set | at build | ID of a Google Tag Manager container. Its scripts run on the page that shows patient images; without the variable no request is made |

## Accounts

An administrator creates accounts in the panel under *Users*, or over REST. A
clinician needs `read` on the imaging collection:

```bash
curl -H "Authorization: Bearer $ADMIN_TOKEN" \
  http://localhost:11023/v1/auth/register \
  -d '{"username":"reader","password":"…"}'

curl -H "Authorization: Bearer $ADMIN_TOKEN" \
  http://localhost:11023/v1/auth/permissions \
  -d '{"username":"reader","collection":"imaging","read":true,"write":false,"admin":false}'
```

`read` covers everything in the collection, including patient names, IDs and
birth dates [if the server keeps them](DICOM.md#identifiers-and-ai-clients).
[AUTHENTICATION.md](AUTHENTICATION.md#granting-permissions) describes groups and
the other permissions.

### Finding the collection

An administrator gets a list of the collections that hold studies, and a single
one is chosen already. An account with `read` alone cannot list collections on
the server, so tell the person the name to type.

With the `vectorStores` module switched on (*System → Features* in the panel),
these accounts get a list of the collections they may read. The module also
opens the [vector store routes](API.md#openai-compatible-vector-stores-v1vector_stores) to API clients.

### What each permission allows

| In the viewer | `read` | `read` and `write` |
|---|---|---|
| Studies, findings, images in three planes, 3D views | yes | yes |
| Measure, compare dates, show side by side | yes | yes |
| Show, measure and compare stored masks | yes | yes |
| Read stored descriptions | yes | yes |
| Mark a structure, import or delete a mask | no | yes |
| Generate or delete a description | no | yes |

Where a control is missing for lack of `write`, the page says so. A collection
the account may not read gives *Access refused*.

The controls and keys of the viewer are those of the panel's Imaging page, in
[PANEL.md](PANEL.md#imaging).

## Signing out

**Sign out** in the header forgets the sign-in and removes the studies, images
and 3D models from the page. The same happens without a click in two cases:

- After 15 minutes without a click, key press or scroll. One minute before, a
  notice counts down and offers **Stay signed in**.
- When the sign-in expires (`MDDB_AUTH_JWT_EXPIRY` on the server) or the server
  refuses it.

The sign-in lasts as long as the browser tab and is kept in `sessionStorage`,
with the time of last use. The viewer writes no patient data or images to the
browser's storage, and the server tells the browser not to cache them.

Signing out does not revoke the token on the server. A copy of it stays valid
until it expires, so choose `MDDB_AUTH_JWT_EXPIRY` with that in mind.

## Messages

| Message | What to do |
|---|---|
| *This viewer needs a server with authentication on* | Set `MDDB_AUTH_ENABLED=true` on the server. The viewer shows no studies without it, also with `MDDB_DICOM_ALLOW_NO_AUTH=true` |
| *Medical imaging is switched off on this server* | Switch the `dicom` module on ([DICOM.md](DICOM.md#quick-start)) |
| *The server could not be asked who may sign in* | Check `MDDB_SERVER` and that the server runs, then press **Try again** |
| *Access refused* | Check the collection name, then grant `read` on it |

## Development

```bash
cd services/mddb-viewer
npm ci
MDDB_SERVER=http://localhost:11023 npm run dev   # http://localhost:3200
npm test
npm run lint
```

`make dev-start` runs it in Docker with the other services, and
`make dev-logs-viewer` shows its log. The
[README of the service](https://github.com/tradik/mddb/blob/main/services/mddb-viewer/README.md)
explains the code shared with the panel.
