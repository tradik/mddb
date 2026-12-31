/**
 * The layout a picture of a series is read in, whatever way it is stored:
 * the patient's right on the left and anterior or the head at the top; in a
 * sagittal picture anterior on the left.
 *
 * Patient axes, as DICOM counts them: 0 runs to the left, 1 to the back,
 * 2 to the head.
 */

/** The letters at the start and the end of each patient axis. */
const SIDES = ['RL', 'AP', 'FH'];
/** Which way a patient axis runs in the layout, from left to right or from top to bottom. */
const READING_SIGNS = [1, 1, -1];
/** An axis further than 10 degrees from the patient's is oblique. */
const MIN_COSINE = Math.cos(Math.PI / 18);

const cross = ([a, b, c], [d, e, f]) => [b * f - c * e, c * d - a * f, a * e - b * d];

/**
 * Along which patient axis each axis of the stored volume runs, and which
 * way: `{ column, row, slice }`, each `{ patient, sign }`. `orientation` holds
 * the six direction cosines of the series; the server orders the slices along
 * their cross product. Null when it is missing or oblique.
 */
export function patientAxes(orientation) {
  if (orientation?.length !== 6) return null;
  const column = orientation.slice(0, 3);
  const row = orientation.slice(3);
  const axes = Object.entries({ column, row, slice: cross(column, row) }).map(([axis, direction]) => {
    const patient = direction.findIndex((part) => Math.abs(part) >= MIN_COSINE);
    return [axis, { patient, sign: Math.sign(direction[patient]) }];
  });
  return axes.every(([, { patient }]) => patient >= 0) ? Object.fromEntries(axes) : null;
}

/** The patient axis a side of a picture runs along, and which way. */
function directionOf(side, axes) {
  const { patient, sign } = axes[side.axis];
  return { patient, sign: sign * Math.sign(side.step) };
}

const reversed = (side, pixels) => ({ ...side, start: side.start + side.step * (pixels - 1), step: -side.step });

/**
 * The geometry of a picture as it is displayed, from its geometry as sent
 * (pictureGeometry). `turn` says how to draw it: `transpose` swaps the sides
 * first, then `flipX` and `flipY` mirror. Without `axes` it stays as stored.
 */
export function readingGeometry(geometry, axes) {
  if (!axes) return { ...geometry, turn: { transpose: false, flipX: false, flipY: false } };
  const transpose = directionOf(geometry.across, axes).patient > directionOf(geometry.down, axes).patient;
  const { width, height, across, down, widthMm, heightMm } = transpose
    ? { width: geometry.height, height: geometry.width, across: geometry.down, down: geometry.across, widthMm: geometry.heightMm, heightMm: geometry.widthMm }
    : geometry;
  const isReversed = (side) => {
    const { patient, sign } = directionOf(side, axes);
    return sign !== READING_SIGNS[patient];
  };
  const turn = { transpose, flipX: isReversed(across), flipY: isReversed(down) };
  return {
    width, height, widthMm, heightMm, turn,
    across: turn.flipX ? reversed(across, width) : across,
    down: turn.flipY ? reversed(down, height) : down,
  };
}

/** The six numbers for a canvas's setTransform that draw a picture as `geometry.turn` says. */
export function drawMatrix({ width, height, turn: { transpose, flipX, flipY } }) {
  const [x, y] = [flipX ? -1 : 1, flipY ? -1 : 1];
  const start = [flipX ? width : 0, flipY ? height : 0];
  return transpose ? [0, y, x, 0, ...start] : [x, 0, 0, y, ...start];
}

/** The letters at the edges of a displayed picture: R, L, A(nterior), P(osterior), H(ead), F(eet); null without `axes`. */
export function edgeLetters({ across, down }, axes) {
  if (!axes) return null;
  const ends = (side) => {
    const { patient, sign } = directionOf(side, axes);
    return sign > 0 ? SIDES[patient] : [...SIDES[patient]].reverse();
  };
  const [[left, right], [top, bottom]] = [ends(across), ends(down)];
  return { left, right, top, bottom };
}

/** Why the pictures of a series are shown as stored, or null when they are not. */
export function storedLayoutNote({ studyDate, orientation }) {
  if (patientAxes(orientation)) return null;
  const reason = orientation?.length === 6 ? 'it was scanned at an angle to the axes of the body' : 'it does not say how the patient lay';
  return `The series of ${studyDate} is shown as stored, without side letters, because ${reason}. Left and right may be swapped.`;
}
