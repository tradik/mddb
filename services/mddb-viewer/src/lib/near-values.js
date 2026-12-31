/** The values of a date around the common point, from the cubes on screen. */
import { formatValue } from '@panel/lib/dicom-format';

/** Registered outlines lie this close to each other almost everywhere, so the same tissue is within it. */
export const NEAR_MM = 5;

/** `{ mean, highest, isCut }` in HU within NEAR_MM of the point; `isCut` when the highest value is beyond the window kept. */
export function valuesNear({ values, cube, stored }, { step, size, origin }, point) {
  const reach = Math.ceil(NEAR_MM / step);
  const middle = point.map((mm, axis) => Math.round((mm - origin[axis]) / step));
  const [low, width] = [stored.center - stored.width / 2, stored.width / 255];
  let [sum, count, highest] = [0, 0, -Infinity];
  for (let z = -reach; z <= reach; z += 1) {
    for (let y = -reach; y <= reach; y += 1) {
      for (let x = -reach; x <= reach; x += 1) {
        const place = [middle[0] + x, middle[1] + y, middle[2] + z];
        if (Math.hypot(x, y, z) * step > NEAR_MM || place.some((at, axis) => at < 0 || at >= size[axis])) continue;
        const at = place[0] + size[0] * (place[1] + size[1] * place[2]);
        const value = values ? values[at] : low + cube[at] * width;
        sum += value;
        count += 1;
        highest = Math.max(highest, value);
      }
    }
  }
  return { mean: sum / count, highest, isCut: !values && highest >= low + stored.width };
}

/** "Within 5 mm: mean 31, highest 640 HU". */
export function nearText(region, grid, point) {
  const { mean, highest, isCut } = valuesNear(region, grid, point);
  return `Within ${NEAR_MM} mm: mean ${formatValue(Math.round(mean))}, highest ${isCut ? 'over ' : ''}${formatValue(Math.round(highest))} HU`;
}
