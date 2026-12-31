# MDDB Viewer

A web app where clinicians sign in with a password and read the CT and X-ray
studies stored in MDDB. It shows three linked planes and 3D, extracts organs,
measures the spine, the aorta, body fat, the abdominal wall, the bowel, the blood
vessels, the appendix and the attachments of tendons, sets measurements beside published values, shows the same place on all dates
of a patient, marks areas for a clinician to assess and keeps a card for each patient.
The admin interface is a separate app,
[`services/mddb-panel`](../mddb-panel/README.md).

The viewer supports the decisions of a clinician. It has not undergone
conformity assessment as a medical device.

The guide for operators and clinicians is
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
| `VIEWER_REFERENCE_COLLECTION` | not set | at start, by `server.js` and Vite; the browser gets it from `/viewer-config.json` |
| `VITE_GTM_ID` | not set | at build; the tag manager stays off without it |

## Code

| Path | Holds |
|---|---|
| `src/App.jsx` | Which screen is shown |
| `src/screens/` | Sign-in, the list of studies, adding a study, the station |
| `src/station/` | The images, the 3D view, the toolbar, the organs and the tabs |
| `src/systems/` | The spine, the aorta, the body composition, the abdominal wall, the bowel, the blood vessels, the appendix and the attachments of tendons: values, charts, places to review and changes |
| `src/segmenter/` | The operator's segmentation model: its jobs, and which outline of an organ is in use |
| `src/stones/` | A possible stone: measurements, ways to the skin, published estimates |
| `src/ranges/` | Measurements beside published values: bars, tables and the switch |
| `src/time/` | The same place on all dates |
| `src/card/` | The patient card: facts, timeline, scans over time, other results, print and export |
| `src/facts/` | The fields for facts about a patient, and the question for those a report would gain from |
| `src/history/` | The timeline, and the events, notes, results and files a clinician enters |
| `src/hypotheses/` | Explanations compared: inputs, shares, charts and sources |
| `src/results/` | The results of a study on one page, for the screen and for print |
| `src/explain/` | The explanation for the patient: draft, approval and printed page |
| `src/ui/` | Buttons, dialogs, messages and the classes they share |
| `src/lib/` | State and calculations, without any markup |
| `test/` | Made-up patients and server answers for the tests |
| `server.js` | Static files, the settings and the proxy to `mddbd` |
| `viewer-config.js` | The settings the browser gets, for `server.js` and Vite |

The client of the REST API, the plane geometry and the 3D renderer come from
`services/mddb-panel/src/lib`, imported as `@panel/lib/…`. Components, layout and
styles are the viewer's own. After a change in a shared file, run the tests of
both apps. `vite.config.js` lists the packages that shared files take from this
app's `node_modules`; add a package there and to `package.json` when a shared
file starts importing it. The Docker build has no `node_modules` of the panel and
fails if one is missing.

```bash
npm test          # with coverage
npm run lint
```

## Colours

The viewer is always dark on the screen. The printed results and the printed card are black on white,
with dark counterparts of `warn` (`#6d4c00`, 7.8:1) and `info` (`#01579b`, 7.4:1). Its colours are Google's Material greys and accents,
set in `src/index.css`. The greys have no tint, because a tint beside an image
changes how its greys are seen.

| Token | Colour | Use | Contrast on `page` / `lifted` |
|---|---|---|---|
| `page` | `#121212` | Background of a page | |
| `panel`, `raised`, `lifted` | `#1b1b1b`, `#262626`, `#383838` | Bars, cards, what the pointer is on | |
| `line` | `#424242` | Dividers without a meaning of their own | |
| `edge` | `#808080` | Borders of fields and buttons | 4.7 / 3.0 |
| `ink` | `#f5f5f5` | Text | 17.2 / 10.8 |
| `ink-soft` | `#bdbdbd` | Second lines, labels | 10.0 / 6.2 |
| `ink-faint` | `#9e9e9e` | Icons of what is not there yet, on `page` and `panel` | 7.0 / 4.4 |
| `mark` | `#a5d6a7` | What is chosen, the main button, the focus ring | 11.4 / 7.1 |
| `warn` | `#ffe082` | What to check before relying on a value | 14.5 / 9.1 |
| `danger` | `#ef9a9a` | A failed request | 8.7 / 5.4 |
| `info` | `#81d4fa` | Notices, a stored decision | 11.4 / 7.1 |

Text needs 4.5:1 and borders and icons 3:1 (WCAG 2.2 AA). Images stand on pure
black, and text on them has a black edge so that it can also be read on white.

The planes have amber, cyan and pink, the organs the colours in
`src/lib/organs.js`, and dense foci `#76ff03`, which nothing else uses. The spine
(`#82b1ff`), the aorta (`#ff6e6e`) and the body (`#ffd54f`), the abdominal wall
(`#ce93d8`), the bowel (`#aed581`), the appendix (`#80deea`) and the attachments of
tendons (`#ffb74d`) have theirs in `src/lib/systems.js`, arteries
(`#ff6e6e`), veins (`#82b1ff`), portal veins (`#b388ff`) and vessels without a name
(`#b0bec5`) in `src/lib/vessels.js`, the tissues of the trunk in `src/lib/body.js`. The compared
explanations have `#ba68c8`, `#26a69a` and `#ff7043`, each with its own line, in
`src/lib/hypotheses.js`; an input is `info` when published, `mark` when measured
and `warn` when assumed. A date in
the view over time has a sign besides its colour, so that dates can be told
apart without seeing colours. In a bar of published values the range is a box, the value
a diamond and its error a line with ends, and the text below says the same.

## Type

Barlow for the interface and Spline Sans Mono for dates, values and the text on
images. Both come with the app as npm packages, and no font is loaded from
another host.
