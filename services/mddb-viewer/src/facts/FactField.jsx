import { useId } from 'react';
import { answerText, factName, mayHaveYear } from '../lib/facts';
import { field, label } from '../ui/styles';

const FIRST_YEAR = 1900;

/** The fields for one fact: an answer or a number, with the day it was taken or the year it happened. `typed` is `{ text, year, date }`. */
export default function FactField({ kind, typed, onChange }) {
  const id = useId();
  const { fact, question, unit, answers, dated, hasYear, low, high } = kind;
  const bind = (name) => ({ value: typed[name], onChange: ({ target }) => onChange({ ...typed, [name]: target.value }) });
  /** Only several fields of one fact are a group. */
  const hasParts = dated || hasYear;
  const Frame = hasParts ? 'fieldset' : 'div';
  return (
    <Frame {...(hasParts && { 'aria-label': factName(fact) })} className="flex min-w-0 flex-wrap items-end gap-2">
      <div className="w-64">
        <label htmlFor={id} className={label}>{question}{unit && `, ${unit}`}</label>
        {answers
          ? <select id={id} className={field} {...bind('text')}><option value="">Not entered</option>{answers.map((answer) => <option key={answer} value={answer}>{answerText(fact, answer)}</option>)}</select>
          : <input id={id} type="number" step="any" min={low} max={high} required={typed.date !== ''} autoComplete="off" className={`${field} font-mono`} {...bind('text')} />}
      </div>
      {dated && <div className="w-40"><label htmlFor={`${id} date`} className={label}>Taken on</label><input id={`${id} date`} type="date" required={typed.text !== ''} className={`${field} font-mono`} {...bind('date')} /></div>}
      {mayHaveYear(kind, typed.text) && <div className="w-28"><label htmlFor={`${id} year`} className={label}>Year, if known</label><input id={`${id} year`} type="number" min={FIRST_YEAR} step={1} autoComplete="off" className={`${field} font-mono`} {...bind('year')} /></div>}
    </Frame>
  );
}
