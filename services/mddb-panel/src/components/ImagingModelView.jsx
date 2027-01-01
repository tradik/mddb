import { Suspense } from 'react';
import { fetchSurface } from '../lib/fetch-surface';
import { lazyPart } from '../lib/lazy-part';

const ModelViewer = lazyPart(() => import('./ModelViewer'));

/** The 3D viewer, loaded when the first model is asked for. */
export default function ImagingModelView({ models, overlay, canvasHeight }) {
  return (
    <Suspense fallback={<output className="block text-sm text-fg-subtle">Loading the 3D viewer…</output>}>
      <ModelViewer models={models} overlay={overlay} fetchModel={fetchSurface} canvasHeight={canvasHeight} />
    </Suspense>
  );
}
