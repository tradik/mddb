import { LogOut } from 'lucide-react';
import IdentityBadge from '@panel/components/IdentityBadge';
import ImagingStudies from '@panel/components/ImagingStudies';
import { secondaryButton } from '@panel/components/training-styles';
import { useFeatures } from '@panel/lib/features';
import { useSessionTimeout } from '../lib/use-session-timeout';
import IdleNotice from './IdleNotice';

/** What a signed-in person sees: the name of the app, their own, and the studies. */
export default function Workspace({ title, onEnd }) {
  const { features } = useFeatures();
  const { secondsLeft, stay } = useSessionTimeout(onEnd);
  const signOut = () => onEnd('signedOut');
  return (
    <div className="flex h-dvh flex-col overflow-hidden bg-surface-muted text-fg">
      <header className="flex flex-wrap items-center gap-x-4 gap-y-2 border-b border-line bg-surface px-4 py-2 sm:px-6">
        <h1 className="min-w-0 flex-1 text-lg font-bold">{title}</h1>
        <IdentityBadge />
        <button type="button" className={secondaryButton} onClick={signOut}><LogOut className="h-4 w-4" aria-hidden="true" /> Sign out</button>
      </header>
      <main className="min-h-0 flex-1 overflow-y-auto p-4 sm:p-6">
        <h2 className="text-xl font-bold">Studies</h2>
        {features.dicom === false
          ? <p role="status" className="mt-2 text-sm text-fg-muted">Medical imaging is switched off on this server. An administrator can switch it on.</p>
          : <ImagingStudies />}
      </main>
      {secondsLeft !== null && <IdleNotice secondsLeft={secondsLeft} onStay={stay} onSignOut={signOut} />}
    </div>
  );
}
