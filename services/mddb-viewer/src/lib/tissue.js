/**
 * The slice the trunk is measured in, coloured by tissue. The server gives the
 * outline of every tissue; two that touch both have their edge there, so a
 * patch without an edge belongs to the tissue whose edge is around it.
 */
import { fetchPicture } from '@panel/lib/slice-picture';
import { CLASSES } from './body';
import { BLACK_WINDOW, OUTLINE, rgbOf } from './mask-picture';
import { whenFree } from './when-free';

/** The ends of the keys of the masks, in the order of CLASSES, then those that only part the others. */
const PARTS = ['subcutaneous-fat', 'visceral-fat', 'intermuscular-fat', 'muscle', 'bone-at-the-level', 'other-tissue'];
const ALPHA = 150;

/** The tissue of every pixel, 1 for the first of `edges`; 0 is none. Each of `edges` tells by pixel whether it is one. */
export function fillTissue(edges, width, height) {
  const tissue = new Uint8Array(width * height);
  edges.forEach((edge, i) => edge.forEach((isEdge, at) => { if (isEdge) tissue[at] = i + 1; }));
  const isSeen = Uint8Array.from(tissue);
  for (let start = 0; start < tissue.length; start += 1) {
    if (isSeen[start]) continue;
    const patch = [start];
    const votes = new Array(edges.length + 1).fill(0);
    let isOutside = false;
    isSeen[start] = 1;
    for (let next = 0; next < patch.length; next += 1) {
      const at = patch[next];
      const [x, y] = [at % width, Math.floor(at / width)];
      if (x === 0 || y === 0 || x === width - 1 || y === height - 1) isOutside = true;
      for (const [dx, dy] of [[1, 0], [-1, 0], [0, 1], [0, -1]]) {
        const [u, v] = [x + dx, y + dy];
        if (u < 0 || v < 0 || u >= width || v >= height) continue;
        const to = v * width + u;
        if (tissue[to]) votes[tissue[to]] += 1;
        else if (!isSeen[to]) {
          isSeen[to] = 1;
          patch.push(to);
        }
      }
    }
    const best = isOutside ? 0 : votes.indexOf(Math.max(...votes));
    if (best) patch.forEach((at) => { tissue[at] = best; });
  }
  return tissue;
}

function edgeOf({ bitmap }) {
  const { width, height } = bitmap;
  const context = Object.assign(document.createElement('canvas'), { width, height }).getContext('2d', { willReadFrequently: true });
  context.drawImage(bitmap, 0, 0);
  const { data } = context.getImageData(0, 0, width, height);
  return Uint8Array.from({ length: width * height }, (_, at) => (data[at * 4] >= OUTLINE ? 1 : 0));
}

/** The coloured slice as `{ bitmap, geometry }`, where `bitmap` is a canvas. */
export async function fetchTissue({ request, masks }, signal) {
  const sorted = PARTS.map((part) => masks.find(({ key }) => key.endsWith(`-${part}`)));
  const pictures = await Promise.all(sorted.map((mask) => mask && whenFree(() => fetchPicture({ ...request, ...BLACK_WINDOW, mask: mask.key, outline: mask.label }, { signal }), signal)));
  const first = pictures.find(Boolean);
  const { width, height } = first.bitmap;
  const none = new Uint8Array(width * height);
  const tissue = fillTissue(pictures.map((picture) => (picture?.info.outline ? edgeOf(picture) : none)), width, height);
  const bitmap = Object.assign(document.createElement('canvas'), { width, height });
  const context = bitmap.getContext('2d');
  const image = context.createImageData(width, height);
  const colors = CLASSES.map(({ color }) => [...rgbOf(color), ALPHA]);
  tissue.forEach((kind, at) => { if (kind > 0 && kind <= colors.length) image.data.set(colors[kind - 1], at * 4); });
  context.putImageData(image, 0, 0);
  return { bitmap, geometry: first.geometry };
}
