// @vitest-environment jsdom
import { expect, test } from 'vitest';
import { act, renderHook } from '@testing-library/react';
import { useOrgans } from './use-organs';

test('a point can be added only to an organ that was extracted', () => {
  const { result } = renderHook(() => useOrgans({ collection: 'c', masks: {} }));
  act(() => result.current.addPoint());
  expect(result.current).toMatchObject({ armed: null, review: null, canAddPoint: false });
});
