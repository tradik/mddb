/** Publications as the server names them. */

/** "Tran et al. 2015" */
export function shortName({ authors, year }) {
  const [first, ...others] = authors.split(',');
  return `${first}${others.length > 0 ? ' et al.' : ''} ${year}`;
}

/** The publication without its identifier, which stands behind it as a link. */
export const citationText = ({ authors, title, journal, year, volume, pages }) => `${authors}. ${title}. ${journal} ${year};${volume}:${pages}.`;

/** Nothing is asked of the address until somebody follows it. */
export const doiUrl = ({ doi }) => `https://doi.org/${doi}`;

const CHECKED = { abstract: 'the abstract', fullText: 'the full text' };
/** Which part of the publication the numbers were compared with. */
export const checkedText = (part) => (part ? `Numbers checked against ${CHECKED[part] ?? part}.` : '');
