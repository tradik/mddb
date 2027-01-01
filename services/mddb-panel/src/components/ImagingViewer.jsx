import { useState } from 'react';
import { canSegment } from '../lib/dicom-format';
import { liveMasks } from '../lib/dicom-masks';
import { storedLayoutNote } from '../lib/reading-layout';
import { useIsPaused, useWarnings } from '../lib/use-pictures';
import { useSeeds } from '../lib/use-seeds';
import { useViewer } from '../lib/use-viewer';
import ImagingPosition from './ImagingPosition';
import ImagingSeriesList from './ImagingSeriesList';
import ImagingViewerFrame from './ImagingViewerFrame';
import ImagingViewerPanes from './ImagingViewerPanes';
import ImagingViewerToolbar from './ImagingViewerToolbar';
import ImagingViewerTools from './ImagingViewerTools';

/**
 * The viewer of a subject's studies: the series on the left, three linked
 * planes and a 3D surface, or two dates side by side, and the tools on the
 * right. `workspace` is what the page keeps: `{ collection, studies,
 * seriesList, version, masks, descriptions, readOnly }`; `start` is `{ key, index }`.
 */
export default function ImagingViewer({ workspace, subjectId, start, onClose }) {
  const { collection, studies, seriesList, version, readOnly } = workspace;
  const viewer = useViewer(collection, seriesList, start);
  const warnings = useWarnings(viewer.loader);
  const notes = viewer.sides.map((side) => storedLayoutNote(side.series)).filter(Boolean);
  const isPaused = useIsPaused(viewer.loader);
  const [tab, setTab] = useState('window');
  const [outlineKey, setOutlineKey] = useState(null);
  const [maskRequest, setMaskRequest] = useState(null);
  const seeds = useSeeds();
  const [{ series, voxel }] = viewer.sides;
  const outlined = liveMasks(series).find(({ key }) => key === outlineKey);

  const open = (key) => {
    viewer.open(key);
    seeds.clear();
  };
  const buildMask = (label) => {
    setMaskRequest({ label });
    viewer.setOnly(viewer.sides.length > 1 ? 'surface' : null);
  };
  const marks = tab === 'masks' && canSegment(series) && !readOnly;

  return (
    <ImagingViewerFrame title={`Studies of ${subjectId}`} onClose={onClose}>
      <ImagingViewerToolbar viewer={viewer} plane={viewer.only ?? 'axial'} />
      {[...notes, ...warnings].map((warning) => <p key={warning} className="border-b border-warning-line bg-warning-soft px-3 py-1 text-sm text-warning-strong">{warning}</p>)}
      <div className="flex min-h-0 flex-1 flex-col overflow-y-auto xl:flex-row xl:overflow-hidden">
        <div className="shrink-0 overflow-y-auto p-3 max-xl:max-h-40 xl:w-56">
          <ImagingSeriesList studies={studies} seriesList={seriesList} sides={viewer.sides} onOpen={open} onBeside={viewer.toggleBeside} />
        </div>
        <div className="flex min-w-0 shrink-0 flex-col gap-1 p-1 xl:min-h-0 xl:flex-1 xl:shrink">
          <div className="min-h-[70vh] flex-1 xl:min-h-0">
            <ImagingViewerPanes viewer={viewer} shared={{ collection, version }} outlined={outlined}
              seeds={{ points: marks ? seeds.points : [], onMark: marks ? () => seeds.add(voxel) : undefined }}
              surface={{ seriesList, maskRequest, onCloseMask: () => setMaskRequest(null) }} />
          </div>
          <div className="space-y-1 px-1">
            {viewer.sides.map((side) => side.volume && <ImagingPosition key={side.slot} collection={collection} side={side} />)}
            <output className="block text-xs text-warning-strong">{isPaused && 'The server is busy. The images follow in a moment.'}</output>
          </div>
        </div>
        <div className="shrink-0 bg-surface p-3 xl:w-[27rem] xl:overflow-y-auto xl:border-l xl:border-line">
          <ImagingViewerTools viewer={viewer} workspace={workspace} tab={tab} onTab={setTab} outline={{ key: outlineKey, set: setOutlineKey }} seeds={seeds} onBuildMask={buildMask} />
        </div>
      </div>
    </ImagingViewerFrame>
  );
}
