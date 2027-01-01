// Answers of the /v1/dicom endpoints for the Imaging suites, in the shape
// docs/openapi.yaml gives them.

const seriesBase = {
  modality: 'CT', bodyPart: 'CHEST', sliceCount: 80, sliceThickness: 1, pixelSpacing: [0.8, 0.8], coverageMm: 80,
  kernel: 'K40', kvp: 120, contrast: 'no', burnedIn: 'no', calibrated: true, geometryIssues: [],
  hasPixels: true, importState: 'complete', findings: [], masks: [], descriptions: [], recognizable: 'no',
  orientation: [1, 0, 0, 0, 1, 0], frameOfReferenceUid: 'f1',
};

/** A series of the study `n`; `patch` replaces fields. */
export const seriesOf = (n, patch = {}) => ({ ...seriesBase, key: `dicom/s${n}/a`, seriesInstanceUid: `a${n}`, ...patch });

export const studyOf = (n, studyDate, series, patch = {}) => ({
  key: `dicom/s${n}`, studyInstanceUid: `s${n}`, studyDate, modality: 'CT', bodyPart: 'CHEST', series, ...patch,
});

export const timelineOf = (studies, patch = {}) => ({
  collection: 'scans', subjectId: 'subject-1', total: studies.length, truncated: false, studies, ...patch,
});

/** Two CT studies half a year apart. */
export const twoStudies = () => timelineOf([
  studyOf(1, '2025-01-10', [seriesOf(1)]),
  studyOf(2, '2025-07-09', [seriesOf(2, {
    sliceCount: 60,
    findings: [{ key: 'dicom/s2/a/findings/x', sliceIndex: 11, source: 'agent', reviewStatus: 'candidate', text: 'Differs from the slices around it.' }],
  })]),
]);

/** Rows and columns of every series here. */
export const GRID = { rows: 100, columns: 200 };

/**
 * What the server says with a picture of a series of `sliceCount` slices, for
 * the `request` of the client. A picture is half as wide as the grid, and the
 * head is up in the coronal and sagittal planes. Slices lie 1 mm apart from -80 mm.
 */
export function imageInfo({ plane = 'axial', index = 0, center = 50, width = 350, mask, sliceCount = 80 } = {}, patch = {}) {
  const none = { slice: 0, row: 0, column: 0 };
  const headUp = { slice: -1 };
  const lies = {
    axial: { origin: { slice: index, row: 0.5, column: 0.5 }, stepX: { column: 2 }, stepY: { row: 2 } },
    coronal: { origin: { slice: sliceCount - 1, row: index, column: 0.5 }, stepX: { column: 2 }, stepY: headUp },
    sagittal: { origin: { slice: sliceCount - 1, row: 0.5, column: index }, stepX: { row: 2 }, stepY: headUp },
  }[plane];
  return {
    plane, index, sliceCount, ...GRID, center, width, unit: 'HU', positionMm: plane === 'axial' ? index - 80 : null, burnedIn: 'no', warning: '',
    mask: mask ? 'outline' : '', pixelWidthMm: 1.6, pixelHeightMm: plane === 'axial' ? 1.6 : 1,
    origin: lies.origin, stepX: { ...none, ...lies.stepX }, stepY: { ...none, ...lies.stepY }, ...patch,
  };
}

/** A stored machine-written description; `patch` replaces fields. */
export const descriptionOf = (id, patch = {}) => ({
  key: `dicom/s2/a/descriptions/${id}`, text: `Text ${id}`, model: 'model-x', createdAt: 1750000000, sliceIndexes: [9, 29], window: { center: 40, width: 400 },
  language: 'en', reviewStatus: 'candidate', stale: false, orientation: 'standard', disclaimer: 'Machine-written.', ...patch,
});

/** A mask of the series `n` as the timeline lists it; `patch` replaces fields. */
export const maskOf = (n, label, patch = {}) => ({
  key: `dicom/s${n}/a/masks/${label}`, label, method: 'regionGrow', voxelCount: 151000, volumeMm3: 96640, meanHu: 32.5,
  reviewStatus: 'candidate', stale: false, ...patch,
});

/** A failed call as the client throws it. */
export function apiFailure(status, error, body) {
  return Object.assign(new Error(`API Error (${status}): ${error}`), { status, body: body === undefined ? { error } : body });
}
