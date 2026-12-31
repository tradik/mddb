// @vitest-environment jsdom
// Pointer, wheel and keyboard control of the 3D view.
import { describe, test, expect, vi, beforeEach } from 'vitest';
import { TURN_STEP, ZOOM_STEP, attachMeshControls } from './mesh-controls';

let canvas;
let view;
let detach;

beforeEach(() => {
  canvas = document.createElement('canvas');
  Object.defineProperty(canvas, 'clientHeight', { value: 100, configurable: true });
  canvas.setPointerCapture = vi.fn();
  view = { orbit: vi.fn(), pan: vi.fn(), zoom: vi.fn(), resetView: vi.fn() };
  detach = attachMeshControls(canvas, view);
});

/** Sends an event with `fields` and returns it. */
function send(type, fields = {}) {
  const event = Object.assign(new Event(type, { cancelable: true, bubbles: true }), { button: 0, pointerId: 1, ...fields });
  canvas.dispatchEvent(event);
  return event;
}
const at = (pointerId, clientX, clientY, more) => ({ pointerId, clientX, clientY, ...more });

describe('pointer', () => {
  test('a drag turns the scene and stops at release', () => {
    send('pointerdown', at(1, 10, 10));
    expect(canvas.setPointerCapture).toHaveBeenCalledWith(1);
    send('pointermove', at(1, 60, 35));
    expect(view.orbit).toHaveBeenLastCalledWith(Math.PI / 2, Math.PI / 4);
    send('pointermove', at(1, 60, 35));
    expect(view.orbit).toHaveBeenLastCalledWith(0, 0); // relative to the last position
    send('pointerup', at(1, 60, 35));
    send('pointermove', at(1, 90, 90));
    expect(view.orbit).toHaveBeenCalledTimes(2);
  });

  test('Shift+drag moves it', () => {
    send('pointerdown', at(1, 0, 0));
    send('pointermove', at(1, 50, 25, { shiftKey: true }));
    expect(view.pan).toHaveBeenCalledWith(0.5, 0.25);
    expect(view.orbit).not.toHaveBeenCalled();
  });

  test('two fingers zoom and move', () => {
    send('pointerdown', at(1, 0, 0));
    send('pointerdown', at(2, 20, 0));
    send('pointermove', at(2, 40, 0));
    expect(view.zoom).toHaveBeenCalledWith(0.5);
    expect(view.pan).toHaveBeenCalledWith(0.1, 0);
    send('pointercancel', at(2, 40, 0));
    send('pointermove', at(1, 10, 0));
    expect(view.orbit).toHaveBeenCalledTimes(1);
  });

  test('two fingers at one point do not divide by zero', () => {
    send('pointerdown', at(1, 5, 5));
    send('pointerdown', at(2, 5, 5));
    send('pointermove', at(2, 5, 5));
    expect(view.zoom).toHaveBeenCalledWith(1);
  });

  test('other buttons do nothing, and a canvas without a height does not divide by zero', () => {
    send('pointerdown', at(1, 0, 0, { button: 2 }));
    send('pointermove', at(1, 10, 0));
    expect(view.orbit).not.toHaveBeenCalled();
    Object.defineProperty(canvas, 'clientHeight', { value: 0, configurable: true });
    send('pointerdown', at(1, 0, 0));
    send('pointermove', at(1, 1, 0));
    expect(view.orbit).toHaveBeenCalledWith(Math.PI, 0);
  });
});

test('the wheel zooms, in pixels or lines, and the page does not scroll', () => {
  expect(send('wheel', { deltaY: 100, deltaMode: 0 }).defaultPrevented).toBe(true);
  expect(view.zoom).toHaveBeenLastCalledWith(Math.exp(0.1));
  send('wheel', { deltaY: -3, deltaMode: 1 });
  expect(view.zoom).toHaveBeenLastCalledWith(Math.exp(-0.048));
});

describe('keyboard', () => {
  test.each([
    ['ArrowLeft', {}, 'orbit', [-TURN_STEP, 0]],
    ['ArrowRight', {}, 'orbit', [TURN_STEP, 0]],
    ['ArrowUp', {}, 'orbit', [0, -TURN_STEP]],
    ['ArrowDown', {}, 'orbit', [0, TURN_STEP]],
    ['ArrowRight', { shiftKey: true }, 'pan', [0.1, 0]],
    ['+', {}, 'zoom', [1 / ZOOM_STEP]],
    ['=', {}, 'zoom', [1 / ZOOM_STEP]],
    ['-', {}, 'zoom', [ZOOM_STEP]],
    ['0', {}, 'resetView', []],
  ])('%s %o calls %s', (key, modifiers, method, args) => {
    expect(send('keydown', { key, ...modifiers }).defaultPrevented).toBe(true);
    const numbers = view[method].mock.calls[0].map((value) => value + 0); // -0 is 0
    expect(numbers).toEqual(args.map((value) => value + 0));
  });

  test.each([['Tab', {}], ['+', { ctrlKey: true }], ['-', { metaKey: true }], ['ArrowLeft', { altKey: true }]])(
    '%s %o stays with the browser',
    (key, modifiers) => {
      expect(send('keydown', { key, ...modifiers }).defaultPrevented).toBe(false);
      Object.values(view).forEach((method) => expect(method).not.toHaveBeenCalled());
    },
  );
});

test('after detaching nothing reacts', () => {
  detach();
  send('keydown', { key: '+' });
  send('wheel', { deltaY: 1, deltaMode: 0 });
  expect(view.zoom).not.toHaveBeenCalled();
});
