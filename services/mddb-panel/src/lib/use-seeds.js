import { useState } from 'react';
import { pointLabel } from './dicom-segment';

const isSame = (point) => (other) => pointLabel(other) === pointLabel(point);

/** The points a region is grown from, in the order they were set, each once. */
export function useSeeds() {
  const [points, setPoints] = useState([]);
  const add = (point) => setPoints((all) => (all.some(isSame(point)) ? all : [...all, point]));
  const remove = (point) => setPoints((all) => all.filter((other) => !isSame(point)(other)));
  const clear = () => setPoints([]);
  return { points, add, remove, clear };
}
