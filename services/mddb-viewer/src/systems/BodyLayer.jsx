import { useEffect } from 'react';
import { readingGeometry } from '@panel/lib/reading-layout';
import { useLatest } from '@panel/lib/use-latest';
import { fetchTissue } from '../lib/tissue';
import PictureCanvas from '../station/PictureCanvas';

/** The tissues of the image the trunk is measured in, over that image. Mounted anew for every set of `masks`. */
export default function BodyLayer({ request, masks, axes, box }) {
  const { data, run } = useLatest();
  useEffect(() => {
    void run((signal) => fetchTissue({ request, masks }, signal));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [run]);
  return data && <PictureCanvas bitmap={data.bitmap} geometry={readingGeometry(data.geometry, axes)} box={box} data-system="body" role="img" aria-label="Fat and muscle, coloured" />;
}
