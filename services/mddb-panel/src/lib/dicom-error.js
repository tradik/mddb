/**
 * Refusals of the imaging endpoints as a title a person can act on and the
 * server's own sentence, which says what exactly was refused.
 */
const TITLES = {
  400: 'The server did not accept these values',
  403: 'Access refused',
  404: 'Not found',
  409: 'Not available for this series',
  413: 'The file is too large',
  415: 'This kind of file is not taken',
  429: 'Too many requests, try again in a moment',
  501: 'This server cannot do this yet',
  502: 'The language model did not answer as expected',
  503: 'The server is busy, try again in a moment',
};

/** Titles by the `reason` a refusal carries; they say more than its status. */
const REASONS = {
  off: 'Descriptions are switched off on this server',
  noAuth: 'Descriptions need a server with authentication',
  notConfigured: 'No language model is set up for descriptions',
  burnedIn: 'Not sent: the images contain burned-in text',
  recognizable: 'Not sent: the series shows a head or a face',
  nothingMeasured: 'No organ is extracted in this study',
  notCT: 'Organs are found in CT series only',
  geometry: 'The slices of this series do not form a volume that can be measured',
  notAbdomen: 'This series does not seem to show the abdomen',
  outsideRange: 'The scan does not reach the whole organ',
  ambiguous: 'The organ could not be told apart from its neighbours',
  notFound: 'It was not found',
  contrast: 'Contrast medium hides dense foci in this scan',
  notCt: 'Only a CT series can be measured',
  thickSlices: 'The slices of this series are too thick or too far apart to be measured',
  noSpine: 'No spine was found in this series',
  tooFewVertebrae: 'The scan shows too few complete vertebrae',
  metal: 'Metal in the scan hides too much',
  notInView: 'The scan does not show enough of the aorta',
  boundaryUnclear: 'The edge of the vessel does not show clearly enough',
  noBody: 'The trunk could not be outlined in this series',
  tooLarge: 'This series is too large to be measured on this server',
  noMatch: 'The two dates cannot be matched',
  phase: 'The two scans are not at the same phase of the contrast agent',
  changed: 'Somebody else changed this in the meantime',
  noSubject: 'No study of this patient is stored in this collection',
  settings: 'These inputs do not fit together',
  evidence: 'What is stored about this finding does not fit together',
  eventDatePrecision: 'The date of an event is not known exactly enough',
  laterDate: 'There is a later study of this organ',
  otherSubject: 'The outline belongs to another patient',
  noSegmenter: 'No segmentation model is connected to this server',
  segmenterNoAuth: 'A segmentation model needs a server with authentication',
  noSeries: 'No series of this study can be sent to the model',
  running: 'A job is already working on this series',
  noModelVectors: 'The model gave no vectors for this outline',
  noOrgan: 'This outline belongs to no organ',
  rejected: 'This outline was rejected',
  tooLong: 'The search took too long. What was found is stored; search again to go on',
  parentMask: 'The outline of the organ around this focus is gone',
};

/** For a refusal that says no more than "forbidden". */
const NO_PERMISSION = 'Your account has no permission for this in this collection. An administrator can grant it.';

/** `{ title, detail }` of a failed request. */
export function dicomErrorParts(error) {
  const title = error.body?.feature ? 'Medical imaging is switched off on this server' : REASONS[error.body?.reason] ?? TITLES[error.status];
  const sentence = error.body?.error ?? error.message;
  return { title: title ?? 'The request failed', detail: sentence === 'forbidden' ? NO_PERMISSION : sentence };
}

/** The same as one line, for a component that shows a message only. */
export function dicomErrorLine(error) {
  const { title, detail } = dicomErrorParts(error);
  return `${title}: ${detail}`;
}
