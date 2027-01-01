import { useEffect, useId, useRef, useState } from 'react';
import { KeyRound, LoaderCircle, LogIn, UserRound } from 'lucide-react';
import { authManager } from '@panel/lib/auth';
import { useAction } from '@panel/lib/use-action';
import Brand from '../ui/Brand';
import ErrorNote from '../ui/ErrorNote';
import { field, icon, label, primary } from '../ui/styles';

/** The sign-in screen. `notice` says why the person is here again. */
export default function SignIn({ title, notice, onSignedIn }) {
  const id = useId();
  const userRef = useRef(null);
  const [form, setForm] = useState({ username: '', password: '' });
  const { busy, error, run } = useAction();
  useEffect(() => userRef.current.focus(), []);

  const submit = (event) => {
    event.preventDefault();
    void run(async () => {
      await authManager.login(form.username, form.password);
      onSignedIn();
    });
  };
  const input = (name, text, Icon, rest) => (
    <div>
      <label htmlFor={`${id}-${name}`} className={label}>{text}</label>
      <div className="relative">
        <Icon {...icon} className="pointer-events-none absolute left-2.5 top-2.5 h-4 w-4 text-ink-faint" />
        <input id={`${id}-${name}`} required value={form[name]} onChange={(e) => setForm({ ...form, [name]: e.target.value })} className={`${field} pl-9`} {...rest} />
      </div>
    </div>
  );

  return (
    <main className="grid min-h-dvh place-items-center bg-black p-4">
      <div className="w-full max-w-sm">
        <Brand className="mb-5 h-14 w-14" />
        <h1 className="text-2xl font-semibold">{title}</h1>
        <p className="mt-1 text-ink-soft">CT and X-ray studies, in three planes and 3D</p>
        {notice && <output className="mt-5 block border-l-2 border-info pl-3 text-sm text-info">{notice}</output>}
        <form onSubmit={submit} className="mt-6 space-y-4">
          {input('username', 'Username', UserRound, { ref: userRef, autoComplete: 'username', autoCapitalize: 'none', spellCheck: false })}
          {input('password', 'Password', KeyRound, { type: 'password', autoComplete: 'current-password' })}
          {error && <ErrorNote error={{ message: error.message }} />}
          <button type="submit" disabled={busy} className={`${primary} w-full`}>
            {busy ? <LoaderCircle {...icon} className="h-4 w-4 animate-spin motion-reduce:animate-none" /> : <LogIn {...icon} />} {busy ? 'Signing in…' : 'Sign in'}
          </button>
        </form>
        <p className="mt-6 text-sm text-ink-faint">Your administrator gives you the username and password. The viewer supports the decisions of a clinician and makes no diagnosis. It has not undergone conformity assessment as a medical device.</p>
      </div>
    </main>
  );
}
