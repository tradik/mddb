// The words that describe the 3D view.
import { test, expect } from 'vitest';
import { boundsText, describeResult, describeScene, valueRange } from './mesh-text';

const mesh = { indices: { length: 3702 }, meta: { intervalMin: -200, intervalMax: 300 } };

test('the state of a date', () => {
  expect(describeResult(undefined)).toBe('loading');
  expect(describeResult({ error: 'x' })).toBe('could not be loaded');
  expect(describeResult({ mesh })).toBe('values -200 to 300, 1,234 triangles');
  expect(describeResult({ mesh: { ...mesh, meta: {} } })).toBe('1,234 triangles');
  expect(describeResult({ mesh: { empty: true, meta: mesh.meta } })).toBe('no voxels in this range (values -200 to 300)');
  expect(describeResult({ mesh: { empty: true, meta: {} } })).toBe('no voxels in this range');
  expect(valueRange({ intervalMin: 1 })).toBe('');
});

test('the scene', () => {
  expect(describeScene([])).toBe('3D view, no date shown.');
  expect(describeScene([{ model: { date: '2026-01-02' }, result: { mesh } }, { model: { date: '2026-02-02' } }]))
    .toBe('3D surface view. 2026-01-02: values -200 to 300, 1,234 triangles; 2026-02-02: loading.');
});

test('bounds in millimetres', () => {
  expect(boundsText({ min: [-0.02, 0, 0.4], max: [0.0351, 0.01, 0.5] })).toBe('x -20 to 35 mm, y 0 to 10 mm, z 400 to 500 mm');
});
