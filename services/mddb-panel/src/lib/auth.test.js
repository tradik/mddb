// @vitest-environment jsdom
// Where the token lives and what a refused sign-in says.
import { describe, test, expect, vi, beforeEach } from 'vitest';
import { jsonResponse, lastRequest, stubFetch, textResponse } from '../../test/fetch-mock.js';

const KEY = 'mddb_auth_token';
const load = async () => {
  vi.resetModules();
  return (await import('./auth')).authManager;
};

beforeEach(() => {
  localStorage.clear();
  sessionStorage.clear();
});

describe('storage', () => {
  test('the token is in sessionStorage only', async () => {
    const auth = await load();
    expect(auth.isAuthenticated()).toBe(false);
    auth.setToken('a.b.c');
    expect([auth.getToken(), sessionStorage.getItem(KEY), localStorage.length]).toEqual(['a.b.c', 'a.b.c', 0]);
    auth.clearToken();
    expect(auth.isAuthenticated()).toBe(false);
  });

  test('a token an old build left on disk moves to the session, unless there is one', async () => {
    localStorage.setItem(KEY, 'old');
    localStorage.setItem('apiKey', 'x');
    expect((await load()).getToken()).toBe('old');
    expect(localStorage.length).toBe(0);
    localStorage.setItem(KEY, 'older');
    expect((await load()).getToken()).toBe('old');
    expect(localStorage.length).toBe(0);
  });

  test('a storage that refuses does not stop the panel', async () => {
    const getItem = vi.spyOn(Storage.prototype, 'removeItem').mockImplementation(() => { throw new Error('blocked'); });
    await expect(load()).resolves.toBeTruthy();
    getItem.mockRestore();
  });
});

describe('signing in and out', () => {
  test('keeps the token of the answer', async () => {
    const auth = await load();
    const fetchMock = stubFetch(jsonResponse({ token: 'n.e.w', expiresAt: 5 }));
    await expect(auth.login('ann', 'secret')).resolves.toEqual({ token: 'n.e.w', expiresAt: 5 });
    expect(lastRequest(fetchMock)).toMatchObject({ url: '/v1/auth/login', method: 'POST', body: { username: 'ann', password: 'secret' } });
    expect(auth.getToken()).toBe('n.e.w');
  });

  test.each([
    [401, 'The username or password is not correct.'],
    [502, 'The server did not sign you in (502). Try again in a moment.'],
  ])('a refusal with %s says what to do', async (status, message) => {
    const auth = await load();
    stubFetch(textResponse('{"error":"x"}', { status }));
    await expect(auth.login('ann', 'no')).rejects.toMatchObject({ message, status });
    expect(auth.isAuthenticated()).toBe(false);
  });

  test('logout clears the token and loads the page anew', async () => {
    const auth = await load();
    auth.setToken('a.b.c');
    const reload = vi.fn();
    vi.stubGlobal('window', { location: { reload } });
    auth.logout();
    expect([auth.getToken(), reload.mock.calls.length]).toEqual([null, 1]);
  });
});
