import { useEffect } from 'react';
import { formatValue } from '@panel/lib/dicom-format';
import { liveMasks } from '@panel/lib/dicom-masks';
import mddbClient from '@panel/lib/mddb-client';
import { useLatest } from '@panel/lib/use-latest';
import ErrorNote from '../ui/ErrorNote';

const HEADS = ['Mean', 'Spread', 'Lowest', 'Highest'];

/** The values inside each organ of the open series. */
export default function DensityTable({ station: { collection, main: { series }, looks } }) {
  const { data, error, run } = useLatest();
  const keys = JSON.stringify(liveMasks(series).map(({ key, label, voxelCount }) => ({ key, label, voxelCount })));
  useEffect(() => {
    void run((signal) => Promise.all(JSON.parse(keys).map(async ({ key, label }) => {
      const { statistics } = await mddbClient.measureDicom({ collection, key: series.key, mask: key }, { signal });
      return { label, statistics };
    })));
  }, [run, collection, series.key, keys]);
  if (keys === '[]') return null;
  return (
    <section aria-labelledby="density-title">
      <h3 id="density-title" className="font-semibold">Density, {series.studyDate}</h3>
      <ErrorNote error={error} />
      {!data && !error && <output className="block text-ink-soft">Measuring the organs…</output>}
      {data && (
        <table className="mt-1 w-full text-xs">
          <thead className="text-ink-soft"><tr><th scope="col" className="text-left font-normal">In HU</th>{HEADS.map((head) => <th key={head} scope="col" className="text-right font-normal">{head}</th>)}</tr></thead>
          <tbody>
            {data.map(({ label, statistics }) => (
              <tr key={label} className="border-t border-line">
                <th scope="row" className="py-1 text-left font-normal"><span aria-hidden="true" className="mr-1.5 inline-block h-2 w-2 rounded-full" style={{ backgroundColor: looks.lookOf(label).color }} />{label}</th>
                {[statistics?.mean, statistics?.stdDev, statistics?.min, statistics?.max].map((value, i) => <td key={HEADS[i]} className="text-right font-mono">{formatValue(value === undefined ? undefined : Math.round(value * 10) / 10)}</td>)}
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </section>
  );
}
