import { pressedClass, secondaryButton } from './training-styles';

/** The buttons of one mask; a mask that is out of date can only be deleted, by whoever may (`onDelete`). */
export default function ImagingMaskActions({ mask, solid, outlined, onOutline, onMeasure, onBuild, onDelete }) {
  const action = (text, onClick, rest) => (
    <button type="button" className={`${secondaryButton} ${pressedClass}`} onClick={onClick} aria-label={`${text}: ${mask.label}`} {...rest}>
      {text}
    </button>
  );
  return (
    <div className="mt-2 flex flex-wrap gap-2">
      {!mask.stale && (
        <>
          {action('Show outline', onOutline, { 'aria-pressed': outlined })}
          {action('Measure in mask', onMeasure)}
          {solid && action('Build 3D view of mask', onBuild)}
        </>
      )}
      {onDelete && action('Delete', onDelete)}
    </div>
  );
}
