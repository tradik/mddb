import { lazy } from 'react';
import PartNotLoaded from '../components/PartNotLoaded';

/**
 * React.lazy for a page or a component; `load` is its dynamic import. A
 * failed import shows a notice in its place instead of taking the panel down.
 */
export function lazyPart(load) {
  return lazy(() => load().catch(() => ({ default: PartNotLoaded })));
}
