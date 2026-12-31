import { canSegment, isUsable } from '../lib/dicom-format';
import ImagingCompare from './ImagingCompare';
import ImagingDescriptions from './ImagingDescriptions';
import ImagingMasks from './ImagingMasks';
import ImagingMeasure from './ImagingMeasure';
import ImagingReadOnlyNotice from './ImagingReadOnlyNotice';
import ImagingSegment from './ImagingSegment';
import ImagingWindowControls from './ImagingWindowControls';
import TabList from './TabList';

const TABS = [
  { id: 'window', label: 'Window' },
  { id: 'measure', label: 'Measure' },
  { id: 'masks', label: 'Masks' },
  { id: 'compare', label: 'Compare' },
  { id: 'descriptions', label: 'Descriptions' },
];

/**
 * The tools beside the images; they work on the first of the open series.
 * `workspace` is what the page keeps: `{ collection, seriesList, masks,
 * descriptions, readOnly }`. `outline` is `{ key, set }` of the mask drawn on the
 * images. Every tab stays mounted, so its texts and results are kept.
 */
export default function ImagingViewerTools({ viewer, workspace, tab, onTab, outline, seeds, onBuildMask }) {
  const { collection, seriesList, masks, descriptions, readOnly } = workspace;
  const [{ series, volume, voxel }] = viewer.sides;
  const usable = seriesList.filter(isUsable);

  const onCreated = (mask) => {
    masks.add(series.key, [mask]);
    outline.set(mask.key);
  };
  const panels = {
    window: <ImagingWindowControls key={series.key} calibrated={series.calibrated} view={viewer.window} shown={volume?.window} onChange={viewer.setWindow} />,
    measure: <ImagingMeasure key={series.key} collection={collection} series={series} />,
    masks: (
      <div key={series.key}>
        {readOnly && <ImagingReadOnlyNotice>masks cannot be made or deleted</ImagingReadOnlyNotice>}
        {canSegment(series) && volume && !readOnly && <ImagingSegment collection={collection} series={series} voxel={voxel} seeds={seeds} onCreated={onCreated} />}
        <ImagingMasks collection={collection} series={series} seriesList={seriesList} outlined={outline.key} onOutline={outline.set} actions={{ remove: masks.remove, build: onBuildMask }} readOnly={readOnly} />
      </div>
    ),
    compare: usable.length > 1
      ? <ImagingCompare collection={collection} seriesList={usable} current={series} />
      : <p className="text-sm text-fg-muted">There is no second series with images to compare with.</p>,
    descriptions: <ImagingDescriptions key={series.key} collection={collection} series={series} slice={voxel?.slice} window={viewer.window} actions={descriptions} readOnly={readOnly} />,
  };
  return (
    <>
      <TabList label="Tools" prefix="viewer" tabs={TABS} tab={tab} onChange={onTab} className="mb-3" />
      {TABS.map(({ id }) => (
        <div key={id} role="tabpanel" id={`viewer-panel-${id}`} aria-labelledby={`viewer-tab-${id}`} hidden={tab !== id}>{panels[id]}</div>
      ))}
    </>
  );
}
