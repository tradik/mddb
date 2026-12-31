import { lineOf, shareText } from '../lib/hypotheses';

const at = (share) => `${share * 100}%`;

/** Every explanation with its share as a bar and the range as a whisker. Without a value there is the range only. */
export default function Shares({ hypotheses }) {
  return (
    <ul className="space-y-3">
      {hypotheses.map(({ id, name, value, low, high }, i) => {
        const { color } = lineOf(i);
        const hasValue = value !== null;
        return (
          <li key={id}>
            <p className="flex flex-wrap justify-between gap-x-4 text-sm"><span className="font-medium">{name}</span><span className="font-mono">{shareText({ value, low, high })}</span></p>
            <svg className="mt-1 h-5 w-full" aria-hidden="true">
              <rect width="100%" height="100%" className="fill-raised print:fill-white print:stroke-line" />
              {hasValue && <rect data-share={value} y="3" width={at(value)} height="14" fill={color} fillOpacity="0.7" />}
              {!hasValue && <rect data-range={high} x={at(low)} y="3" width={at(high - low)} height="14" fill={color} fillOpacity="0.35" />}
              <g className="stroke-ink" strokeWidth="1.5"><line x1={at(low)} x2={at(high)} y1="10" y2="10" /><line x1={at(low)} x2={at(low)} y1="5" y2="15" /><line x1={at(high)} x2={at(high)} y1="5" y2="15" /></g>
            </svg>
          </li>
        );
      })}
    </ul>
  );
}
