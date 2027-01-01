import { ALL_SETS, HEAT, setText } from '../lib/novelty';
import { field } from '../ui/styles';

const css = (color) => `rgb(${color.join(' ')})`;

/** Turns the map of the scores on the images on, for one comparison or for all of them, and says what its colours mean. */
export default function ScoreControls({ review: { sets, scoreSet, setScoreSet } }) {
  if (sets.length === 0) return null;
  return (
    <div className="mt-3 space-y-1.5">
      <label className="flex items-center gap-2 whitespace-nowrap">Score map{' '}
        <select value={scoreSet} onChange={(e) => setScoreSet(e.target.value)} className={`${field} min-h-8!`}>
          <option value="">Off</option>
          <option value={ALL_SETS}>All comparisons</option>
          {sets.map((name) => <option key={name} value={name}>Against {setText(name)}</option>)}
        </select>
      </label>
      {scoreSet && (
        <p className="flex items-center gap-2 text-xs text-ink-soft">
          <span className="font-mono">{HEAT.from}</span>
          <span aria-hidden="true" className="h-2.5 flex-1" style={{ background: `linear-gradient(to right, ${css(HEAT.low)}, ${css(HEAT.high)})` }} />
          <span className="font-mono">{HEAT.to}+</span>
          <span>more unusual</span>
        </p>
      )}
    </div>
  );
}
