// plane-view: zoom, pan and the window drag.
import { describe, test, expect } from 'vitest';
import { START_VIEW, draggedWindow, panned, pictureBox, zoomed } from './plane-view';

const area = { width: 400, height: 200 };
const geometry = { widthMm: 100, heightMm: 100 };

describe('the box of a picture', () => {
  test('fits without stretching, in the middle', () => {
    expect(pictureBox(area, geometry, START_VIEW)).toEqual({ left: 100, top: 0, width: 200, height: 200 });
    expect(pictureBox(area, { widthMm: 400, heightMm: 100 }, START_VIEW)).toEqual({ left: 0, top: 50, width: 400, height: 100 });
  });

  test('zoom at a point keeps what is under it', () => {
    const point = { x: 150, y: 40 };
    const share = (view) => {
      const box = pictureBox(area, geometry, view);
      return [(point.x - box.left) / box.width, (point.y - box.top) / box.height];
    };
    const view = zoomed({ zoom: 2, x: 0.1, y: -0.2 }, 1.5, area, point);
    expect(view.zoom).toBe(3);
    share({ zoom: 2, x: 0.1, y: -0.2 }).forEach((part, i) => expect(share(view)[i]).toBeCloseTo(part));
  });

  test('zoom has limits and works from the middle without a point', () => {
    expect(zoomed(START_VIEW, 0.5, area)).toEqual({ zoom: 1, x: 0, y: 0 });
    expect(zoomed(START_VIEW, 1000, area).zoom).toBe(20);
  });

  test('pan is a share of the pane and stops before the picture is lost', () => {
    expect(panned(START_VIEW, { dx: 40, dy: -20 }, area)).toEqual({ zoom: 1, x: 0.1, y: -0.1 });
    expect(panned(START_VIEW, { dx: 9999, dy: -9999 }, area)).toEqual({ zoom: 1, x: 0.5, y: -0.5 });
  });
});

test('a window drag widens to the right and raises the centre downwards, in proportion', () => {
  expect(draggedWindow({ center: 40, width: 400 }, { dx: 10, dy: 5 })).toEqual({ center: 45, width: 410 });
  expect(draggedWindow({ center: 40, width: 1600 }, { dx: 10, dy: -5 })).toEqual({ center: 20, width: 1640 });
  expect(draggedWindow({ center: 40, width: 80 }, { dx: -500, dy: 0 })).toEqual({ center: 40, width: 1 });
});
