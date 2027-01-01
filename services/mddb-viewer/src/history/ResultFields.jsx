import { useEffect, useId, useRef, useState } from 'react';
import { ListPlus, Plus, Trash2 } from 'lucide-react';
import { MAX_CONCLUSION } from '../lib/events';
import { EXAMINATIONS, FLAGS, ITEM_NAMES } from '../lib/laboratory';
import { EMPTY_ROW, readLines } from '../lib/result-lines';
import { Choice, Labelled } from '../ui/Fields';
import { button, field, icon } from '../ui/styles';

const COLUMNS = [['name', 'Name', 'w-44'], ['value', 'Value', 'w-24'], ['unit', 'Unit', 'w-24'], ['range', 'Stated range', 'w-28']];

/** The values of a result, one row each: typed in, or read from pasted lines and then checked. */
function Items({ items, onChange }) {
  const names = useId();
  /** A name for every row, which stays with it when a row before it is removed. */
  const [ids, setIds] = useState(() => items.map((_, i) => i));
  const [lines, setLines] = useState('');
  const [isRead, setRead] = useState(false);
  const pasted = useRef(null);
  // Lines nobody read would be lost with the form.
  useEffect(() => pasted.current.setCustomValidity(lines.trim() === '' ? '' : 'Read these lines, or empty this field.'), [lines]);
  const { left } = readLines(isRead ? lines : '');
  const change = (at, patch) => onChange(items.map((item, i) => (i === at ? { ...item, ...patch } : item)));
  const add = (rows) => {
    const next = Math.max(-1, ...ids) + 1;
    setIds([...ids, ...rows.map((_, i) => next + i)]);
    onChange([...items, ...rows]);
  };
  /** The focus goes on to the button of the row that takes the place. */
  const remove = (at, button) => {
    button.closest('tr').nextElementSibling?.querySelector('button').focus();
    setIds(ids.filter((_, i) => i !== at));
    onChange(items.filter((_, i) => i !== at));
  };
  const read = () => {
    const found = readLines(lines);
    add(found.rows);
    setLines(found.left.join('\n'));
    setRead(true);
  };
  return (
    <fieldset className="space-y-3">
      <legend className="mb-1 text-sm font-semibold">Values</legend>
      <div className="flex flex-wrap items-end gap-2">
        <Labelled text="Paste values, one per line" className="min-w-72 flex-1" hint="Name, value, unit and the range in brackets, for example: Potassium 4.2 mmol/L [3.5–5.1]">
          {(id) => <textarea ref={pasted} id={id} rows={3} value={lines} onChange={({ target }) => { setLines(target.value); setRead(false); }} className={`${field} py-1.5 font-mono`} />}
        </Labelled>
        <button type="button" disabled={lines.trim() === ''} className={button} onClick={read}><ListPlus {...icon} /> Read the lines</button>
      </div>
      {left.length > 0 && <p role="alert" className="text-xs text-warn">No value was found in what is left above. Enter it below.</p>}
      {items.length > 0 && (
        <>
          <p className="text-xs text-ink-soft">Check every row against the original before you save. A comma counts as the decimal point.</p>
          <datalist id={names}>{Object.values(ITEM_NAMES).map((name) => <option key={name} value={name} />)}</datalist>
          <div className="overflow-x-auto">
            <table className="text-left text-xs">
              <thead className="text-ink-soft"><tr>{[...COLUMNS.map(([, label]) => label), 'Marked by the laboratory'].map((label) => <th key={label} scope="col" className="pb-1 pr-2 font-medium">{label}</th>)}<th scope="col"><span className="sr-only">Remove</span></th></tr></thead>
              <tbody>
                {items.map((item, at) => (
                  <tr key={ids[at]}>
                    {COLUMNS.map(([name, label, width]) => <td key={name} className="pb-1 pr-2"><input aria-label={`${label}, row ${at + 1}`} required={['name', 'value'].includes(name) && Object.values(item).some(Boolean)} list={name === 'name' ? names : undefined} autoComplete="off" value={item[name]} onChange={({ target }) => change(at, { [name]: target.value })} className={`${field} ${width}`} /></td>)}
                    <td className="pb-1 pr-2"><select aria-label={`Mark, row ${at + 1}`} value={item.flag} onChange={({ target }) => change(at, { flag: target.value })} className={`${field} w-28`}><option value="">Not marked</option>{Object.entries(FLAGS).map(([flag, name]) => <option key={flag} value={flag}>{name}</option>)}</select></td>
                    <td className="pb-1"><button type="button" aria-label={`Remove row ${at + 1}`} className={button} onClick={({ currentTarget }) => remove(at, currentTarget)}><Trash2 {...icon} /></button></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </>
      )}
      <button type="button" className={button} onClick={() => add([EMPTY_ROW])}><Plus {...icon} /> Add a row</button>
    </fieldset>
  );
}

/** The part of the form for the result of another examination; `bind(name)` ties a field to it. */
export default function ResultFields({ bind, items, onItems }) {
  return (
    <>
      <Choice text="Examination" required empty="Choose" choices={EXAMINATIONS} {...bind('examination')} />
      <Items items={items} onChange={onItems} />
      <Labelled text="Conclusion of the report" className="max-w-2xl" hint="As the report words it. A result needs values, a conclusion or both.">
        {(id) => <textarea id={id} rows={3} maxLength={MAX_CONCLUSION} className={`${field} py-1.5`} {...bind('conclusion')} />}
      </Labelled>
    </>
  );
}
