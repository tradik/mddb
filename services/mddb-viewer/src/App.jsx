import ImagingError from '@panel/components/ImagingError';
import LoginForm from '@panel/components/LoginForm';
import { primaryButton } from '@panel/components/training-styles';
import Message from './components/Message';
import Workspace from './components/Workspace';
import { useSession } from './lib/use-session';

const TITLE = 'MDDB Imaging Viewer';

/** The viewer app: a sign-in form, and behind it the studies and nothing else. */
export default function App() {
  const { status, notice, error, end, check, onSignedIn } = useSession();
  switch (status) {
    case 'signedIn':
      return <Workspace title={TITLE} onEnd={end} />;
    case 'signIn':
      return (
        <LoginForm onSuccess={onSignedIn} title={TITLE} subtitle="Sign in to read CT and X-ray studies" notice={notice}
          submitLabel="Sign in" busyLabel="Signing in…" hint="Your administrator gives you the username and password." />
      );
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
          <ImagingError error={error} />
          <button type="button" className={primaryButton} onClick={() => void check()}>Try again</button>
        </Message>
      );
    default:
      return <Message title={TITLE}><p role="status">Connecting to the server…</p></Message>;
  }
}
