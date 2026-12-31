import { formatValue } from '@panel/lib/dicom-format';
import { heightAt, midlineChart, unclearPlaces, voxelAtHeight, wallNotes, wallTables } from '../lib/wall';
import Table from '../ui/Table';
import LineChart from './LineChart';
import PlaceList from './PlaceList';
import Reviews from './Reviews';

const HEADS = ['Measure', 'Value', 'Error from'];

/** The midline, the groins and the opening of the diaphragm, or why one could not be assessed. */
export const WallTables = ({ data }) => wallTables(data).map(({ title, rows, reason }) => (reason
  ? <p key={title} className="mt-3 text-xs text-warn">{reason}</p>
  : <Table key={title} caption={title} heads={HEADS} rows={rows.map(({ name, value, from }) => ({ id: name, cells: [name, value, from] }))} className="mt-3" />));

/** The abdominal wall of one date: the places to look at, the distance of the rectus muscles over the height, the values and what was not looked at. */
export default function WallView({ station, series, data }) {
  const { systems, main, goTo } = station;
  const { profile } = data.midline;
  const chart = midlineChart(data);
  const pick = (voxel) => goTo(series.key, voxel);
  return (
    <div className="grid gap-x-6 gap-y-4 xl:grid-cols-[minmax(16rem,1fr)_2fr_minmax(16rem,1fr)]">
      <div className="space-y-3">
        <Reviews station={station} reviews={systems.reviewsOf('wall', series)} title="Places to review" none="No place is suggested." />
        <PlaceList title="Places where the wall cannot be followed" places={unclearPlaces(data)} onPick={pick} />
      </div>
      <section aria-label="Measurements of the abdominal wall" className="min-w-0 overflow-x-auto">
        {chart && main.volume && (
          <LineChart title="Distance between the rectus muscles over the height, mm" note={`From the head to the feet. Dotted: an edge does not show beside it.${chart.limits.length > 0 ? ' Shaded along the line: measurement error. Yellow: the reference.' : ''}`} {...chart} at={profile[0].zMm - heightAt(data, main.volume, main.voxel)}
            onPick={(index) => pick(voxelAtHeight(data, main.volume, profile[index].zMm))} textOf={(index) => [profile[index].level, `${formatValue(profile[index].widthMm)} mm`].filter(Boolean).join(': ')} />
        )}
        <WallTables data={data} />
      </section>
      <section aria-label="What was looked at" className="space-y-0.5 text-xs text-ink-soft">
        <h3 className="text-sm font-semibold text-ink">What was looked at</h3>
        <p>On the images the line follows the layer of muscle and fascia. It is dashed where the layer does not show.</p>
        {wallNotes(data).map((note) => <p key={note}>{note}</p>)}
      </section>
    </div>
  );
}
