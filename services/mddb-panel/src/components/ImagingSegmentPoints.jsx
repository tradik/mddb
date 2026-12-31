import { useRef } from 'react';
import { pointLabel } from '../lib/dicom-segment';
import { labelClass, secondaryButton } from './training-styles';

/** The points set so far, numbered as on the image. */
export default function ImagingSegmentPoints({ points, onRemove }) {
  const titleRef = useRef(null);
  const remove = (point) => {
    onRemove(point);
    titleRef.current.focus(); // the button goes with its point
  };
  return (
    <div>
      <p ref={titleRef} tabIndex={-1} className={labelClass}>Points</p>
      {points.length === 0 && <p className="text-sm text-fg-subtle">Set at least one point inside the structure.</p>}
      <ol className="space-y-1">
        {points.map((point, i) => (
          <li key={pointLabel(point)} className="flex flex-wrap items-center gap-3 text-sm text-fg">
            <span>{i + 1}. {pointLabel(point)}</span>
            <button type="button" className={secondaryButton} onClick={() => remove(point)} aria-label={`Remove point ${i + 1}`}>Remove</button>
          </li>
        ))}
      </ol>
    </div>
  );
}
