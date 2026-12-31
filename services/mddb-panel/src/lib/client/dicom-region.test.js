// client/dicom-region: a cube of grey values with its place in its headers.
import { expect, test, vi } from 'vitest';
import { lastRequest, stubFetch } from '../../../test/fetch-mock.js';

vi.mock('../auth', () => ({ authManager: { getToken: () => 'tok' } }));

const { default: client } = await import('../mddb-client');

test('getDicomRegion reads the values and what the headers say about them', async () => {
  const registration = { status: 'registered', meanMm: 0.8 };
  const headers = {
    'X-Dicom-Dimensions': '2,1,1', 'X-Dicom-Spacing-Mm': '1', 'X-Dicom-Origin-Mm': '-1.5,2,3', 'X-Dicom-Transform': '1,0,0,4,0,1,0,5,0,0,1,6,0,0,0,1',
    'X-Dicom-Registration': JSON.stringify(registration),
  };
  const fetchMock = stubFetch(new Response(Int16Array.from([-1024, 60]), { headers }));
  await expect(client.getDicomRegion({ collection: 'c', key: 'k', mask: 'm', reference: 'r', size: 160 })).resolves.toEqual({
    values: Int16Array.from([-1024, 60]), dimensions: [2, 1, 1], spacingMm: 1, originMm: [-1.5, 2, 3], transform: [1, 0, 0, 4, 0, 1, 0, 5, 0, 0, 1, 6, 0, 0, 0, 1], registration,
  });
  expect(lastRequest(fetchMock).url).toBe('/v1/dicom/region?collection=c&key=k&mask=m&reference=r&size=160');
});
