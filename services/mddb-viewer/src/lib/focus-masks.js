/**
 * A dense focus stored as a mask of its own. One from the review says in
 * `focus` which mask it lies in and where; one that was clicked says so in its
 * key: `<series>/masks/focus-right-kidney-41-26-51`. The label is free, and
 * storing the same place under the same name with another label renames it.
 */
import mddbClient from '@panel/lib/mddb-client';
import { boxAround } from './grow-organ';
import { labelOfSlug } from './organ-groups';
import { plainTail } from './outlines';
import { slug } from './slug';
import { whenFree } from './when-free';

const KEY = /\/masks\/focus-(.+)-(\d+)-(\d+)-(\d+)$/;
/** Nothing below this many HU is a dense focus. */
const DENSE_HU = 130;
const MAX_HU = 3071;
/** The mean of an organ whose own is not known. */
const TISSUE_HU = 35;
/** How far around a click its values are looked at, and how far the focus may reach, in millimetres. */
const PROBE_MM = 2;
const REACH_MM = 20;
/** A focus of the review and a stored one are the same when their centres lie this close, in millimetres. */
const SAME_PLACE_MM = 1;

const nameOf = (parent, { slice, row, column }) => `focus-${slug(parent)}-${slice}-${row}-${column}`;

/** The last part of the key of a mask. */
const tailOf = (key) => key.slice(key.lastIndexOf('/') + 1);
const parentOf = ({ key, focus }) => (focus ? slug(plainTail(tailOf(focus.parentMask))) : KEY.exec(key)?.[1]);

/** The voxel a person clicked for a focus, or null for one the server placed. */
export function clickedAt({ key }) {
  const match = KEY.exec(key);
  if (!match) return null;
  const [slice, row, column] = match.slice(2).map(Number);
  return { slice, row, column };
}

/** The organ a stored focus lies in, in words, whatever the focus itself is called. */
export function organOfFocus(mask) {
  const parent = parentOf(mask);
  return labelOfSlug(parent) ?? parent.replaceAll('-', ' ');
}

export const isFocusMask = (mask) => parentOf(mask) !== undefined;
/** The masks of the foci in an organ. */
export const fociIn = (masks, organ) => masks.filter((mask) => parentOf(mask) === slug(organ));

/** The mask a focus of the review (areas.js) was stored as. */
export function maskOfFocus({ masks }, { maskKey, centreMm }) {
  const isThere = ({ focus }) => focus && Math.hypot(...centreMm.map((mm, axis) => mm - focus.centreMm[axis])) <= SAME_PLACE_MM;
  return masks.find((mask) => mask.key === maskKey || isThere(mask));
}

/** "Right kidney focus 2": the first name that no mask has yet. */
export function freeName(seriesList, organ) {
  const taken = new Set(seriesList.flatMap(({ masks }) => masks.map(({ label }) => label.toLowerCase())));
  for (let n = 1; ; n += 1) {
    const name = `${organ} focus ${n}`;
    if (!taken.has(name.toLowerCase())) return name;
  }
}

/** The name of a stored focus below its organ, which need not be named again. */
export const shortName = (label, organ) => (label.toLowerCase().startsWith(`${organ.toLowerCase()} focus `) ? `F${label.slice(organ.length + 2)}` : label);

/** Half the way from the tissue of the organ to the core of the focus, so that its size does not depend on how dense it is. */
const limitOf = (organ, coreHu) => Math.max(DENSE_HU, Math.round(((organ.meanHu ?? TISSUE_HU) + coreHu) / 2));

/**
 * Stores a focus the server listed inside the mask `organ`. Without a label
 * the server names it, the same on every date; `stored` is its mask when it
 * only gets another label.
 */
export function storeFocus({ collection, series, organ, label, centre, stored }, { signal }) {
  return whenFree(() => mddbClient.segmentDicom({ collection, key: series.key, focus: { mask: organ.key, centre }, label, name: stored && tailOf(stored.key) }, { signal }), signal);
}

/** Stores the focus at a voxel a person clicked. */
export async function growFocus({ collection, series, volume, organ, label, voxel }, { signal } = {}) {
  const asPart = ({ slice, row, column }) => ({ slices: slice, box: { rows: row, columns: column } });
  const { statistics } = await mddbClient.measureDicom({ collection, key: series.key, ...asPart(boxAround([voxel], PROBE_MM, volume)) }, { signal });
  const isDense = statistics?.max >= DENSE_HU;
  if (!isDense) throw new Error(`There is nothing dense here. A dense focus has ${DENSE_HU} HU or more: zoom in and click the middle of it.`);
  return mddbClient.segmentDicom({
    collection, key: series.key, label, name: nameOf(organ.label, voxel), seeds: [voxel], huMin: limitOf(organ, statistics.max), huMax: MAX_HU, openingRadius: 0, ...asPart(boxAround([voxel], REACH_MM, volume)),
  }, { signal });
}
