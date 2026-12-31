import { useEffect, useId, useRef } from 'react';

/** A modal window. Escape calls `onClose`, and the focus goes back to where it was. */
export default function Dialog({ title, role, className = 'w-[min(34rem,92vw)]', onClose, children }) {
  const id = useId();
  const ref = useRef(null);
  useEffect(() => {
    const dialog = ref.current;
    dialog.showModal();
    return () => dialog.close();
  }, []);
  const onCancel = (event) => {
    event.preventDefault(); // the owner takes the dialog away
    onClose();
  };
  return (
    <dialog ref={ref} role={role} aria-labelledby={id} onCancel={onCancel}
      className={`m-auto max-h-[85vh] ${className} overflow-y-auto rounded border border-edge bg-panel p-5 text-ink backdrop:bg-black/70`}>
      <h2 id={id} className="mb-3 text-lg font-semibold">{title}</h2>
      {children}
    </dialog>
  );
}
