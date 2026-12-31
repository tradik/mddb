/** The most slices one request may send to the language model. */
export const MAX_DESCRIBED = 16;

/** A form as it starts for a series. */
export const describeForm = ({ sliceCount }) => ({ onlyThis: false, count: String(Math.min(8, sliceCount)), language: 'en', focus: '' });

/**
 * The describe request for the texts of the form. `place` is what is on
 * screen: `{ collection, series, slice, window }`. `allowRecognizable` repeats
 * a request the server refused because a person can be recognised.
 */
export function describeRequest({ onlyThis, count, language, focus }, { collection, series, slice, window }, allowRecognizable) {
  return {
    collection,
    key: series.key,
    ...(onlyThis ? { slices: [slice] } : { count: Number(count) }),
    ...(window.width !== undefined && { window }),
    language: language.trim(),
    ...(focus.trim() && { focus: focus.trim() }),
    ...(allowRecognizable && { allowRecognizable }),
  };
}
