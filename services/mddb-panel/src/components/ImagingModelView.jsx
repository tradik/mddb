import { Suspense } from 'react';
import mddbClient from '../lib/mddb-client';
import { dicomErrorLine } from '../lib/dicom-error';
import { lazyPart } from '../lib/lazy-part';

const ModelViewer = lazyPart(() => import('./ModelViewer'));

/** Reads a model with the panel's sign-in; a refusal becomes one readable line. */
async function fetchModel(url, options) {
  try {
    return await mddbClient.fetchDicomSurface(url, options);
  } catch (error) {
    throw new Error(dicomErrorLine(error), { cause: error });
  }
}

/** The 3D viewer, loaded when the first model is asked for. */
export default function ImagingModelView({ models, overlay, canvasHeight }) {
  return (
    <Suspense fallback={<p role="status" className="text-sm text-fg-subtle">Loading the 3D viewer…</p>}>
      <ModelViewer models={models} overlay={overlay} fetchModel={fetchModel} canvasHeight={canvasHeight} />
    </Suspense>
  );
}
