// client/dicom-masks: the requests that store masks.
import { describe, test, expect, vi, beforeEach } from 'vitest';
import { expectEndpoint, stubFetch, lastRequest, jsonResponse } from '../../../test/fetch-mock.js';

vi.mock('../auth', () => ({ authManager: { getToken: () => 'tok' } }));

const { default: client } = await import('../mddb-client');

beforeEach(() => {
  vi.spyOn(console, 'error').mockImplementation(() => {});
});

const seeds = [{ slice: 0, row: 1, column: 2 }];

describe('segmentDicom', () => {
  test.each([
    ['a tolerance', { tolerance: 30, openingRadius: 0 }],
    ['a range in some slices', { huMin: -20, huMax: 100, openingRadius: 2, slices: { start: 3, end: 9 } }],
  ])('sends %s', (_name, values) => {
    const body = { collection: 'c', key: 'k', label: 'left', seeds, ...values };
    return expectEndpoint(client, (c) => c.segmentDicom(body), '/v1/dicom/segment', 'POST', body);
  });

  test('names an organ in place of points', () => {
    const body = { collection: 'c', key: 'k', organ: 'liver' };
    return expectEndpoint(client, (c) => c.segmentDicom(body), '/v1/dicom/segment', 'POST', body);
  });

  test('a refusal keeps the report of the server', async () => {
    const body = { error: 'not bounded', report: { voxels: 9 } };
    stubFetch(jsonResponse(body, { status: 409 }));
    await expect(client.segmentDicom({ seeds })).rejects.toMatchObject({ status: 409, body });
  });
});

test('reviewDicom asks about one mask, with the limits given', () => {
  const body = { collection: 'c', key: 'k', mask: 'k/masks/liver', minZ: 3, novelty: { minZ: 6 } };
  return expectEndpoint(client, (c) => c.reviewDicom(body), '/v1/dicom/review', 'POST', body);
});

describe('importDicomMask', () => {
  test('sends the file last, with the session token', async () => {
    const fetchMock = stubFetch(jsonResponse({ masks: [], problems: [] }, { status: 201 }));
    const { signal } = new AbortController();
    const file = new File(['ab'], 'labels.raw');
    await expect(client.importDicomMask({ collection: 'c', key: 'k', labels: { 1: 'left' }, file }, { signal })).resolves.toEqual({ masks: [], problems: [] });
    const request = lastRequest(fetchMock);
    expect(request).toMatchObject({ url: '/v1/dicom/mask', method: 'POST', signal, headers: { Authorization: 'Bearer tok' } });
    expect([...request.body.keys()]).toEqual(['collection', 'key', 'labels', 'volume']);
    expect([request.body.get('collection'), request.body.get('key'), request.body.get('labels')]).toEqual(['c', 'k', '{"1":"left"}']);
    expect(await request.body.get('volume').text()).toBe('ab');
  });

  test('works without options', async () => {
    stubFetch(jsonResponse({ masks: [] }));
    await expect(client.importDicomMask({ labels: {}, file: new Blob([]) })).resolves.toEqual({ masks: [] });
  });
});
