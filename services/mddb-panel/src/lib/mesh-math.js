/**
 * Camera and matrix arithmetic of the 3D view, without any GL. Matrices are
 * column-major Float32Array(16), as WebGL takes them; the world's up is +z.
 *
 * A camera is `{ target, distance, yaw, pitch }`: it circles `target`, and at
 * yaw 0, pitch 0 it stands in front of the patient (towards -y), so the
 * patient's left is on the right of the screen.
 */

/** Vertical field of view, in radians. */
export const FIELD_OF_VIEW = (35 * Math.PI) / 180;
/** The camera stops short of the poles, where "up" has no direction. */
export const MAX_PITCH = (89 * Math.PI) / 180;
/** Free space around a fitted scene. */
const FIT_MARGIN = 1.1;
/** How near and how far the camera may go, in radii of the scene. */
const ZOOM_RANGE = [0.05, 20];

export const dot = (a, b) => a[0] * b[0] + a[1] * b[1] + a[2] * b[2];
export const add = (a, b, scale = 1) => a.map((value, axis) => value + scale * b[axis]);

const clamp = (value, low, high) => Math.min(high, Math.max(low, value));

/** `a × b` for 4×4 matrices. */
export function multiply(a, b) {
  const out = new Float32Array(16);
  for (let i = 0; i < 16; i++) {
    const row = i % 4;
    const column = i - row;
    for (let k = 0; k < 4; k++) out[i] += a[row + 4 * k] * b[column + k];
  }
  return out;
}

/** An OpenGL perspective projection. */
export function perspective(fieldOfView, aspect, near, far) {
  const f = 1 / Math.tan(fieldOfView / 2);
  const depth = near - far;
  return new Float32Array([f / aspect, 0, 0, 0, 0, f, 0, 0, 0, 0, (far + near) / depth, -1, 0, 0, (2 * far * near) / depth, 0]);
}

/** The camera's axes in the world: unit vectors to the right, up and into the screen. */
export function cameraAxes({ yaw, pitch }) {
  const [sinYaw, cosYaw, sinPitch, cosPitch] = [Math.sin(yaw), Math.cos(yaw), Math.sin(pitch), Math.cos(pitch)];
  return {
    right: [cosYaw, sinYaw, 0],
    up: [-sinYaw * sinPitch, cosYaw * sinPitch, cosPitch],
    forward: [-sinYaw * cosPitch, cosYaw * cosPitch, -sinPitch],
  };
}

/** The world-to-camera matrix. */
export function viewMatrix(camera) {
  const { right, up, forward } = cameraAxes(camera);
  const eye = add(camera.target, forward, -camera.distance);
  return new Float32Array([
    right[0], up[0], -forward[0], 0,
    right[1], up[1], -forward[1], 0,
    right[2], up[2], -forward[2], 0,
    -dot(right, eye), -dot(up, eye), dot(forward, eye), 1,
  ]);
}

/** Projection × view for a camera looking at a scene inside `sphere`. */
export function cameraMatrix(camera, sphere, aspect) {
  const fromTarget = Math.hypot(...add(sphere.centre, camera.target, -1));
  // A little further than the farthest point, so rounding does not clip it.
  const far = 1.01 * (camera.distance + fromTarget + sphere.radius);
  return multiply(perspective(FIELD_OF_VIEW, aspect, camera.distance / 100, far), viewMatrix(camera));
}

/** The middle of a bounding box. */
export const centreOf = ({ min, max }) => min.map((value, axis) => (value + max[axis]) / 2);

/** The sphere around several bounding boxes, each moved by its offset; null without a box. */
export function boundingSphere(boxes, offsets) {
  if (boxes.length === 0) return null;
  const corner = (pick, side) => [0, 1, 2].map((axis) => pick(...boxes.map((box, i) => box[side][axis] + offsets[i][axis])));
  const box = { min: corner(Math.min, 'min'), max: corner(Math.max, 'max') };
  const radius = Math.hypot(...add(box.max, box.min, -1)) / 2;
  // A flat or single-point surface still needs a camera distance above zero.
  return { centre: centreOf(box), radius: Math.max(radius, 1e-4) };
}

/** The camera moved so that the whole sphere is on screen, its direction kept. */
export function fitCamera(camera, sphere, aspect) {
  const halfAngle = Math.atan(Math.tan(FIELD_OF_VIEW / 2) * Math.min(1, aspect));
  return { ...camera, target: sphere.centre, distance: (FIT_MARGIN * sphere.radius) / Math.sin(halfAngle) };
}

/** Whether the camera looks past the sphere, as after a change to a study placed elsewhere. */
export const looksPast = (camera, sphere) => Math.hypot(...add(sphere.centre, camera.target, -1)) > sphere.radius;

/** The camera looking from another side at what it looks at now. */
export const turnedCamera = (camera, yaw, pitch) => ({ ...camera, yaw, pitch: clamp(pitch, -MAX_PITCH, MAX_PITCH) });

/**
 * How the camera sees a view of `width` × `height` pixels: `project(point)`
 * is where a point of the world lies in it, `{ x, y }`, and `metresPerPixel`
 * the scale at the camera's target.
 */
export function pictureOf(camera, width, height) {
  const { right, up, forward } = cameraAxes(camera);
  const eye = add(camera.target, forward, -camera.distance);
  const perMetre = height / 2 / Math.tan(FIELD_OF_VIEW / 2);
  return {
    metresPerPixel: camera.distance / perMetre,
    project(point) {
      const from = add(point, eye, -1);
      const scale = perMetre / dot(from, forward);
      return { x: width / 2 + dot(from, right) * scale, y: height / 2 - dot(from, up) * scale };
    },
  };
}

/** Turns the scene by angles in radians: positive `right` and `down` follow a pointer moving right and down. */
export const orbitCamera = (camera, right, down) => ({
  ...camera,
  yaw: (camera.yaw - right) % (2 * Math.PI),
  pitch: clamp(camera.pitch + down, -MAX_PITCH, MAX_PITCH),
});

/** Multiplies the distance by `factor` (below 1 moves closer), within the range of the scene. */
export const zoomCamera = (camera, factor, sphere) => ({
  ...camera,
  distance: clamp(camera.distance * factor, ZOOM_RANGE[0] * sphere.radius, ZOOM_RANGE[1] * sphere.radius),
});

/** Moves the scene with the pointer by fractions of the view's height. */
export function panCamera(camera, right, down) {
  const axes = cameraAxes(camera);
  const height = 2 * camera.distance * Math.tan(FIELD_OF_VIEW / 2);
  return { ...camera, target: add(add(camera.target, axes.right, -right * height), axes.up, down * height) };
}
