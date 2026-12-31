import { useEffect, useId, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { ArrowLeft, X } from 'lucide-react';
import { approvalText, draftText, isAltered, isApproved, isDraft, languageName } from '../lib/explanations';
import { NOT_SET_UP } from '../lib/statements';
import ErrorNote from '../ui/ErrorNote';
import IconButton from '../ui/IconButton';
import { button, icon } from '../ui/styles';
import DraftEditor from './DraftEditor';
import ExplainForm from './ExplainForm';
import PatientPage from './PatientPage';

function List({ title, items, textOf, onOpen }) {
  if (items.length === 0) return null;
  return (
    <section aria-label={title} className="mt-6">
      <h3 className="font-semibold">{title}</h3>
      <ul className="mt-1 divide-y divide-line">
        {items.map((item) => <li key={item.key} className="flex flex-wrap items-center gap-3 py-2 text-sm"><span className="flex-1">{textOf(item)}, <span lang={item.language}>{languageName(item.language)}</span></span><button type="button" className={button} onClick={() => onOpen(item.key)}>Open</button></li>)}
      </ul>
    </section>
  );
}

/**
 * Explanations of a study for the patient: a new draft, its editing and
 * approval, and those approved before. An account that may only read sees the
 * approved ones. Only an approved text has a printed page.
 */
export default function ExplainDialog({ station, explanations, undecided, onReview, onClose }) {
  const id = useId();
  const ref = useRef(null);
  const [openKey, setOpenKey] = useState(null);
  const { readOnly, canExplain, seriesList } = station;
  const { items, error, isLoaded } = explanations;
  const open = items.find(({ key }) => key === openKey);
  const approved = items.filter(isApproved);
  const altered = items.filter(isAltered);
  const titleOf = (key) => seriesList.flatMap(({ findings }) => findings).find((finding) => finding.key === key)?.text.split('\n')[0] ?? key;
  const create = async (request, signal) => setOpenKey((await explanations.create(request, signal)).key);
  const approve = async (text) => setOpenKey((await explanations.approve(open, text)).key);
  useEffect(() => {
    const dialog = ref.current;
    dialog.showModal();
    return () => dialog.close();
  }, []);
  const onCancel = (event) => {
    event.preventDefault();
    event.stopPropagation(); // React passes it on to the sheet of results, which stays open
    onClose();
  };
  return createPortal(
    <dialog ref={ref} aria-labelledby={id} onCancel={onCancel} className="explain-dialog m-auto max-h-[92vh] w-[min(52rem,94vw)] overflow-y-auto rounded border border-edge bg-panel p-5 text-ink backdrop:bg-black/70">
      <div className="mb-3 flex items-center gap-2 print:hidden">
        <h2 id={id} className="flex-1 text-lg font-semibold">Explanation for the patient</h2>
        {open && <button type="button" className={button} onClick={() => setOpenKey(null)}><ArrowLeft {...icon} /> All explanations</button>}
        <IconButton icon={X} label="Close the explanation" place="end" onClick={onClose} />
      </div>
      {!(open && isApproved(open)) && <p className="hidden print:block">Only an explanation approved by a clinician can be printed.</p>}
      {open && isApproved(open) && <PatientPage explanation={open} />}
      {open && !isApproved(open) && <DraftEditor key={open.key} draft={open} approved={approved.find(({ draftKey }) => draftKey === open.key)} explanations={explanations} titleOf={titleOf} onApprove={approve} />}
      {!open && (
        <div className="print:hidden">
          {readOnly && <p className="text-sm text-ink-soft">Your account can read approved explanations here but not write them.</p>}
          {!readOnly && !canExplain && <p className="text-sm text-ink-soft">{NOT_SET_UP}</p>}
          {!readOnly && canExplain && <ExplainForm undecided={undecided} hasEstimates={station.hasStoneFacts} onReview={onReview} onCreate={create} />}
          <ErrorNote error={error} className="mt-4" />
          {readOnly && isLoaded && approved.length === 0 && <p className="mt-2 text-sm">None is approved for this study yet.</p>}
          {!readOnly && <List title="Drafts" items={items.filter(isDraft)} textOf={draftText} onOpen={setOpenKey} />}
          <List title="Approved" items={approved} textOf={approvalText} onOpen={setOpenKey} />
          {altered.length > 0 && <p className="mt-4 text-sm text-warn">Approved texts changed afterwards outside this page, so nobody has approved them as they are now: {altered.length}. Open the draft to approve a text again.</p>}
        </div>
      )}
    </dialog>,
    document.body,
  );
}
