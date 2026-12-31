/**
 * The fixed wording around a stored description. Its text is the output of a
 * model, so no reader may miss what it is and what it is not.
 */
export const DRAFT_NOTICE = 'Written by a language model from selected images. A draft for review by a qualified person, not a diagnosis.';

/** When a description was written, from seconds since 1970. */
export const writtenAt = (seconds) => new Date(seconds * 1000).toLocaleString('en-GB', { dateStyle: 'medium', timeStyle: 'short' });

/**
 * What to know before reading one. Unless `orientation` is `standard`, the
 * model did not get the images in the reading layout.
 */
export function descriptionCautions({ stale, orientation }) {
  return [
    stale && 'Out of date: the series changed after this was written.',
    orientation !== 'standard' && 'Do not rely on left or right in this text: the model got the images as stored, not in the usual reading layout.',
  ].filter(Boolean);
}
