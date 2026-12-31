import { MonitorPlay } from 'lucide-react';
import { analysisTables, findingTable, organTable, studyLinks } from '../lib/patient-card';
import { button, icon } from '../ui/styles';
import DatesTable from './DatesTable';

/** What the scans show on every date: organs, findings, and the spine, the aorta and the other analyses. */
export default function ImagingOverTime({ history, mayOpen, onOpen }) {
  const shared = { mayOpen, onOpen };
  const studies = studyLinks(history).filter(({ seriesKey }) => mayOpen(seriesKey));
  return (
    <div className="space-y-5">
      {studies.length > 0 && <div className="flex flex-wrap gap-2 print:hidden">{studies.map(({ ref, date, seriesKey }) => <button key={ref} type="button" className={button} onClick={() => onOpen(seriesKey)}><MonitorPlay {...icon} /> Open {date}</button>)}</div>}
      {history.organs.length > 0 && <DatesTable caption="Organs on every date" head="Organ" table={organTable(history)} {...shared} />}
      {history.findings.length > 0
        ? <DatesTable caption="Findings on every date" head="Finding" table={findingTable(history)} {...shared} />
        : <p className="text-sm">No finding is known yet. The findings of an organ appear here once it is outlined and analysed.</p>}
      {analysisTables(history).map((table) => <DatesTable key={table.id} caption={`${table.title} on every date`} head="Measured" table={table} {...shared} />)}
    </div>
  );
}
