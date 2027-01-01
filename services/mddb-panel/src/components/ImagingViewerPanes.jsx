import { isSolid } from '../lib/dicom-format';
import { liveMasks } from '../lib/dicom-masks';
import { PLANES } from '../lib/plane-geometry';
import ImagingError from './ImagingError';
import ImagingPane from './ImagingPane';
import ImagingSurfacePane from './ImagingSurfacePane';

/** The planes a series can be shown in: one image alone has no others. */
const planesOf = ({ sliceCount }) => (sliceCount > 1 ? Object.keys(PLANES) : ['axial']);

/**
 * The panes in the middle: three planes and the 3D surface of one series, one
 * of them alone, or one plane of two series side by side. `shared` goes to
 * every plane: `{ collection, version }`. `outlined` is the mask drawn on the
 * first series; the second shows its own mask of that label. `seeds` is
 * `{ points, onMark }` and `surface` the rest of the 3D pane's properties.
 */
export default function ImagingViewerPanes({ viewer, shared, outlined, seeds, surface }) {
  const { sides, only } = viewer;
  const [main, second] = sides;
  const toggleOnly = (id) => () => viewer.setOnly(only === id ? null : id);
  const pane = (side, plane, rest) => {
    const key = `${side.slot} ${side.series.key} ${plane}`;
    if (side.error) return <div key={key} className="p-4"><ImagingError error={side.error} /></div>;
    if (!side.volume) return <output key={key} className="block p-4 text-sm text-fg-muted">Reading the series…</output>;
    return <ImagingPane key={key} viewer={viewer} side={side} plane={plane} {...shared} {...rest} />;
  };

  if (second && only !== 'surface') {
    const plane = only ?? 'axial';
    return (
      <div className="grid h-full grid-rows-2 gap-1 lg:grid-cols-2 lg:grid-rows-1">
        {pane(main, plane, { mask: outlined, ...seeds })}
        {pane(second, plane, { mask: outlined && liveMasks(second.series, outlined.label)[0], points: [] })}
      </div>
    );
  }
  const planes = planesOf(main.series);
  const several = planes.length > 1;
  const grid = only || !several ? 'grid-rows-1' : 'auto-rows-[20rem] md:auto-rows-auto md:grid-cols-2 md:grid-rows-2';
  return (
    <div className={`grid h-full gap-1 ${grid}`}>
      {planes.filter((plane) => !only || plane === only).map((plane) => (
        pane(main, plane, { mask: outlined, ...seeds, onToggleOnly: several ? toggleOnly(plane) : undefined })))}
      {isSolid(main.series) && (!only || only === 'surface') && (
        <ImagingSurfacePane {...shared} {...surface} series={main.series} isAlone={only === 'surface'} onToggleOnly={toggleOnly('surface')} />
      )}
    </div>
  );
}
