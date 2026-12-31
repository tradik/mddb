import { maskFacts } from '../lib/dicom-masks';

/** A mask by the label its user gave it, with its numbers and any `caveats` of the server. */
export default function ImagingMaskFacts({ mask }) {
  return (
    <div className="min-w-0">
      <p className="break-words text-sm font-medium text-fg">{mask.label}</p>
      <ul className="mt-1 flex flex-wrap gap-x-4 gap-y-1 text-xs text-fg-subtle">
        {maskFacts(mask).map((fact) => <li key={fact}>{fact}</li>)}
      </ul>
      {mask.stale && <p className="mt-1 text-sm text-warning-strong">Out of date: the series changed after this mask was made. Delete it and make it again.</p>}
      {mask.caveats?.length > 0 && (
        <ul className="mt-1 list-disc pl-5 text-sm text-fg-muted">
          {mask.caveats.map((caveat) => <li key={caveat}>{caveat}</li>)}
        </ul>
      )}
    </div>
  );
}
