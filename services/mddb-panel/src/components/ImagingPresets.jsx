import { pressedClass, secondaryButton } from './training-styles';

/** Buttons that fill in a pair of numbers; `isActive` marks the one in use. */
export default function ImagingPresets({ label, presets, isActive, onPick }) {
  return (
    <fieldset aria-label={label} className="flex min-w-0 flex-wrap gap-1.5">
      {presets.map((preset) => (
        <button
          key={preset.label}
          type="button"
          aria-pressed={isActive(preset)}
          onClick={() => onPick(preset)}
          className={`${secondaryButton} ${pressedClass}`}
        >
          {preset.label}
        </button>
      ))}
    </fieldset>
  );
}
