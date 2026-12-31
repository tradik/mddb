import { formatValue } from '@panel/lib/dicom-format';

const SIZE = { width: 420, height: 130, side: 44, top: 14, bottom: 22 };
/** Room above and below the values where the chart does not start at 0, as a part of their span. */
const ROOM = 0.15;

/** The ends of the scale: from 0, or close around the values. */
function scaleOf(points, isFromZero) {
  const highest = Math.max(...points.map(({ high }) => high));
  if (isFromZero) return [0, Math.max(1, highest)];
  const lowest = Math.min(...points.map(({ low }) => low));
  const room = Math.max(1, (highest - lowest) * ROOM);
  return [Math.floor(lowest - room), Math.ceil(highest + room)];
}

/** Values by date, `lines` of `{ name, color, points }` with points `{ date, value, low, high }`, each with a bar for its error. */
export default function DateChart({ label, lines, isFromZero = false }) {
  const { width, height, side, top, bottom } = SIZE;
  const points = lines.flatMap((line) => line.points);
  const times = points.map(({ date }) => Date.parse(date));
  const [first, last] = [Math.min(...times), Math.max(...times)];
  const [lowest, highest] = scaleOf(points, isFromZero);
  const x = (date) => side + ((Date.parse(date) - first) / (last - first || 1)) * (width - 2 * side);
  const y = (value) => height - bottom - ((value - lowest) / (highest - lowest)) * (height - top - bottom);
  return (
    <svg viewBox={`0 0 ${width} ${height}`} className="w-full max-w-xl" role="img" aria-label={label}>
      <path d={`M${side - 14} ${height - bottom}H${width - side + 14}`} className="stroke-edge" />
      {[lowest, highest].map((value) => <text key={value} x={side - 18} y={y(value) + 4} textAnchor="end" fontSize="10" className="fill-ink-soft font-mono">{formatValue(Math.round(value))}</text>)}
      {lines.map(({ name, color, points: own }) => (
        <g key={name} stroke={color} fill="none">
          <polyline points={own.map(({ date, value }) => `${x(date)},${y(value)}`).join(' ')} strokeWidth="2" />
          {own.map(({ date, value, low, high }) => <g key={date}><path d={`M${x(date)} ${y(low)}V${y(high)}`} /><circle cx={x(date)} cy={y(value)} r="3" fill={color} /></g>)}
        </g>
      ))}
      {[...new Set(points.map(({ date }) => date))].map((date) => <text key={date} x={x(date)} y={height - 6} textAnchor="middle" fontSize="10" className="fill-ink-soft font-mono">{date.slice(0, 7)}</text>)}
    </svg>
  );
}

/** The colours of the lines with their names. */
export const Legend = ({ lines }) => <ul className="flex flex-wrap gap-x-4 text-xs">{lines.map(({ name, color }) => <li key={name} className="flex items-center gap-1.5"><span aria-hidden="true" className="h-2.5 w-2.5 rounded-full" style={{ backgroundColor: color }} />{name}</li>)}</ul>;
