import { LoaderCircle, Send, X } from 'lucide-react';
import { canSegment, seriesName } from '@panel/lib/dicom-format';
import { modelName, structureText } from '../lib/outlines';
import { isAtWork, isRunning, jobText, seriesText, shareOf } from '../lib/segmenter-job';
import { studyOfSeries } from '../lib/worklist';
import ErrorNote from '../ui/ErrorNote';
import { button, icon } from '../ui/styles';

const isSendable = (series) => canSegment(series) && series.sliceCount > 1;

/** One series of a job: how far it is, and what was not stored and why. */
function JobSeries({ item, series }) {
  const name = series ? `${seriesName(series)}, ${series.studyDate}` : 'A series';
  return (
    <li className="space-y-1">
      <p><span className="font-medium">{name}</span>: {seriesText(item)}</p>
      {isAtWork(item) && <progress aria-label={`Progress of ${name}`} value={shareOf(item)} max={1} className="h-1.5 w-full accent-mark" />}
      {item.message && <p className="text-warn">{item.message}</p>}
      {item.notStored.length > 0 && <ul className="list-disc pl-4 text-ink-soft">{item.notStored.map((left) => <li key={`${left.name} ${left.reason}`}>{structureText(left)}: {left.message}</li>)}</ul>}
    </li>
  );
}

function Job({ segmenter: { job, isCancelling, cancel, dismiss }, seriesList, readOnly }) {
  const running = isRunning(job);
  return (
    <div className="space-y-2 rounded-sm border border-line p-2">
      <p role="status" className="flex items-center gap-2 text-sm">
        {running && <LoaderCircle {...icon} className="h-4 w-4 shrink-0 animate-spin text-mark motion-reduce:animate-none" />}{isCancelling ? 'Cancelling…' : `${jobText(job)}.`}
      </p>
      <ul className="space-y-2">{job.series.map((item) => <JobSeries key={item.key} item={item} series={seriesList.find(({ key }) => key === item.key)} />)}</ul>
      {running && <p className="text-ink-soft">You can go on working or leave: the job runs on the server.</p>}
      {running && !readOnly && <button type="button" className={button} disabled={isCancelling} onClick={cancel}><X {...icon} /> Cancel the job</button>}
      {!running && <button type="button" className={button} onClick={dismiss}>Close</button>}
    </div>
  );
}

/** What the model can outline, and what the operator does not want stored. */
function Structures({ structures }) {
  if (structures.length === 0) return null;
  return (
    <details>
      <summary className="cursor-pointer text-ink-soft focus-visible:outline-2 focus-visible:outline-mark">What it outlines ({structures.length})</summary>
      <ul className="mt-1 list-disc pl-4">{structures.map((structure) => <li key={structure.name} className="first-letter:uppercase">{structureText(structure)}{!structure.stored && <span className="text-ink-soft">, not stored on this server</span>}</li>)}</ul>
    </details>
  );
}

/**
 * The segmentation model of the operator: which it is, sending the open series
 * or its study to it, and the job. What it outlines are candidates, like the
 * outlines of the server. Nothing of this is there where no model is connected.
 */
export default function SegmenterSection({ station }) {
  const { segmenter, main: { series }, studies, seriesList, readOnly } = station;
  if (!segmenter.isOn) return null;
  const { status, statusError, load, job, isStarting, startError, start, followError, follow, isHeldBack, confirm } = segmenter;
  const study = studyOfSeries(studies, series.key);
  const sendable = seriesList.filter(({ key }) => study.series.some((item) => item.key === key)).filter(isSendable);
  const isPossible = isSendable(series);
  const isBlocked = isStarting || isRunning(job);
  return (
    <section aria-labelledby="segmenter-title" className="mx-2 mt-3 space-y-2 border-t border-line pt-3 text-xs">
      <h3 id="segmenter-title" className="text-sm font-semibold">Segmentation model</h3>
      <ErrorNote error={statusError} onRetry={() => void load()} />
      {status?.model && <p>{modelName(status.model)}{!status.ready && <span className="text-ink-soft">, busy or still starting</span>}</p>}
      {status?.problem && <p className="text-warn">The model does not answer as expected: {status.problem}.</p>}
      <p className="text-ink-soft">When it runs, the pixel data of the series leave this server and go to the service that its operator set up. Patient ID, name and dates are not sent.</p>
      {isPossible && !readOnly && (
        <div className="flex flex-wrap gap-2">
          <button type="button" className={button} disabled={isBlocked} onClick={() => start({ key: series.key })}><Send {...icon} /> Outline this series</button>
          {sendable.length > 1 && <button type="button" className={button} disabled={isBlocked} onClick={() => start({ study: study.key })}><Send {...icon} /> Outline the whole study</button>}
        </div>
      )}
      {isPossible && readOnly && <p className="text-ink-soft">A user with write access to this collection can run it.</p>}
      <ErrorNote error={startError} />
      {startError?.body?.messages?.length > 0 && <ul className="list-disc pl-4">{startError.body.messages.map((message) => <li key={message}>{message}</li>)}</ul>}
      {isHeldBack && <button type="button" className={button} onClick={confirm}><Send {...icon} /> Send it all the same</button>}
      {job && <Job segmenter={segmenter} seriesList={seriesList} readOnly={readOnly} />}
      <ErrorNote error={followError} onRetry={follow} />
      {status && <Structures structures={status.structures} />}
      <p className="text-ink-soft">Its outlines are candidates to check, and no diagnosis.</p>
    </section>
  );
}
