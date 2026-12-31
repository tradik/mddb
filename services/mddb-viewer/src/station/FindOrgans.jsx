import { LoaderCircle, X } from 'lucide-react';
import ErrorNote from '../ui/ErrorNote';
import { button, icon } from '../ui/styles';

/** The search for everything the server can find: that it runs, why it failed, and what its answer leaves open. */
export default function FindOrgans({ finder, isFinding, answer }) {
  return (
    <div className="space-y-2 px-2 pt-2 text-xs">
      {isFinding && (
        <div role="status" className="flex flex-wrap items-center gap-2 text-sm">
          <LoaderCircle {...icon} className="h-4 w-4 animate-spin text-mark motion-reduce:animate-none" />
          <span className="flex-1">Looking for the organs. This can take a few minutes.</span>
          <button type="button" className={button} onClick={finder.cancel}><X {...icon} /> Stop the search</button>
        </div>
      )}
      <ErrorNote error={finder.error} />
      {answer && (
        <>
          {answer.caveats.map((caveat) => <p key={caveat} className="text-ink-soft">{caveat}</p>)}
          {answer.notLocated.length > 0 && (
            <details>
              <summary className="cursor-pointer text-ink-soft focus-visible:outline-2 focus-visible:outline-mark">Not looked for ({answer.notLocated.length})</summary>
              <ul className="mt-1 list-disc space-y-0.5 pl-4">{answer.notLocated.map(({ structure, reason }) => <li key={structure}><span className="inline-block first-letter:uppercase">{structure}</span>: {reason}</li>)}</ul>
            </details>
          )}
        </>
      )}
    </div>
  );
}
