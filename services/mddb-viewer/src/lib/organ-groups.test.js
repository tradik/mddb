import { expect, test } from 'vitest';
import { groupedLabels, isBackground, isSearchedInside, isServerLabel, labelOfOrgan, labelOfSlug, searchText } from './organ-groups';
import { pancreasFacts } from './pancreas';

test('structures in their groups, unknown ones last', () => {
  expect(groupedLabels(['Mine', 'SACRUM', 'Liver'])).toEqual([{ title: 'Solid organs', labels: ['Liver'] }, { title: 'Bones', labels: ['SACRUM'] }, { title: 'Other structures', labels: ['Mine'] }]);
  expect([isServerLabel('Mine'), isServerLabel('sacrum'), isBackground('Mine'), isBackground('Left ribs')]).toEqual([false, true, false, true]);
  expect(['Mine', 'Liver', 'Gallbladder', 'Left psoas muscle', 'Stomach', 'Left lung', 'Sacrum'].map(isSearchedInside)).toEqual([true, true, true, true, false, false, false]);
  expect([labelOfOrgan('pancreas'), labelOfOrgan('x'), labelOfSlug('pancreas-body-and-tail'), labelOfSlug('x')]).toEqual(['Pancreas, body and tail', undefined, 'Pancreas, body and tail', undefined]);
  expect(searchText({ status: 'later' })).toBe('later');
  expect(searchText({ status: 'notAssessable', reason: 'failed', message: 'the search failed; the log says why' })).toBe('the search failed; the log says why');
  expect(searchText({ status: 'notAssessable', reason: 'tooLong', message: 'it was stopped' })).toBe('the search took too long: it was stopped');
  expect(searchText({ status: 'notAssessable', reason: 'outsideRange', message: 'the iliac crests do not show' })).toBe('cannot be assessed in this scan: the iliac crests do not show');
  expect(searchText({ status: 'notFound', message: 'the organ was not found: nothing looks like it' })).toBe('not found: nothing looks like it');
});

test('the pancreas without an outline of the spleen', () => {
  expect(pancreasFacts({ bodyThicknessMm: 18, tailThicknessMm: 15, meanHu: 38 }).map(([name]) => name)).toEqual(['Thickness of the body', 'Thickness of the tail', 'Mean density']);
});
