/**
 * Unusual regions: parts of an organ whose small cubes look unlike those they
 * were compared with, by density and texture. The server compares them by
 * vectors with the rest of the organ, its earlier dates, the other kidney and
 * the same organ of other patients. A region is a suggestion to look at.
 */
import { formatValue } from '@panel/lib/dicom-format';
import { PLANES } from '@panel/lib/plane-geometry';
import { deviationFacts } from './dense-foci';
import { rounded as tenths } from './measurement-error';
import { modelName } from './outlines';
import { slug } from './slug';

/** What an organ is compared with, by the name of the set. */
const SETS = { self: 'the rest of the organ', prior: 'its earlier dates', contralateral: 'the organ on the other side', reference: 'other patients' };
export const setText = (name) => SETS[name] ?? name;
/** The strongest score of any comparison at a place. */
export const ALL_SETS = 'all';

export const isUnusual = ({ kind }) => kind === 'unusual';

const rounded = (value) => formatValue(tenths(value));

/** What a region is unlike, by how much, and how large it is. */
export function unusualFacts({ flaggedBy, score, volumeMl, percentiles = [], deviation }) {
  return [
    `Unlike ${flaggedBy.map(setText).join(', ')}`, `score ${rounded(score)}, ${rounded(volumeMl)} ml`,
    ...percentiles.map(({ set, percentile, of }) => `the score is above that of ${rounded(percentile)} % of ${formatValue(of)} cubes: ${setText(set)}`),
    ...deviationFacts(deviation),
  ];
}

/** The comparisons that could not be made: `{ name, reason }`. */
export const notCompared = ({ sets }) => sets.filter(({ insufficientReference }) => insufficientReference);

/** Whose vectors were compared. */
export const spaceText = ({ source, model, modelVersion }) => (source === 'segmenter' ? `the vectors of the model ${modelName({ id: model, version: modelVersion })}` : 'the vectors of the server');

const THREE_DECIMALS = 1000;
/** How far the organ as a whole lies from those it was compared with, where the model gives a vector for it. `dateOf(maskKey)` is the date of an outline of this patient. */
export const wholeDistances = ({ sets }, dateOf) => sets.flatMap(({ name, structureDistances = [] }) => structureDistances.map(({ maskKey, distance }) => {
  const date = dateOf(maskKey);
  const on = date ? `, ${date}` : '';
  return `The organ as a whole and ${setText(name)}${on}: distance ${formatValue(Math.round(distance * THREE_DECIMALS) / THREE_DECIMALS)}, where 0 is the same.`;
}));

/** By what the other patients were limited, and why if they were not. */
function chosenText({ filter, reason, leftOut }) {
  if (filter !== 'none') return `${leftOut} left out for another sex or a distant age band`;
  const why = reason ? `: ${reason}` : '';
  return `not limited to patients of the same sex and a similar age${why}`;
}

/** How the other patients were chosen by sex and age band, or null where the server does not say. */
export function demographicsText({ demographics }) {
  if (!demographics) return null;
  const { unknown } = demographics;
  const rest = unknown > 0 ? `; sex or age not known for ${unknown}` : '';
  return `Other patients: ${chosenText(demographics)}${rest}.`;
}

/** The places like an area, without the area itself. */
export function othersThan({ centreMm }, maskKey, places, cubeMm) {
  return places.filter((place) => place.maskKey !== maskKey || Math.hypot(...place.centreMm.map((mm, axis) => mm - centreMm[axis])) >= cubeMm);
}

const bytesOf = (base64) => Uint8Array.from(atob(base64), (char) => char.codePointAt(0));

/**
 * The scores of an answer on their grid: `{ grid, scores, anchors }`. `scores`
 * has bytes by set and the highest of them as ALL_SETS; `anchors` are places
 * known both as a voxel and in millimetres. Null without any score or anchor.
 */
export function scoreMapOf({ novelty, candidates, denseFoci = [] }) {
  const scores = Object.fromEntries(Object.entries(novelty?.grid.scores ?? {}).map(([name, text]) => [name, bytesOf(text)]));
  const all = Object.values(scores);
  const anchors = [...(novelty?.regions ?? []), ...candidates, ...denseFoci].map(({ centre, centreMm }) => ({ centre, centreMm }));
  if (all.length === 0 || anchors.length === 0) return null;
  return { grid: novelty.grid, anchors, scores: { ...scores, [ALL_SETS]: all[0].map((_, at) => Math.max(...all.map((bytes) => bytes[at]))) } };
}

/** The voxel along an axis at a place in millimetres. The anchors are rounded to voxels, so their mean is used. */
function voxelsAlong(axis, { axes, spacing }, anchors) {
  const { patient, sign } = axes[axis];
  const scale = sign / spacing[axis];
  const start = anchors.reduce((sum, { centre, centreMm }) => sum + centre[axis] - centreMm[patient] * scale, 0) / anchors.length;
  return { patient, toVoxel: (mm) => start + mm * scale, toMm: (voxel) => (voxel - start) / scale };
}

/**
 * The scores on one image: `{ width, height, values, share }`, where `share`
 * is the part of the picture they cover. Null where the image misses the grid
 * or the series does not say how the patient lay.
 */
export function scoresOnImage({ grid, scores, anchors }, set, { plane, index, volume, geometry }) {
  const bytes = scores[set];
  const { axis } = PLANES[plane];
  if (!bytes || !volume.axes || !Object.values(volume.spacing).every((mm) => mm > 0)) return null;
  const { originMm, stepMm, dimensions, scoreSteps } = grid;
  const through = voxelsAlong(axis, volume, anchors);
  const layer = Math.round((through.toMm(index) - originMm[through.patient]) / stepMm);
  if (layer < 0 || layer >= dimensions[through.patient]) return null;
  const side = (drawn, pixels) => {
    const { patient, toVoxel } = voxelsAlong(drawn.axis, volume, anchors);
    const count = dimensions[patient];
    const place = (cell) => ((toVoxel(originMm[patient] + cell * stepMm) - drawn.start) / drawn.step + 0.5) / pixels;
    const [a, b] = [place(-0.5), place(count - 0.5)];
    return { patient, count, isReversed: a > b, from: Math.min(a, b), size: Math.abs(b - a) };
  };
  const [across, down] = [side(geometry.across, geometry.width), side(geometry.down, geometry.height)];
  const values = new Float32Array(across.count * down.count);
  const cell = [0, 0, 0];
  cell[through.patient] = layer;
  for (let y = 0; y < down.count; y += 1) {
    for (let x = 0; x < across.count; x += 1) {
      cell[across.patient] = across.isReversed ? across.count - 1 - x : x;
      cell[down.patient] = down.isReversed ? down.count - 1 - y : y;
      const byte = bytes[(cell[2] * dimensions[1] + cell[1]) * dimensions[0] + cell[0]];
      values[y * across.count + x] = Math.max(0, byte - 1) / scoreSteps;
    }
  }
  return { width: across.count, height: down.count, values, share: { left: across.from, top: down.from, width: across.size, height: down.size } };
}

/** The scores the colours run between, and those colours. */
export const HEAT = { from: 2, to: 10, low: [255, 213, 79], high: [255, 61, 0] };
const LOW_ALPHA = 60;
const HIGH_ALPHA = 190;

/** Colours RGBA `data` by the scores; below HEAT.from it stays clear. */
export function paintScores(data, values) {
  values.forEach((value, at) => {
    const share = Math.min(1, (value - HEAT.from) / (HEAT.to - HEAT.from));
    const between = (low, high) => Math.round(low + (high - low) * Math.max(0, share));
    data.set([...HEAT.low.map((part, i) => between(part, HEAT.high[i])), share < 0 ? 0 : between(LOW_ALPHA, HIGH_ALPHA)], at * 4);
  });
}

const TWO_DECIMALS = 100;
/** The place of a match in words. */
export function matchText({ set, studyDate, distance }) {
  const source = set === 'reference' ? 'Another patient' : `${studyDate}, ${setText(set)}`;
  return `${source}, distance ${formatValue(Math.round(distance * TWO_DECIMALS) / TWO_DECIMALS)}`;
}

/** What tells matches apart in a list. */
export const matchId = ({ maskKey, centre: { slice, row, column } }) => slug(`${maskKey} ${slice} ${row} ${column}`);
