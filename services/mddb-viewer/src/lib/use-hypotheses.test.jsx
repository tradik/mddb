// @vitest-environment jsdom
import { expect, test, vi } from 'vitest';
import { act, renderHook } from '@testing-library/react';
import mddbClient from '@panel/lib/mddb-client';
import { useHypotheses } from './use-hypotheses';

test('nothing is calculated while there is neither a focus nor an answer', async () => {
  vi.spyOn(mddbClient, 'getStoredDicomHypotheses').mockResolvedValue({ hypotheses: [] });
  const weigh = vi.spyOn(mddbClient, 'weighDicomHypotheses');
  const { result } = renderHook(() => useHypotheses({ collection: 'c', subjectId: 'p' }));
  await act(async () => {});
  expect(result.current).toMatchObject({ answer: null, isLoaded: true });
  await act(async () => result.current.calculate());
  expect(weigh).not.toHaveBeenCalled();
});
