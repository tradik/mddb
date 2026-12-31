import { useState } from 'react';
import { MessageCircleHeart } from 'lucide-react';
import { NOT_SET_UP } from '../lib/statements';
import { useExplanations } from '../lib/use-explanations';
import { button, icon } from '../ui/styles';
import ExplainDialog from './ExplainDialog';

/**
 * The way to the explanations of a study for the patient. A server that writes
 * none may still hold some. `undecided` is how many findings nobody confirmed or
 * rejected, or null while they are looked for.
 */
export default function Explanations({ station, study, undecided, onReview }) {
  const [isOpen, setOpen] = useState(false);
  const explanations = useExplanations({ collection: station.collection, study: study.key });
  if (!station.canExplain && explanations.items.length === 0) return <p className="text-xs text-ink-soft">{NOT_SET_UP}</p>;
  return (
    <>
      <button type="button" className={button} disabled={undecided === null} onClick={() => setOpen(true)}><MessageCircleHeart {...icon} /> Explanation for the patient</button>
      {isOpen && <ExplainDialog station={station} explanations={explanations} undecided={undecided} onReview={onReview} onClose={() => setOpen(false)} />}
    </>
  );
}
