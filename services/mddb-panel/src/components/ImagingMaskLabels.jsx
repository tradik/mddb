import { useId, useRef } from 'react';
import { inputClass, labelClass, secondaryButton } from './training-styles';

/**
 * The label map of a volume as rows of value and label. `rows` is
 * `[{ id, value, label }]`; ids only tell the rows apart.
 */
export default function ImagingMaskLabels({ rows, onChange }) {
  const id = useId();
  const addRef = useRef(null);
  const edit = (row, patch) => onChange(rows.map((other) => (other === row ? { ...row, ...patch } : other)));
  const add = () => onChange([...rows, { id: rows.at(-1).id + 1, value: '', label: '' }]);
  const remove = (row) => {
    onChange(rows.filter((other) => other !== row));
    addRef.current.focus(); // the button goes with its row
  };
  return (
    <fieldset>
      <legend className={labelClass}>Labels in the file</legend>
      <ol className="space-y-2">
        {rows.map((row, i) => (
          <li key={row.id} className="flex flex-wrap items-end gap-3">
            <div className="w-28">
              <label htmlFor={`${id}-value-${row.id}`} className={labelClass}>Value {i + 1}</label>
              <input id={`${id}-value-${row.id}`} type="number" step="1" min="1" max="255" required value={row.value} onChange={(e) => edit(row, { value: e.target.value })} className={inputClass} />
            </div>
            <div className="w-64 max-w-full">
              <label htmlFor={`${id}-label-${row.id}`} className={labelClass}>Label {i + 1}</label>
              <input id={`${id}-label-${row.id}`} required maxLength={64} value={row.label} onChange={(e) => edit(row, { label: e.target.value })} className={inputClass} />
            </div>
            {rows.length > 1 && <button type="button" className={secondaryButton} onClick={() => remove(row)} aria-label={`Remove label ${i + 1}`}>Remove</button>}
          </li>
        ))}
      </ol>
      <button ref={addRef} type="button" className={`${secondaryButton} mt-2`} onClick={add}>Add a label</button>
    </fieldset>
  );
}
