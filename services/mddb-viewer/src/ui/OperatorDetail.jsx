/** What only the person who runs the server can act on, folded away. */
export default function OperatorDetail({ text }) {
  return <details className="text-xs text-ink-soft print:hidden"><summary className="cursor-pointer focus-visible:outline-2 focus-visible:outline-mark">For the operator of the server</summary><p className="mt-1 break-words">{text}</p></details>;
}
