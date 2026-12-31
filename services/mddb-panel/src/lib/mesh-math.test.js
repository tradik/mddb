// Camera arithmetic: what lands where on the screen, in clip coordinates.
import { describe, test, expect } from 'vitest';
import {
  MAX_PITCH, boundingSphere, cameraAxes, cameraMatrix, dot, fitCamera, looksPast, multiply, orbitCamera, panCamera, pictureOf, turnedCamera, zoomCamera,
} from './mesh-math';

const camera = { target: [0, 0, 0], distance: 2, yaw: 0, pitch: 0 };
const unitSphere = { centre: [0, 0, 0], radius: 1 };

/** The normalised screen position of a world point: x right, y up, z into the screen, each -1 to 1. */
function project(point, view = camera, aspect = 1, sphere = unitSphere) {
  const m = cameraMatrix(view, sphere, aspect);
  const out = [0, 1, 2, 3].map((row) => m[row] * point[0] + m[4 + row] * point[1] + m[8 + row] * point[2] + m[12 + row]);
  return out.slice(0, 3).map((value) => value / out[3]);
}

describe('camera', () => {
  test('stands in front of the patient with the head up and the left side on the right', () => {
    expect(project([0, 0, 0]).slice(0, 2)).toEqual([0, 0]);
    expect(project([0, 0, 0.1])[1]).toBeGreaterThan(0); // head
    expect(project([0.1, 0, 0])[0]).toBeGreaterThan(0); // left
    expect(project([0, -0.5, 0])[2]).toBeLessThan(project([0, 0.5, 0])[2]); // the front is nearer
  });

  test('its axes stay perpendicular unit vectors in every direction', () => {
    const { right, up, forward } = cameraAxes({ yaw: 0.7, pitch: -0.4 });
    for (const axis of [right, up, forward]) expect(dot(axis, axis)).toBeCloseTo(1);
    expect(dot(right, up)).toBeCloseTo(0);
    expect(dot(right, forward)).toBeCloseTo(0);
    expect(dot(up, forward)).toBeCloseTo(0);
  });

  test('the scene follows a pointer that moves right and down', () => {
    const front = [0, -0.5, 0];
    expect(project(front, orbitCamera(camera, 0.2, 0))[0]).toBeGreaterThan(0);
    expect(project(front, orbitCamera(camera, 0, 0.2))[1]).toBeLessThan(0);
    const moved = panCamera(camera, 0.25, 0.25);
    // A quarter of the view's height is half a clip unit.
    expect(project([0, 0, 0], moved)[0]).toBeCloseTo(0.5);
    expect(project([0, 0, 0], moved)[1]).toBeCloseTo(-0.5);
  });

  test('turning stops short of the poles', () => {
    expect(orbitCamera(camera, 0, 9).pitch).toBe(MAX_PITCH);
    expect(orbitCamera(camera, 0, -9).pitch).toBe(-MAX_PITCH);
  });

  test('zoom keeps the distance within the range of the scene', () => {
    expect(zoomCamera(camera, 0.5, unitSphere).distance).toBe(1);
    expect(zoomCamera(camera, 1e-9, unitSphere).distance).toBe(0.05);
    expect(zoomCamera(camera, 1e9, unitSphere).distance).toBe(20);
  });

  test.each([1, 2.5, 0.4])('a fitted sphere is on screen at aspect %f', (aspect) => {
    const sphere = { centre: [1, 2, 3], radius: 0.4 };
    const fitted = fitCamera({ ...camera, yaw: 1, pitch: 0.5 }, sphere, aspect);
    expect(fitted).toMatchObject({ yaw: 1, pitch: 0.5, target: [1, 2, 3] });
    const { right, up, forward } = cameraAxes(fitted);
    for (const axis of [right, up, forward]) {
      for (const side of [-0.4, 0.4]) {
        const point = sphere.centre.map((value, i) => value + side * axis[i]);
        project(point, fitted, aspect, sphere).forEach((value) => expect(Math.abs(value)).toBeLessThan(1));
      }
    }
  });
});

test('multiply by the identity changes nothing', () => {
  const identity = Float32Array.from({ length: 16 }, (_, i) => (i % 5 === 0 ? 1 : 0));
  const m = Float32Array.from({ length: 16 }, (_, i) => i);
  expect(multiply(m, identity)).toEqual(m);
  expect(multiply(identity, m)).toEqual(m);
});

describe('bounds', () => {
  const box = { min: [0, 0, 0], max: [2, 2, 1] };

  test('of several shifted boxes', () => {
    expect(boundingSphere([box], [[0, 0, 0]])).toEqual({ centre: [1, 1, 0.5], radius: 1.5 });
    expect(boundingSphere([box, box], [[0, 0, 0], [2, 0, 0]]).centre).toEqual([2, 1, 0.5]);
  });

  test('of nothing, and of a single point', () => {
    expect(boundingSphere([], [])).toBeNull();
    expect(boundingSphere([{ min: [1, 1, 1], max: [1, 1, 1] }], [[0, 0, 0]]).radius).toBeGreaterThan(0);
  });

  test('looksPast compares the target with the sphere', () => {
    expect(looksPast(camera, { centre: [0.5, 0, 0], radius: 1 })).toBe(false);
    expect(looksPast(camera, { centre: [5, 0, 0], radius: 1 })).toBe(true);
  });
});

test('turnedCamera looks from another side and stays below the poles', () => {
  expect(turnedCamera(camera, 1, 9)).toEqual({ ...camera, yaw: 1, pitch: MAX_PITCH });
});

test('pictureOf puts points where the camera matrix does', () => {
  const view = { target: [0.1, 0, 0.2], distance: 2, yaw: 0.6, pitch: 0.3 };
  const { project: placeOf, metresPerPixel } = pictureOf(view, 600, 400);
  const point = [0.3, -0.2, 0.4];
  const [x, y] = project(point, view, 1.5);
  expect(placeOf(point).x).toBeCloseTo((x + 1) * 300);
  expect(placeOf(point).y).toBeCloseTo((1 - y) * 200);
  const { right } = cameraAxes(view);
  const beside = view.target.map((value, axis) => value + right[axis] * metresPerPixel * 10);
  expect(placeOf(beside).x).toBeCloseTo(310);
});
