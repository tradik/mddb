import { useEffect, useId, useRef } from 'react';
import { createPortal } from 'react-dom';
import { Calculator, LoaderCircle, Save, X } from 'lucide-react';
import { organText } from '../lib/events';
import { outdatedText, priorsText, problemOf, storedText } from '../lib/hypotheses';
import { useHypotheses } from '../lib/use-hypotheses';
import ErrorNote from '../ui/ErrorNote';
import IconButton from '../ui/IconButton';
import { button, icon, primary } from '../ui/styles';
import Factors from './Factors';
import { Evidence, Sources } from './Grounds';
import Influences from './Influences';
import OverInput from './OverInput';
import Shares from './Shares';

function Part({ title, children }) {
  const id = useId();
  return <section aria-labelledby={id} className="border-t border-line pt-3"><h3 id={id} className="mb-2 font-semibold">{title}</h3>{children}</section>;
}

/** The inputs beside what follows from them. */
function Calculation({ hypotheses, readOnly }) {
  const { answer, inputs, isChanged, busy, change, calculate, error } = hypotheses;
  const { result, evidence, outdated = [] } = answer;
  const { status } = result;
  const isStored = Boolean(answer.stored ?? answer.key);
  const priors = priorsText(result, inputs);
  const hasProblem = Object.values(inputs).some((typed) => problemOf(typed) !== null);
  const submit = (event) => {
    event.preventDefault();
    void calculate();
  };
  if (status === 'notApplicable') {
    return (
      <div className="space-y-4">
        <div className="text-sm"><p className="font-medium text-warn">The comparison does not fit this finding.</p><ul className="list-disc pl-5">{result.reasons.map((reason) => <li key={reason}>{reason}</li>)}</ul></div>
        <Part title="What it starts from"><Evidence evidence={evidence} /></Part>
      </div>
    );
  }
  return (
    <div className="grid gap-x-8 gap-y-5 lg:grid-cols-2">
      <form onSubmit={submit} aria-label="Inputs" className="space-y-4">
        <Part title="Inputs"><Factors result={result} inputs={inputs} readOnly={readOnly} onChange={change} /></Part>
        <div className="sticky -bottom-5 space-y-2 border-t border-line bg-panel py-3">
          {priors && <p className="text-sm text-warn">{priors}</p>}
          <ErrorNote error={error} />
          <div className="flex flex-wrap items-center gap-2">
            <button type="submit" disabled={busy || hasProblem || priors !== null} className={primary}>{busy ? <LoaderCircle {...icon} className="h-4 w-4 animate-spin motion-reduce:animate-none" /> : <Calculator {...icon} />} Calculate</button>
            {!readOnly && <button type="button" disabled={busy || isChanged || isStored} className={button} onClick={() => void calculate({ store: true })}><Save {...icon} /> Store the calculation</button>}
            <span role="status" className="text-sm text-ink-soft">{isChanged && 'The inputs changed. The result is of those before.'}{!isChanged && isStored && 'Stored'}</span>
          </div>
        </div>
      </form>
      <div className={`space-y-5 ${isChanged ? 'opacity-60' : ''}`}>
        <Part title="Result">
          {outdatedText(outdated) && <p className="mb-3 text-sm text-warn">{outdatedText(outdated)}</p>}
          <p className="mb-2 text-sm text-ink-soft">{result.yearsSinceTreatment} years from the treatment to the last scan. In brackets and as a line: the lowest and highest result while every input lies anywhere in its range.</p>
          {status === 'needsInput' && <p className="mb-2 text-sm text-warn">Inputs are missing, so only ranges can be given.</p>}
          <Shares hypotheses={result.hypotheses} />
          {result.notes.map((note) => <p key={note} className="mt-2 text-sm text-ink-soft">{note}</p>)}
        </Part>
        {result.sensitivity.length > 0 && <Part title="What moves the result"><Influences key={JSON.stringify(result.sensitivity)} result={result} /></Part>}
        <Part title="The result over one input"><OverInput result={result} /></Part>
        <Part title="What it starts from"><Evidence evidence={evidence} /></Part>
        <Part title="Sources"><Sources result={result} /></Part>
        <Part title="Method"><p className="text-xs text-ink-soft">{result.method}</p></Part>
      </div>
    </div>
  );
}

/**
 * Explanations compared for the dense focus `focus`, or the stored calculation
 * `storedKey`. An account that may only read can calculate but not store.
 */
export default function HypothesesDialog({ collection, subjectId, readOnly, focus, storedKey, onClose }) {
  const id = useId();
  const ref = useRef(null);
  const hypotheses = useHypotheses({ collection, subjectId, focus, storedKey });
  const { answer, stored, isLoaded, busy, error, storedError, open } = hypotheses;
  useEffect(() => {
    const dialog = ref.current;
    dialog.showModal();
    return () => dialog.close();
  }, []);
  const onCancel = (event) => {
    event.preventDefault();
    event.stopPropagation(); // React passes it on to the sheet below, which stays open
    onClose();
  };
  const isGone = storedKey && isLoaded && !answer;
  return createPortal(
    <dialog ref={ref} aria-labelledby={id} onCancel={onCancel} className="m-auto max-h-[94vh] w-[min(84rem,96vw)] overflow-y-auto rounded border border-edge bg-panel p-5 text-ink backdrop:bg-black/70">
      <div className="sticky -top-5 z-10 -mx-5 -mt-5 mb-4 border-b border-line bg-panel px-5 pb-3 pt-4">
        <div className="flex items-start gap-2">
          <h2 id={id} className="flex-1 text-lg font-semibold">Explanations compared{answer && `, ${organText(answer.focus.organ).toLowerCase()}`}</h2>
          <IconButton icon={X} label="Close the comparison" place="end" onClick={onClose} />
        </div>
        {answer && <p className="mt-2 border-l-2 border-warn pl-3 text-sm">{answer.result.name}. {answer.result.statement}</p>}
      </div>
      {!answer && busy && <p role="status" className="flex items-center gap-2 text-sm"><LoaderCircle {...icon} className="h-4 w-4 animate-spin text-mark motion-reduce:animate-none" /> Following the finding through the scans. This can take a minute.</p>}
      {!answer && <ErrorNote error={error} />}
      {isGone && <p className="text-sm">This calculation is not stored any more.</p>}
      {answer && <Calculation hypotheses={hypotheses} readOnly={readOnly} />}
      <ErrorNote error={storedError} className="mt-4" />
      {stored.length > 0 && (
        <section aria-label="Stored calculations" className="mt-5 border-t border-line pt-3">
          <h3 className="font-semibold">Stored calculations of this patient</h3>
          <ul className="mt-1 divide-y divide-line text-sm">
            {stored.map((item) => <li key={item.key} className="flex flex-wrap items-center gap-3 py-2"><span className="flex-1">{organText(item.focus.organ)}, {storedText(item)}{item.outdated.length > 0 && <span className="block text-xs text-warn">{outdatedText(item.outdated)}</span>}</span><button type="button" aria-pressed={answer?.key === item.key} className={button} onClick={() => open(item)}>Open</button></li>)}
          </ul>
        </section>
      )}
    </dialog>,
    document.body,
  );
}
