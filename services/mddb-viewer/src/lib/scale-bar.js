/** Round lengths in millimetres for the bar on an image. */
const LENGTHS = [1, 2, 5, 10, 20, 50, 100, 200, 500];

/** The longest round length that fits into `maxPixels`: `{ mm, pixels }`, or null without a scale. */
export function scaleBar(pixelsPerMm, maxPixels) {
  const mm = LENGTHS.findLast((length) => length * pixelsPerMm <= maxPixels);
  return mm === undefined ? null : { mm, pixels: mm * pixelsPerMm };
}

/** "5 cm" or "20 mm". */
export const lengthText = (mm) => (mm >= 10 && mm % 10 === 0 ? `${mm / 10} cm` : `${mm} mm`);
