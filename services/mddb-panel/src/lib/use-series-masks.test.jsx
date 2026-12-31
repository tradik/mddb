// @vitest-environment jsdom
// useSeriesMasks: the lists of a loaded timeline while the page changes them.
import { test, expect, afterEach } from 'vitest';
import { act, cleanup, renderHook } from '@testing-library/react';
import { useSeriesMasks } from './use-series-masks';
import { descriptionOf, maskOf, seriesOf, studyOf } from '../../test/imaging-fixtures.js';

afterEach(cleanup);

test('adds, replaces and removes masks of one series', () => {
  const studies = [studyOf(1, '2025-01-10', [seriesOf(1, { masks: [maskOf(1, 'left')] })]), studyOf(2, '2025-07-09', [seriesOf(2, { masks: undefined })])];
  const { result } = renderHook(() => useSeriesMasks(studies));
  const lists = () => result.current.series.map((s) => s.masks.map((m) => `${m.label} ${m.meanHu}`));
  expect([lists(), result.current.version, result.current.series[1].studyDate]).toEqual([[['left 32.5'], []], 0, '2025-07-09']);
  act(() => result.current.masks.add('dicom/s2/a', [maskOf(2, 'x'), maskOf(2, 'y')]));
  act(() => result.current.masks.add('dicom/s1/a', [maskOf(1, 'left', { meanHu: 40 })]));
  expect([lists(), result.current.version]).toEqual([[['left 40'], ['x 32.5', 'y 32.5']], 2]);
  act(() => result.current.masks.remove('dicom/s2/a', maskOf(2, 'x').key));
  expect([lists(), result.current.version]).toEqual([[['left 40'], ['y 32.5']], 3]);
});

test('descriptions are kept beside the masks and do not touch their version', () => {
  const studies = [studyOf(2, '2025-07-09', [seriesOf(2, { descriptions: [descriptionOf('one')] })])];
  const { result } = renderHook(() => useSeriesMasks(studies));
  act(() => result.current.descriptions.add('dicom/s2/a', [descriptionOf('two')]));
  act(() => result.current.descriptions.remove('dicom/s2/a', descriptionOf('one').key));
  expect(result.current.series[0].descriptions).toEqual([descriptionOf('two')]);
  expect([result.current.version, result.current.series[0].masks]).toEqual([0, []]);
});

test('a stored finding shows at once', () => {
  const { result } = renderHook(() => useSeriesMasks([studyOf(2, '2025-07-09', [seriesOf(2)])]));
  act(() => result.current.findings.add('dicom/s2/a', [{ key: 'f', text: 'one' }]));
  act(() => result.current.findings.add('dicom/s2/a', [{ key: 'f', text: 'two' }]));
  expect([result.current.series[0].findings, result.current.version]).toEqual([[{ key: 'f', text: 'two' }], 0]);
});
