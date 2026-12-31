import { useState } from 'react';
import { BOWEL_CLASSES, CONTENT_HEADS, SEGMENT_HEADS, bowelNotes, calibreChart, contentRows, coverageTexts, gravityOf, nearestSection, neutralPlaces, segmentRows, stationText } from '../lib/bowel';
import Table from '../ui/Table';
import { Legend } from './DateChart';
import LineChart from './LineChart';
import PlaceList from './PlaceList';
import Reviews from './Reviews';

const LENGTH = 16;

/** The direction fluid collects in, seen from the feet: the front of the patient is up and the left side is on the right. */
function Gravity({ data }) {
  const { x, y, text } = gravityOf(data);
  return (
    <div className="flex items-center gap-3">
      <svg viewBox="-24 -24 48 48" className="h-12 w-12 shrink-0" role="img" aria-label="Direction in which fluid collects, the front of the patient is up">
        <circle r="22" className="fill-none stroke-edge" />
        <g transform={`rotate(${(Math.atan2(y, x) * 180) / Math.PI})`} className="fill-none stroke-ink" strokeWidth="2.5"><path d={`M${-LENGTH} 0H${LENGTH}M${LENGTH - 7} -6L${LENGTH} 0L${LENGTH - 7} 6`} /></g>
      </svg>
      <p>{text}</p>
    </div>
  );
}

/** What the bowel holds and the parts that were followed; `rowOf` may add what a press on a part does. */
export const BowelTables = ({ data, rowOf = () => ({}) }) => (
  <>
    <Table caption="What the bowel holds" heads={CONTENT_HEADS} rows={contentRows(data)} />
    {data.segments.length > 0 && <Table caption="Parts that could be followed" heads={SEGMENT_HEADS} rows={segmentRows(data).map((row) => ({ ...row, ...rowOf(row) }))} className="mt-4" />}
  </>
);

/** The bowel of one date: how much of it was followed, the places to look at, its parts and the calibre along one of them. */
export default function BowelView({ station, series, data }) {
  const { systems, main, goTo } = station;
  const [chosen, setChosen] = useState(data.segments[0]?.id);
  const segment = data.segments.find(({ id }) => id === chosen);
  const pick = (voxel) => goTo(series.key, voxel);
  const open = (id) => {
    setChosen(id);
    pick(data.segments.find((item) => item.id === id).centre.voxel);
  };
  return (
    <div className="space-y-4">
      <div className="text-sm">{coverageTexts(data).map((text) => <p key={text}>{text}</p>)}</div>
      <div className="grid gap-x-6 gap-y-4 xl:grid-cols-[minmax(16rem,1fr)_2fr_minmax(16rem,1fr)]">
        <div className="space-y-3">
          <Reviews station={station} reviews={systems.reviewsOf('bowel', series)} title="Places to review" none="No place is suggested." />
          {neutralPlaces(data).map(({ title, places }) => <PlaceList key={title} title={title} places={places} onPick={pick} />)}
        </div>
        <section aria-label="Measurements of the bowel" className="min-w-0 space-y-3 overflow-x-auto">
          {segment?.centreline.length > 1 && main.volume && (
            <LineChart title={`Calibre along part ${segment.id}, mm`} note="Shaded: measurement error. Dotted: the section does not show the whole lumen." start="Start" lines={calibreChart(segment)} at={nearestSection(segment, main.voxel, main.volume.spacing).alongMm}
              onPick={(index) => pick(segment.centreline[index].place.voxel)} textOf={(index) => stationText(segment.centreline[index])} />
          )}
          <BowelTables data={data} rowOf={({ id }) => ({ isCurrent: id === chosen, onPick: () => open(id) })} />
          <Legend lines={BOWEL_CLASSES} />
        </section>
        <section aria-label="What was looked at" className="space-y-1.5 text-xs text-ink-soft">
          <h3 className="text-sm font-semibold text-ink">What limits the result</h3>
          <Gravity data={data} />
          {bowelNotes(data).map((note) => <p key={note}>{note}</p>)}
        </section>
      </div>
    </div>
  );
}
