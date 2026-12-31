import { useId, useState } from 'react';
import { WINDOW_PRESETS } from '../lib/dicom-format';
import ImagingPresets from './ImagingPresets';
import { inputClass, labelClass } from './training-styles';

const STORED = { label: 'Stored window' };

/** The largest number the server takes for a window. */
const LIMIT = 1e7;

/** The window two typed texts describe, or null while they describe none. */
function windowOf({ center, width }) {
  if (center.trim() === '' || width.trim() === '') return null;
  const parsed = { center: Number(center), width: Number(width) };
  return Math.abs(parsed.center) <= LIMIT && parsed.width >= 1 && parsed.width <= LIMIT ? parsed : null;
}

/**
 * Sets which values are drawn from black to white. `view` is the chosen
 * window, `{}` for the one stored with the series; `shown` is the window of
 * the image on screen, if there is one. Typed numbers apply as soon as both are valid.
 */
export default function ImagingWindowControls({ calibrated, view, shown, onChange }) {
  const id = useId();
  const [draft, setDraft] = useState(null);
  const { center = '', width = '' } = view.width === undefined ? { ...shown } : view;
  const fields = draft ?? { center: String(center), width: String(width) };
  const invalid = draft !== null && windowOf(draft) === null;

  const type = (name) => (e) => {
    const next = { ...fields, [name]: e.target.value };
    setDraft(next);
    const parsed = windowOf(next);
    if (parsed) onChange(parsed);
  };
  const pick = (preset) => {
    setDraft(null);
    onChange(preset === STORED ? {} : { center: preset.center, width: preset.width });
  };

  return (
    <div className="mt-3 space-y-2">
      <ImagingPresets label="Window" presets={calibrated ? [STORED, ...WINDOW_PRESETS] : [STORED]}
        isActive={(preset) => preset.center === view.center && preset.width === view.width} onPick={pick} />
      <div className="grid max-w-sm grid-cols-2 gap-3">
        <div>
          <label htmlFor={`${id}-center`} className={labelClass}>Window centre</label>
          <input id={`${id}-center`} type="number" step="any" value={fields.center} onChange={type('center')} aria-invalid={invalid} className={inputClass} />
        </div>
        <div>
          <label htmlFor={`${id}-width`} className={labelClass}>Window width</label>
          <input id={`${id}-width`} type="number" step="any" min="1" value={fields.width} onChange={type('width')} aria-invalid={invalid} className={inputClass} />
        </div>
      </div>
      {invalid && <p role="alert" className="text-xs text-danger">Enter a centre and a width of at least 1. The image keeps the window before.</p>}
    </div>
  );
}
