import { useEffect } from 'react';
import { fetchSurface } from '@panel/lib/fetch-surface';
import { parseGlb } from '@panel/lib/glb';
import { useLatest } from '@panel/lib/use-latest';
import { DIRECTIONS, diametersText, mmText } from '../lib/diameters';
import { maskSurface } from '../lib/organ-surface';
import ErrorNote from '../ui/ErrorNote';

const MM = 1000;

/** The three diameters of a stored focus; those of an older mask come from its surface. */
export default function FocusSize({ mask, ...place }) {
  return mask.sizeMm ? <p className="text-xs">Diameters: {diametersText(mask.sizeMm, place.series)}</p> : <FromSurface mask={mask} {...place} />;
}

function FromSurface({ collection, series, mask }) {
  const { data, error, run } = useLatest();
  const url = maskSurface(collection, series, mask);
  useEffect(() => {
    void run(async (signal) => parseGlb(await fetchSurface(url, { signal })).bounds);
  }, [run, url]);
  if (error) return <ErrorNote error={error} />;
  if (!data) return null;
  return <p className="text-xs">Diameters: {DIRECTIONS.map((direction, axis) => `${mmText((data.max[axis] - data.min[axis]) * MM)} ${direction}`).join(', ')}</p>;
}
