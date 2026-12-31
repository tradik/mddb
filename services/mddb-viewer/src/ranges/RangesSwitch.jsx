/** Shows the published values beside the measurements or leaves them out, on a server that has them. */
export default function RangesSwitch({ ranges }) {
  if (!ranges.isOn) return null;
  return <label className="flex items-center gap-2 text-xs"><input type="checkbox" checked={ranges.isShown} onChange={(event) => ranges.setShown(event.target.checked)} /> Show reference ranges</label>;
}
