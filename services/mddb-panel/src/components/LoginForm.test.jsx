// @vitest-environment jsdom
// The sign-in form with the texts of the panel, and those of another app.
import { test, expect, vi, beforeEach, afterEach } from 'vitest';
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';

vi.mock('../lib/auth', () => ({ authManager: { login: vi.fn() } }));

const { authManager } = await import('../lib/auth');
const { default: LoginForm } = await import('./LoginForm');

const onSuccess = vi.fn();
const signIn = () => {
  fireEvent.change(screen.getByLabelText('Username'), { target: { value: 'ann' } });
  fireEvent.change(screen.getByLabelText('Password'), { target: { value: 'secret' } });
  return act(async () => fireEvent.submit(screen.getByLabelText('Password').form));
};

beforeEach(() => {
  onSuccess.mockReset();
  vi.mocked(authManager.login).mockReset().mockResolvedValue({});
});
afterEach(cleanup);

test('starts in the username field and signs in', async () => {
  render(<LoginForm onSuccess={onSuccess} />);
  expect(document.activeElement).toBe(screen.getByLabelText('Username'));
  expect(screen.getByRole('heading', { name: 'MDDB' })).toBeTruthy();
  expect(screen.getByText('Default credentials: admin / changeme')).toBeTruthy();
  expect(screen.queryByRole('status')).toBeNull();
  await signIn();
  expect(authManager.login).toHaveBeenCalledWith('ann', 'secret');
  expect(onSuccess).toHaveBeenCalledTimes(1);
});

test('a refusal is announced and the form can be sent again', async () => {
  let refuse;
  vi.mocked(authManager.login).mockReturnValue(new Promise((_, reject) => { refuse = reject; }));
  render(<LoginForm onSuccess={onSuccess} />);
  await signIn();
  expect(screen.getByRole('button', { name: 'Logging in...' }).disabled).toBe(true);
  await act(async () => refuse(new Error('Wrong.')));
  expect(screen.getByRole('alert').textContent).toBe('Wrong.');
  expect(screen.getByRole('button', { name: 'Login' }).disabled).toBe(false);
  expect(onSuccess).not.toHaveBeenCalled();
});

test('another app gives its own words', () => {
  render(<LoginForm onSuccess={onSuccess} title="Viewer" subtitle="Studies" notice="Signed out." submitLabel="Sign in" hint={null} />);
  expect(screen.getByRole('heading', { name: 'Viewer' })).toBeTruthy();
  expect(screen.getByRole('status').textContent).toBe('Signed out.');
  expect(screen.getByRole('button', { name: 'Sign in' })).toBeTruthy();
  expect(screen.queryByText(/admin/)).toBeNull();
});
