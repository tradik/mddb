/** The part of a pane that takes the mouse, the touch and the keys: it fills the pane, and `cursor` is the class of the chosen tool. Role and name come with the rest. */
export default function PaneFrame({ frameRef, cursor, children, ...rest }) {
  return (
    <div ref={frameRef} {...rest} className={`absolute inset-0 touch-none select-none overflow-hidden focus-visible:outline-2 focus-visible:-outline-offset-3 focus-visible:outline-mark ${cursor}`}>
      {children}
    </div>
  );
}
