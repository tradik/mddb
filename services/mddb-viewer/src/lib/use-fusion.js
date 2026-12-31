import { useEffect, useState } from 'react';
import { fetchSurface } from '@panel/lib/fetch-surface';
import { parseGlb } from '@panel/lib/glb';
import { useLatest } from '@panel/lib/use-latest';
import { NO_NUDGE, alignVolumes, startAnchor } from './alignment';
import { organSurface, sharedOrgans } from './organ-surface';

/** The share of the stack at which the middle of a surface lies, from its place along the body. */
function sliceOf({ mesh, volume }) {
  const { firstMm, lastMm, size } = volume;
  const { min, max } = mesh.bounds;
  const headMm = ((min[2] + max[2]) / 2) * 1000 * volume.axes.slice.sign;
  return ((headMm - firstMm) / (lastMm - firstMm)) * (size.slice - 1);
}

/** Whether slices of a volume run along the body and their places are known, as `sliceOf` needs. */
const isStacked = ({ axes, firstMm, lastMm }) => axes?.slice.patient === 2 && firstMm !== null && lastMm !== null && firstMm !== lastMm;

const START = { mode: 'blend', opacity: 50, curtain: 50, threshold: 60, tint: '#ff9100', hasOutlines: true, nudge: NO_NUDGE };

/**
 * One study laid over another: how it is drawn and how both are aligned.
 * `sides` are the two of the viewer and `rule` how their positions match.
 * Without a shared frame of reference an organ extracted on both dates gives
 * the height; `alignedOn` is its label. `alignment` is null until both sizes
 * are known.
 */
export function useFusion({ isOn, collection, sides, rule }) {
  const [settings, setSettings] = useState(START);
  const { data: height, busy, run } = useLatest();
  const [first, second] = sides;
  const [a, b] = [first?.volume, second?.volume];
  const pair = isOn && a && b ? `${first.series.key} ${second.series.key}` : null;
  const shared = pair ? sharedOrgans(first.series, second.series) : [];
  const largest = shared[0]?.label;
  const needsOrgan = pair && rule === 'relative' && largest && isStacked(a) && isStacked(b);

  const alignOn = (label) => run(async (signal) => {
    const [from, to] = await Promise.all([first, second].map(async ({ series, volume }) => {
      const mesh = parseGlb(await fetchSurface(organSurface(collection, series, label), { signal }));
      return sliceOf({ mesh, volume });
    }));
    return { pair, label, from, to };
  });
  useEffect(() => {
    if (needsOrgan) void alignOn(largest);
    // The organ is chosen once for a pair of series; later the person decides.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [pair, Boolean(needsOrgan)]);

  const change = (patch) => setSettings((s) => ({ ...s, ...patch }));
  let alignment = null;
  const isOnOrgan = Boolean(pair) && height?.pair === pair;
  if (pair && rule) {
    const anchor = startAnchor(rule, a, b);
    if (isOnOrgan) {
      anchor.from = { ...anchor.from, slice: height.from };
      anchor.to = { ...anchor.to, slice: height.to };
    }
    alignment = alignVolumes(a, b, anchor, settings.nudge);
  }
  return { ...settings, change, alignment, alignedOn: isOnOrgan ? height.label : null, isAligning: busy, organs: shared.map(({ label }) => label), alignOn, isOn };
}
