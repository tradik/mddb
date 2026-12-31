import { Printer } from 'lucide-react';
import { approvalText, patientText } from '../lib/explanations';
import CopyText from '../results/CopyText';
import { button, icon } from '../ui/styles';

/** An approved explanation as the patient gets it. The text is that of a model, so it stays plain text. */
export default function PatientPage({ explanation }) {
  return (
    <>
      <div className="mb-4 flex flex-wrap items-center gap-2 print:hidden">
        <button type="button" className={button} onClick={() => window.print()}><Printer {...icon} /> Print for the patient</button>
        <CopyText text={patientText(explanation)} name="Explanation as text" />
      </div>
      <article aria-label="Approved explanation" className="space-y-6">
        <p lang={explanation.language} dir="auto" className="whitespace-pre-wrap break-words text-base leading-relaxed">{explanation.text}</p>
        <footer className="space-y-1 border-t border-edge pt-3 text-sm"><p>{explanation.disclaimer}</p><p>{approvalText(explanation)}</p></footer>
      </article>
    </>
  );
}
