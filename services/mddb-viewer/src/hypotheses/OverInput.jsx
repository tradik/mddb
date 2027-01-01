import { useState } from 'react';
import { lineOf, percentText, shareText, shownFunctions } from '../lib/hypotheses';
import Table from '../ui/Table';
import { button } from '../ui/styles';

const SIZE = { width: 640, height: 240, left: 44, right: 12, top: 10, bottom: 34 };
const TICKS = [0, 0.25, 0.5, 0.75, 1];

function Chart({ name, points, hypotheses }) {
  const { width, height, left, right, top, bottom } = SIZE;
  const x = (share) => left + share * (width - left - right);
  const y = (share) => height - bottom - share * (height - top - bottom);
  const path = (list, index, field) => list.map((point) => `${x(point.at)},${y(point.hypotheses[index][field])}`).join(' ');
  return (
    <svg viewBox={`0 0 ${width} ${height}`} className="w-full" role="img" aria-label={`Share of every explanation over: ${name}`}>
      {TICKS.map((tick) => (
        <g key={tick} fontSize="12" className="fill-ink-soft font-mono">
          <path d={`M${left} ${y(tick)}H${width - right}`} className="stroke-line" strokeWidth="0.75" />
          <text x={left - 6} y={y(tick) + 4} textAnchor="end">{tick * 100} %</text>
          <text x={x(tick)} y={height - 14} textAnchor="middle">{tick * 100}</text>
        </g>
      ))}
      {hypotheses.map(({ id }, i) => {
        const { color, dash } = lineOf(i);
        const known = points.filter((point) => point.hypotheses[i].value !== null);
        return (
          <g key={id}>
            <polygon points={`${path(points, i, 'high')} ${path(points.toReversed(), i, 'low')}`} fill={color} fillOpacity="0.18" />
            <polyline points={path(known, i, 'value')} fill="none" stroke={color} strokeWidth="2.5" strokeDasharray={dash} />
          </g>
        );
      })}
    </svg>
  );
}

/** The result over one input, with the ranges shaded; the input can be chosen where there are several. */
export default function OverInput({ result }) {
  const shown = shownFunctions(result);
  const [chosen, setChosen] = useState(null);
  const nameOf = (id) => result.factors.find((factor) => factor.id === id)?.name ?? id;
  if (shown.length === 0) return <p className="text-sm">The curve over an input shows once only one input is missing.</p>;
  const { factor, points } = shown.find((item) => item.factor === chosen) ?? shown[0];
  return (
    <div className="space-y-2 text-sm">
      {shown.length > 1 && <fieldset aria-label="Input" className="flex min-w-0 flex-wrap gap-2">{shown.map((item) => <button key={item.factor} type="button" aria-pressed={item.factor === factor} className={button} onClick={() => setChosen(item.factor)}>{nameOf(item.factor)}</button>)}</fieldset>}
      <p>{nameOf(factor)}, in per cent, from left to right. Shaded: the range.</p>
      <Chart name={nameOf(factor)} points={points} hypotheses={result.hypotheses} />
      <ul className="flex flex-wrap gap-x-5 gap-y-1 text-xs">
        {result.hypotheses.map(({ id, name }, i) => <li key={id} className="flex items-center gap-2"><svg width="28" height="6" aria-hidden="true"><line x2="28" y1="3" y2="3" stroke={lineOf(i).color} strokeWidth="3" strokeDasharray={lineOf(i).dash} /></svg>{name}</li>)}
      </ul>
      <details><summary className="cursor-pointer text-xs focus-visible:outline-2 focus-visible:outline-mark">The curve as a table</summary>
        <Table caption="" heads={['Input', ...result.hypotheses.map(({ name }) => name)]} rows={points.map((point) => ({ id: point.at, cells: [percentText(point.at), ...point.hypotheses.map(shareText)] }))} />
      </details>
    </div>
  );
}
