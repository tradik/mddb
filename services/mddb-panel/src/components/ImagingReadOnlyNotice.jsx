/** Says in one line why the controls that change a collection are missing. */
export default function ImagingReadOnlyNotice({ children }) {
  return (
    <p className="my-3 rounded border border-info-line bg-info-soft p-2 text-sm text-info-strong">
      Your account can read this collection but not change it, so {children}.
    </p>
  );
}
