// @vitest-environment jsdom
import { expect, test } from 'vitest';
import { act, renderHook } from '@testing-library/react';
import { useDistances } from './use-distances';

const place = { seriesKey: 's', plane: 'axial', index: 3, widthMm: 100, heightMm: 50 };
const at = (x, y = 0.5) => ({ x, y });

test('a drag keeps a distance, a click does not', () => {
  const { result } = renderHook(() => useDistances());
  act(() => result.current.extend(at(0.5)));
  act(() => result.current.finish());
  expect(result.current).toMatchObject({ list: [], draft: null });
  act(() => result.current.begin(place, at(0.1)));
  act(() => result.current.finish());
  expect(result.current.list).toEqual([]);
  act(() => result.current.begin(place, at(0.1)));
  act(() => result.current.extend(at(1.4)));
  act(() => result.current.finish());
  expect(result.current.list).toMatchObject([{ id: 1, a: at(0.1), b: at(1) }]);
});

test('two marks on one image make a distance; a mark elsewhere starts again', () => {
  const { result } = renderHook(() => useDistances());
  act(() => result.current.mark(place, at(0.1)));
  act(() => result.current.finish());
  for (const other of [{ index: 4 }, { index: 4, plane: 'coronal' }, { index: 4, plane: 'coronal', seriesKey: 't' }]) {
    act(() => result.current.mark({ ...place, ...other }, at(0.2)));
    expect(result.current.draft).toMatchObject({ ...other, a: at(0.2), isMarked: true });
  }
  act(() => result.current.mark({ ...place, index: 4, plane: 'coronal', seriesKey: 't' }, at(0.6)));
  expect(result.current.list).toHaveLength(1);
  act(() => result.current.remove(1));
  act(() => result.current.mark(place, at(0.1)));
  act(() => result.current.cancel());
  expect(result.current).toMatchObject({ list: [], draft: null });
});
