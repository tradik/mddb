import { useEffect, useRef } from 'react';
import { CalendarRange } from 'lucide-react';
import { button, icon } from '../ui/styles';

/** The menu of a right click on an image, at that point of the pane. */
export default function PlaceMenu({ at: { x, y }, onShow, onClose }) {
  const ref = useRef(null);
  useEffect(() => ref.current.focus(), []);
  const onKeyDown = (event) => {
    if (event.key !== 'Escape' && event.key !== 'Tab') return;
    event.preventDefault();
    event.stopPropagation();
    onClose();
  };
  return (
    <div role="menu" aria-label="This place" data-own-keys onKeyDown={onKeyDown} onBlur={onClose} className="absolute z-30" style={{ left: `min(${x}px, 100% - 17rem)`, top: `min(${y}px, 100% - 3rem)` }}>
      <button ref={ref} type="button" role="menuitem" className={`${button} shadow-lg`} onClick={onShow}><CalendarRange {...icon} /> Show this place on all dates</button>
    </div>
  );
}
