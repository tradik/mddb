import { useId } from 'react';
import { formatValue } from '@panel/lib/dicom-format';

const SIZE = { width: 300, height: 46, top: 10, bottom: 26 };

/**
 * A value beside the range of a study group. The range is a box, dashed and
 * fading at an end the study does not give; the value is a diamond on a bar as
 * wide as its measurement error; the value expected in the group is a line in
 * the box and a cut-off a line through the whole height. Shapes and places
 * tell them apart without the colours, and `label` says the same in words.
 */
export default function RangeBar({ bar, label }) {
  const id = useId();
  const { width, height, top, bottom } = SIZE;
  const middle = (top + bottom) / 2;
  const x = (percent) => (percent / 100) * width;
  const { range, value, low, high, expected, cutOffs, unit } = bar;
  const text = (at, number, anchor = 'middle') => <text x={x(at)} y={height - 6} textAnchor={anchor} fontSize="11" className="fill-ink-soft font-mono">{formatValue(number)}</text>;
  return (
    <svg viewBox={`0 0 ${width} ${height}`} role="img" aria-label={label} className="w-full max-w-90">
      {range && (
        <g data-range="">
          <linearGradient id={id}><stop offset="0" stopColor="var(--color-info)" stopOpacity={range.isOpenBelow ? 0 : 0.35} /><stop offset="0.3" stopColor="var(--color-info)" stopOpacity="0.35" /><stop offset="0.7" stopColor="var(--color-info)" stopOpacity="0.35" /><stop offset="1" stopColor="var(--color-info)" stopOpacity={range.isOpenAbove ? 0 : 0.35} /></linearGradient>
          <rect x={x(range.start)} y={top} width={x(range.end) - x(range.start)} height={bottom - top} fill={`url(#${id})`} />
          <path d={`M${x(range.start)} ${top}H${x(range.end)}M${x(range.start)} ${bottom}H${x(range.end)}`} className="stroke-info" strokeWidth="1" />
          {!range.isOpenBelow && <><path d={`M${x(range.start)} ${top}V${bottom}`} className="stroke-info" strokeWidth="1.5" />{text(range.start, range.from)}</>}
          {!range.isOpenAbove && <><path d={`M${x(range.end)} ${top}V${bottom}`} className="stroke-info" strokeWidth="1.5" />{text(range.end, range.to)}</>}
        </g>
      )}
      {expected !== null && <path data-expected="" d={`M${x(expected)} ${top}V${bottom}`} className="stroke-info" strokeWidth="1" strokeDasharray="2 2" />}
      {cutOffs.map(({ at, value: number }) => <g key={number} data-cut-off=""><path d={`M${x(at)} ${top - 6}V${bottom + 4}`} className="stroke-ink" strokeWidth="1.25" strokeDasharray="5 3" />{text(at, number)}</g>)}
      <path data-error="" d={`M${x(low)} ${middle}H${x(high)}M${x(low)} ${middle - 5}V${middle + 5}M${x(high)} ${middle - 5}V${middle + 5}`} className="stroke-ink" strokeWidth="2" />
      <path data-value="" d={`M${x(value)} ${middle - 7}l6 7l-6 7l-6 -7Z`} className="fill-warn stroke-page" strokeWidth="1" />
      <text x={width} y={top - 2} textAnchor="end" fontSize="10" className="fill-ink-soft">{unit}</text>
    </svg>
  );
}
