import { useState } from 'react';
import { useFeatures } from '@panel/lib/features';
import { useMe } from '@panel/lib/use-me';
import { useSubjectStudies } from '@panel/lib/use-subject-studies';
import { useSessionTimeout } from '../lib/use-session-timeout';
import TopBar from '../ui/TopBar';
import IdleNotice from './IdleNotice';
import Station from './Station';
import Worklist from './Worklist';

/**
 * The screens of a signed-in person: the list of a patient's studies and the
 * station. Whom they looked up is kept here, in memory, so it is still filled
 * in when they come back from the station and gone after the sign-out.
 */
export default function SignedIn({ title, onEnd }) {
  const { features } = useFeatures();
  const { me } = useMe();
  const { secondsLeft, stay } = useSessionTimeout(onEnd);
  const subject = useSubjectStudies();
  const [query, setQuery] = useState({ collection: null, subjectId: '' });
  const [start, setStart] = useState(null);
  const account = { me, onSignOut: () => onEnd('signedOut') };

  // A study that was just imported opens once the reloaded list has it.
  const isListed = start !== null && subject.timeline?.studies.some(({ series }) => series.some(({ key }) => key === start.key));

  let screen;
  if (features.dicom === false) {
    screen = (
      <>
        <TopBar {...account}><h1 className="font-semibold">{title}</h1></TopBar>
        <output className="block p-6 text-sm text-ink-soft">Medical imaging is switched off on this server. An administrator can switch it on.</output>
      </>
    );
  } else if (isListed) {
    screen = <Station timeline={subject.timeline} startKey={start.key} isExtracting={start.isExtracting} hasResults={start.hasResults} isOverTime={start.isOverTime} account={account} onClose={() => setStart(null)} />;
  } else {
    screen = <Worklist title={title} account={account} subject={subject} query={query} onQuery={setQuery} onOpen={(key, how) => setStart({ key, ...how })} />;
  }
  return (
    <div className="flex h-dvh flex-col overflow-hidden bg-page">
      {screen}
      {secondsLeft !== null && <IdleNotice secondsLeft={secondsLeft} onStay={stay} onSignOut={account.onSignOut} />}
    </div>
  );
}
