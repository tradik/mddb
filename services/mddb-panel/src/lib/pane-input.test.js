// @vitest-environment jsdom
// pane-input: what the wheel, a drag and the keys do, by tool.
import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { fireEvent } from '@testing-library/react';
import { TOOLS, attachPaneInput } from './pane-input';
import { START_VIEW } from './plane-view';

let element;
let pane;
let detach;

beforeEach(() => {
  element = document.createElement('div');
  element.tabIndex = 0;
  document.body.append(element);
  element.setPointerCapture = vi.fn();
  vi.spyOn(element, 'getBoundingClientRect').mockReturnValue({ left: 10, top: 20 });
  pane = {
    tool: 'crosshair', index: 30, last: 79, view: START_VIEW, area: { width: 400, height: 400 }, window: { center: 40, width: 400, unit: 'HU' },
    ...Object.fromEntries(['moveTo', 'pointTo', 'setView', 'setWindow', 'setTool', 'toggleOnly', 'mark'].map((name) => [name, vi.fn()])),
  };
  detach = attachPaneInput(element, () => pane);
});
afterEach(() => {
  detach();
  element.remove();
});

const pointer = (type, x, y, init) => fireEvent(element, new PointerEvent(type, { pointerId: 1, clientX: x + 10, clientY: y + 20, bubbles: true, cancelable: true, ...init }));
const drag = (dx, dy) => {
  pointer('pointerdown', 100, 100);
  pointer('pointermove', 100 + dx, 100 + dy);
  pointer('pointerup', 100 + dx, 100 + dy);
};

describe('the wheel', () => {
  test('moves by travel or by line and never scrolls the page', () => {
    expect(fireEvent.wheel(element, { deltaY: 60 })).toBe(false);
    expect(pane.moveTo).not.toHaveBeenCalled(); // not a whole step yet
    fireEvent.wheel(element, { deltaY: 60 });
    fireEvent.wheel(element, { deltaY: -3, deltaMode: 1 });
    fireEvent.wheel(element, { deltaY: -3, deltaMode: 1 });
    expect(pane.moveTo.mock.calls).toEqual([[31], [29]]);
  });

  test('with Ctrl it zooms at the pointer', () => {
    fireEvent.wheel(element, { deltaY: -100, ctrlKey: true, clientX: 210, clientY: 220 });
    expect(pane.setView).toHaveBeenCalledWith({ zoom: 1.25, x: 0, y: 0 });
    expect(pane.moveTo).not.toHaveBeenCalled();
  });
});

describe('a drag', () => {
  test('the crosshair follows from the first press, and the pane takes the focus', () => {
    drag(5, 7);
    expect(pane.pointTo.mock.calls).toEqual([[{ x: 100, y: 100 }], [{ x: 105, y: 107 }]]);
    expect(document.activeElement).toBe(element);
    pointer('pointermove', 1, 1); // after the end
    expect(pane.pointTo).toHaveBeenCalledTimes(2);
  });

  test.each([
    ['scroll', 'moveTo', 32],
    ['window', 'setWindow', { center: 52, width: 420 }],
    ['pan', 'setView', { zoom: 1, x: 0.05, y: 0.03 }],
  ])('%s', (tool, call, value) => {
    pane.tool = tool;
    drag(20, 12);
    expect(pane[call].mock.calls).toEqual([[value]]);
    expect(pane.pointTo).not.toHaveBeenCalled();
  });

  test('zoom: up enlarges around the point where it began', () => {
    pane.tool = 'zoom';
    drag(0, -200);
    const [view] = pane.setView.mock.calls[0];
    expect(view.zoom).toBeCloseTo(Math.E);
    expect(view.x).toBeCloseTo((0.25 - 0.5) * (1 - Math.E));
  });

  test('without a picture there is no window to drag', () => {
    Object.assign(pane, { tool: 'window', window: undefined });
    drag(20, 0);
    expect(pane.setWindow).not.toHaveBeenCalled();
  });

  test('other buttons and a second finger do nothing; a cancelled drag ends', () => {
    pointer('pointerdown', 1, 1, { button: 2 });
    expect(pane.pointTo).not.toHaveBeenCalled();
    pointer('pointerdown', 1, 1);
    pointer('pointerdown', 9, 9, { pointerId: 2 });
    pointer('pointermove', 9, 9, { pointerId: 2 });
    pointer('pointerup', 9, 9, { pointerId: 2 });
    expect(pane.pointTo).toHaveBeenCalledTimes(1);
    pointer('pointercancel', 1, 1);
    pointer('pointermove', 5, 5);
    expect(pane.pointTo).toHaveBeenCalledTimes(1);
  });
});

describe('keys', () => {
  const key = (name, init) => fireEvent.keyDown(element, { key: name, ...init });

  test.each([
    ['ArrowRight', 31], ['ArrowUp', 31], ['ArrowLeft', 29], ['ArrowDown', 29], ['PageUp', 40], ['PageDown', 20], ['Home', 0], ['End', 79],
  ])('%s moves to %i', (name, index) => {
    expect(key(name)).toBe(false);
    expect(pane.moveTo).toHaveBeenCalledWith(index);
  });

  test('zoom, pan and fit', () => {
    key('+');
    key('=');
    pane.view = { zoom: 2.5, x: 0, y: 0 };
    key('-');
    key('ArrowLeft', { shiftKey: true });
    key('0');
    expect(pane.setView.mock.calls.map(([view]) => view)).toEqual([
      { zoom: 1.25, x: 0, y: 0 }, { zoom: 1.25, x: 0, y: 0 }, { zoom: 2, x: 0, y: 0 }, { zoom: 2.5, x: -0.1, y: 0 }, START_VIEW]);
  });

  test('each tool has its key, also in upper case', () => {
    TOOLS.forEach((tool) => key(tool.key.toUpperCase()));
    expect(pane.setTool.mock.calls.flat()).toEqual(['crosshair', 'scroll', 'window', 'zoom', 'pan']);
  });

  test('one plane alone, and a point, where they are available', () => {
    key('m');
    key('Enter');
    expect([pane.toggleOnly, pane.mark].map((fn) => fn.mock.calls.length)).toEqual([1, 1]);
    pane.mark = undefined;
    expect(key('Enter')).toBe(true);
  });

  test('the shortcuts of the browser and other keys keep their meaning', () => {
    expect([key('+', { ctrlKey: true }), key('p', { metaKey: true }), key('ArrowLeft', { altKey: true }), key('Tab')]).toEqual([true, true, true, true]);
  });
});
