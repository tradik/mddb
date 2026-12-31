// @vitest-environment jsdom
// ModelViewer: one date or an overlay, its controls, the states of a load,
// the text alternative, and the fallback without WebGL2.
import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { StrictMode } from 'react';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import ModelViewer from './ModelViewer';
import { KEPT_RESULTS } from '../lib/use-mesh-models';
import { TETRAHEDRON, writeGlb } from '../../test/glb-fixture';
import { fakeWebGl2, stubAnimationFrames, stubResizeObserver } from '../../test/fake-webgl2';

const LABEL = "Each model is shown in its own scanner's coordinates. The studies are not aligned; an offset between models is not a measured change.";
const study = (month, url = `/m${month}`) => ({ date: `2026-0${month}-01`, url, label: `CT 2026-0${month}-01` });
const models = [study(1), study(2), study(3)];
const surface = () => writeGlb(TETRAHEDRON);

let gl;
let frames;
let fetchModel;

beforeEach(() => {
  gl = fakeWebGl2();
  frames = stubAnimationFrames();
  stubResizeObserver();
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockImplementation(() => gl);
  fetchModel = vi.fn(async () => surface());
});
afterEach(cleanup);

/** Renders the viewer and lets its loads settle. */
async function show(props = {}) {
  const all = { models, fetchModel, ...props };
  const ui = render(<ModelViewer {...all} />);
  await act(async () => {});
  return { ...ui, change: async (next) => { ui.rerender(<ModelViewer {...all} {...next} />); await act(async () => {}); } };
}
const click = async (name) => { fireEvent.click(screen.getByRole('button', { name })); await act(async () => {}); };
const lastFrame = () => { frames.flush(); return gl.lastFrame(); };
const canvasLabel = () => screen.getByRole('img').getAttribute('aria-label');
const fetched = () => fetchModel.mock.calls.map(([url]) => url);

describe('one date', () => {
  test('the latest is shown, described, and drawn opaque', async () => {
    await show();
    expect(fetched()).toEqual(['/m3']);
    expect(screen.getByText(LABEL)).toBeTruthy();
    expect(canvasLabel()).toBe('3D surface view. 2026-03-01: values 300 to 3071, 4 triangles.');
    expect(lastFrame().draws).toMatchObject([{ blended: false, count: 12 }]);
    expect(screen.queryByRole('checkbox')).toBeNull();
  });

  test('another date replaces it; a date seen before is not loaded again', async () => {
    await show();
    const select = screen.getByRole('combobox', { name: 'Date' });
    fireEvent.change(select, { target: { value: '2026-01-01#1' } });
    expect(canvasLabel()).toContain('2026-01-01: loading');
    await act(async () => {});
    expect(canvasLabel()).toContain('2026-01-01: values');
    fireEvent.change(select, { target: { value: '2026-03-01#1' } });
    await act(async () => {});
    expect(fetched()).toEqual(['/m3', '/m1']);
  });

  test('the opacity slider makes it translucent', async () => {
    await show();
    fireEvent.change(screen.getByRole('slider', { name: 'Opacity of CT 2026-03-01' }), { target: { value: '30' } });
    const frame = lastFrame();
    expect(frame.colors.at(-1)).toBe(0.3);
    expect(frame.draws).toMatchObject([{ blended: true, count: 12 }]);
  });

  test('no models', async () => {
    await show({ models: [] });
    expect(screen.getByText('No models to show.')).toBeTruthy();
    expect(canvasLabel()).toBe('3D view, no date shown.');
    expect(fetchModel).not.toHaveBeenCalled();
  });
});

describe('overlay', () => {
  test('each date has a toggle, a colour and an opacity', async () => {
    await show({ overlay: true });
    await click('CT 2026-01-01');
    expect(screen.getByRole('button', { name: 'CT 2026-01-01' }).getAttribute('aria-pressed')).toBe('true');
    expect(screen.getAllByRole('slider')).toHaveLength(2);
    expect(lastFrame().draws).toMatchObject([{ blended: true, count: 24 }]);
    await click('CT 2026-03-01');
    await click('CT 2026-01-01');
    expect(canvasLabel()).toBe('3D view, no date shown.');
    expect(lastFrame().draws).toEqual([]);
  });

  test('"centre models" is display only and moves the models together', async () => {
    await show({ overlay: true });
    fireEvent.click(screen.getByRole('checkbox', { name: /Centre models \(display only/ }));
    expect(lastFrame().offsets[2]).toBeCloseTo(-0.15);
  });

  test('at most four dates at once', async () => {
    await show({ overlay: true, models: [1, 2, 3, 4, 5].map((month) => study(month)) });
    expect(screen.getByText('Up to 4 dates at once.')).toBeTruthy();
    for (const month of [1, 2, 3]) await click(`CT 2026-0${month}-01`);
    expect(screen.getByRole('button', { name: 'CT 2026-04-01' }).disabled).toBe(true);
    expect(screen.getByRole('button', { name: 'CT 2026-05-01' }).disabled).toBe(false);
  });
});

describe('view', () => {
  test.each(['Turn left', 'Turn right', 'Turn up', 'Turn down', 'Zoom in', 'Zoom out'])('%s, and reset', async (name) => {
    await show();
    const home = [...lastFrame().camera];
    await click(name);
    expect([...lastFrame().camera]).not.toEqual(home);
    await click('Reset view');
    expect([...lastFrame().camera]).toEqual(home);
  });

  test('the canvas takes the keyboard and says how', async () => {
    await show();
    const canvas = screen.getByRole('img');
    expect(canvas.tabIndex).toBe(0);
    expect(document.getElementById(canvas.getAttribute('aria-describedby')).textContent).toContain('arrow keys turn');
    const home = [...lastFrame().camera];
    fireEvent.keyDown(canvas, { key: 'ArrowLeft' });
    expect([...lastFrame().camera]).not.toEqual(home);
  });
});

describe('states of a load', () => {
  test('an empty surface', async () => {
    fetchModel.mockResolvedValue(writeGlb(null));
    await show();
    expect(screen.getByText('no voxels in this range (values 300 to 3071)')).toBeTruthy();
    expect(screen.queryByRole('slider')).toBeNull();
    expect(lastFrame().draws).toEqual([]);
  });

  test('a surface cut at the edge says so', async () => {
    fetchModel.mockResolvedValue(writeGlb(TETRAHEDRON, { report: { open: true } }));
    await show();
    expect(screen.getByText(/The surface is cut at the edge/)).toBeTruthy();
  });

  test('a failed load is shown, reported and can be tried again', async () => {
    const onError = vi.fn();
    fetchModel.mockRejectedValueOnce(new Error('403 forbidden'));
    await show({ onError });
    expect(screen.getByRole('alert').textContent).toBe('403 forbidden');
    expect(onError).toHaveBeenCalledWith('CT 2026-03-01: 403 forbidden');
    expect(canvasLabel()).toContain('could not be loaded');
    await click('Try again');
    expect(screen.queryByRole('alert')).toBeNull();
    expect(canvasLabel()).toContain('4 triangles');
  });

  test('an error without a message, and without a listener', async () => {
    fetchModel.mockRejectedValueOnce(undefined);
    await show();
    expect(screen.getByRole('alert').textContent).toBe('The surface could not be loaded.');
  });
});

describe('changing models', () => {
  /** A fetchModel whose answers are given by hand, by URL. */
  function pendingFetch() {
    const calls = {};
    fetchModel = vi.fn((url, { signal }) => new Promise((resolve, reject) => { calls[url] = { resolve, reject, signal }; }));
    return calls;
  }

  test('a new value range keeps the date, aborts the old load and ignores its answer', async () => {
    const calls = pendingFetch();
    const onError = vi.fn();
    const ui = await show({ onError });
    fireEvent.change(screen.getByRole('combobox'), { target: { value: '2026-02-01#1' } });
    await ui.change({ models: [study(1, '/n1'), study(2, '/n2'), study(3, '/n3')] });
    expect(Object.keys(calls)).toEqual(['/m3', '/m2', '/n2']);
    expect(calls['/m2'].signal.aborted).toBe(true);
    await act(async () => { calls['/m2'].reject(new Error('aborted')); calls['/m3'].resolve(surface()); });
    expect(onError).not.toHaveBeenCalled();
    expect(canvasLabel()).toContain('2026-02-01: loading');
    await act(async () => calls['/n2'].resolve(surface()));
    expect(canvasLabel()).toContain('2026-02-01: values');
  });

  test('a new array with the same models loads nothing twice', async () => {
    pendingFetch();
    const ui = await show();
    await ui.change({ models: models.map((m) => ({ ...m })) });
    expect(fetchModel).toHaveBeenCalledTimes(1);
  });

  test('only the last few surfaces are kept', async () => {
    const ui = await show({ models: [study(1, '/0')] });
    for (let i = 1; i <= KEPT_RESULTS; i++) await ui.change({ models: [study(1, `/${i}`)] });
    fetchModel.mockClear();
    await ui.change({ models: [study(1, '/1')] });
    expect(fetchModel).not.toHaveBeenCalled();
    await ui.change({ models: [study(1, '/0')] });
    expect(fetched()).toEqual(['/0']);
  });

  test('unmounting aborts the load and frees every GL object', async () => {
    const calls = pendingFetch();
    const ui = await show();
    ui.unmount();
    expect(calls['/m3'].signal.aborted).toBe(true);
    expect(gl.alive.size).toBe(0);
  });

  test('StrictMode leaves one renderer', async () => {
    render(<StrictMode><ModelViewer models={models} fetchModel={fetchModel} /></StrictMode>);
    await waitFor(() => expect(canvasLabel()).toContain('4 triangles'));
    expect([...gl.alive].filter(({ kind }) => kind === 'Program')).toHaveLength(1);
  });
});

describe('without WebGL2', () => {
  test('the surfaces are described in text', async () => {
    gl = null;
    await show({ overlay: true });
    expect(screen.queryByRole('img')).toBeNull();
    expect(screen.queryByRole('button', { name: 'Reset view' })).toBeNull();
    expect(screen.getByRole('status').textContent).toContain('WebGL 2 is not available');
    const item = within(screen.getByRole('listitem'));
    expect(item.getByText('values 300 to 3071, 4 triangles')).toBeTruthy();
    expect(item.getByText('x 0 to 100 mm, y 0 to 200 mm, z 0 to 300 mm')).toBeTruthy();
    expect(screen.getByText(LABEL)).toBeTruthy();
  });

  test('a lost context is explained until it is back', async () => {
    await show();
    fireEvent(screen.getByRole('img'), new Event('webglcontextlost', { cancelable: true }));
    expect(screen.getByRole('status').textContent).toContain('paused');
    fireEvent(screen.getByRole('img'), new Event('webglcontextrestored'));
    expect(screen.queryByRole('status')).toBeNull();
    expect(lastFrame().draws).toHaveLength(1);
  });
});
