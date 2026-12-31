# MDDB Viewer

A web app where clinicians sign in with a password and read the CT and X-ray
studies stored in MDDB: three linked planes, 3D surfaces, measurements, masks
and the comparison of dates. It shows nothing else of the server. The admin
interface is a separate app, [`services/mddb-panel`](../mddb-panel/README.md).

The guide for operators, with accounts, permissions and sign-out rules, is
[docs/VIEWER.md](../../docs/VIEWER.md).

## Run

Requires Node.js 24.3 or later and an MDDB server with authentication and the
[`dicom` module](../../docs/DICOM.md) on.

```bash
npm ci
MDDB_SERVER=http://localhost:11023 npm run dev     # http://localhost:3200, hot reload
```

## Build and deploy

```bash
npm run build                                      # dist/
MDDB_SERVER=http://localhost:11023 npm start       # serves dist/ and passes /v1/ on
```

The Docker image is built from the root of the repository, because it needs the
panel's sources:

```bash
docker build -f services/mddb-viewer/Dockerfile -t mddb-viewer .
```

Put a reverse proxy with TLS in front of it.

## Configuration

| Variable | Default | Read |
|---|---|---|
| `MDDB_SERVER` | `http://localhost:11023` | at start, by `server.js` and Vite |
| `PORT` | `3200` | at start, by `server.js` |
| `VITE_GTM_ID` | not set | at build; the tag manager stays off without it |

## Code

| Path | Holds |
|---|---|
| `src/App.jsx` | Which screen is shown: sign-in, studies or a message |
| `src/components/` | The frame around the studies, the idle notice, messages |
| `src/lib/` | The session: sign-in state, expiry, sign-out without use |
| `server.js` | Static files and the proxy to `mddbd` |

The imaging interface has one source, `services/mddb-panel/src`, imported as
`@panel/…`. A change to `Imaging*.jsx` there reaches both apps, so run the tests
of both. `vite.config.js` lists the packages that shared files take from this
app's `node_modules`; add a package there and to `package.json` when a shared
file starts importing it. The Docker build has no `node_modules` of the panel and
fails if one is missing.

```bash
npm test          # with coverage
npm run lint
```

## Colours and style

The viewer uses the panel's colour tokens (`services/mddb-panel/src/index.css`)
in light and dark, and follows the setting of the system. The palette and
contrast rules are in
[docs/PANEL.md](../../docs/PANEL.md#colours-and-contrast).
