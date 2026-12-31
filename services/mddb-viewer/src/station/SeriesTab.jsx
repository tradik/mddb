import { seriesFacts, seriesName } from '@panel/lib/dicom-format';

/** The technical properties of the series on screen. */
export default function SeriesTab({ station }) {
  return station.viewer.sides.map(({ series }) => (
    <section key={series.key} className="mb-4 text-sm">
      <h3 className="font-semibold">{seriesName(series)}</h3>
      <p className="font-mono text-xs text-ink-soft">{series.studyDate}</p>
      <ul className="mt-2 space-y-1 text-ink-soft">{seriesFacts(series).map((fact) => <li key={fact}>{fact}</li>)}</ul>
    </section>
  ));
}
