import { formatCount, formatValue, geometryLabel, rangeLabel } from '../lib/dicom-format';

const cell = 'px-2 py-1.5 text-right tabular-nums';

function Statistics({ result }) {
  const { statistics, unit } = result;
  const { percentiles, ...values } = statistics;
  const rows = [
    ['Lowest', values.min], ['Highest', values.max], ['Mean', values.mean], ['Standard deviation', values.stdDev],
    ...Object.entries(percentiles).map(([name, value]) => [`Percentile ${name.slice(1)}`, value]),
  ];
  return (
    <table className="w-full text-sm text-fg">
      <caption className="pb-1 text-left font-medium">Values{unit && ` in ${unit}`}</caption>
      <tbody className="divide-y divide-line">
        {rows.map(([name, value]) => (
          <tr key={name}><th scope="row" className="px-2 py-1.5 text-left font-normal">{name}</th><td className={cell}>{formatValue(value)}</td></tr>
        ))}
      </tbody>
    </table>
  );
}

function Intervals({ result }) {
  return (
    <table className="w-full text-sm text-fg">
      <caption className="pb-1 text-left font-medium">Ranges{result.unit && ` in ${result.unit}`}</caption>
      <thead className="text-xs text-fg-subtle">
        <tr><th scope="col" className="px-2 py-1.5 text-left">Range</th><th scope="col" className={cell}>Voxels</th><th scope="col" className={cell}>Share, %</th><th scope="col" className={cell}>Volume, mm³</th></tr>
      </thead>
      <tbody className="divide-y divide-line">
        {result.intervals.map(({ min, max, voxels, fraction, volumeMm3 }) => (
          <tr key={rangeLabel(min, max)}>
            <th scope="row" className="px-2 py-1.5 text-left font-normal">{rangeLabel(min, max)}</th>
            <td className={cell}>{formatCount(voxels)}</td><td className={cell}>{formatValue(fraction * 100)}</td><td className={cell}>{formatValue(volumeMm3)}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

/** The answer of a measurement: what was measured, its statistics and its ranges. */
export default function ImagingMeasurement({ result }) {
  const { slices, voxels, padding, statistics, intervals, calibrated, geometryIssues } = result;
  return (
    <div className="@container mt-4">
      <p className="text-sm text-fg">
        Slices {slices.start + 1} to {slices.end}: {formatCount(voxels)} voxels measured, {formatCount(padding)} padding voxels left out.
      </p>
      {!calibrated && <p className="text-sm text-fg-muted">The values are not calibrated and cannot be compared with those of another image.</p>}
      {geometryIssues.length > 0 && <p className="text-sm text-warning-strong">Geometry: {geometryLabel(geometryIssues)}.</p>}
      {geometryIssues.includes('sliceGap') && <p className="text-sm text-warning-strong">Slices are missing, so the volumes are lower bounds.</p>}
      <div className="mt-3 grid items-start gap-6 @2xl:grid-cols-2">
        {statistics && <Statistics result={result} />}
        {intervals.length > 0 && <Intervals result={result} />}
      </div>
    </div>
  );
}
