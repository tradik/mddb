import { useState } from 'react';

const KEY = 'mddb-viewer-reference-ranges';

/**
 * Whether published values stand beside the measurements: `isOn` where the
 * server has them, `isShown` as chosen for as long as the tab is open. `option`
 * is what a request says about them, nothing for a server that does not know
 * them.
 */
export function useReferenceRanges(isOn) {
  const [isWanted, setWanted] = useState(() => sessionStorage.getItem(KEY) !== 'off');
  const isShown = isOn && isWanted;
  return {
    isOn, isShown, option: isOn ? isWanted : undefined,
    setShown: (next) => {
      sessionStorage.setItem(KEY, next ? 'on' : 'off');
      setWanted(next);
    },
  };
}
