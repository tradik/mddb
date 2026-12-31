// What an account may read and write, asked through the real client.
import { describe, test, expect, vi } from 'vitest';
import { jsonResponse, lastRequest, stubFetch } from '../../../test/fetch-mock.js';

vi.mock('../auth', () => ({ authManager: { getToken: () => 'tok' } }));

const { default: client } = await import('../mddb-client');
const { onSessionRejected } = await import('../session-events');

const refusal = (status) => jsonResponse({ error: 'refused' }, { status });
vi.spyOn(console, 'error').mockImplementation(() => {});

describe('listReadableCollections', () => {
  test('every collection, for an account that may read all', async () => {
    const fetchMock = stubFetch(jsonResponse({ collections: [{ name: 'a' }, { name: 'b' }] }), jsonResponse({}));
    await expect(client.listReadableCollections()).resolves.toEqual(['a', 'b']);
    expect(lastRequest(fetchMock)).toMatchObject({ url: '/v1/stats', method: 'GET' });
    await expect(client.listReadableCollections()).resolves.toEqual([]);
  });

  test('else the list the server filters to the account', async () => {
    const fetchMock = stubFetch(refusal(403), jsonResponse({ data: [{ id: 'scans' }], has_more: false }));
    await expect(client.listReadableCollections()).resolves.toEqual(['scans']);
    expect(lastRequest(fetchMock).url).toBe('/v1/vector_stores?limit=100');
  });

  test.each([
    ['the filtered list is switched off', refusal(404)],
    ['it holds more than one answer does', jsonResponse({ data: [{ id: 'scans' }], has_more: true })],
  ])('unknown when %s', async (_label, answer) => {
    stubFetch(refusal(403), answer);
    await expect(client.listReadableCollections()).resolves.toBeNull();
  });

  test('any other failure is reported', async () => {
    stubFetch(refusal(503), refusal(403), refusal(500));
    await expect(client.listReadableCollections()).rejects.toMatchObject({ status: 503 });
    await expect(client.listReadableCollections()).rejects.toMatchObject({ status: 500 });
  });
});

describe('listImagingCollections', () => {
  test('is the answer of the server, or null from one without the route', async () => {
    const list = [{ name: 'scans', studies: 2, canWrite: true }];
    const fetchMock = stubFetch(jsonResponse(list), refusal(404));
    await expect(client.listImagingCollections()).resolves.toEqual(list);
    expect(lastRequest(fetchMock)).toMatchObject({ url: '/v1/dicom/collections', method: 'GET' });
    await expect(client.listImagingCollections()).resolves.toBeNull();
  });

  test('a module that is off and any other failure are reported', async () => {
    stubFetch(jsonResponse({ error: 'feature disabled', feature: 'dicom' }, { status: 404 }), refusal(403));
    await expect(client.listImagingCollections()).rejects.toMatchObject({ status: 404 });
    await expect(client.listImagingCollections()).rejects.toMatchObject({ status: 403 });
  });
});

describe('mayWriteCollection', () => {
  test.each([[405, true], [403, false], [500, true]])('%s means %s', async (status, expected) => {
    const fetchMock = stubFetch(refusal(status));
    await expect(client.mayWriteCollection('a b')).resolves.toBe(expected);
    const request = lastRequest(fetchMock);
    expect([request.url, request.method, request.body]).toEqual(['/v1/update?collection=a%20b', 'GET', undefined]);
  });

  test('an answer without an error counts as yes, and an abort stays an abort', async () => {
    stubFetch(jsonResponse({}), new DOMException('stopped', 'AbortError'));
    await expect(client.mayWriteCollection('a')).resolves.toBe(true);
    await expect(client.mayWriteCollection('a')).rejects.toMatchObject({ name: 'AbortError' });
  });
});

test('a refused token is reported to whoever listens, once per request', async () => {
  const listener = vi.fn();
  const stop = onSessionRejected(listener);
  stubFetch(refusal(401), refusal(403), refusal(401));
  await expect(client.getMe()).rejects.toMatchObject({ status: 401 });
  await expect(client.getMe()).rejects.toMatchObject({ status: 403 });
  expect(listener).toHaveBeenCalledTimes(1);
  stop();
  await expect(client.getMe()).rejects.toMatchObject({ status: 401 });
  expect(listener).toHaveBeenCalledTimes(1);
});
