import { useEffect, useRef } from 'react';
import { CalendarRange } from 'lucide-react';
import { button, icon } from '../ui/styles';

/** The menu of a right click on an image, at that point of the pane. Escape and Tab close it and give the focus to `openerRef`. */
export default function PlaceMenu({ at: { x, y }, openerRef, onShow, onClose }) {
  const ref = useRef(null);
  useEffect(() => ref.current.focus(), []);
  const onKeyDown = (event) => {
    if (event.key !== 'Escape' && event.key !== 'Tab') return;
    event.preventDefault();
    event.stopPropagation();
    openerRef.current.focus(); // the menu closes as it loses the focus
  };
  return (
    <div role="menu" aria-label="This place" data-own-keys className="absolute z-30" style={{ left: `min(${x}px, 100% - 17rem)`, top: `min(${y}px, 100% - 3rem)` }}>
      <button ref={ref} type="button" role="menuitem" onKeyDown={onKeyDown} onBlur={onClose} className={`${button} shadow-lg`} onClick={onShow}><CalendarRange {...icon} /> Show this place on all dates</button>
    </div>
  );
}
