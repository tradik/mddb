// client/dicom: the imaging endpoints, reached through the default client.
import { describe, test, expect, vi, beforeEach } from 'vitest';
import { expectEndpoint, stubFetch, lastRequest, jsonResponse } from '../../../test/fetch-mock.js';

vi.mock('../auth', () => ({ authManager: { getToken: () => 'tok' } }));

const { default: client } = await import('../mddb-client');

beforeEach(() => {
  vi.spyOn(console, 'error').mockImplementation(() => {});
});

describe('JSON endpoints', () => {
  test.each([
    ['timeline', (c) => c.getDicomTimeline({ collection: 'my scans', subjectId: 'a/1', bodyPart: '', modality: 'CT' }), '/v1/dicom/timeline?collection=my+scans&subjectId=a%2F1&modality=CT', 'GET'],
    ['measure', (c) => c.measureDicom({ collection: 'c', key: 'k', slices: { start: 0, end: 4 } }), '/v1/dicom/measure', 'POST', { collection: 'c', key: 'k', slices: { start: 0, end: 4 } }],
    ['compare', (c) => c.compareDicom({ collection: 'c', series: ['a', 'b'], minChangePercent: 10 }), '/v1/dicom/compare', 'POST', { collection: 'c', series: ['a', 'b'], minChangePercent: 10 }],
    ['measure in a mask', (c) => c.measureDicom({ collection: 'c', key: 'k', mask: 'm' }), '/v1/dicom/measure', 'POST', { collection: 'c', key: 'k', mask: 'm' }],
    ['compare by label', (c) => c.compareDicom({ collection: 'c', series: ['a', 'b'], label: 'left' }), '/v1/dicom/compare', 'POST', { collection: 'c', series: ['a', 'b'], label: 'left' }],
    ['measure a box', (c) => c.measureDicom({ collection: 'c', key: 'k', box: { rows: { start: 1, end: 2 } } }), '/v1/dicom/measure', 'POST', { collection: 'c', key: 'k', box: { rows: { start: 1, end: 2 } } }],
    ['describe', (c) => c.describeDicom({ collection: 'c', key: 'k', slices: [3], language: 'en', other: 1 }), '/v1/dicom/describe', 'POST', { collection: 'c', key: 'k', slices: [3], language: 'en' }],
    ['explain', (c) => c.explainDicom({ collection: 'c', key: 's', language: 'en', readingLevel: 'simple', other: 1 }), '/v1/dicom/explain', 'POST', { collection: 'c', key: 's', language: 'en', readingLevel: 'simple' }],
    ['approve', (c) => c.approveDicomExplanation({ collection: 'c', key: 'k', text: 't' }), '/v1/dicom/explain/approve', 'POST', { collection: 'c', key: 'k', text: 't' }],
    ['report', (c) => c.getDicomReport({ collection: 'c', study: 's', deidentify: true, referenceCollection: '' }), '/v1/dicom/report?collection=c&study=s&deidentify=true', 'GET'],
    ['find the organs', (c) => c.findDicomOrgans({ collection: 'c', key: 'k', organs: ['liver'], replace: true, other: 1 }), '/v1/dicom/organs', 'POST', { collection: 'c', key: 'k', organs: ['liver'], replace: true }],
    ['spine', (c) => c.getDicomSpine({ collection: 'c', key: 'k', storeMasks: true, other: 1 }), '/v1/dicom/spine', 'POST', { collection: 'c', key: 'k', storeMasks: true }],
    ['aorta', (c) => c.getDicomAorta({ collection: 'c', key: 'k' }), '/v1/dicom/aorta', 'POST', { collection: 'c', key: 'k' }],
    ['body', (c) => c.getDicomBody({ collection: 'c', key: 'k' }), '/v1/dicom/body', 'POST', { collection: 'c', key: 'k' }],
    ['wall', (c) => c.getDicomWall({ collection: 'c', key: 'k' }), '/v1/dicom/wall', 'POST', { collection: 'c', key: 'k' }],
    ['bowel', (c) => c.getDicomBowel({ collection: 'c', key: 'k' }), '/v1/dicom/bowel', 'POST', { collection: 'c', key: 'k' }],
    ['wall over time', (c) => c.compareDicomWall({ collection: 'c', beforeKey: 'a', afterKey: 'b' }), '/v1/dicom/wall/compare', 'POST', { collection: 'c', beforeKey: 'a', afterKey: 'b' }],
    ['bowel over time', (c) => c.compareDicomBowel({ collection: 'c', beforeKey: 'a', afterKey: 'b' }), '/v1/dicom/bowel/compare', 'POST', { collection: 'c', beforeKey: 'a', afterKey: 'b' }],
    ['vessels', (c) => c.getDicomVessels({ collection: 'c', key: 'k' }), '/v1/dicom/vessels', 'POST', { collection: 'c', key: 'k' }],
    ['appendix', (c) => c.getDicomAppendix({ collection: 'c', key: 'k' }), '/v1/dicom/appendix', 'POST', { collection: 'c', key: 'k' }],
    ['appendix over time', (c) => c.compareDicomAppendix({ collection: 'c', beforeKey: 'a', afterKey: 'b' }), '/v1/dicom/appendix/compare', 'POST', { collection: 'c', beforeKey: 'a', afterKey: 'b' }],
    ['attachments of tendons', (c) => c.getDicomEntheses({ collection: 'c', key: 'k' }), '/v1/dicom/entheses', 'POST', { collection: 'c', key: 'k' }],
    ['attachments of tendons over time', (c) => c.compareDicomEntheses({ collection: 'c', beforeKey: 'a', afterKey: 'b' }), '/v1/dicom/entheses/compare', 'POST', { collection: 'c', beforeKey: 'a', afterKey: 'b' }],
    ['vessels over time', (c) => c.compareDicomVessels({ collection: 'c', beforeKey: 'a', afterKey: 'b' }), '/v1/dicom/vessels/compare', 'POST', { collection: 'c', beforeKey: 'a', afterKey: 'b' }],
    ['spine without published values', (c) => c.getDicomSpine({ collection: 'c', key: 'k', references: false }), '/v1/dicom/spine', 'POST', { collection: 'c', key: 'k', references: false }],
    ['review without published values', (c) => c.reviewDicom({ collection: 'c', key: 'k', mask: 'm', references: false }), '/v1/dicom/review', 'POST', { collection: 'c', key: 'k', mask: 'm', references: false }],
    ['report without published values', (c) => c.getDicomReport({ collection: 'c', study: 's', references: false }), '/v1/dicom/report?collection=c&study=s&references=false', 'GET'],
    ['explain with published estimates', (c) => c.explainDicom({ collection: 'c', key: 's', includeOutcomeEstimates: true }), '/v1/dicom/explain', 'POST', { collection: 'c', key: 's', includeOutcomeEstimates: true }],
    ['card', (c) => c.getDicomCard({ collection: 'c', subjectId: 's', deidentify: true }), '/v1/dicom/card?collection=c&subjectId=s&deidentify=true', 'GET'],
    ['spine over time', (c) => c.compareDicomSpine({ collection: 'c', beforeKey: 'a', afterKey: 'b' }), '/v1/dicom/spine/compare', 'POST', { collection: 'c', beforeKey: 'a', afterKey: 'b' }],
    ['events', (c) => c.getDicomEvents({ collection: 'c', subjectId: 's', history: true }), '/v1/dicom/events?collection=c&subjectId=s&history=true', 'GET'],
    ['a new event', (c) => c.addDicomEvent({ collection: 'c', subjectId: 's', fields: { date: '2025', kind: 'other' } }), '/v1/dicom/events/add', 'POST', { collection: 'c', subjectId: 's', date: '2025', kind: 'other' }],
    ['a changed event', (c) => c.updateDicomEvent({ collection: 'c', key: 'e', revision: 'r', fields: { date: '2025', kind: 'other' } }), '/v1/dicom/events/update', 'POST', { collection: 'c', key: 'e', revision: 'r', date: '2025', kind: 'other' }],
    ['a deleted event', (c) => c.deleteDicomEvent({ collection: 'c', key: 'e' }), '/v1/dicom/events/delete', 'POST', { collection: 'c', key: 'e' }],
    ['history', (c) => c.getDicomHistory({ collection: 'c', subjectId: 's' }), '/v1/dicom/history?collection=c&subjectId=s', 'GET'],
    ['facts', (c) => c.getDicomFacts({ collection: 'c', subjectId: 's' }), '/v1/dicom/facts?collection=c&subjectId=s', 'GET'],
    ['missing facts', (c) => c.getNeededDicomFacts({ collection: 'c', subjectId: 's' }), '/v1/dicom/facts/needed?collection=c&subjectId=s', 'GET'],
    ['entered facts', (c) => c.setDicomFacts({ collection: 'c', subjectId: 's', facts: [{ fact: 'patientSex', answer: 'F' }] }), '/v1/dicom/facts/set', 'POST', { collection: 'c', subjectId: 's', facts: [{ fact: 'patientSex', answer: 'F' }] }],
    ['a deleted fact', (c) => c.deleteDicomFact({ collection: 'c', key: 'f' }), '/v1/dicom/facts/delete', 'POST', { collection: 'c', key: 'f' }],
    ['hypotheses', (c) => c.weighDicomHypotheses({ collection: 'c', subjectId: 's', focus: { mask: 'm' }, settings: { factors: {} }, store: true }), '/v1/dicom/hypotheses', 'POST', { collection: 'c', subjectId: 's', focus: { mask: 'm' }, settings: { factors: {} }, store: true }],
    ['stored hypotheses', (c) => c.getStoredDicomHypotheses({ collection: 'c', subjectId: 's' }), '/v1/dicom/hypotheses/stored?collection=c&subjectId=s', 'GET'],
    ['explanations', (c) => c.getDicomExplanations({ collection: 'c', key: 's' }), '/v1/dicom/explanations?collection=c&key=s', 'GET'],
  ])('%s', (_label, ...row) => expectEndpoint(client, ...row));

  test.each([
    ['timeline', (o) => client.getDicomTimeline({ collection: 'c', subjectId: 's' }, o)],
    ['measure', (o) => client.measureDicom({ collection: 'c', key: 'k' }, o)],
    ['compare', (o) => client.compareDicom({ collection: 'c', series: [] }, o)],
    ['describe', (o) => client.describeDicom({ collection: 'c', key: 'k' }, o)],
  ])('%s passes the abort signal', async (_label, call) => {
    const fetchMock = stubFetch();
    const { signal } = new AbortController();
    await call({ signal });
    expect(lastRequest(fetchMock).signal).toBe(signal);
  });
});

test('the report as text', async () => {
  const fetchMock = stubFetch(new Response('REPORT'));
  await expect(client.getDicomReportText({ collection: 'c', study: 's', referenceCollection: 'normal' })).resolves.toBe('REPORT');
  expect(lastRequest(fetchMock).url).toBe('/v1/dicom/report?collection=c&study=s&referenceCollection=normal&format=text');
});

describe('getDicomImage', () => {
  const answer = (headers) => new Response('png', { headers });

  test('sends the slice and the window with the session token, and reads the headers', async () => {
    const fetchMock = stubFetch(answer({
      'X-Dicom-Index': '0', 'X-Dicom-Rows': '512', 'X-Dicom-Columns': '400', 'X-Dicom-Slice-Count': '80', 'X-Dicom-Window-Center': '40', 'X-Dicom-Window-Width': '400',
      'X-Dicom-Unit': 'HU', 'X-Dicom-Slice-Position-Mm': '-119.5', 'X-Dicom-Burned-In': 'yes', 'X-Dicom-Warning': 'Look out.',
    }));
    const { signal } = new AbortController();
    const { blob, info } = await client.getDicomImage({ collection: 'c', key: 'dicom/1/2', index: 0, center: 40, width: 400 }, { signal });
    const request = lastRequest(fetchMock);
    expect(request.url).toBe('/v1/dicom/image?collection=c&key=dicom%2F1%2F2&index=0&center=40&width=400');
    expect(request.headers.Authorization).toBe('Bearer tok');
    expect(request.signal).toBe(signal);
    expect(await blob.text()).toBe('png');
    expect(info).toEqual({ plane: 'axial', pixelWidthMm: null, pixelHeightMm: null, origin: null, stepX: null, stepY: null, mask: '', index: 0, rows: 512, columns: 400, sliceCount: 80, center: 40, width: 400, unit: 'HU', positionMm: -119.5, burnedIn: 'yes', warning: 'Look out.' });
  });

  test('another plane, with its place in the volume', async () => {
    const fetchMock = stubFetch(answer({
      'X-Dicom-Plane': 'coronal', 'X-Dicom-Pixel-Width-Mm': '0.8', 'X-Dicom-Pixel-Height-Mm': '1', 'X-Dicom-Mask': 'none',
      'X-Dicom-Voxel-Origin': '0.5,7,79', 'X-Dicom-Voxel-Step-X': '2,0,0', 'X-Dicom-Voxel-Step-Y': '0,0,-1.25',
    }));
    const { info } = await client.getDicomImage({ collection: 'c', key: 'k', plane: 'coronal', index: 7, maxSize: 16 });
    expect(lastRequest(fetchMock).url).toBe('/v1/dicom/image?collection=c&key=k&plane=coronal&index=7&maxSize=16');
    expect(info).toMatchObject({
      plane: 'coronal', pixelWidthMm: 0.8, pixelHeightMm: 1, mask: 'none',
      origin: { column: 0.5, row: 7, slice: 79 }, stepX: { column: 2, row: 0, slice: 0 }, stepY: { column: 0, row: 0, slice: -1.25 },
    });
  });

  test('a busy server says how long to wait', async () => {
    stubFetch(jsonResponse({ error: 'busy' }, { status: 503, headers: { 'Retry-After': '7' } }));
    await expect(client.getDicomImage({ collection: 'c', key: 'k' })).rejects.toMatchObject({ status: 503, retryAfter: 7 });
  });

  test('a mask to outline goes with the request', async () => {
    const fetchMock = stubFetch(answer({}));
    await client.getDicomImage({ collection: 'c', key: 'k', index: 1, mask: 'k/masks/a' });
    expect(lastRequest(fetchMock).url).toBe('/v1/dicom/image?collection=c&key=k&index=1&mask=k%2Fmasks%2Fa');
  });

  test('headers the server leaves out are absent, not zero', async () => {
    const fetchMock = stubFetch(answer({ 'X-Dicom-Unit': '', 'X-Dicom-Index': '' }));
    const { info } = await client.getDicomImage({ collection: 'c', key: 'k', index: 1 });
    expect(lastRequest(fetchMock).url).toBe('/v1/dicom/image?collection=c&key=k&index=1');
    expect(info).toEqual({ plane: 'axial', pixelWidthMm: null, pixelHeightMm: null, origin: null, stepX: null, stepY: null, mask: '', index: null, rows: null, columns: null, sliceCount: null, center: null, width: null, unit: '', positionMm: null, burnedIn: 'unknown', warning: '' });
  });
});

describe('surfaces', () => {
  const url = '/v1/dicom/surface?collection=c&key=dicom%2F1&huMin=300&huMax=3071';

  test('the address names the series and the range', () => {
    expect(client.dicomSurfaceUrl({ collection: 'c', key: 'dicom/1', huMin: 300, huMax: 3071 })).toBe(url);
  });

  test('the address of a mask needs no range', () => {
    expect(client.dicomSurfaceUrl({ collection: 'c', key: 'k', mask: 'k/masks/a' })).toBe('/v1/dicom/surface?collection=c&key=k&mask=k%2Fmasks%2Fa');
  });

  test('the bytes are fetched with the session token', async () => {
    const fetchMock = stubFetch(new Response('glTF'));
    const { signal } = new AbortController();
    const bytes = await client.fetchDicomSurface(url, { signal });
    expect(new TextDecoder().decode(bytes)).toBe('glTF');
    expect(lastRequest(fetchMock)).toMatchObject({ url, signal, headers: { Authorization: 'Bearer tok' } });
  });

  test('a refusal carries its status and sentence', async () => {
    stubFetch(jsonResponse({ error: 'too many triangles' }, { status: 409 }));
    await expect(client.fetchDicomSurface(url)).rejects.toMatchObject({ status: 409, body: { error: 'too many triangles' } });
  });
});
