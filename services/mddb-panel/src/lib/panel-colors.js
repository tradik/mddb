/** Reads the panel's colour tokens (src/index.css) for drawing outside CSS. */

/** Used where a token cannot be read. */
const FALLBACK = [0.5, 0.5, 0.5];

/** `#rgb` (the build shortens tokens) or `#rrggbb` as [r, g, b], 0 to 1; null for anything else. */
export function parseHexColor(text) {
  const hex = /^#([0-9a-f]{3}|[0-9a-f]{6})$/i.exec(text.trim())?.[1];
  if (!hex) return null;
  const size = hex.length / 3;
  return [0, 1, 2].map((i) => Number.parseInt(hex.slice(i * size, (i + 1) * size).repeat(3 - size), 16) / 255);
}

/** The current value of `--color-<name>`, in the mode (light or dark) on screen. */
export function tokenColor(name) {
  const styles = getComputedStyle(document.documentElement);
  return parseHexColor(styles.getPropertyValue(`--color-${name}`)) ?? FALLBACK;
}
