/**
 * A mask as a coloured overlay. The server draws only the outline of a mask,
 * into the image. In a window far above every stored value the image itself is
 * black, so the outline is all that is left and can be coloured, filled and
 * laid over any picture.
 */

/** A window in which every stored value is black. */
export const BLACK_WINDOW = { center: 10000000, width: 1 };

/** The outline is white; a pixel this bright belongs to it. */
export const OUTLINE = 128;
const FILL_ALPHA = 0.28;

/** Marks what can be reached from the edge of the picture without crossing the outline. */
function outsideOf(isLine, width, height) {
  const outside = new Uint8Array(width * height);
  const stack = [];
  const visit = (x, y) => {
    const at = y * width + x;
    if (x < 0 || y < 0 || x >= width || y >= height || outside[at] || isLine[at]) return;
    outside[at] = 1;
    stack.push(at);
  };
  for (let x = 0; x < width; x += 1) {
    visit(x, 0);
    visit(x, height - 1);
  }
  for (let y = 0; y < height; y += 1) {
    visit(0, y);
    visit(width - 1, y);
  }
  while (stack.length > 0) {
    const at = stack.pop();
    const x = at % width;
    const y = (at - x) / width;
    visit(x - 1, y);
    visit(x + 1, y);
    visit(x, y - 1);
    visit(x, y + 1);
  }
  return outside;
}

export function rgbOf(hex) {
  return [1, 3, 5].map((at) => Number.parseInt(hex.slice(at, at + 2), 16));
}

/** Colours RGBA `data` in place: the outline solid, what it encloses translucent, the rest clear. */
export function paintMask({ data, width, height }, hex, { filled = true } = {}) {
  const color = rgbOf(hex);
  const isLine = new Uint8Array(width * height);
  for (let at = 0; at < isLine.length; at += 1) isLine[at] = data[at * 4] >= OUTLINE ? 1 : 0;
  const outside = filled ? outsideOf(isLine, width, height) : null;
  for (let at = 0; at < isLine.length; at += 1) {
    data.set(color, at * 4);
    if (isLine[at]) data[at * 4 + 3] = 255;
    else data[at * 4 + 3] = filled && !outside[at] ? Math.round(255 * FILL_ALPHA) : 0;
  }
}
