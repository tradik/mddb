import { ScanSearch } from 'lucide-react';
import { densitiesOf, isLiver } from '../lib/liver-density';
import ErrorNote from '../ui/ErrorNote';
import { button, icon } from '../ui/styles';
import DensityDates from './DensityDates';

/** Below the images of the liver: its density on every date, measured once somebody asks for it. */
export default function LiverDates({ station }) {
  const { overTime: { label, dates }, review, canReview } = station;
  if (!isLiver(label) || !canReview) return null;
  const own = review.results.filter(({ mask }) => isLiver(mask.label));
  const density = densitiesOf(own).at(-1);
  const newest = dates.findLast(({ mask }) => mask);
  const isMeasured = own.some(({ answer }) => answer);
  if (!density && (isMeasured || !newest)) return null;
  return (
    <div className="max-h-48 shrink-0 overflow-y-auto border-t border-line bg-panel px-3 py-2 text-sm">
      {density ? <DensityDates density={density} /> : (
        <>
          <button type="button" className={button} disabled={Boolean(review.at)} onClick={() => void review.analyse([newest])}><ScanSearch {...icon} /> {review.at ? 'Measuring the density…' : 'Measure the density on every date'}</button>
          <ErrorNote error={own[0]?.error} />
        </>
      )}
    </div>
  );
}
