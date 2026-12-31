import { pancreasFacts } from '../lib/pancreas';
import Facts from '../ui/Facts';

/** The thickness and the density of the pancreas on one date, with what the scan cannot show. */
export default function PancreasDensity({ series: { studyDate }, density }) {
  return (
    <section aria-label={`Pancreas, ${studyDate}`} className="mt-3 space-y-2 border-t border-line pt-2 text-xs">
      <h4 className="flex justify-between gap-2 text-sm font-medium"><span>Pancreas</span><span className="font-mono text-xs text-ink-soft">{studyDate}</span></h4>
      <Facts facts={pancreasFacts(density)} />
      {density.caveats.map((caveat) => <p key={caveat} className="text-ink-soft">{caveat}</p>)}
    </section>
  );
}
