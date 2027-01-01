import { useState } from 'react';
import { PAIR_HEADS, VESSEL_HEADS, VESSEL_LOOKS, bloodRows, calciumPlaces, contrastTexts, coverageTexts, pairRows, segmentTexts, segmentsOf, unresolvedPlaces, vesselChart, vesselNotes, vesselRows, vesselStationText } from '../lib/vessels';
import { nearestStation } from '../lib/aorta';
import { field } from '../ui/styles';
import Table from '../ui/Table';
import { Legend } from './DateChart';
import LineChart from './LineChart';
import PlaceList from './PlaceList';
import Reviews from './Reviews';

/** The named vessels, both sides beside each other, and the blood; `rowOf` may add what a press on a vessel does. */
export function VesselTables({ data, rowOf = () => ({}) }) {
  const [vessels, pairs] = [vesselRows(data), pairRows(data)];
  return (
    <>
      {vessels.length > 0 && <Table caption="Vessels that were followed" heads={VESSEL_HEADS} rows={vessels.map((row) => ({ ...row, ...rowOf(row) }))} />}
      {pairs.length > 0 && <Table caption="Left beside right" heads={PAIR_HEADS} rows={pairs} className="mt-4" />}
      <Table caption="Blood and large vessels" heads={['Measure', 'Value', 'Error from']} rows={bloodRows(data).map(({ name, value, from }) => ({ id: name, cells: [name, value, from] }))} className="mt-4" />
    </>
  );
}

/** The vessels of one date: whether there is contrast agent, the places to look at, the diameter along one vessel, and what was not followed. */
export default function VesselsView({ station, series, data }) {
  const { systems, main, goTo } = station;
  const segments = segmentsOf(data);
  const [chosen, setChosen] = useState(segments[0]?.id);
  const segment = segments.find(({ id }) => id === chosen);
  const pick = (voxel) => goTo(series.key, voxel);
  const open = (id) => {
    const { stations } = segments.find((item) => item.id === id);
    setChosen(id);
    pick(stations[Math.floor(stations.length / 2)].centre.voxel);
  };
  return (
    <div className="space-y-4">
      <div className={`border-l-2 pl-3 text-sm ${data.treeAvailable ? 'border-line' : 'border-info'}`}>{[...contrastTexts(data), ...coverageTexts(data)].map((text) => <p key={text}>{text}</p>)}</div>
      <div className="grid gap-x-6 gap-y-4 xl:grid-cols-[minmax(16rem,1fr)_2fr_minmax(16rem,1fr)]">
        <div className="space-y-3">
          <Reviews station={station} reviews={systems.reviewsOf('vessels', series)} title="Places to review" none="No place is suggested." />
          <PlaceList title="Parts that could not be measured" places={unresolvedPlaces(data)} onPick={pick} />
          <PlaceList title="Deposits of calcium" places={calciumPlaces(data)} onPick={pick} />
        </div>
        <section aria-label="Measurements of the blood vessels" className="min-w-0 space-y-3 overflow-x-auto">
          {segment && main.volume && (
            <>
              <label className="flex flex-wrap items-center gap-2 text-sm">
                Vessel in the chart{' '}
                <select value={chosen} onChange={(event) => open(event.target.value)} className={`${field} min-h-7! w-auto!`}>{segments.map(({ id, title }) => <option key={id} value={id}>{title}</option>)}</select>
              </label>
              <LineChart key={chosen} title="Diameter along the vessel, mm" note="Shaded: measurement error. Dotted: not measured clearly. Yellow: the smallest diameter this scan can measure." start="Beginning" {...vesselChart(data, segment)}
                at={nearestStation(segment.stations, main.voxel, main.volume.spacing).distanceMm} onPick={(index) => pick(segment.stations[index].centre.voxel)} textOf={(index) => vesselStationText(segment.stations[index])} />
              <div className="text-xs text-ink-soft">{segmentTexts(segment).map((text) => <p key={text}>{text}</p>)}</div>
            </>
          )}
          <VesselTables data={data} rowOf={({ segment: id }) => (segments.some((item) => item.id === id) ? { isCurrent: id === chosen, onPick: () => open(id) } : {})} />
          <Legend lines={Object.values(VESSEL_LOOKS)} />
        </section>
        <section aria-label="What was looked at" className="space-y-0.5 text-xs text-ink-soft">
          <h3 className="text-sm font-semibold text-ink">What limits the result</h3>
          {vesselNotes(data).map((note) => <p key={note}>{note}</p>)}
        </section>
      </div>
    </div>
  );
}
