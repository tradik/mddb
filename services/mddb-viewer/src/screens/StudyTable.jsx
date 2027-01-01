import { useState } from 'react';
import { Bone, Box, CalendarRange, ClipboardList, IdCard, MonitorPlay } from 'lucide-react';
import { useFeatures } from '@panel/lib/features';
import { isUsable } from '@panel/lib/dicom-format';
import PatientCard from '../card/PatientCard';
import { useFacts } from '../lib/use-facts';
import { WHOLE, datesOf } from '../lib/time-dates';
import { plural, worklistRows } from '../lib/worklist';
import Thumbnail from '../ui/Thumbnail';
import { button, icon, primary } from '../ui/styles';

const HEADS = ['Images', 'Date', 'Modality', 'Body part', 'Description', 'Series', 'Organs'];

function Row({ row: { study, main, seriesCount, imageCount, organCount }, collection, loader, onOpen }) {
  const pictures = study.series.filter(isUsable).sort((a, b) => b.sliceCount - a.sliceCount).slice(0, 3);
  const cell = 'px-3 py-3 align-middle';
  return (
    <tr className="relative border-b border-line hover:bg-raised">
      <td className={cell}>
        <span className="flex gap-1.5">{pictures.map((series) => <Thumbnail key={series.key} loader={loader} collection={collection} series={series} className="h-20 w-20" />)}</span>
      </td>
      <td className={`${cell} whitespace-nowrap font-mono text-base`}><time dateTime={study.studyDate}>{study.studyDate}</time></td>
      <td className={cell}><span className="inline-flex items-center gap-1.5 rounded-sm bg-lifted px-2 py-0.5 text-sm font-semibold"><Bone {...icon} /> {study.modality}</span></td>
      <td className={cell}>{study.bodyPart || '—'}</td>
      <td className={cell}>{study.description || '—'}</td>
      <td className={`${cell} whitespace-nowrap`}>{plural(seriesCount, 'series', 'series')}<span className="block text-sm text-ink-soft">{plural(imageCount, 'image')}</span></td>
      <td className={cell}>{organCount > 0 ? <span className="inline-flex items-center gap-1.5 whitespace-nowrap text-mark"><Box {...icon} /> {organCount} in 3D</span> : <span className="text-ink-faint">none yet</span>}</td>
      <td className={`${cell} text-right`}>
        {main
          ? (
            <span className="inline-flex gap-2">
              <button type="button" onClick={() => onOpen(main.key, { hasResults: true })} aria-label={`Results of the study of ${study.studyDate}`} className={`${button} relative z-10`}><ClipboardList {...icon} /> Results</button>
              <button type="button" onClick={() => onOpen(main.key)} aria-label={`Open the study of ${study.studyDate}`} className={`${button} after:absolute after:inset-0`}><MonitorPlay {...icon} /> Open</button>
            </span>
          )
          : <span className="text-sm text-ink-faint">No images stored</span>}
      </td>
    </tr>
  );
}

/** The studies of one person, newest first. A click anywhere in a row opens it. */
export default function StudyTable({ timeline, loader, onOpen }) {
  const { collection, subjectId, studies, total, truncated } = timeline;
  const { dicomEvents, dicomFacts, dicomCard, dicomReview, dicomHypotheses, dicomAttachments } = useFeatures();
  const [isCardOpen, setCardOpen] = useState(false);
  const facts = useFacts({ collection, subjectId, isOn: dicomFacts && isCardOpen });
  if (studies.length === 0) return <output className="block py-10 text-center text-ink-soft">No studies are stored for this patient ID in this collection.</output>;
  const dates = datesOf(studies, studies.flatMap(({ series }) => series), WHOLE);
  return (
    <section aria-labelledby="studies-title">
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
        <h2 id="studies-title" className="text-lg font-semibold">Studies of {subjectId}</h2>
        {dates.length > 1 && (
          <>
            <button type="button" className={primary} onClick={() => onOpen(dates.at(-1).key, { isOverTime: true })}><CalendarRange {...icon} /> Over time</button>
            <p className="text-sm text-ink-soft">The same place on all {dates.length} CT dates, side by side</p>
          </>
        )}
        {(dicomFacts || dicomEvents) && <button type="button" className={`${button} ml-auto min-h-9!`} onClick={() => setCardOpen(true)}><IdCard {...icon} /> Patient card</button>}
      </div>
      {isCardOpen && <PatientCard patient={timeline} facts={facts} can={{ events: dicomEvents, card: dicomCard, review: dicomReview, weigh: dicomHypotheses, attach: dicomAttachments }} seriesKeys={studies.flatMap(({ series }) => series.map(({ key }) => key))} onOpen={(key) => onOpen(key)} onClose={() => setCardOpen(false)} />}
      {truncated && <p className="text-sm text-warn">The newest {studies.length} of {total} studies are shown.</p>}
      <div className="mt-3 overflow-x-auto">
        <table className="w-full text-left">
          <thead>
            <tr className="border-b border-edge text-xs text-ink-soft">
              {HEADS.map((head) => <th key={head} scope="col" className="px-3 py-2 font-semibold">{head}</th>)}
              <th scope="col"><span className="sr-only">Open</span></th>
            </tr>
          </thead>
          <tbody>{worklistRows(studies).map((row) => <Row key={row.study.key} row={row} collection={collection} loader={loader} onOpen={onOpen} />)}</tbody>
        </table>
      </div>
    </section>
  );
}
