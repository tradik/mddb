const SIZE = { width: 280, height: 64, side: 34, top: 18, bottom: 14 };

/** The width of a month under the chart. The table below has every date, so one without room is left out. */
const LABEL = 46;

/** The volumes of an organ over time, one for each date, with a bar for the measurement error where it is known. The axis starts at zero, so the slope keeps its proportion. */
export default function VolumeChart({ points, color }) {
  const known = points.filter(({ ml }) => ml !== undefined);
  if (known.length < 2) return null;
  const times = known.map(({ date }) => Date.parse(date));
  const [start, end] = [times[0], times.at(-1)];
  const highest = Math.max(...known.map(({ ml, errors }) => ml + (errors.ml?.plusMinus ?? 0)));
  const { width, height, side, top, bottom } = SIZE;
  const scale = highest ? (height - top - bottom) / highest : 0;
  const places = known.map(({ ml, date, errors }, i) => ({
    date, ml, x: side + ((times[i] - start) / (end - start)) * (width - 2 * side), y: height - bottom - ml * scale, reach: (errors.ml?.plusMinus ?? 0) * scale,
  }));
  const last = places.at(-1).x;
  const labelled = places.reduce((all, { x }) => (x === last || (x - (all.at(-1) ?? -LABEL) >= LABEL && last - x >= LABEL) ? [...all, x] : all), []);
  const volumes = known.map(({ date, ml }) => `${date} ${Math.round(ml)} ml`).join(', ');
  return (
    <svg viewBox={`0 0 ${width} ${height}`} className="w-full" role="img" aria-label={`Volume by date: ${volumes}`}>
      <path d={`M${side - 20} ${height - bottom}H${width - side + 20}`} className="stroke-line" />
      <polyline points={places.map(({ x, y }) => `${x},${y}`).join(' ')} fill="none" stroke={color} strokeWidth="2" />
      {places.map(({ date, ml, x, y, reach }) => (
        <g key={date} className="font-mono" fontSize="10" textAnchor="middle">
          <path d={`M${x} ${y}V${height - bottom}`} className="stroke-line" />
          {reach > 0 && <path data-error="" d={`M${x - 5} ${y - reach}h10M${x} ${y - reach}V${y + reach}M${x - 5} ${y + reach}h10`} className="stroke-ink" fill="none" />}
          <circle cx={x} cy={y} r="3.5" fill={color} />
          <text x={x} y={y - 7 - Math.max(0, reach - 3)} className="fill-ink">{Math.round(ml)}</text>
          {labelled.includes(x) && <text x={x} y={height - 3} className="fill-ink-soft">{date.slice(0, 7)}</text>}
        </g>
      ))}
    </svg>
  );
}
