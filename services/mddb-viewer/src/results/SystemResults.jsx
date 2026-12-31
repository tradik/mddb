import { Ruler } from 'lucide-react';
import { Change } from '../systems/SystemChange';
import { AppendixTables } from '../systems/AppendixView';
import { BodyTables } from '../systems/BodyView';
import { BowelTables } from '../systems/BowelView';
import { EnthesesTables } from '../systems/EnthesesView';
import { SpineTables } from '../systems/SpineView';
import ReducedNote from '../systems/ReducedNote';
import { VesselTables } from '../systems/VesselsView';
import { WallTables } from '../systems/WallView';
import { aortaSummary } from '../lib/aorta';
import { systemNotes } from '../lib/results-systems';
import { systemHistory } from '../lib/system-history';
import RangeTable from '../ranges/RangeTable';
import ErrorNote from '../ui/ErrorNote';
import Facts from '../ui/Facts';
import { button, icon } from '../ui/styles';
import SystemHistory from './SystemHistory';

const TABLES = {
  spine: ({ data }) => <SpineTables data={data} />,
  aorta: ({ data }) => <Facts facts={aortaSummary(data)} />,
  body: ({ data }) => <BodyTables data={data} />,
  wall: ({ data }) => <WallTables data={data} />,
  bowel: ({ data }) => <BowelTables data={data} />,
  vessels: ({ data }) => <VesselTables data={data} />,
  appendix: ({ data }) => <AppendixTables data={data} />,
  entheses: ({ data }) => <EnthesesTables data={data} />,
};

/** What was measured of the spine, the aorta, the trunk, the abdominal wall, the bowel, the blood vessels, the appendix and the attachments of tendons. What was not measured can be asked for here. */
export function SystemResults({ station, measured }) {
  const { systems, main: { series } } = station;
  const { at } = systems;
  return (
    <div className="space-y-6">
      {systems.systems.map(({ id, label, measure }) => {
        const found = measured.find((system) => system.id === id);
        const Values = TABLES[id];
        return (
          <section key={id} aria-label={label} className={`text-sm ${found ? '' : 'print:hidden'}`}>
            <h4 className="mb-1 text-base font-semibold">{label}</h4>
            {found && <><ReducedNote reduced={found.data.reducedResolution} /><div className="overflow-x-auto"><Values data={found.data} /></div><div className="mt-2 space-y-0.5 text-xs">{systemNotes(found).map((note) => <p key={note}>{note}</p>)}</div><RangeTable references={found.data.references} ranges={station.ranges} label={label} /></>}
            {!found && <ErrorNote error={systems.errorOf(id, series)} className="mb-2" />}
            {!found && <button type="button" className={`${button} mt-2 print:hidden`} disabled={Boolean(at)} onClick={() => systems.measureOne(id, series)}><Ruler {...icon} /> {at?.id === id && at.seriesKey === series.key ? 'Measuring…' : measure}</button>}
          </section>
        );
      })}
    </div>
  );
}

/**
 * The systems over time: their history from the report on all dates, or, on a
 * server whose report has none, what changed since the date before.
 */
export function SystemsOverTime({ station, measured, report, studyDate }) {
  const { systems, systemDates, main, canReport, facts } = station;
  const before = systemDates[systemDates.findIndex(({ key }) => key === main.series.key) - 1];
  const isPending = canReport && !report.data && !report.error;
  return systems.systems.map(({ id, label }) => {
    const history = systemHistory(id, report.data?.[id]);
    if (history) return <SystemHistory key={id} id={id} history={history} studyDate={studyDate} systems={systems} facts={facts.facts} />;
    if (isPending || !before || report.data?.[id]?.overTime || !measured.some((system) => system.id === id)) return null;
    return (
      <section key={id} aria-label={`${label} over time`} className="mt-5 text-sm">
        <h4 className="mb-1 text-base font-semibold">{label}, since {before.studyDate}</h4>
        <Change station={station} id={id} before={before} after={main.series} isBrief />
      </section>
    );
  });
}
