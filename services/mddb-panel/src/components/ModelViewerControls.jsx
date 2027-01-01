import { SLOT_COLORS } from '../lib/model-selection';
import { TURN_STEP, ZOOM_STEP } from '../lib/mesh-controls';
import { boundsText, describeResult } from '../lib/mesh-text';

const FOCUS = 'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus';
const BUTTON = `px-2 py-1 min-h-6 text-xs rounded border border-line-strong ${FOCUS}`;
const PLAIN_BUTTON = `${BUTTON} text-fg-muted hover:bg-surface-subtle`;

const VIEW_ACTIONS = [
  ['Turn left', (view) => view.orbit(-TURN_STEP, 0)],
  ['Turn right', (view) => view.orbit(TURN_STEP, 0)],
  ['Turn up', (view) => view.orbit(0, -TURN_STEP)],
  ['Turn down', (view) => view.orbit(0, TURN_STEP)],
  ['Zoom in', (view) => view.zoom(1 / ZOOM_STEP)],
  ['Zoom out', (view) => view.zoom(ZOOM_STEP)],
  ['Reset view', (view) => view.resetView()],
];

/** The square in the colour a date has in the 3D view. */
function Swatch({ slot }) {
  return (
    <span
      aria-hidden="true"
      className="inline-block w-3 h-3 rounded-sm shrink-0"
      style={{ backgroundColor: `var(--color-${SLOT_COLORS[slot]})` }}
    />
  );
}

/** Turning and zooming without dragging. */
export function ViewButtons({ view }) {
  return (
    <fieldset aria-label="3D view" className="flex min-w-0 flex-wrap gap-1">
      {VIEW_ACTIONS.map(([label, act]) => (
        <button key={label} type="button" className={PLAIN_BUTTON} onClick={() => act(view)}>{label}</button>
      ))}
    </fieldset>
  );
}

/** Picks one date, or in an overlay switches each date on and off. */
export function DatePicker({ models, slots, overlay, onSelect, onToggle }) {
  if (!overlay) {
    return (
      <label className="flex min-w-0 items-center gap-2 text-xs text-fg-subtle">
        Date{' '}
        <select
          value={slots.find(Boolean)}
          onChange={(e) => onSelect(e.target.value)}
          className={`min-w-0 px-2 py-1 border border-line-strong rounded bg-surface text-fg ${FOCUS}`}
        >
          {models.map(({ id, label }) => <option key={id} value={id}>{label}</option>)}
        </select>
      </label>
    );
  }
  const full = !slots.includes(null);
  return (
    <div className="space-y-1">
      <fieldset aria-label="Dates shown" className="flex min-w-0 flex-wrap gap-1">
        {models.map(({ id, label }) => {
          const slot = slots.indexOf(id);
          const shown = slot >= 0;
          return (
            <button
              key={id}
              type="button"
              aria-pressed={shown}
              disabled={full && !shown}
              onClick={() => onToggle(id)}
              className={`${BUTTON} inline-flex items-center gap-1 disabled:opacity-50 ${shown ? 'bg-info-muted text-info-strong' : 'text-fg-muted hover:bg-surface-subtle'}`}
            >
              {shown && <Swatch slot={slot} />}
              {label}
            </button>
          );
        })}
      </fieldset>
      {models.length > slots.length && (
        <p className="text-xs text-fg-subtle">Up to {slots.length} dates at once.</p>
      )}
    </div>
  );
}

/** One shown date: its colour, what the file holds, its opacity, and a retry after an error. */
export function ShownModel({ model, slot, result, opacity, withBounds, onOpacity, onRetry }) {
  const hasSurface = Boolean(result?.mesh) && !result.mesh.empty;
  return (
    <li className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-fg-muted">
      <span className="inline-flex items-center gap-1 font-medium">
        <Swatch slot={slot} />
        {model.label}
      </span>
      {result?.error ? (
        <>
          <span role="alert" className="text-danger">{result.error}</span>
          <button type="button" className={PLAIN_BUTTON} onClick={() => onRetry(model.url)}>Try again</button>
        </>
      ) : (
        <span aria-live="polite">{describeResult(result)}</span>
      )}
      {hasSurface && withBounds && <span>{boundsText(result.mesh.bounds)}</span>}
      {hasSurface && result.mesh.meta.report?.open && (
        <span>The surface is cut at the edge of the scanned volume or at missing slices.</span>
      )}
      {hasSurface && !withBounds && (
        <label className="inline-flex items-center gap-2">
          <span>Opacity <span className="sr-only">of {model.label}</span></span>
          <input
            type="range"
            min={10}
            max={100}
            step={5}
            value={opacity}
            aria-valuetext={`${opacity}%`}
            onChange={(e) => onOpacity(model.id, Number(e.target.value))}
            className={`w-32 min-h-6 accent-primary-600 ${FOCUS}`}
          />
          <span aria-hidden="true">{opacity}%</span>
        </label>
      )}
    </li>
  );
}
