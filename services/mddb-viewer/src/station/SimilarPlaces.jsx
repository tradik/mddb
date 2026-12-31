import { LoaderCircle, ScanSearch } from 'lucide-react';
import { isUnusual, matchId, matchText } from '../lib/novelty';
import ErrorNote from '../ui/ErrorNote';
import { button, icon } from '../ui/styles';

/** Places of a comparison, each with a button that opens it next to the area. Those of other patients are only named. */
function Places({ title, places, area, station }) {
  const { seriesList, showBeside } = station;
  return (
    <section aria-label={title}>
      <h5 className="font-medium">{title}</h5>
      <ul className="mt-1 space-y-1">
        {places.map((place) => (
          <li key={matchId(place)} className="flex items-center justify-between gap-2">
            <span className="text-ink-soft">{matchText(place)}</span>
            {seriesList.some(({ key }) => key === place.seriesKey) && <button type="button" className={`${button} shrink-0`} onClick={() => showBeside(area, place)}>{place.seriesKey === area.seriesKey ? 'Go there' : 'Side by side'}</button>}
          </li>
        ))}
      </ul>
    </section>
  );
}

/** What an area was compared with, and the search for places that look like it. */
export default function SimilarPlaces({ station, area }) {
  const { similar, findSimilar } = station.review;
  const isAsked = similar.id === area.id;
  return (
    <div className="space-y-2">
      {isUnusual(area) && area.evidence.length > 0 && <Places title="Closest matches, still unlike it" places={area.evidence} area={area} station={station} />}
      <button type="button" className={button} disabled={similar.busy} onClick={() => findSimilar(area)}>
        {similar.busy && isAsked ? <LoaderCircle {...icon} className="h-4 w-4 animate-spin motion-reduce:animate-none" /> : <ScanSearch {...icon} />} Find similar places
      </button>
      {isAsked && <ErrorNote error={similar.error} />}
      {isAsked && similar.places?.length === 0 && <p className="text-ink-soft">No other place was found.</p>}
      {isAsked && similar.places?.length > 0 && <Places title="Similar places" places={similar.places} area={area} station={station} />}
    </div>
  );
}
