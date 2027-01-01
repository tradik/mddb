import { useEffect, useRef } from 'react';

const SCROLL_KEYS = new Set(['ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown', 'PageUp', 'PageDown', 'Home', 'End']);

/** Whether an element takes the key itself: a text field any, a slider or the panels the arrows. */
function isTaken(target, key) {
  if (target.closest('select, textarea, input:not([type=range], [type=checkbox], [type=radio], [type=color])')) return true;
  if (key === 'Enter') return Boolean(target.closest('button, a, input, summary'));
  return SCROLL_KEYS.has(key) && Boolean(target.closest('input, [data-own-keys]'));
}

/**
 * Calls `actionOf(event)` for a key pressed anywhere in the station and runs
 * the function it returns. A key belongs to the page only: not to a field, an
 * open dialog or the browser.
 */
export function useShortcuts(actionOf) {
  const latest = useRef(actionOf);
  useEffect(() => {
    latest.current = actionOf;
  });
  useEffect(() => {
    const onKeyDown = (event) => {
      if (event.ctrlKey || event.metaKey || event.altKey || event.defaultPrevented) return;
      if (document.querySelector('dialog[open]') || isTaken(event.target, event.key)) return;
      const action = latest.current(event);
      if (!action) return;
      event.preventDefault();
      action();
    };
    document.addEventListener('keydown', onKeyDown);
    return () => document.removeEventListener('keydown', onKeyDown);
  }, []);
}
