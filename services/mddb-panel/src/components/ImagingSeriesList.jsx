import { isUsable, seriesLabel, unusableReason } from '../lib/dicom-format';
import { pressedClass, secondaryButton } from './training-styles';

/** What tells a series from the others of its study: its description, or its properties. */
const rowLabel = ({ description, modality, bodyPart, sliceCount, kernel }) => description || seriesLabel({ modality, bodyPart, sliceCount, kernel });

function SeriesRow({ series, isMain, isBeside, onOpen, onBeside }) {
  const label = rowLabel(series);
  const reason = isUsable(series) ? null : unusableReason(series);
  const slices = series.sliceCount === 1 ? '1 image' : `${series.sliceCount} slices`;
  return (
    <li className="space-y-1">
      <button type="button" aria-pressed={isMain} disabled={reason !== null} onClick={onOpen}
        aria-label={[`Open ${label}, ${series.studyDate}`, series.description && slices, reason].filter(Boolean).join(', ')}
        className={`${secondaryButton} ${pressedClass} w-full flex-col items-start! gap-0! text-left disabled:opacity-100 disabled:border-dashed`}>
        <span className="break-words">{label}</span>
        <span className="text-xs font-normal text-fg-subtle">{[series.description && slices, reason].filter(Boolean).join(' · ')}</span>
      </button>
      {!reason && !isMain && (
        <button type="button" aria-pressed={isBeside} onClick={onBeside} aria-label={`Side by side: ${label}, ${series.studyDate}`}
          className={`${secondaryButton} ${pressedClass} px-2! py-0.5! text-xs!`}>
          Side by side
        </button>
      )}
    </li>
  );
}

/** Every series of the subject by study date: one is open, another can stand beside it. */
export default function ImagingSeriesList({ studies, seriesList, sides, onOpen, onBeside }) {
  const byKey = new Map(seriesList.map((series) => [series.key, series]));
  const [main, beside] = sides.map(({ series }) => series.key);
  return (
    <nav aria-label="Series" className="space-y-4">
      {studies.map((study) => (
        <section key={study.key} aria-label={`Study of ${study.studyDate}`}>
          <h3 className="mb-1 text-sm font-semibold text-fg">
            <time dateTime={study.studyDate}>{study.studyDate}</time> <span className="font-normal text-fg-muted">{study.bodyPart}</span>
          </h3>
          <ul className="space-y-2">
            {study.series.map(({ key }) => (
              <SeriesRow key={key} series={byKey.get(key)} isMain={key === main} isBeside={key === beside} onOpen={() => onOpen(key)} onBeside={() => onBeside(key)} />
            ))}
          </ul>
        </section>
      ))}
    </nav>
  );
}
