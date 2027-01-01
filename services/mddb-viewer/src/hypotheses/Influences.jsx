import { useState } from 'react';
import { CLASSES, influenceRows, percentText } from '../lib/hypotheses';
import { button } from '../ui/styles';
import ClassMark from './ClassMark';

const at = (share) => `${share * 100}%`;

/** How far each input moves one explanation when it goes through its range, the strongest first. */
export default function Influences({ result }) {
  const { hypotheses, assumedShare } = result;
  const [index, setIndex] = useState(() => hypotheses.reduce((best, { value }, i) => (value > hypotheses[best].value ? i : best), 0));
  const { rows, still } = influenceRows(result, index);
  const chosen = hypotheses[index];
  return (
    <div className="space-y-3 text-sm">
      <fieldset aria-label="Explanation" className="flex min-w-0 flex-wrap gap-2 print:hidden">{hypotheses.map(({ id, name }, i) => <button key={id} type="button" aria-pressed={i === index} className={`${button} text-left`} onClick={() => setIndex(i)}>{name}</button>)}</fieldset>
      <p>{chosen.name}: {percentText(chosen.value)}, the line in the chart. Each bar shows where it goes while one input moves from its lowest to its highest value.</p>
      {rows.length === 0 && <p>No input moves this explanation.</p>}
      <ul className="space-y-2">
        {rows.map(({ id, name, kind, low, high, from, to }) => (
          <li key={id}>
            <p className="flex flex-wrap items-baseline justify-between gap-x-4 text-xs"><span className="font-medium">{name}</span><ClassMark kind={kind} /></p>
            <svg className="h-4 w-full" aria-hidden="true">
              <rect width="100%" height="100%" className="fill-raised print:fill-white print:stroke-line" />
              <rect data-class={kind} x={at(Math.min(from, to))} y="2" width={at(Math.abs(to - from))} height="12" className={CLASSES[kind].fill} />
              <line x1={at(chosen.value)} x2={at(chosen.value)} y1="0" y2="16" className="stroke-page" strokeWidth="5" />
              <line x1={at(chosen.value)} x2={at(chosen.value)} y1="0" y2="16" className="stroke-ink" strokeWidth="1.5" />
            </svg>
            <p className="text-xs text-ink-soft">{percentText(from)} with this input at {percentText(low)}, {percentText(to)} at {percentText(high)}</p>
          </li>
        ))}
      </ul>
      {still.length > 0 && <p className="text-xs text-ink-soft">These do not move it: {still.join('; ')}.</p>}
      {assumedShare !== null && <p>Assumed inputs account for {percentText(assumedShare)} of the spread of the result.</p>}
    </div>
  );
}
