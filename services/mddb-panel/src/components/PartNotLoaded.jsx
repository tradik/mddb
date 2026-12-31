/** Shown when the browser cannot fetch the code of a part, as after an upgrade. */
export default function PartNotLoaded() {
  return (
    <p role="alert" className="m-4 rounded border border-danger-line bg-danger-soft p-3 text-sm text-danger-strong">
      This part of the panel could not be loaded. Reload the browser page.
    </p>
  );
}
