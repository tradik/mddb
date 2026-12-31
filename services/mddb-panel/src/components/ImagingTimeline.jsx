import { isUsable, mainSeries, seriesFacts, seriesLabel } from '../lib/dicom-format';
import { cardClass, secondaryButton } from './training-styles';

function SeriesRow({ series, studyDate, onShow }) {
  const dated = { ...series, studyDate };
  const { length } = series.findings;
  return (
    <li className="flex flex-wrap items-start justify-between gap-3 py-3">
      <div className="min-w-0 flex-1">
        <p className="text-sm font-medium text-fg">{seriesLabel(series)}</p>
        {series.description && <p className="text-sm text-fg-soft">{series.description}</p>}
        <ul className="mt-1 flex flex-wrap gap-x-4 gap-y-1 text-xs text-fg-subtle">
          {seriesFacts(series).map((fact) => <li key={fact}>{fact}</li>)}
          {length > 0 && <li>{length === 1 ? '1 finding' : `${length} findings`}</li>}
        </ul>
      </div>
      {isUsable(series) && (
        <button type="button" className={secondaryButton} onClick={() => onShow(series)} aria-label={`Open in viewer: ${seriesLabel(dated)}`}>
          Open in viewer
        </button>
      )}
    </li>
  );
}

/** The studies of a subject by date, each with its series and their state; both open in the viewer. */
export default function ImagingTimeline({ timeline, onShow }) {
  const { subjectId, studies, total, truncated } = timeline;
  return (
    <section className={cardClass} aria-labelledby="imaging-timeline-title">
      <h3 id="imaging-timeline-title" className="break-words text-lg font-semibold text-fg">Studies of {subjectId}</h3>
      {truncated && <p className="text-sm text-warning-strong">The newest {studies.length} of {total} studies are shown.</p>}
      <ol className="mt-2 space-y-4">
        {studies.map((study) => (
          <li key={study.key} className="border-l-2 border-accent pl-4">
            <h4 className="text-base font-semibold text-fg">
              <time dateTime={study.studyDate}>{study.studyDate}</time>
              <span className="ml-2 text-sm font-normal text-fg-muted">{[study.modality, study.bodyPart].filter(Boolean).join(' · ')}</span>
            </h4>
            {mainSeries(study.series) && (
              <button type="button" className={`${secondaryButton} mt-1`} onClick={() => onShow(mainSeries(study.series))} aria-label={`Open study ${study.studyDate} in viewer`}>
                Open study in viewer
              </button>
            )}
            {study.description && <p className="text-sm text-fg-soft">{study.description}</p>}
            {study.series.length === 0 ? <p className="py-2 text-sm text-fg-subtle">No series stored.</p> : (
              <ul className="divide-y divide-line">
                {study.series.map((series) => <SeriesRow key={series.key} series={series} studyDate={study.studyDate} onShow={onShow} />)}
              </ul>
            )}
          </li>
        ))}
      </ol>
    </section>
  );
}
