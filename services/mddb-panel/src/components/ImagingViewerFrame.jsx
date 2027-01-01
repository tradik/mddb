import { useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { Maximize, Minimize, X } from 'lucide-react';
import { secondaryButton } from './training-styles';

/** Makes the rest of the panel unreachable while the viewer covers it, and gives the focus back. */
function useCover(titleRef) {
  useEffect(() => {
    const root = document.getElementById('root');
    const opener = document.activeElement;
    root?.setAttribute('inert', '');
    titleRef.current.focus();
    return () => {
      root?.removeAttribute('inert');
      opener.focus();
    };
  }, [titleRef]);
}

/** Whether `ref` fills the screen, and the switch; null where a browser cannot do it. */
function useFullScreen(ref) {
  const [isFull, setIsFull] = useState(false);
  useEffect(() => {
    const update = () => setIsFull(document.fullscreenElement !== null);
    document.addEventListener('fullscreenchange', update);
    return () => document.removeEventListener('fullscreenchange', update);
  }, []);
  const toggle = () => {
    if (isFull) void document.exitFullscreen();
    else void ref.current.requestFullscreen();
  };
  return { isFull, toggle: document.fullscreenEnabled ? toggle : null };
}

/** The window of the viewer: it covers the panel, and the whole screen on request. */
export default function ImagingViewerFrame({ title, onClose, children }) {
  const ref = useRef(null);
  const titleRef = useRef(null);
  useCover(titleRef);
  const { isFull, toggle } = useFullScreen(ref);
  const Icon = isFull ? Minimize : Maximize;
  return createPortal(
    <dialog open aria-modal="true" aria-label={title} className="fixed inset-0 z-50 h-auto w-auto">
      {/* A browser refuses to show a <dialog> itself on the full screen. */}
      <div ref={ref} className="flex h-full flex-col bg-surface-muted text-fg">
        <header className="flex items-center gap-3 border-b border-line bg-surface px-3 py-1.5">
          <h2 ref={titleRef} tabIndex={-1} className="min-w-0 flex-1 truncate text-base font-semibold focus:outline-none">{title}</h2>
          {toggle && (
            <button type="button" aria-pressed={isFull} onClick={toggle} className={secondaryButton}><Icon className="h-4 w-4" aria-hidden="true" /> Full screen</button>
          )}
          <button type="button" onClick={onClose} className={secondaryButton}><X className="h-4 w-4" aria-hidden="true" /> Close viewer</button>
        </header>
        {children}
      </div>
    </dialog>,
    document.body,
  );
}
