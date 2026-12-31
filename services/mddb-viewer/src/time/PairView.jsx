import { useCallback, useMemo } from 'react';
import { paintDifference } from '../lib/difference';
import { rgbOf } from '../lib/mask-picture';
import { isApproximate, placementText } from '../lib/registration';
import { CUTS, cutLevels, paintLevels, smoothed } from '../lib/region-planes';
import { field } from '../ui/styles';
import CutSigns from './CutSigns';
import CutFrame from './CutFrame';
import CutOutline from './CutOutline';
import LevelsCanvas from './LevelsCanvas';

const SETTINGS = {
  blend: { name: 'opacity', text: 'Opacity', unit: '%', min: 0, max: 100, step: 1 },
  curtain: { name: 'curtain', text: 'Curtain', unit: '%', min: 0, max: 100, step: 1 },
  difference: { name: 'threshold', text: 'Show from', unit: 'HU', min: 10, max: 200, step: 5 },
};

function PairControls({ overTime, first, second }) {
  const { mode, change, placed, pair, regions, label } = overTime;
  const texts = [first, second].map(({ key, date }) => ({ date, text: placementText(regions[key].placement, label) })).filter(({ text }) => text);
  const isRough = [first, second].some(({ key }) => isApproximate(regions[key].placement));
  const { name, text, unit, ...range } = SETTINGS[mode];
  const choose = (slot, label) => (
    <label className="flex items-center gap-1.5">{label}
      <select value={pair[slot]} onChange={(e) => change({ pair: pair.with(slot, e.target.value) })} className={`${field} min-h-7! w-auto! font-mono`}>
        {placed.map(({ key, date }) => <option key={key} value={key} disabled={key === pair[1 - slot]}>{date}</option>)}
      </select>
    </label>
  );
  return (
    <div data-own-keys className="flex flex-wrap items-center gap-x-4 gap-y-1.5 border-b border-line bg-panel px-3 py-1.5 text-sm text-ink-soft">
      {choose(0, 'Below')}
      {choose(1, 'On top')}
      <label className="flex items-center gap-2">{text}
        <input type="range" {...range} value={overTime[name]} onChange={(e) => change({ [name]: Number(e.target.value) })} className="w-32" />
        <span className="w-14 font-mono text-xs text-ink">{overTime[name]} {unit}</span>
      </label>
      {mode === 'difference' && (
        <p className="flex flex-wrap items-center gap-3">
          <span className="flex items-center gap-1.5"><span aria-hidden="true" className="h-3 w-3 bg-[#ff9100]" /> denser on {second.date}</span>
          <span className="flex items-center gap-1.5"><span aria-hidden="true" className="h-3 w-3 bg-[#29b6f6]" /> less dense than on {first.date}</span>
        </p>
      )}
      <p className="w-full text-xs text-warn">{isRough && 'The two dates lie only roughly on each other. '}{texts.map(({ date, text }) => `${date}: ${text}`).join(' ')} Near edges a difference can come from the position alone.</p>
    </div>
  );
}

/** Two dates in one image: mixed, on either side of a curtain, or the map of their differences. */
export default function PairView({ station }) {
  const { overTime, isInverted } = station;
  const { mode, pair, placed, regions, plane, point, grid, window, opacity, curtain, threshold, hasOutlines } = overTime;
  const [first, second] = pair.map((key) => placed.find((date) => date.key === key));
  const cut = CUTS[plane];
  const mm = point[cut.through];
  const [a, b] = [regions[first.key], regions[second.key]];
  const { stored } = b;
  // `done` says that a cube, which is filled in place, has new slices.
  // eslint-disable-next-line react-hooks/exhaustive-deps
  const below = useMemo(() => cutLevels(a.cube, grid, cut, mm), [a.cube, a.done, grid, cut, mm]);
  // eslint-disable-next-line react-hooks/exhaustive-deps
  const above = useMemo(() => cutLevels(b.cube, grid, cut, mm), [b.cube, b.done, grid, cut, mm]);
  const paintBelow = useCallback((pixels) => paintLevels(pixels, below, stored, window), [below, stored, window]);
  const paintAbove = useCallback((pixels) => {
    if (mode !== 'difference') {
      paintLevels(pixels, above, stored, window, mode === 'blend' ? rgbOf(second.color) : undefined);
      return;
    }
    const [width, height] = [grid.size[cut.across], grid.size[cut.down]];
    const before = new Uint8ClampedArray(pixels.length);
    paintLevels(before, smoothed(below, width, height), stored, stored);
    paintLevels(pixels, smoothed(above, width, height), stored, stored);
    paintDifference(before, pixels, { width: stored.width, threshold });
  }, [mode, above, below, stored, window, second.color, grid, cut, threshold]);
  const filter = isInverted ? 'invert(1)' : undefined;
  return (
    <>
      <PairControls overTime={overTime} first={first} second={second} />
      <div className="grid min-h-72 flex-1">
        <CutFrame station={station} dateKey={second.key} label={`${first.date} and ${second.date}`} color="#ffffff" isFirst
          title={[first, second].map(({ key, date, color }) => <p key={key} className="text-sm font-semibold" style={{ color }}>{date}</p>)}
          marks={({ placeOf, box, geometry }) => [first, second].map((date) => (
            <g key={date.key}>
              {hasOutlines && regions[date.key].mesh && <CutOutline region={regions[date.key]} overTime={overTime} color={date.color} box={box} geometry={geometry} />}
              <CutSigns station={station} date={date} placeOf={placeOf} />
            </g>
          ))}>
          {(box, geometry) => (
            <>
              <LevelsCanvas geometry={geometry} box={box} paint={paintBelow} role="img" aria-label={`Cut through the study of ${first.date}`} style={{ filter }} />
              <LevelsCanvas geometry={geometry} box={box} paint={paintAbove} role="img" aria-label={`Cut through the study of ${second.date}`}
                style={{ opacity: mode === 'blend' ? opacity / 100 : 1, clipPath: mode === 'curtain' ? `inset(0 0 0 ${curtain}%)` : undefined, filter: mode === 'curtain' ? filter : undefined }} />
            </>
          )}
        </CutFrame>
      </div>
    </>
  );
}
