/** A text as a part of a document key. */
export const slug = (text) => text.toLowerCase().replace(/[^a-z0-9]+/g, '-');
