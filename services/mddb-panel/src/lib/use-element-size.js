import { useEffect, useState } from 'react';

/** The inner size of the element in `ref`, kept up to date; null before it is known. */
export function useElementSize(ref) {
  const [size, setSize] = useState(null);
  useEffect(() => {
    const observer = new ResizeObserver(([{ contentRect: { width, height } }]) => {
      setSize(width > 0 && height > 0 ? { width, height } : null);
    });
    observer.observe(ref.current);
    return () => observer.disconnect();
  }, [ref]);
  return size;
}
