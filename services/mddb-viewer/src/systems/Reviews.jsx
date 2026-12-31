import { CalendarRange } from 'lucide-react';
import { decisionText } from '../lib/areas';
import Decision from '../station/Decision';
import ErrorRows from '../ui/ErrorRows';
import { button, icon } from '../ui/styles';

/** The places of a system to look at, each with what was compared; choosing one moves all images there. */
export default function Reviews({ station, reviews, title, none }) {
  const { systems, seriesList, timeMode } = station;
  return (
    <section aria-label={title}>
      <h3 className="font-semibold">{title}</h3>
      {reviews.length === 0 && <p className="text-sm">{none} That does not mean that nothing is there.</p>}
      <ol className="divide-y divide-line text-xs">
        {reviews.map((review, at) => {
          const isSelected = systems.selected?.id === review.id;
          const series = seriesList.find(({ key }) => key === review.seriesKey);
          const stored = series.findings.find(({ key }) => key === review.findingKey);
          return (
            <li key={review.id} className={`py-2 ${isSelected ? 'border-l-2 border-l-mark pl-2' : ''}`}>
              <button type="button" aria-pressed={isSelected} onClick={() => systems.select(review)} className="w-full text-left hover:text-mark focus-visible:outline-2 focus-visible:outline-mark">
                <span className="block text-sm font-medium">{at + 1}. {review.name}, {review.label}</span>
                {review.facts.map((fact) => <span key={fact} className="block text-ink-soft">{fact}</span>)}
                {stored && <span className="font-medium text-info">{decisionText(review, stored.reviewStatus)}, by a clinician</span>}
              </button>
              {isSelected && (
                <div className="mt-2 space-y-2">
                  {timeMode.isPossible && <button type="button" className={button} onClick={() => station.showPlace({ series, voxel: review.centre })}><CalendarRange {...icon} /> The same place on every date</button>}
                  <ErrorRows uncertainty={review.uncertainty} />
                  <Decision station={station} area={review} stored={stored} />
                </div>
              )}
            </li>
          );
        })}
      </ol>
    </section>
  );
}
