import { BODY_HEADS, DISC_HEADS, SPINE_NOTE, bodyRows, curveTexts, discRows, labelNote } from '../lib/spine';
import { confidenceText } from '../lib/systems';
import Table from '../ui/Table';
import Reviews from './Reviews';

/** The vertebral bodies and the disc spaces; `rowOf` may add what a press on one does. */
export function SpineTables({ data, rowOf = () => ({}) }) {
  const rows = (list, name) => list.map((row) => ({ ...row, id: `${name} ${row.level}`, ...rowOf(row, name) }));
  return (
    <>
      <Table caption="Vertebral bodies" heads={BODY_HEADS} rows={rows(bodyRows(data), 'body')} />
      <Table caption="Disc spaces" heads={DISC_HEADS} rows={rows(discRows(data), 'disc')} className="mt-4" />
    </>
  );
}

/** The spine of one date: the levels to look at, the tables and the angles. */
export default function SpineView({ station, series, data }) {
  const { systems, main, goTo } = station;
  const { slice } = main.voxel;
  const current = data.vertebrae.find(({ box: { slices } }) => slice >= slices.start && slice < slices.end)?.level;
  return (
    <div className="grid gap-x-6 gap-y-4 xl:grid-cols-[minmax(16rem,1fr)_3fr]">
      <Reviews station={station} reviews={systems.reviewsOf('spine', series)} title="Levels to review" none="No level reaches a limit." />
      <section aria-label="Measurements of the spine" className="min-w-0 overflow-x-auto">
        <p className={`pb-2 text-xs ${data.labelsCertain ? 'text-ink-soft' : 'text-warn'}`}>{labelNote(data)}</p>
        <SpineTables data={data} rowOf={({ level, centre }, name) => ({ isCurrent: name === 'body' && level === current, onPick: () => goTo(series.key, centre.voxel) })} />
        <h3 className="mt-4 text-sm font-semibold">Curvature</h3>
        <div className="text-xs">{curveTexts(data).map((text) => <p key={text}>{text}</p>)}</div>
        <div className="mt-2 text-xs text-ink-soft">{[SPINE_NOTE, ...data.warnings, confidenceText(data.confidence)].map((text) => <p key={text}>{text}</p>)}</div>
      </section>
    </div>
  );
}
