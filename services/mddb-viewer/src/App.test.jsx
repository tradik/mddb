// @vitest-environment jsdom
// The app from the sign-in to the sign-out, with the real client; only the server is a stand-in.
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { jsonResponse } from '@panel-test/fetch-mock.js';
import { seriesOf, studyOf, timelineOf } from '@panel-test/imaging-fixtures.js';
import { resetFeatures } from '@panel/lib/features';
import App from './App';
import { IDLE_MS, startClock } from './lib/session-clock';

const TITLE = 'MDDB Imaging Viewer';
const TOKEN = 'mddb_auth_token';
const refuse = (status, error = 'refused') => () => jsonResponse({ error }, { status });
const signedIn = (options) => Boolean(options.headers?.Authorization);

/** Answers by path; a test replaces those it is about. */
let server;
const calls = () => fetch.mock.calls.map(([url]) => url);

beforeEach(() => {
  sessionStorage.clear();
  localStorage.clear();
  resetFeatures();
  server = {
    '/v1/config': (o) => (signedIn(o) ? jsonResponse({ authEnabled: true }) : refuse(401, 'missing authentication')()),
    '/v1/auth/login': () => jsonResponse({ token: 'a.b.c' }),
    '/v1/auth/me': () => jsonResponse({ username: 'ann', admin: false }),
    '/v1/features': () => jsonResponse({ features: [{ name: 'dicom', enabled: true }] }),
    '/v1/dicom/collections': refuse(404),
    '/v1/stats': refuse(403, 'forbidden'),
    '/v1/vector_stores': refuse(404),
    '/v1/search': () => jsonResponse([{ meta: { subjectId: ['subject-1'] } }]),
    '/v1/dicom/timeline': () => jsonResponse(timelineOf([studyOf(1, '2025-01-10', [seriesOf(1)])])),
    '/v1/update': refuse(403, 'forbidden'),
  };
  vi.stubGlobal('fetch', vi.fn(async (url, options = {}) => server[url.split('?')[0]](options)));
  vi.spyOn(console, 'error').mockImplementation(() => {});
  window.HTMLDialogElement.prototype.showModal = function showModal() { this.open = true; };
  window.HTMLDialogElement.prototype.close = function close() { this.open = false; };
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

const show = () => act(async () => render(<App />));
const type = (label, value) => fireEvent.change(screen.getByLabelText(label), { target: { value } });
const press = (name) => act(async () => fireEvent.click(screen.getByRole('button', { name })));
const signIn = async () => {
  type('Username', 'ann');
  type('Password', 'secret');
  await press('Sign in');
};
const openStudies = async () => {
  type('Collection', 'scans');
  await act(async () => fireEvent.blur(screen.getByLabelText('Collection')));
  type('Patient ID', 'subject-1');
  await press('Show studies');
};
const expectSignIn = (notice) => {
  expect(screen.getByRole('button', { name: 'Sign in' })).toBeTruthy();
  expect(screen.queryByRole('status')?.textContent).toBe(notice);
  expect(document.body.textContent).not.toMatch(/subject-1|scans|ann/);
  expect([sessionStorage.length, localStorage.length]).toEqual([0, 0]);
};

describe('signing in', () => {
  test('nothing but the form before it, and no word of administration', async () => {
    render(<App />);
    expect(screen.getByText('Connecting to the server…')).toBeTruthy();
    await act(async () => {});
    expectSignIn(undefined);
    expect(screen.getByRole('heading').textContent).toBe(TITLE);
    expect(document.body.textContent).not.toMatch(/panel|admin \/|changeme/i);
    expect(calls()).toEqual(['/v1/config']);
  });

  test('then the name of the app, that of the person, and the studies', async () => {
    await show();
    await signIn();
    expect(within(screen.getByRole('banner')).getByText('ann')).toBeTruthy();
    expect(screen.getAllByRole('heading').map((h) => h.textContent)).toEqual([TITLE]);
    expect(screen.queryAllByRole('link')).toEqual([]);
    expect(screen.getByText('Enter a collection and a patient ID to list the studies of that person.')).toBeTruthy();
    await openStudies();
    expect(screen.getByRole('heading', { name: 'Studies of subject-1' })).toBeTruthy();
    expect(screen.getByText(/^Your account can read this collection\. Adding studies needs write access/)).toBeTruthy();
    expect(Object.keys(sessionStorage).sort()).toEqual([TOKEN, 'mddbViewer.clock'].sort());
    expect(Object.values(sessionStorage).join()).not.toMatch(/subject-1|scans/);
  });

  test('the form also comes up where the settings can be read without a token', async () => {
    server['/v1/config'] = () => jsonResponse({ authEnabled: true });
    await show();
    expectSignIn(undefined);
  });

  test('the button says that it is at work', async () => {
    await show();
    let answer;
    server['/v1/auth/login'] = () => new Promise((resolve) => { answer = resolve; });
    await signIn();
    expect(screen.getByRole('button', { name: 'Signing in…' }).disabled).toBe(true);
    await act(async () => answer(refuse(401, 'wrong password')()));
    expect(screen.getByRole('alert').textContent).toMatch(/not correct/);
  });

  test('a session of this tab goes on after a reload', async () => {
    sessionStorage.setItem(TOKEN, 'a.b.c');
    await show();
    expect(screen.getByRole('button', { name: 'Sign out' })).toBeTruthy();
  });

  test('but not one that was left unused too long', async () => {
    sessionStorage.setItem(TOKEN, 'a.b.c');
    startClock();
    vi.spyOn(Date, 'now').mockReturnValue(Date.now() + IDLE_MS);
    await show();
    expectSignIn('You were signed out because the viewer was not used for a while.');
    expect(fetch).not.toHaveBeenCalled();
  });
});

describe('signing out', () => {
  test('on request nothing of the studies is left', async () => {
    await show();
    await signIn();
    await openStudies();
    await press('Sign out');
    expectSignIn('You are signed out.');
  });

  test('a refused token ends the session wherever it is noticed', async () => {
    await show();
    await signIn();
    server['/v1/dicom/timeline'] = refuse(401, 'invalid token');
    server['/v1/update'] = refuse(401, 'invalid token');
    await openStudies();
    expectSignIn('Your session has ended. Sign in again.');
  });

  test('after a while without use, with a notice a minute before', async () => {
    vi.useFakeTimers();
    await show();
    await signIn();
    await openStudies();
    const pass = (ms) => act(() => vi.advanceTimersByTimeAsync(ms));
    const notice = () => screen.queryByRole('alertdialog', { name: 'Are you still there?' });
    await pass(IDLE_MS - 60_000);
    expect(notice().textContent).toContain('signed out in 60 seconds.');
    await press('Stay signed in');
    expect(notice()).toBeNull();
    await pass(IDLE_MS - 1000);
    expect(notice().textContent).toContain('signed out in 1 second.');
    await pass(1000);
    expectSignIn('You were signed out because the viewer was not used for a while.');
  });

  test('the notice stands above everything else and can sign out at once', async () => {
    vi.useFakeTimers();
    await show();
    await signIn();
    await act(() => vi.advanceTimersByTimeAsync(IDLE_MS - 60_000));
    expect(screen.getByRole('alertdialog').open).toBe(true);
    await press('Sign out now');
    expectSignIn('You are signed out.');
  });
});

describe('servers that cannot be used', () => {
  test('one without authentication shows no studies', async () => {
    server['/v1/config'] = () => jsonResponse({ authEnabled: false });
    await show();
    expect(screen.getByRole('alert').textContent).toMatch(/^This viewer needs a server with authentication on/);
    expect(screen.queryByRole('button')).toBeNull();
    expect(calls()).toEqual(['/v1/config']);
  });

  test('one that does not answer can be asked again', async () => {
    const { '/v1/config': works } = server;
    server['/v1/config'] = refuse(502, 'backend unavailable');
    await show();
    expect(screen.getByRole('alert').textContent).toContain('backend unavailable');
    server['/v1/config'] = works;
    await press('Try again');
    expectSignIn(undefined);
  });

  test('one with the module switched off says so', async () => {
    server['/v1/features'] = () => jsonResponse({ features: [{ name: 'dicom', enabled: false }] });
    await show();
    await signIn();
    expect(screen.getByRole('status').textContent).toMatch(/^Medical imaging is switched off/);
    expect(screen.queryByLabelText('Collection')).toBeNull();
  });
});
