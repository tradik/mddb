import { weightLine } from '../lib/facts';
import DateChart from '../systems/DateChart';

/** The weight on its dates, once there are two. */
export default function WeightChart({ facts }) {
  const line = weightLine(facts);
  if (!line) return null;
  return <figure className="space-y-1"><figcaption className="text-xs text-ink-soft">Weight by date, kg, stated and not measured</figcaption><DateChart label="Weight by date, kg" lines={[line]} /></figure>;
}
