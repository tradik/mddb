import { useCallback, useEffect } from 'react';
import { useLatest } from '@panel/lib/use-latest';
import { crossSection, halfOf, outlineIn } from '../lib/cross-section';
import { systemOf } from '../lib/systems';
import LevelsCanvas from '../time/LevelsCanvas';
import ErrorNote from '../ui/ErrorNote';

const FULL = { left: 0, top: 0, width: '100%', height: '100%' };
/** The images are asked for once the crosshair rests. */
const REST_MS = 250;

/** The vessel cut at right angles to its centreline, with the measured outline; dashed where its edge does not show. Mounted anew for every `section`. */
export default function CrossSection({ collection, series, volume, section }) {
  const { data, error, run } = useLatest();
  const isPlaced = volume.axes !== null;
  useEffect(() => {
    if (!isPlaced) return undefined;
    const timer = setTimeout(() => void run((signal) => crossSection({ collection, series, volume, station: section }, signal)), REST_MS);
    return () => clearTimeout(timer);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [run]);
  const paint = useCallback((pixels) => data.levels.forEach((level, at) => pixels.set([level, level, level, 255], at * 4)), [data]);
  if (!isPlaced) return <p className="text-ink-soft">This series lies at an angle to the body, so only its own planes can be shown.</p>;
  const side = 2 * halfOf(section) + 1;
  return (
    <div className="relative my-1 aspect-square w-56 max-w-full overflow-hidden bg-black">
      {data && <LevelsCanvas geometry={{ width: data.side, height: data.side }} box={FULL} paint={paint} role="img" aria-label={`Cross-section of the aorta, ${Math.round(section.distanceMm)} mm along the vessel`} />}
      <svg viewBox={`0 0 ${side} ${side}`} aria-hidden="true" className="absolute inset-0 h-full w-full">
        <polygon points={outlineIn(section).map(({ x, y }) => `${x},${y}`).join(' ')} fill="none" stroke={systemOf('aorta').color} strokeWidth="0.5" strokeDasharray={section.boundaryClear ? undefined : '1.5 1.5'} />
      </svg>
      {!data && !error && <p role="status" className="on-image absolute inset-x-0 bottom-5 text-center">Reading the images…</p>}
      <ErrorNote error={error} />
      <span className="on-image absolute bottom-1 right-2 font-mono">{side} mm wide</span>
    </div>
  );
}
