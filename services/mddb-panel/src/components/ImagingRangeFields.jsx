import { useId } from 'react';
import { HU_RANGES } from '../lib/dicom-format';
import ImagingPresets from './ImagingPresets';
import { inputClass, labelClass } from './training-styles';

/** A range of HU values, picked or typed; `range` holds the texts `{ min, max }`. */
export default function ImagingRangeFields({ range, onChange }) {
  const id = useId();
  const field = (name, label, min) => (
    <div>
      <label htmlFor={`${id}-${name}`} className={labelClass}>{label}</label>
      <input id={`${id}-${name}`} type="number" step="1" min={min} max="32767" required value={range[name]}
        onChange={(e) => onChange({ ...range, [name]: e.target.value })} className={inputClass} />
    </div>
  );
  return (
    <>
      <ImagingPresets label="Value range in HU" presets={HU_RANGES}
        isActive={({ min, max }) => range.min === String(min) && range.max === String(max)}
        onPick={({ min, max }) => onChange({ min: String(min), max: String(max) })} />
      <div className="grid max-w-sm grid-cols-2 gap-3">
        {field('min', 'Lowest value, HU', '-32768')}
        {field('max', 'Highest value, HU', range.min || '-32768')}
      </div>
    </>
  );
}
