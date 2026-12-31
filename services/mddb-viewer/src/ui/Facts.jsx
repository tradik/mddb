/** Names beside their values, `[name, value]`. */
export default function Facts({ facts }) {
  return <dl className="grid grid-cols-[max-content_1fr] gap-x-4 gap-y-0.5 text-xs">{facts.map(([name, value]) => <div key={name} className="contents"><dt className="text-ink-soft">{name}</dt><dd className="font-mono">{value}</dd></div>)}</dl>;
}
