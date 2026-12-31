import { ZONE_NOTE, aortaSummary, diameterChart, nearestStation, stationFacts, stationPlace } from '../lib/aorta';
import { measured } from '../lib/measurement-error';
import { confidenceText, systemOf } from '../lib/systems';
import Facts from '../ui/Facts';
import CrossSection from './CrossSection';
import LineChart from './LineChart';
import Reviews from './Reviews';

/** The aorta of one date: the places to look at, the diameter along it, the cross-section at the crosshair and the vessel as a whole. */
export default function AortaView({ station, series, data }) {
  const { systems, main, goTo, collection } = station;
  const { stations } = data;
  const current = nearestStation(stations, main.voxel, main.volume?.spacing);
  const { points, bands, limits } = diameterChart(data);
  const textOf = (index) => {
    const { distanceMm, maxMm, diameterUncertainty, boundaryClear, ...place } = stations[index];
    return `${Math.round(distanceMm)} mm along the vessel, ${stationPlace(place)}: ${measured(maxMm, 'mm', diameterUncertainty)}${boundaryClear ? '' : ', edge not clear'}`;
  };
  return (
    <div className="grid gap-x-6 gap-y-4 xl:grid-cols-[minmax(16rem,1fr)_2fr_minmax(16rem,1fr)]">
      <Reviews station={station} reviews={systems.reviewsOf('aorta', series)} title="Places to review" none="No place reaches a limit." />
      <section aria-label="Measurements of the aorta" className="min-w-0 space-y-3">
        <LineChart title="Largest diameter along the vessel, mm" note="Shaded: measurement error. Dotted: the edge does not show clearly. Yellow: limit from which a place is listed for review."
          lines={[{ name: 'Diameter', color: systemOf('aorta').color, points }]} bands={bands} limits={limits} at={current.distanceMm} onPick={(index) => goTo(series.key, stations[index].centre.voxel)} textOf={textOf} />
        <Facts facts={aortaSummary(data)} />
        <div className="text-xs text-ink-soft">{[...(data.zonesCertain ? [] : [ZONE_NOTE]), ...data.warnings, confidenceText(data.confidence)].map((text) => <p key={text}>{text}</p>)}</div>
      </section>
      <section aria-label="Cross-section" className="text-xs">
        <h3 className="text-sm font-semibold">Cross-section nearest the crosshair</h3>
        {main.volume && <CrossSection key={`${series.key} ${current.index}`} collection={collection} series={series} volume={main.volume} section={current} />}
        {stationFacts(current).map((fact) => <p key={fact}>{fact}</p>)}
      </section>
    </div>
  );
}
