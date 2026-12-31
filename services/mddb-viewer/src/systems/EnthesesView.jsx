import { FOCUS_HEADS, FOCUS_KINDS, MUSCLE_HEADS, SITE_HEADS, enthesesNotes, enthesesStatement, focusRows, muscleRows, muscleTexts, siteRows } from '../lib/entheses';
import Table from '../ui/Table';
import { Legend } from './DateChart';
import Reviews from './Reviews';

/** The dense foci, the muscles and the attachments that were looked at; `onPick` makes the names go to their place. */
export function EnthesesTables({ data, onPick }) {
  const placed = ({ voxel, ...row }) => ({ ...row, ...(onPick && voxel && { onPick: () => onPick(voxel) }) });
  const foci = focusRows(data);
  return (
    <>
      {foci.length > 0 && <Table caption="Dense foci near the attachments" heads={FOCUS_HEADS} rows={foci.map(placed)} />}
      {data.status !== 'notAssessable' && <Table caption="Both sides of the muscle that bends the hip" heads={MUSCLE_HEADS} rows={muscleRows(data)} className="mt-4" />}
      <div className="mt-1 text-xs text-ink-soft">{muscleTexts(data).map((text) => <p key={text}>{text}</p>)}</div>
      {data.sites.length > 0 && <Table caption="Attachments that were looked for" heads={SITE_HEADS} rows={siteRows(data).map(placed)} className="mt-4" />}
    </>
  );
}

/** The attachments of tendons around the pelvis on one date: what was looked at, the places to review, and the dense foci. */
export default function EnthesesView({ station, series, data }) {
  const { systems, goTo } = station;
  return (
    <div className="space-y-4">
      <div className={`border-l-2 pl-3 text-sm ${data.status === 'assessed' ? 'border-line' : 'border-info'}`}>{enthesesStatement(data).map((text) => <p key={text}>{text}</p>)}</div>
      <div className="grid gap-x-6 gap-y-4 xl:grid-cols-[minmax(16rem,1fr)_2fr_minmax(16rem,1fr)]">
        <Reviews station={station} reviews={systems.reviewsOf('entheses', series)} title="Places to review" none="No place is suggested." />
        <section aria-label="Measurements at the attachments of tendons" className="min-w-0 space-y-3 overflow-x-auto">
          <EnthesesTables data={data} onPick={(voxel) => goTo(series.key, voxel)} />
          {data.foci.length > 0 && <Legend lines={Object.values(FOCUS_KINDS)} />}
        </section>
        <section aria-label="What was looked at" className="space-y-0.5 text-xs text-ink-soft">
          <h3 className="text-sm font-semibold text-ink">What limits the result</h3>
          {enthesesNotes(data).map((note) => <p key={note}>{note}</p>)}
        </section>
      </div>
    </div>
  );
}
