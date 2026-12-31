/**
 * Refusals of the imaging endpoints as a title a person can act on and the
 * server's own sentence, which says what exactly was refused.
 */
const TITLES = {
  400: 'The server did not accept these values',
  403: 'Access refused',
  404: 'Not found',
  409: 'Not available for this series',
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
