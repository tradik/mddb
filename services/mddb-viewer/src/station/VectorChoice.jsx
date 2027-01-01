import { modelName } from '../lib/outlines';
import { field } from '../ui/styles';

/** Whose vectors the organs are compared by, where the connected model gives some. */
export default function VectorChoice({ station: { segmenter: { isOn, status }, vectors, setVectors } }) {
  const hasVectors = status?.embeddingDimension > 0;
  if (!isOn || !status?.model || !hasVectors) return null;
  return (
    <div className="mt-2 space-y-1 text-xs text-ink-soft">
      <label className="flex items-center gap-2 whitespace-nowrap">Compare by the vectors of{' '}
        <select value={vectors} onChange={(e) => setVectors(e.target.value)} className={`${field} min-h-8! min-w-0`}>
          <option value="">the server</option>
          <option value="segmenter">the model {modelName(status.model)}</option>
        </select>
      </label>
      {vectors && <p>Only outlines that this model made have its vectors. A change applies from the next analysis on.</p>}
    </div>
  );
}
