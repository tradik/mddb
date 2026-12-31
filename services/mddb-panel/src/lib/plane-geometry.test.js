// plane-geometry: between pictures of the three planes and stored voxels.
import { describe, test, expect } from 'vitest';
import { colorOfAxis, movedTo, pictureGeometry, pixelOf, placed, voxelAt, PLANES } from './plane-geometry';
import { imageInfo } from '../../test/imaging-fixtures.js';

const size = { slice: 80, row: 100, column: 200 };
const coronal = pictureGeometry(imageInfo({ plane: 'coronal', index: 7 }), { width: 100, height: 80 });
const axial = pictureGeometry(imageInfo(), { width: 100, height: 50 });

test('a place without parts is the middle, and stays inside the volume', () => {
  expect(placed({}, size)).toEqual({ slice: 40, row: 50, column: 100 });
  expect(placed({ slice: 500, row: -3, column: 0 }, size)).toEqual({ slice: 79, row: 0, column: 0 });
  expect(movedTo({ slice: 1, row: 2, column: 3 }, 'row', 999, size)).toEqual({ slice: 1, row: 99, column: 3 });
});

test('each plane has its own colour in the others', () => {
  expect(new Set(['slice', 'row', 'column'].map(colorOfAxis)).size).toBe(3);
  expect(colorOfAxis('row')).toBe(PLANES.coronal.color);
});

describe('pictures', () => {
  test('a coronal one has the last slice on top', () => {
    expect(coronal).toMatchObject({ widthMm: 160, heightMm: 80, across: { axis: 'column' }, down: { axis: 'slice', step: -1 } });
    const voxel = { slice: 0, row: 7, column: 0 };
    expect(voxelAt({ x: 0, y: 0 }, coronal, voxel, size)).toEqual({ slice: 79, row: 7, column: 0 });
    expect(voxelAt({ x: 0.505, y: 0.99 }, coronal, voxel, size)).toEqual({ slice: 0, row: 7, column: 101 });
    expect(voxelAt({ x: 9, y: 9 }, coronal, voxel, size)).toEqual({ slice: 0, row: 7, column: 199 });
  });

  test('pixelOf is the way back', () => {
    const voxel = { slice: 20, row: 7, column: 60 };
    const { x, y } = pixelOf(voxel, coronal);
    expect([x, y]).toEqual([30.25, 59.5]);
    expect(voxelAt({ x: x / 100, y: y / 80 }, coronal, { ...voxel, slice: 0, column: 0 }, size)).toEqual(voxel);
  });

  test('without a mapping it is axial and covers the grid, in pixels', () => {
    const plain = pictureGeometry({ rows: 100, columns: 200 }, { width: 100, height: 50 });
    expect(plain.across).toEqual(axial.across);
    expect(plain.down).toEqual(axial.down);
    expect([plain.widthMm, plain.heightMm]).toEqual([100, 50]);
  });
});
