import { CLASSES } from '../lib/hypotheses';

/** Where a value comes from, by word and colour. */
export default function ClassMark({ kind }) {
  const { name, dot } = CLASSES[kind];
  return <span className="inline-flex items-center gap-1.5 whitespace-nowrap text-xs text-ink-soft"><span aria-hidden="true" className={`h-2.5 w-2.5 rounded-full print:border print:border-black ${dot}`} />{name}</span>;
}
