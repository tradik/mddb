import { useEffect, useId, useMemo, useState } from 'react';
import { DatePicker, ShownModel, ViewButtons } from './ModelViewerControls';
import { SLOT_COLORS, selectOne, shownSlots, toggle, withIds } from '../lib/model-selection';
import { describeScene } from '../lib/mesh-text';
import { tokenColor } from '../lib/panel-colors';
import { useTheme } from '../lib/theme';
import { useMeshModels } from '../lib/use-mesh-models';
import { useMeshRenderer } from '../lib/use-mesh-renderer';

/** In percent; an overlay starts translucent, so an inner surface shows through. */
const DEFAULT_OPACITY = { single: 100, overlay: 50 };

/** What replaces or explains the canvas when the browser cannot draw. */
const STATUS_TEXT = {
  lost: 'The browser has paused the 3D view. It continues when the graphics device is available again.',
  unavailable: 'This browser cannot show the 3D view because WebGL 2 is not available. The surfaces are described below.',
};

/**
 * ModelViewer shows the 3D surfaces of a subject's studies, one date at a
 * time or, with `overlay`, several over each other. Nothing here measures or
 * aligns anything.
 *
 * - `models`: `[{ date, url, label }]`, one surface file per study. The
 *   chosen dates stay chosen when only the URLs change.
 * - `fetchModel(url, { signal })`: resolves to the file's ArrayBuffer; the
 *   signal aborts when the file is no longer needed.
 * - `overlay`: several dates at once, each with its own toggle.
 * - `onError(message)`: called for each file that cannot be loaded; the
 *   viewer shows the message itself as well.
 * - `canvasHeight`: a class for the height of the drawing.
 */
export default function ModelViewer({ models, fetchModel, overlay = false, onError, canvasHeight = 'h-96' }) {
  const helpId = useId();
  const [chosen, setChosen] = useState(null);
  const [opacities, setOpacities] = useState({});
  const [centred, setCentred] = useState(false);
  const { resolved: theme } = useTheme();
  const { canvasRef, renderer, status } = useMeshRenderer();

  const entries = useMemo(() => withIds(models), [models]);
  const slots = useMemo(() => shownSlots(chosen, entries, overlay), [chosen, entries, overlay]);
  const wanted = useMemo(
    () => slots.flatMap((id, slot) => (id ? [{ ...entries.find((model) => model.id === id), slot }] : [])),
    [slots, entries],
  );
  const { results, retry } = useMeshModels(wanted, fetchModel, onError);

  const defaultOpacity = overlay ? DEFAULT_OPACITY.overlay : DEFAULT_OPACITY.single;
  const shown = wanted.map((model) => ({
    model,
    result: results[model.url],
    opacity: opacities[model.id] ?? defaultOpacity,
  }));

  useEffect(() => {
    if (!renderer) return;
    const drawn = wanted
      .map((model) => ({ ...model, mesh: results[model.url]?.mesh }))
      .filter(({ mesh }) => mesh && !mesh.empty)
      .map(({ id, slot, mesh }) => ({
        mesh,
        color: tokenColor(SLOT_COLORS[slot]),
        opacity: (opacities[id] ?? defaultOpacity) / 100,
      }));
    renderer.setModels(drawn, { centred: overlay && centred, background: tokenColor('surface-muted') });
  }, [renderer, wanted, results, opacities, defaultOpacity, overlay, centred, theme]);

  const unavailable = status === 'unavailable';
  return (
    <section aria-label="3D models" className="space-y-3">
      {entries.length === 0 ? (
        <p className="text-sm text-fg-subtle">No models to show.</p>
      ) : (
        <DatePicker
          models={entries}
          slots={slots}
          overlay={overlay}
          onSelect={(id) => setChosen(selectOne(id))}
          onToggle={(id) => setChosen(toggle(slots, id))}
        />
      )}

      {STATUS_TEXT[status] && <output className="block text-sm text-fg-muted">{STATUS_TEXT[status]}</output>}
      {!unavailable && (
        <canvas
          ref={canvasRef}
          role="img"
          tabIndex={0}
          aria-label={describeScene(shown)}
          aria-describedby={helpId}
          className={`block w-full ${canvasHeight} rounded border border-line touch-none cursor-grab active:cursor-grabbing focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus`}
        />
      )}
      <p className="text-sm text-fg-muted">
        Each model is shown in its own scanner's coordinates. The studies are not aligned; an offset between models is not a measured change.
      </p>

      {renderer && !unavailable && (
        <>
          <ViewButtons view={renderer} />
          <p id={helpId} className="text-xs text-fg-subtle">
            Drag to turn, Shift+drag or two fingers to move, wheel or pinch to zoom. With the view focused: arrow keys turn, Shift+arrow moves, + and - zoom, 0 resets.
          </p>
        </>
      )}
      {overlay && !unavailable && (
        <label className="flex items-center gap-2 text-xs text-fg-muted">
          <input type="checkbox" checked={centred} onChange={(e) => setCentred(e.target.checked)} className="w-4 h-4 accent-primary-600" />{' '}
          Centre models (display only: moves them to a common centre and measures nothing)
        </label>
      )}

      <ul aria-label="Models shown" className="space-y-2">
        {shown.map(({ model, result, opacity }) => (
          <ShownModel
            key={model.id}
            model={model}
            slot={model.slot}
            result={result}
            opacity={opacity}
            withBounds={unavailable}
            onOpacity={(id, value) => setOpacities((all) => ({ ...all, [id]: value }))}
            onRetry={retry}
          />
        ))}
      </ul>
    </section>
  );
}
