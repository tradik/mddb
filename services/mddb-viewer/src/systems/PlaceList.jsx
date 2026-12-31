/** Places that are information and no suggestions, folded away; a press on one moves all images there. */
export default function PlaceList({ title, places, onPick }) {
  if (places.length === 0) return null;
  return (
    <details className="text-xs">
      <summary className="cursor-pointer font-medium focus-visible:outline-2 focus-visible:outline-mark">{title} ({places.length})</summary>
      <p className="mt-1 text-ink-soft">For information. These are no suggestions.</p>
      <ul className="mt-1 space-y-0.5">{places.map(({ text, voxel }, at) => <li key={`${at} ${text}`}><button type="button" onClick={() => onPick(voxel)} className="text-left underline decoration-edge underline-offset-2 hover:text-mark focus-visible:outline-2 focus-visible:outline-mark">{text}</button></li>)}</ul>
    </details>
  );
}
