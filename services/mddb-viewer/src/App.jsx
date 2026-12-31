import { LoaderCircle, RefreshCw } from 'lucide-react';
import { useSession } from './lib/use-session';
import Message from './screens/Message';
import SignedIn from './screens/SignedIn';
import SignIn from './screens/SignIn';
import ErrorNote from './ui/ErrorNote';
import { icon, primary } from './ui/styles';

const TITLE = 'MDDB Imaging Viewer';

/** The viewer app: the sign-in, and behind it the studies and the reading station. */
export default function App() {
  const { status, notice, error, end, check, onSignedIn } = useSession();
  switch (status) {
    case 'signedIn':
      return <SignedIn title={TITLE} onEnd={end} />;
    case 'signIn':
      return <SignIn title={TITLE} notice={notice} onSignedIn={onSignedIn} />;
    case 'noAuth':
      return (
        <Message title={TITLE}>
          <p role="alert">This viewer needs a server with authentication on. The server it is connected to lets anybody in, so no studies are shown here.</p>
        </Message>
      );
    case 'unreachable':
      return (
        <Message title={TITLE}>
          <p>The server could not be asked who may sign in.</p>
          <ErrorNote error={error} />
          <button type="button" className={primary} onClick={() => void check()}><RefreshCw {...icon} /> Try again</button>
        </Message>
      );
    default:
      return <Message title={TITLE}><p role="status" className="flex items-center gap-2"><LoaderCircle {...icon} className="h-4 w-4 animate-spin motion-reduce:animate-none" /> Connecting to the server…</p></Message>;
  }
}
