const SIZE = { width: 420, height: 130, side: 52, top: 12, bottom: 24 };
const BAND = 30;
const ROOM = 0.12;
const COLOR = '#90caf9';

/** A number for the scale, with about three digits. */
const scaleText = (value) => String(Number(value.toPrecision(3)));

/**
 * One value of another examination by date, with the range the laboratory
 * stated for that date shaded. `points` are `{ date, value, low, high }`; a
 * range with one limit is shaded to the edge.
 */
export default function ValueChart({ title, points }) {
  const { width, height, side, top, bottom } = SIZE;
  const times = points.map(({ date }) => Date.parse(date));
  const [first, last] = [Math.min(...times), Math.max(...times)];
  const values = points.flatMap(({ value, low = value, high = value }) => [value, low, high]);
  const room = (Math.max(...values) - Math.min(...values)) * ROOM || Math.abs(values[0]) * ROOM || 1;
  const [lowest, highest] = [Math.min(...values) - room, Math.max(...values) + room];
  const x = (date) => side + ((Date.parse(date) - first) / (last - first || 1)) * (width - 2 * side);
  const y = (value) => height - bottom - ((value - lowest) / (highest - lowest)) * (height - top - bottom);
  const hasRange = ({ low, high }) => low !== undefined || high !== undefined;
  return (
    <figure className="min-w-0 break-inside-avoid">
      <figcaption className="text-xs font-semibold">{title}</figcaption>
      <svg viewBox={`0 0 ${width} ${height}`} className="w-full max-w-xl" role="img" aria-label={`${title} by date`}>
        {points.filter(hasRange).map(({ date, low = lowest, high = highest }, at) => <rect key={`${date} ${at}`} data-range="" x={x(date) - BAND / 2} width={BAND} y={y(high)} height={y(low) - y(high)} className="fill-lifted" />)}
        <path d={`M${side - BAND / 2} ${height - bottom}H${width - side + BAND / 2}`} className="stroke-edge" />
        {[lowest, highest].map((value) => <text key={value} x={side - BAND / 2 - 4} y={y(value) + 4} textAnchor="end" fontSize="10" className="fill-ink-soft font-mono">{scaleText(value)}</text>)}
        <polyline points={points.map(({ date, value }) => `${x(date)},${y(value)}`).join(' ')} fill="none" stroke={COLOR} strokeWidth="2" />
        {points.map(({ date, value }, at) => <g key={`${date} ${at}`}><circle cx={x(date)} cy={y(value)} r="3.5" fill={COLOR} /><text x={x(date)} y={y(value) - 7} textAnchor="middle" fontSize="10" className="fill-ink font-mono">{value}</text></g>)}
        {[...new Set(points.map(({ date }) => date))].map((date) => <text key={date} x={x(date)} y={height - 8} textAnchor="middle" fontSize="10" className="fill-ink-soft font-mono">{date.slice(0, 7)}</text>)}
      </svg>
    </figure>
  );
}
