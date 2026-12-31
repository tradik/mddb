import { expect, test } from 'vitest';
import { operatorText, withReduced } from './reduced';

const reducedResolution = { reason: 'Too large.' };

test('the sentence about averaged voxels stands once', () => {
  const full = { warnings: ['Thick slices.'] };
  expect(withReduced(full)).toBe(full);
  expect(withReduced({ reducedResolution, warnings: ['Too large. Small parts can be missing.', 'Thick slices.'] })).toEqual({ warnings: ['Thick slices.'], reducedResolution: { reason: 'Too large.', text: 'Too large. Small parts can be missing.' } });
  expect(withReduced({ reducedResolution, warnings: ['Thick slices.'] })).toMatchObject({ warnings: ['Thick slices.'], reducedResolution: { text: 'Too large.' } });
  expect(withReduced({ reducedResolution })).toMatchObject({ warnings: [], reducedResolution: { text: 'Too large.' } });
});

test('the operator reads which setting to raise', () => {
  expect(operatorText({ setting: 'MADE_UP', limitBytes: 1048576 * 1.5, neededBytes: 1048576 * 2.1 })).toBe('MADE_UP allows 1 MiB. Full resolution of this series needs 3 MiB.');
});
