import { TriangleAlert } from 'lucide-react';
import { dicomErrorParts } from '@panel/lib/dicom-error';
import OperatorDetail from './OperatorDetail';
import { button, icon } from './styles';

/** A failed request: what it means, the server's own sentence, and another try where it helps. */
export default function ErrorNote({ error, onRetry, className = '' }) {
  if (!error) return null;
  const { title, detail } = error.status ? dicomErrorParts(error) : { title: error.message };
  return (
    <div role="alert" className={`flex gap-2 rounded-sm border border-danger bg-black/80 p-2.5 text-sm ${className}`}>
      <TriangleAlert {...icon} className="mt-0.5 h-4 w-4 shrink-0 text-danger" />
      <div className="min-w-0 space-y-1">
        <p className="font-medium text-danger">{title}</p>
        {detail && <p className="break-words text-ink-soft">{detail}</p>}
        {error.body?.operator && <OperatorDetail text={error.body.operator} />}
        {onRetry && <button type="button" className={button} onClick={onRetry}>Try again</button>}
      </div>
    </div>
  );
}
