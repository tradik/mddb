import { operatorText } from '../lib/reduced';
import OperatorDetail from '../ui/OperatorDetail';

/** Says beside a result that it was measured in averaged voxels; `date` names the study where two are shown. */
export default function ReducedNote({ reduced, date }) {
  if (!reduced) return null;
  const text = reduced.text ?? reduced.reason;
  return <div className="mb-3 border-l-2 border-warn pl-3 text-sm"><p>{date ? `${date}: ` : ''}{text}</p>{reduced.limit && <OperatorDetail text={operatorText(reduced.limit)} />}</div>;
}
