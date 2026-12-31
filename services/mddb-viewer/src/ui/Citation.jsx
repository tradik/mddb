import { ExternalLink } from 'lucide-react';
import { checkedText, citationText, doiUrl } from '../lib/citation';

/** A publication with a link to it, which opens apart from the page and does not tell where it was followed from. */
export default function Citation({ citation, checkedAgainst }) {
  return (
    <p className="text-ink-soft">
      {citationText(citation)}{' '}
      <a href={doiUrl(citation)} target="_blank" rel="noreferrer noopener" className="break-all underline underline-offset-2 hover:text-mark focus-visible:outline-2 focus-visible:outline-mark">doi:{citation.doi}<ExternalLink className="ml-1 inline h-3 w-3 print:hidden" aria-hidden="true" /><span className="sr-only"> (opens in a new tab)</span></a>
      {' '}{checkedText(checkedAgainst)}
    </p>
  );
}
