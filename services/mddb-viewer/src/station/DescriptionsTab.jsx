import { Bot, TriangleAlert } from 'lucide-react';
import { DRAFT_NOTICE, descriptionCautions, writtenAt } from '@panel/lib/dicom-description';
import { useFeatures } from '@panel/lib/features';
import { icon } from '../ui/styles';
import DescribeForm from './DescribeForm';

/** One stored description with the label that no reader may miss; its text is plain text only. */
function Description({ description }) {
  const { text, model, createdAt, sliceIndexes, window, language, reviewStatus, disclaimer, warning } = description;
  return (
    <li className="space-y-2 rounded-sm border border-line p-2.5">
      <div className="flex gap-2 border-l-2 border-warn pl-2 text-warn">
        <TriangleAlert {...icon} className="mt-0.5 h-4 w-4 shrink-0" />
        <div><p className="font-semibold">{DRAFT_NOTICE}</p><p className="mt-1">{disclaimer}</p></div>
      </div>
      {[...descriptionCautions(description), warning].filter(Boolean).map((caution) => <p key={caution} className="font-medium text-warn">{caution}</p>)}
      <p lang={language} className="whitespace-pre-wrap break-words">{text}</p>
      <p className="text-xs text-ink-soft">Images {sliceIndexes.map((index) => index + 1).join(', ')}, window {window.center}/{window.width}. {model}, {writtenAt(createdAt)}. Review status: {reviewStatus}.</p>
    </li>
  );
}

/** The descriptions a language model wrote of the open series, and the form for another where that is possible. */
export default function DescriptionsTab({ station }) {
  const { main: { series, voxel }, collection, readOnly, viewer, descriptions } = station;
  const { dicomDescribe } = useFeatures();
  return (
    <div className="space-y-3 text-sm">
      <h3 className="flex items-center gap-2 font-semibold"><Bot {...icon} /> Descriptions by a language model</h3>
      {series.descriptions.length === 0 && <p className="text-ink-soft">None is stored for this series.</p>}
      <ul className="space-y-3">{series.descriptions.toReversed().map((description) => <Description key={description.key} description={description} />)}</ul>
      {readOnly && <p className="text-ink-soft">Your account can read this collection but not change it, so it cannot ask for a new one.</p>}
      {!readOnly && !dicomDescribe && <p className="text-ink-soft">This server does not write descriptions. An administrator can set it up.</p>}
      {!readOnly && dicomDescribe && (
        <DescribeForm key={series.key} place={{ collection, series, slice: voxel?.slice, window: viewer.window }} onCreated={(created) => descriptions.add(series.key, [created])} />
      )}
    </div>
  );
}
