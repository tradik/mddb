import { derivedRows, patientRows } from '../lib/facts';
import DerivedValues from './DerivedValues';

const link = 'text-left underline decoration-edge underline-offset-2 hover:text-mark focus-visible:outline-2 focus-visible:outline-mark print:hidden';

/** A fact nobody entered, with the way to the form that takes it; an account that only reads has none. */
export const EnterFact = ({ name, onPatient }) => (onPatient ? <button type="button" className={link} onClick={onPatient}>Enter {name}</button> : null);

/** The size of the patient and what is calculated from it, and for each missing fact what waits for it. `onPatient` opens the form for the facts. */
export default function PatientSection({ header, patient, missing, onPatient }) {
  const rows = patientRows(header, patient);
  return (
    <>
      {rows.length > 0 && <dl className="grid grid-cols-[max-content_1fr] gap-x-6 gap-y-1 text-sm">{rows.map(([name, value]) => <div key={name} className="contents"><dt className="text-ink-soft">{name}</dt><dd className="font-medium">{value}</dd></div>)}</dl>}
      {rows.length === 0 && <p className="text-sm">Nothing is known of the size, the age and the sex of the patient.</p>}
      <DerivedValues rows={derivedRows(patient)} />
      {missing.length > 0 && <ul className="mt-3 space-y-1 text-sm">{missing.map(({ fact, name, text }) => <li key={fact}>{text} <EnterFact name={name} onPatient={onPatient} /></li>)}</ul>}
    </>
  );
}
