/**
 * Where two pictures of the same window differ, as a colour map: orange where
 * the second study is denser, blue where it is less dense. It compares the
 * displayed grey levels, so what lies beyond the ends of the window counts as
 * its end.
 */
const DENSER = [255, 145, 0];
const LESS_DENSE = [41, 182, 246];

/** Longest side of the map: it averages neighbouring pixels and with them the noise. */
export const MAP_SIZE = 256;

/**
 * Turns RGBA `second` into the map, in place, and returns the share of the
 * compared pixels that differ by more than `threshold`. `width` is that of the
 * window, so both are in its unit.
 */
export function paintDifference(first, second, { width, threshold }) {
  let compared = 0;
  let marked = 0;
  for (let at = 0; at < second.length; at += 4) {
    const isCovered = second[at + 3] > 250;
    const difference = ((second[at] - first[at]) / 255) * width;
    const size = Math.abs(difference);
    if (isCovered) compared += 1;
    if (!isCovered || size <= threshold) {
      second[at + 3] = 0;
      continue;
    }
    marked += 1;
    const [r, g, b] = difference > 0 ? DENSER : LESS_DENSE;
    second[at] = r;
    second[at + 1] = g;
    second[at + 2] = b;
    second[at + 3] = Math.min(230, 90 + (size / width) * 280);
  }
  return compared === 0 ? 0 : marked / compared;
}
