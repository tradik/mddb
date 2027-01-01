import { useLayoutEffect } from 'react';

/**
 * Shows the `<dialog>` of `ref` as a modal window while its component is on
 * the page, and returns its `onCancel`: Escape calls `onClose`, and the owner
 * takes the dialog away. The focus then goes back to where it was.
 */
export function useModal(ref, onClose) {
  // A layout effect: its clean-up runs while the dialog is still in the page. Closed later, it does not give the focus back.
  useLayoutEffect(() => {
    const dialog = ref.current;
    dialog.showModal();
    return () => dialog.close();
  }, [ref]);
  return (event) => {
    event.preventDefault();
    event.stopPropagation(); // React passes it on to a dialog around this one, which stays open
    onClose();
  };
}
