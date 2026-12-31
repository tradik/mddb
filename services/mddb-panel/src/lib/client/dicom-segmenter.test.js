// client/dicom-segmenter and client/dicom-attachments: the requests they send.
import { beforeEach, expect, test, vi } from 'vitest';
import { expectEndpoint, jsonResponse, lastRequest, stubFetch } from '../../../test/fetch-mock.js';

vi.mock('../auth', () => ({ authManager: { getToken: () => 'tok' } }));

const { default: client } = await import('../mddb-client');

beforeEach(() => {
  vi.spyOn(console, 'error').mockImplementation(() => {});
});

const job = { collection: 'c', id: 'j1' };
test.each([
  ['the model and its jobs', (c) => c.getDicomSegmenter({ collection: 'c' }), '/v1/dicom/segmenter?collection=c', 'GET', undefined],
  ['a series', (c) => c.runDicomSegmenter({ collection: 'c', key: 'k' }), '/v1/dicom/segmenter/run', 'POST', { collection: 'c', key: 'k' }],
  ['a study with a head', (c) => c.runDicomSegmenter({ collection: 'c', study: 's', allowRecognizable: true }), '/v1/dicom/segmenter/run', 'POST', { collection: 'c', study: 's', allowRecognizable: true }],
  ['a job', (c) => c.getDicomSegmenterJob(job), '/v1/dicom/segmenter/job?collection=c&id=j1', 'GET', undefined],
  ['the end of a job', (c) => c.cancelDicomSegmenterJob(job), '/v1/dicom/segmenter/cancel', 'POST', job],
  ['the outline in use', (c) => c.setCurrentDicomMask({ collection: 'c', mask: 'k/masks/a' }), '/v1/dicom/mask/current', 'POST', { collection: 'c', mask: 'k/masks/a' }],
  ['an attachment that goes', (c) => c.deleteDicomAttachment({ collection: 'c', key: 'e/attachments/1' }), '/v1/dicom/attachments/delete', 'POST', { collection: 'c', key: 'e/attachments/1' }],
])('%s', (_name, call, url, method, body) => expectEndpoint(client, call, url, method, body));

test('an attachment is sent with the file last, and comes back as bytes', async () => {
  const fetchMock = stubFetch(jsonResponse({ key: 'a' }, { status: 201 }), new Response('bytes'));
  await expect(client.addDicomAttachment({ collection: 'c', event: 'e', file: new File(['ab'], 'n.txt') })).resolves.toEqual({ key: 'a' });
  const { url, body, headers } = lastRequest(fetchMock);
  expect([url, headers.Authorization, [...body.keys()], body.get('name')]).toEqual(['/v1/dicom/attachments/add', 'Bearer tok', ['collection', 'event', 'name', 'file'], 'n.txt']);
  const blob = await client.getDicomAttachment({ collection: 'c', key: 'e/attachments/1' });
  expect(await blob.text()).toBe('bytes');
  expect(lastRequest(fetchMock).url).toBe('/v1/dicom/attachments?collection=c&key=e%2Fattachments%2F1');
});
