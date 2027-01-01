import { DRAWN_AREAS } from '../lib/body';
import { amountText } from '../lib/measured-value';
import { measurementText } from '../lib/systems';
import Table from '../ui/Table';
import DateChart, { Legend } from './DateChart';

const COLUMNS = Object.keys(DRAWN_AREAS);

/** The trunk on all dates measured so far, beside the weight stated with each scan. */
export default function BodyDates({ station, list }) {
  const dates = list.map((series) => ({ series, data: station.systems.dataOf('body', series) })).filter(({ data }) => data).map(({ series, data }) => ({ series, data, slab: data.reference.slab }));
  if (dates.length < 2) return null;
  const lines = COLUMNS.map((name) => ({
    ...DRAWN_AREAS[name], points: dates.map(({ series, slab }) => ({ date: series.studyDate, value: slab[name].value, ...slab[name].uncertainty })),
  }));
  return (
    <section aria-label="Every measured date" className="space-y-2">
      <h3 className="text-sm font-semibold">Fat and muscle around the level, cm²</h3>
      <DateChart label="Fat and muscle at the level by date, cm²" lines={lines} isFromZero />
      <Legend lines={lines} />
      <Table caption="Around the level on every measured date" heads={['Date', ...COLUMNS.map((name) => measurementText(name)), 'Stated weight']}
        rows={dates.map(({ series, data, slab }) => ({ id: series.key, cells: [series.studyDate, ...COLUMNS.map((name) => amountText(slab[name], 'cm²')), data.stated?.weightKg ? `${data.stated.weightKg} kg` : '–'], note: data.reference.levelCertain ? '' : 'level estimated' }))} />
    </section>
  );
}
