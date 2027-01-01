import { formatValue } from '@panel/lib/dicom-format';
import { CLASSES, amountRows, bodyNotes, profileChart, statedFacts } from '../lib/body';
import { masksOfSystem } from '../lib/system-masks';
import { button } from '../ui/styles';
import Facts from '../ui/Facts';
import Table from '../ui/Table';
import LineChart from './LineChart';

const HEADS = ['Measure', 'Value', 'Error from'];
const rowsOf = (list) => list.map(({ name, value, from }) => ({ id: name, cells: [name, value, from] }));

/** The values at the level and over the abdomen. */
export function BodyTables({ data }) {
  const { level, volumes } = amountRows(data);
  return (
    <>
      <Table caption="At the level" heads={HEADS} rows={rowsOf(level)} />
      <Table caption="Over the scanned abdomen" heads={HEADS} rows={rowsOf(volumes)} className="mt-4" />
    </>
  );
}

/** The build of the trunk on one date: the coloured slice, the values and the fat along the scan. */
export default function BodyView({ station, series, data }) {
  const { main, systems, goTo, readOnly } = station;
  const { reference, profile } = data;
  const { lines, bands } = profileChart(data);
  const sign = main.volume?.axes?.slice.sign ?? 1;
  const sliceMm = main.volume?.spacing.slice;
  const sliceOf = (zMm) => Math.max(0, Math.min(series.sliceCount - 1, Math.round(reference.slice + (sign * (zMm - reference.zMm)) / sliceMm)));
  const zMm = reference.zMm + sign * (main.voxel.slice - reference.slice) * sliceMm;
  const textOf = (index) => {
    const { zMm: at, outlineCut } = profile[index];
    const areas = lines.map(({ name, points }) => `${name.toLowerCase()} ${outlineCut ? 'at least ' : ''}${formatValue(points[index].y)} cm²`).join(', ');
    return `Image ${sliceOf(at) + 1}: ${areas}`;
  };
  const hasColours = masksOfSystem(series, 'body').length > 0;
  const stated = statedFacts(data);
  return (
    <div className="grid gap-x-6 gap-y-4 xl:grid-cols-2">
      <section aria-label="Measurements of the body" className="min-w-0 overflow-x-auto">
        <div className={`pb-2 text-xs ${reference.levelCertain ? 'text-ink-soft' : 'text-warn'}`}>{bodyNotes(data).map((note) => <p key={note}>{note}</p>)}</div>
        <BodyTables data={data} />
        {stated.length > 0 && <div className="mt-3"><h3 className="text-sm font-semibold">Stated with the scan, not measured</h3><Facts facts={stated} /></div>}
      </section>
      <section aria-label="Along the scan" className="min-w-0 space-y-3">
        <div className="flex flex-wrap items-center gap-x-4 gap-y-2 text-xs">
          <button type="button" className={button} onClick={() => goTo(series.key, { slice: reference.slice })}>Show image {reference.slice + 1}, where it is measured</button>
          {hasColours && <button type="button" aria-pressed={systems.hasTissue} className={button} onClick={() => systems.setTissue(!systems.hasTissue)}>Colours on the image</button>}
          {hasColours && <ul aria-label="What the colours mean" className="flex flex-wrap gap-x-4 gap-y-1">{CLASSES.map(({ id, name, color }) => <li key={id} className="flex items-center gap-1.5"><span aria-hidden="true" className="h-3 w-3" style={{ backgroundColor: color }} />{name}</li>)}</ul>}
          {!hasColours && <p className="text-ink-soft">{readOnly ? 'The image is coloured by tissue once a user with write access has stored the outlines.' : 'Store the outlines to see the image coloured by tissue.'}</p>}
        </div>
        <LineChart title="Fat and muscle along the scan, cm²" note={'From the head to the feet. Dotted: the body reaches beyond the scanned field, so the value is at least this.'} lines={lines} bands={bands} at={profile[0].zMm - zMm}
          onPick={(index) => goTo(series.key, { slice: sliceOf(profile[index].zMm) })} textOf={textOf} />
      </section>
    </div>
  );
}
