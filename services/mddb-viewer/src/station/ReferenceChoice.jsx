import { field } from '../ui/styles';

/** Which studies of other patients the organs are compared with, or how to get some. */
export default function ReferenceChoice({ reference: { name, choose, choices, isRefused } }) {
  return (
    <div className="mt-2 space-y-1 text-xs text-ink-soft">
      {choices.length > 0 && (
        <label className="flex items-center gap-2 whitespace-nowrap">Compare with reference collection{' '}
          <select value={name} onChange={(e) => choose(e.target.value)} className={`${field} min-h-8! min-w-0`}>
            <option value="">none</option>
            {choices.map((choice) => <option key={choice}>{choice}</option>)}
          </select>
        </label>
      )}
      {isRefused && <p className="text-warn">Your account cannot read the reference collection of this viewer. An administrator can grant it.</p>}
      {!name && !isRefused && <p>Organs are not compared with other patients. {choices.length > 0 ? 'Choose a collection of reference studies for that.' : 'An administrator can set a collection of reference studies for this viewer.'}</p>}
      {choices.length > 0 && <p>A change applies from the next analysis on.</p>}
    </div>
  );
}
