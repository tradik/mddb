import { useEffect, useState } from 'react';
import { Download } from 'lucide-react';
import { resultsText } from '../lib/results-text';
import { withoutIdentity } from '../lib/without-identity';
import { button, icon } from '../ui/styles';
import CopyText from './CopyText';

const noTime = () => '';

/** The results as text to copy or to download; whose they are is left out unless somebody asks for it. */
export default function ExportText({ results, studyDate, timeOf }) {
  const [isIdentified, setIdentified] = useState(false);
  const text = isIdentified ? resultsText(results, timeOf) : resultsText(withoutIdentity(results, studyDate), noTime);
  const [url, setUrl] = useState(undefined);
  useEffect(() => () => URL.revokeObjectURL(url), [url]);
  // The address is made at the click, before the browser follows the link.
  const prepare = (event) => {
    const next = URL.createObjectURL(new Blob([text], { type: 'text/plain;charset=utf-8' }));
    event.currentTarget.href = next;
    setUrl(next);
  };
  return (
    <>
      <CopyText text={text} name="Results as text" action="Copy this page as text" />
      <a href={url ?? '#'} download="results.txt" className={button} onClick={prepare}><Download {...icon} /> Download this page as text</a>
      <label className="flex items-center gap-2 text-sm"><input type="checkbox" checked={isIdentified} onChange={(e) => setIdentified(e.target.checked)} /> Include patient ID, dates and typed notes</label>
      {isIdentified && <p className="w-full text-xs text-warn">The text now tells whose study this is.</p>}
    </>
  );
}
