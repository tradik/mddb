// reading-layout: every stored orientation ends up in the reading layout, and
// a point of the displayed picture still belongs to the same voxel.
import { describe, test, expect } from 'vitest';
import { drawMatrix, edgeLetters, patientAxes, readingGeometry, storedLayoutNote } from './reading-layout';
import { pictureGeometry, pixelOf, voxelAt } from './plane-geometry';
import { seriesOf } from '../../test/imaging-fixtures.js';

/** Direction cosines of axial slices for each way a patient can lie in the scanner. */
const POSITIONS = [
  ['head first, supine', [1, 0, 0, 0, 1, 0]],
  ['head first, prone', [-1, 0, 0, 0, -1, 0]],
  ['feet first, supine', [-1, 0, 0, 0, 1, 0]],
  ['feet first, prone', [1, 0, 0, 0, -1, 0]],
  ['head first, one side down', [0, 1, 0, -1, 0, 0]],
  ['head first, other side down', [0, -1, 0, 1, 0, 0]],
  ['feet first, one side down', [0, 1, 0, 1, 0, 0]],
  ['feet first, other side down', [0, -1, 0, -1, 0, 0]],
];

const size = { slice: 30, row: 40, column: 60 };
const none = { slice: 0, row: 0, column: 0 };
const AXES = Object.keys(size);

/** A picture across `x` and down `y` of the volume, half as large as its grid; `up` starts it at the last slice. */
function pictureOf(x, y, up) {
  const pixels = { width: size[x] / 2, height: size[y] / 2 };
  return pictureGeometry({
    origin: { ...none, [x]: 0.5, [y]: up ? size[y] - 1.5 : 0.5 },
    stepX: { ...none, [x]: 2 },
    stepY: { ...none, [y]: up ? -2 : 2 },
    pixelWidthMm: 1, pixelHeightMm: 3,
  }, pixels);
}

const PICTURES = [
  ['stored', pictureOf('column', 'row')],
  ['across the rows, last slice on top', pictureOf('column', 'slice', true)],
  ['across the rows, first slice on top', pictureOf('column', 'slice')],
  ['across the columns, last slice on top', pictureOf('row', 'slice', true)],
  ['across the columns, first slice on top', pictureOf('row', 'slice')],
];

const cross = ([a, b, c], [d, e, f]) => [b * f - c * e, c * d - a * f, a * e - b * d];

/** The way through the patient (left, back, head) from one voxel to another. */
function wayInPatient(orientation, from, to) {
  const [column, row] = [orientation.slice(0, 3), orientation.slice(3)];
  const directions = { column, row, slice: cross(column, row) };
  return [0, 1, 2].map((part) => Math.sign(AXES.reduce((sum, axis) => sum + directions[axis][part] * (to[axis] - from[axis]), 0)));
}

describe.each(POSITIONS)('%s', (_position, orientation) => {
  const axes = patientAxes(orientation);

  test.each(PICTURES)('%s: right on the left, anterior or head on top', (_name, stored) => {
    const shown = readingGeometry(stored, axes);
    const at = (x, y) => voxelAt({ x, y }, shown, none, size);
    const across = wayInPatient(orientation, at(0.1, 0.5), at(0.9, 0.5));
    const down = wayInPatient(orientation, at(0.5, 0.1), at(0.5, 0.9));
    // Compared as text: 0 and -0 are one direction.
    const layout = `${across} / ${down}`;
    const letters = {
      '1,0,0 / 0,1,0': { left: 'R', right: 'L', top: 'A', bottom: 'P' },
      '1,0,0 / 0,0,-1': { left: 'R', right: 'L', top: 'H', bottom: 'F' },
      '0,1,0 / 0,0,-1': { left: 'A', right: 'P', top: 'H', bottom: 'F' },
    };
    expect(Object.keys(letters)).toContain(layout);
    expect(edgeLetters(shown, axes)).toEqual(letters[layout]);
  });

  test.each(PICTURES)('%s: point, voxel and point again', (_name, stored) => {
    const shown = readingGeometry(stored, axes);
    for (const [x, y] of [[0, 0], [3, 2], [shown.width - 1, shown.height - 1]]) {
      // The middle of a pixel lies between two voxels; a quarter further is one.
      const point = { x: x + 0.25, y: y + 0.25 };
      const voxel = voxelAt({ x: point.x / shown.width, y: point.y / shown.height }, shown, none, size);
      expect(pixelOf(voxel, shown)).toEqual(point);
    }
  });

  test.each(PICTURES)('%s: each pixel is drawn where its voxel is marked', (_name, stored) => {
    const shown = readingGeometry(stored, axes);
    const [a, b, c, d, e, f] = drawMatrix(shown);
    const voxel = { slice: 4, row: 7, column: 11 };
    const { x, y } = pixelOf(voxel, stored);
    expect(pixelOf(voxel, shown)).toEqual({ x: a * x + c * y + e, y: b * x + d * y + f });
    expect(shown.widthMm / shown.width).toBe(shown.turn.transpose ? 3 : 1);
    expect(shown.heightMm / shown.height).toBe(shown.turn.transpose ? 1 : 3);
  });
});

test('a localizer seen from the front gets head on top as well', () => {
  const axes = patientAxes([0, 0, -1, -1, 0, 0]);
  const shown = readingGeometry(pictureOf('column', 'row'), axes);
  expect(shown.turn).toEqual({ transpose: true, flipX: true, flipY: false });
  expect(edgeLetters(shown, axes)).toEqual({ left: 'R', right: 'L', top: 'H', bottom: 'F' });
});

describe('a series that cannot be laid out', () => {
  const tilted = (degrees) => [1, 0, 0, 0, Math.cos(degrees * Math.PI / 180), Math.sin(degrees * Math.PI / 180)];

  test.each([
    ['without an orientation', undefined, 'it does not say how the patient lay'],
    ['with half of one', [1, 0, 0], 'it does not say how the patient lay'],
    ['oblique', tilted(20), 'it was scanned at an angle'],
    ['with directions that are not perpendicular', [1, 0, 0, 1, 0, 0], 'it was scanned at an angle'],
  ])('%s stays as stored, and the note says why', (_name, orientation, reason) => {
    const stored = pictureOf('column', 'row');
    const axes = patientAxes(orientation);
    expect(axes).toBeNull();
    const shown = readingGeometry(stored, axes);
    expect(shown).toMatchObject(stored);
    expect(drawMatrix(shown)).toEqual([1, 0, 0, 1, 0, 0]);
    expect(edgeLetters(shown, axes)).toBeNull();
    expect(storedLayoutNote({ studyDate: '2025-01-10', orientation })).toContain(reason);
  });

  test('a small tilt is allowed', () => {
    expect(patientAxes(tilted(5))).toEqual(patientAxes([1, 0, 0, 0, 1, 0]));
    expect(storedLayoutNote(seriesOf(1))).toBeNull();
  });
});
