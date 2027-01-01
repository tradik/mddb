// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import Dialog from './Dialog';

afterEach(cleanup);

test('is closed while it is still in the page, so that the browser gives the focus back', () => {
  const wasInPage = [];
  window.HTMLDialogElement.prototype.showModal = vi.fn();
  window.HTMLDialogElement.prototype.close = function close() { wasInPage.push(this.isConnected); };
  const show = (isOpen) => <main>{isOpen && <Dialog title="Help" onClose={() => {}}>Text</Dialog>}</main>;
  const { rerender } = render(show(true));
  rerender(show(false));
  expect(wasInPage).toEqual([true]);
});

test('Escape closes the inner one of two dialogs alone', () => {
  window.HTMLDialogElement.prototype.showModal = function showModal() { this.open = true; };
  window.HTMLDialogElement.prototype.close = vi.fn();
  const [onOuter, onInner] = [vi.fn(), vi.fn()];
  render(<Dialog title="Outer" onClose={onOuter}><Dialog title="Inner" onClose={onInner}>Text</Dialog></Dialog>);
  fireEvent(screen.getByRole('dialog', { name: 'Inner' }), new Event('cancel', { cancelable: true }));
  expect(onInner).toHaveBeenCalledTimes(1);
  expect(onOuter).not.toHaveBeenCalled();
});
