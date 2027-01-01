import { useId } from 'react';
import { inputClass, labelClass } from './training-styles';

/**
 * Whether whole series are compared or the masks with one label. `label` is
 * null for whole series; `labels` are those that can be chosen, `missing` the
 * names of the chosen series without the label.
 */
export default function ImagingCompareScope({ label, labels, missing, onChange }) {
  const id = useId();
  const choice = (byLabel, text) => (
    <label className="flex items-center gap-2">
      <input type="radio" name={`${id}-scope`} checked={(label !== null) === byLabel} onChange={() => onChange(byLabel)} /> {text}
    </label>
  );
  return (
    <fieldset className="space-y-2">
      <legend className={labelClass}>What to compare</legend>
      <div className="flex flex-wrap gap-x-6 gap-y-2 text-sm text-fg">
        {choice(false, 'Whole series')}
        {choice(true, 'A labelled structure')}
      </div>
      {label !== null && (
        <>
          <div className="max-w-sm">
            <label htmlFor={`${id}-label`} className={labelClass}>Mask label</label>
            <select id={`${id}-label`} value={label} disabled={labels.length === 0} onChange={(e) => onChange(true, e.target.value)} className={inputClass}>
              {labels.map((name) => <option key={name}>{name}</option>)}
            </select>
          </div>
          {labels.length === 0 && <output className="block text-sm text-warning-strong">No label is on two of the chosen series. Make a mask with the same label on each date first.</output>}
          <p className="text-sm text-fg-muted">Masks are made separately for each date. Compare only masks made with the same value range and opening radius.</p>
          {labels.length > 0 && missing.length > 0 && (
            <div className="text-sm text-fg-muted">
              <p id={`${id}-missing`}>Chosen series without a usable mask of this label:</p>
              <ul aria-labelledby={`${id}-missing`} className="list-disc pl-5">{missing.map((name) => <li key={name}>{name}</li>)}</ul>
            </div>
          )}
        </>
      )}
    </fieldset>
  );
}
