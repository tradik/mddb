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
