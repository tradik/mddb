import { Eye, Hourglass, TriangleAlert } from 'lucide-react';

const small = { className: 'h-3.5 w-3.5 shrink-0', 'aria-hidden': true };

/** The line under the images: what to know about them and about the account. */
export default function StatusBar({ isPaused, notes, readOnly }) {
  return (
    <footer className="flex flex-wrap items-center gap-x-5 gap-y-0.5 border-t border-line bg-panel px-3 py-1 text-xs text-ink-soft">
      <span role="status" className="empty:hidden">
        {isPaused && <span className="flex items-center gap-1.5 text-warn"><Hourglass {...small} /> The server is busy. The images follow in a moment.</span>}
      </span>
      {notes.map((note) => <span key={note} className="flex items-center gap-1.5 text-warn"><TriangleAlert {...small} /> {note}</span>)}
      {readOnly && <span className="flex items-center gap-1.5"><Eye {...small} /> Your account can read this collection but not change it.</span>}
      <span className="ml-auto">Marked areas are suggestions for a clinician’s assessment.</span>
    </footer>
  );
}
