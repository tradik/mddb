// @vitest-environment jsdom
// Which collections are offered on the Imaging page.
import { test, expect, vi, beforeEach, afterEach } from 'vitest';
import { act, cleanup, renderHook } from '@testing-library/react';

vi.mock('./mddb-client', () => ({ default: { listImagingCollections: vi.fn(), listReadableCollections: vi.fn(), search: vi.fn() } }));

const { default: client } = await import('./mddb-client');
const { useImagingCollections } = await import('./use-imaging-collections');

const answer = async () => {
  const { result } = renderHook(() => useImagingCollections());
  expect(result.current).toEqual({ names: null, access: {}, busy: true, error: null });
  await act(async () => {});
  return result.current;
};

beforeEach(() => {
  for (const fn of Object.values(client)) vi.mocked(fn).mockReset();
  client.listImagingCollections.mockResolvedValue(null);
});
afterEach(cleanup);

test('those the server lists, with what the account may do', async () => {
  client.listImagingCollections.mockResolvedValue([{ name: 'a', studies: 2, canWrite: true }, { name: 'b', studies: 1, canWrite: false }]);
  expect(await answer()).toEqual({ names: ['a', 'b'], access: { a: true, b: false }, busy: false, error: null });
  expect(client.listReadableCollections).not.toHaveBeenCalled();
});

test('those with a study, and those that could not be asked', async () => {
  client.listReadableCollections.mockResolvedValue(['blog', 'scans', 'slow']);
  client.search.mockImplementation(async ({ collection }) => {
    if (collection === 'slow') throw new Error('timeout');
    return { documents: collection === 'scans' ? [{}] : [] };
  });
  expect(await answer()).toEqual({ names: ['scans', 'slow'], access: {}, busy: false, error: null });
  expect(client.search).toHaveBeenCalledWith({ collection: 'blog', filterMeta: { kind: ['dicomStudy'] }, limit: 1 });
});

test('all of them, unasked, when there are very many', async () => {
  const names = Array.from({ length: 101 }, (_, i) => `c${i}`);
  client.listReadableCollections.mockResolvedValue(names);
  expect((await answer()).names).toEqual(names);
  expect(client.search).not.toHaveBeenCalled();
});

test('unknown when the server does not list them, or fails', async () => {
  client.listReadableCollections.mockResolvedValue(null);
  expect(await answer()).toEqual({ names: null, access: {}, busy: false, error: null });
  const error = new Error('down');
  client.listReadableCollections.mockRejectedValue(error);
  expect(await answer()).toEqual({ names: null, access: {}, busy: false, error });
});
