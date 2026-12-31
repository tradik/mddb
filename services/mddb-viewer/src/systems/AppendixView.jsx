import { appendixChart, appendixNotes, appendixPlaces, appendixRows, appendixStatement, appendixTexts, crossSectionText } from '../lib/appendix';
import { nearestSection } from '../lib/bowel';
import Table from '../ui/Table';
import LineChart from './LineChart';
import PlaceList from './PlaceList';
import Reviews from './Reviews';

/** The tube that may be the appendix in numbers; nothing without one. */
export function AppendixTables({ data }) {
  const rows = appendixRows(data);
  return rows.length > 0 && <Table caption="The tube that may be the appendix" heads={['Measure', 'Value', 'Error from']} rows={rows.map(({ name, value, from }) => ({ id: name, cells: [name, value, from] }))} />;
}

/** The appendix of one date: whether a tube was found and what weakens the answer, the places to look at, and its diameter along the way. */
export default function AppendixView({ station, series, data }) {
  const { systems, main, goTo } = station;
  const pick = (voxel) => goTo(series.key, voxel);
  const lines = appendixChart(data);
  return (
    <div className="space-y-4">
      <div className={`border-l-2 pl-3 text-sm ${data.status === 'found' ? 'border-line' : 'border-info'}`}>{appendixStatement(data).map((text) => <p key={text}>{text}</p>)}</div>
      <div className="grid gap-x-6 gap-y-4 xl:grid-cols-[minmax(16rem,1fr)_2fr_minmax(16rem,1fr)]">
        <div className="space-y-3">
          <Reviews station={station} reviews={systems.reviewsOf('appendix', series)} title="Places to review" none="No place is suggested." />
          <PlaceList title="Where the parts lie" places={appendixPlaces(data)} onPick={pick} />
        </div>
        <section aria-label="Measurements of the appendix" className="min-w-0 space-y-3 overflow-x-auto">
          {lines[0].points.length > 1 && main.volume && (
            <LineChart title="Outer diameter along the tube, mm" note="Shaded: measurement error. Dotted: beside a stretch that was not measured." start="Caecum" lines={lines} at={nearestSection(data, main.voxel, main.volume.spacing).alongMm}
              onPick={(index) => pick(data.centreline[index].place.voxel)} textOf={(index) => crossSectionText(data.centreline[index])} />
          )}
          <AppendixTables data={data} />
          <div className="space-y-0.5 text-xs">{appendixTexts(data).map((text) => <p key={text}>{text}</p>)}</div>
        </section>
        <section aria-label="What was looked at" className="space-y-0.5 text-xs text-ink-soft">
          <h3 className="text-sm font-semibold text-ink">What limits the result</h3>
          {appendixNotes(data).map((note) => <p key={note}>{note}</p>)}
        </section>
      </div>
    </div>
  );
}
