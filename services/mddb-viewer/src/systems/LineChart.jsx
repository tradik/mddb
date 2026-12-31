import { formatValue } from '@panel/lib/dicom-format';
import { rounded } from '../lib/measurement-error';

const SIZE = { width: 640, height: 210, left: 40, right: 12, top: 26, bottom: 30 };
const TICKS = 4;

/** Neighbouring points joined to runs with a clear edge or without. */
function runsOf(points) {
  const runs = [];
  points.slice(1).forEach((point, at) => {
    const isClear = points[at].isClear && point.isClear;
    if (runs.at(-1)?.isClear === isClear) runs.at(-1).points.push(point);
    else runs.push({ isClear, points: [points[at], point] });
  });
  return runs;
}

/** A round step that parts `highest` into a few. */
function stepOf(highest) {
  const power = 10 ** Math.floor(Math.log10(highest / TICKS));
  return [1, 2, 5, 10].map((factor) => factor * power).find((step) => highest / step <= TICKS);
}

const bandShade = (at) => (at % 2 ? 'fill-raised' : 'fill-lifted');

/**
 * Values along the body. `lines` are `{ name, color, points }` with points
 * `{ index, x, y, low, high, isClear }`; a run that is not clear is dashed, and
 * the range from `low` to `high` is shaded. `bands` shade parts of the length, one to review `isMarked`,
 * `limits` are dashed lines and `at` is the x of the place on screen. A click
 * gives the index of the nearest point to `onPick`, and the slider below does
 * the same for the keyboard. `start` names the left end.
 */
export default function LineChart({ title, note, lines, bands = [], limits = [], at, onPick, textOf, start: startText = 'Upper end' }) {
  const { width, height, left, right, top, bottom } = SIZE;
  const [{ points }] = lines;
  const end = points.at(-1).x || 1;
  const highest = Math.max(1, ...lines.flatMap((line) => line.points.map(({ y, high = y }) => high)), ...limits.map(({ y }) => y)) * 1.05;
  const x = (value) => left + (value / end) * (width - left - right);
  const y = (value) => height - bottom - (value / highest) * (height - top - bottom);
  const path = (list, field = 'y') => list.map((point) => `${x(point.x)},${y(point[field])}`).join(' ');
  const nearest = (value) => points.reduce((best, point, i) => (Math.abs(point.x - value) < Math.abs(points[best].x - value) ? i : best), 0);
  const current = nearest(at);
  const pick = (event) => {
    const box = event.currentTarget.getBoundingClientRect();
    onPick(points[nearest(((((event.clientX - box.left) / box.width) * width - left) / (width - left - right)) * end)].index);
  };
  const step = stepOf(highest);
  const ticks = Array.from({ length: Math.floor(highest / step) + 1 }, (_, i) => i * step);
  const text = textOf(points[current].index);
  return (
    <figure className="min-w-0">
      <figcaption className="text-sm font-semibold">{title}</figcaption>
      <svg viewBox={`0 0 ${width} ${height}`} className="w-full cursor-pointer" role="img" aria-label={`${title}, ${note}`} onClick={pick}>
        {bands.map(({ name, start, end: last, isMarked }, i) => (
          <g key={`${name} ${start}`}>
            <rect x={x(start)} y={top} width={x(last) - x(start)} height={height - top - bottom} data-marked={isMarked} className={isMarked ? 'fill-warn' : bandShade(i)} fillOpacity={isMarked ? 0.25 : 0.7} />
            <text x={x(start) + 3} y={i % 2 ? 23 : 10} fontSize="12" className="fill-ink-soft">{name}</text>
          </g>
        ))}
        {ticks.map((tick) => <g key={tick}><path d={`M${left} ${y(tick)}H${width - right}`} className="stroke-line" strokeWidth="0.75" /><text x={left - 5} y={y(tick) + 3} textAnchor="end" fontSize="12" className="fill-ink-soft font-mono">{formatValue(rounded(tick))}</text></g>)}
        {limits.map((limit) => <path key={limit.start} data-limit={limit.y} d={`M${x(limit.start)} ${y(limit.y)}H${x(limit.end)}`} className="stroke-warn" strokeWidth="1.5" strokeDasharray="7 4" />)}
        {lines.map(({ name, color, points: list }) => (
          <g key={name} fill="none">
            {list[0].low !== undefined && <polygon data-error="" points={`${path(list, 'high')} ${path(list.toReversed(), 'low')}`} fill={color} fillOpacity="0.25" />}
            {runsOf(list).map((run) => <polyline key={run.points[0].index} data-clear={run.isClear} points={path(run.points)} stroke={color} strokeWidth="2" strokeDasharray={run.isClear ? undefined : '3 4'} />)}
          </g>
        ))}
        <path d={`M${x(points[current].x)} ${top}V${height - bottom}`} className="stroke-ink" strokeWidth="1.25" />
        {lines.map(({ name, color, points: list }) => <circle key={name} cx={x(list[current].x)} cy={y(list[current].y)} r="4" fill={color} className="stroke-black" />)}
        <text x={left} y={height - 16} fontSize="12" className="fill-ink-soft">{startText}</text>
        <text x={width - right} y={height - 16} textAnchor="end" fontSize="12" className="fill-ink-soft">{formatValue(Math.round(end))} mm</text>
      </svg>
      <p className="text-xs text-ink-soft">{note}</p>
      {lines.length > 1 && <ul className="flex flex-wrap gap-x-4 text-xs">{lines.map(({ name, color }) => <li key={name} className="flex items-center gap-1.5"><span aria-hidden="true" className="h-0.5 w-4" style={{ backgroundColor: color }} />{name}</li>)}</ul>}
      <input type="range" min={0} max={points.length - 1} value={current} aria-label={`${title}, place`} aria-valuetext={text} onChange={(event) => onPick(points[Number(event.target.value)].index)} className="w-full" />
      <p className="text-xs">{text}</p>
    </figure>
  );
}
