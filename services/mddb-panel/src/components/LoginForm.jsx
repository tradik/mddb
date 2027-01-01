import { useEffect, useId, useRef, useState } from 'react';
import { authManager } from '../lib/auth';

const inputClass = 'w-full px-3 py-2 border border-line-strong rounded-md bg-surface text-fg focus:outline-none focus:ring-2 focus:ring-focus';
const labelClass = 'block text-sm font-medium text-fg-muted mb-1';

/**
 * The sign-in screen of the panel and, with its own texts, of the viewer app.
 * `notice` says why the person is here again (a session that ended) and
 * `hint` stands below the form.
 */
export default function LoginForm({
  onSuccess, title = 'MDDB', subtitle = 'AI-Native Document Database', notice, submitLabel = 'Login', busyLabel = 'Logging in...',
  hint = 'Default credentials: admin / changeme',
}) {
  const id = useId();
  const usernameRef = useRef(null);
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState(null);
  const [loading, setLoading] = useState(false);

  // An effect, not autoFocus: what the form replaces may still hold the page inert.
  useEffect(() => usernameRef.current.focus(), []);

  const handleSubmit = async (e) => {
    e.preventDefault();
    setError(null);
    setLoading(true);

    try {
      await authManager.login(username, password);
      onSuccess();
    } catch (err) {
      setError(err.message);
    } finally {
      setLoading(false);
    }
  };

  return (
    <main className="min-h-screen bg-surface-muted flex items-center justify-center p-4">
      <div className="max-w-md w-full bg-surface rounded-lg shadow-lg p-8">
        <div className="text-center mb-6">
          <h1 className="text-3xl font-bold text-fg mb-2">{title}</h1>
          <p className="text-fg-subtle">{subtitle}</p>
        </div>

        {notice && <output className="block mb-4 rounded-md border border-info-line bg-info-soft px-4 py-3 text-sm text-info-strong">{notice}</output>}

        <form onSubmit={handleSubmit} className="space-y-4">
          <div>
            <label htmlFor={`${id}-username`} className={labelClass}>Username</label>
            <input ref={usernameRef} id={`${id}-username`} type="text" value={username} onChange={(e) => setUsername(e.target.value)}
              autoComplete="username" autoCapitalize="none" spellCheck={false} className={inputClass} required />
          </div>

          <div>
            <label htmlFor={`${id}-password`} className={labelClass}>Password</label>
            <input id={`${id}-password`} type="password" value={password} onChange={(e) => setPassword(e.target.value)}
              autoComplete="current-password" className={inputClass} required />
          </div>

          {error && (
            <div role="alert" className="bg-danger-soft border border-danger-line text-danger px-4 py-3 rounded-md text-sm">
              {error}
            </div>
          )}

          <button
            type="submit"
            disabled={loading}
            className="w-full bg-blue-600 text-white py-2 px-4 rounded-md hover:bg-blue-700 focus:outline-none focus:ring-2 focus:ring-focus focus:ring-offset-2 disabled:opacity-50 disabled:cursor-not-allowed transition-colors"
          >
            {loading ? busyLabel : submitLabel}
          </button>
        </form>

        {hint && <p className="mt-6 text-center text-sm text-fg-faint">{hint}</p>}
      </div>
    </main>
  );
}
